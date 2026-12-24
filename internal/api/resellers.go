// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Reseller Center: who is a reseller, privileges, IP addresses, name servers.

type MakeResellerReq struct {
	OwnSelf bool `json:"own_self"` // the reseller owns its own account
}

type PrivListReq struct {
	Privs []string `json:"privs"`
}

type ResellerIDsReq struct {
	IDs []int64 `json:"ids"`
}

type MyNameserversReq struct {
	Nameservers []string `json:"nameservers"`
}

type resellerRow struct {
	ID       int64  `db:"id" json:"id"`
	Username string `db:"username" json:"username"`
	Domain   string `db:"primary_domain" json:"domain"`
	Status   string `db:"status" json:"status"`
	Accounts int64  `db:"accounts" json:"accounts"`
	OwnSelf  bool   `db:"own_self" json:"own_self"`
}

func (s *Server) mountResellers(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/resellers", "accounts", "Resellers with the number of their accounts", nil, s.h(s.resellerList))
	s.opPerm(r, rbac.TokensSelf, "GET", "/admin/privileges", "accounts", "Every privilege of a reseller, and the stored lists", nil, s.h(s.privCatalogue))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/privilege-lists/{name}", "accounts", "Store a list of privileges", PrivListReq{}, s.h(s.putPrivList))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/privilege-lists/{name}", "accounts", "Delete a list of privileges", nil, s.h(s.delPrivList))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/accounts/{id}/reseller", "accounts", "Give an account reseller privileges", MakeResellerReq{}, s.h(s.makeReseller))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/accounts/{id}/reseller", "accounts", "Take the reseller privileges away; the reseller's accounts and packages go to root", nil, s.h(s.dropReseller))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/resellers/reset", "accounts", "Resellers may use only their own packages again", ResellerIDsReq{}, s.h(s.resetResellers))
	s.opPerm(r, rbac.HostingRead, "GET", "/admin/my-nameservers", "accounts", "Name servers of the logged-in reseller", nil, s.h(s.myNameservers))
	s.opPerm(r, rbac.HostingWrite, "PUT", "/admin/my-nameservers", "accounts", "Set them", MyNameserversReq{}, s.h(s.putMyNameservers))
}

func (s *Server) resellerList(_ http.ResponseWriter, r *http.Request) (any, error) {
	return store.Select[resellerRow](r.Context(), s.Store.R, `SELECT u.id, u.username, u.primary_domain, u.status, COALESCE(u.owner_id=u.id,0) AS own_self,
		(SELECT COUNT(*) FROM users c WHERE c.owner_id=u.id) AS accounts FROM users u WHERE u.role='reseller' AND u.status<>'terminating' ORDER BY u.username`)
}

type privList struct {
	Name  string   `json:"name"`
	Privs []string `json:"privs"`
}

func (s *Server) privCatalogue(_ http.ResponseWriter, r *http.Request) (any, error) {
	if userOf(r).Role == "reseller" { // for the page of its API tokens
		return map[string]any{"privileges": privileges}, nil
	}
	rows, err := store.Select[struct {
		Name  string `db:"name"`
		Privs string `db:"privs"`
	}](r.Context(), s.Store.R, `SELECT name, privs FROM privilege_lists ORDER BY name`)
	if err != nil {
		return nil, err
	}
	lists := []privList{}
	for _, x := range rows {
		l := privList{Name: x.Name, Privs: []string{}}
		_ = json.Unmarshal([]byte(x.Privs), &l.Privs)
		lists = append(lists, l)
	}
	return map[string]any{"privileges": privileges, "standard": standardPrivs(), "lists": lists}, nil
}

var rePrivList = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.-]{0,59}$`)

func tidyPrivs(in []string) ([]string, error) {
	out := []string{}
	for _, c := range in {
		if _, ok := privKnown[c]; !ok {
			return nil, &apiError{Status: 400, Code: "unknown_privilege", Field: "privs", Message: c}
		}
	}
	for _, p := range privileges { // one order, no doubles
		if slices.Contains(in, p.Code) {
			out = append(out, p.Code)
		}
	}
	return out, nil
}

func (s *Server) putPrivList(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PrivListReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(chi.URLParam(r, "name"))
	if !rePrivList.MatchString(name) {
		return nil, badField("invalid_name", "name")
	}
	l, err := tidyPrivs(in.Privs)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(l)
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO privilege_lists(name,privs) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET privs=excluded.privs`, name, string(b)); err != nil {
		return nil, err
	}
	s.audit(r, "reseller.list", name, strings.Join(l, " "), true)
	return s.privCatalogue(w, r)
}

func (s *Server) delPrivList(w http.ResponseWriter, r *http.Request) (any, error) {
	name := chi.URLParam(r, "name")
	res, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM privilege_lists WHERE name=?`, name)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, notFound()
	}
	s.audit(r, "reseller.list", name, "deleted", true)
	return s.privCatalogue(w, r)
}

func (s *Server) makeReseller(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in MakeResellerReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	if u.Role != "user" {
		return nil, conflict("already_reseller")
	}
	q := `UPDATE users SET role='reseller', max_accounts=-1, reseller_disk_mb=-1, owner_id=CASE WHEN ? THEN id ELSE owner_id END, version=version+1 WHERE id=? AND role='user'`
	b, _ := json.Marshal(standardPrivs())
	if err := s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), q, in.OwnSelf, u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO reseller_limits(user_id,privs,updated_at) VALUES(?,?,?) ON CONFLICT(user_id) DO NOTHING`, u.ID, string(b), s.Now().Unix())
		return err
	}); err != nil {
		return nil, err
	}
	s.audit(r, "reseller.add", u.Username, "", true)
	return map[string]any{"ok": true}, nil
}

func (s *Server) dropReseller(_ http.ResponseWriter, r *http.Request) (any, error) {
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	if u.Role != "reseller" {
		return nil, notFound()
	}
	to := userOf(r).ID
	if root, err := s.userByName(r.Context(), rootUser); err == nil {
		to = root.ID
	}
	var moved int64
	if err := s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), `UPDATE users SET owner_id=?, version=version+1 WHERE owner_id=?`, to, u.ID)
		if err != nil {
			return err
		}
		moved, _ = res.RowsAffected()
		for _, q := range []string{`UPDATE packages SET owner_id=NULL WHERE owner_id=?`, `DELETE FROM reseller_limits WHERE user_id=?`,
			`UPDATE users SET role='user', max_accounts=-1, reseller_disk_mb=-1, version=version+1 WHERE id=?`, `DELETE FROM sessions WHERE realm='admin' AND user_id=?`} {
			if _, err := tx.ExecContext(r.Context(), q, u.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.audit(r, "reseller.remove", u.Username, "", true)
	return map[string]any{"ok": true, "moved": moved}, nil
}

func (s *Server) resetResellers(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ResellerIDsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.IDs) == 0 {
		return nil, badField("nothing_to_change", "ids")
	}
	for _, id := range in.IDs {
		u, err := s.userByID(r.Context(), id)
		if err != nil || u.Role != "reseller" {
			return nil, notFound()
		}
		l := slices.DeleteFunc(s.privsOf(r.Context(), s.Store.R, id), func(c string) bool { return c == "viewglobalpackages" })
		b, _ := json.Marshal(l)
		if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO reseller_limits(user_id,privs,updated_at) VALUES(?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET privs=excluded.privs, packages_on=0, allowed_packages='[]', package_counts='{}', updated_at=excluded.updated_at`, id, string(b), s.Now().Unix()); err != nil {
			return nil, err
		}
		s.audit(r, "reseller.reset", u.Username, "", true)
	}
	return map[string]any{"ok": true}, nil
}

// ---- name servers and addresses of a reseller's accounts --------------------------

func tidyNS(in []string) ([]string, error) {
	out := []string{}
	for _, n := range in {
		n = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(n), "."))
		if n == "" {
			continue
		}
		if validate.Domain(n) != nil || slices.Contains(out, n) {
			return nil, badField("invalid_nameservers", "nameservers")
		}
		out = append(out, n)
	}
	if len(out) == 1 || len(out) > 4 {
		return nil, badField("invalid_nameservers", "nameservers")
	}
	return out, nil
}

func (s *Server) myNameservers(_ http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	if u.Role != "reseller" {
		return nil, forbidden()
	}
	return map[string]any{"nameservers": s.resellerNS(r.Context(), u.ID), "server": s.nameservers()}, nil
}

func (s *Server) putMyNameservers(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MyNameserversReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	if u.Role != "reseller" {
		return nil, forbidden()
	}
	ns, err := tidyNS(in.Nameservers)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO reseller_limits(user_id,nameservers,updated_at) VALUES(?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET nameservers=excluded.nameservers, updated_at=excluded.updated_at`, u.ID, strings.Join(ns, " "), s.Now().Unix()); err != nil {
		return nil, err
	}
	s.audit(r, "reseller.nameservers", u.Username, strings.Join(ns, " "), true)
	return s.myNameservers(w, r)
}

func (s *Server) resellerNS(ctx context.Context, id int64) []string {
	var v string
	_ = s.Store.R.QueryRowContext(ctx, `SELECT nameservers FROM reseller_limits WHERE user_id=?`, id).Scan(&v)
	return strings.Fields(v)
}

// nameserversFor: new zones of an account use the name servers of its
// reseller; a reseller's own account uses them too.
func (s *Server) nameserversFor(ctx context.Context, u *store.User) []string {
	id := int64(0)
	switch {
	case u == nil:
	case u.Role == "reseller":
		id = u.ID
	case u.OwnerID != nil:
		id = *u.OwnerID
	}
	if ns := s.resellerNS(ctx, id); len(ns) > 0 {
		return ns
	}
	return s.nameservers()
}

// resellerMainIP is the shared address for new accounts of a reseller ("" = the server's).
func (s *Server) resellerMainIP(ctx context.Context, owner *store.User) string {
	if owner == nil || owner.Role != "reseller" {
		return ""
	}
	var ip string
	_ = s.Store.R.QueryRowContext(ctx, `SELECT main_ip FROM reseller_limits WHERE user_id=?`, owner.ID).Scan(&ip)
	if ip == s.serverIP() {
		return ""
	}
	return ip
}

// delegatedIPs: ok reports whether the reseller may use ip for an account of its own.
func (s *Server) delegatedIPs(ctx context.Context, owner *store.User) func(ip string) bool {
	if owner == nil || owner.Role != "reseller" {
		return func(string) bool { return true }
	}
	l := s.resellerLimitsOf(ctx, s.Store.R, owner)
	return func(ip string) bool { return !l.IPsOn || slices.Contains(l.IPs, ip) }
}

func tidyIPs(in []string) ([]string, error) {
	out := []string{}
	for _, x := range in {
		a, err := netip.ParseAddr(strings.TrimSpace(x))
		if err != nil || !a.Is4() {
			return nil, badField("invalid_ip", "ips")
		}
		if v := a.String(); !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, nil
}
