// SPDX-License-Identifier: Apache-2.0

package api

// v1.2 account functions of the administrator panel: every domain of the
// server, the account's own functions used on its behalf, demo mode, forced
// password change and messages to all users.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

const jobAnnounce = "mail.announce"

type AccountFlagsReq struct {
	Demo               *bool `json:"demo,omitempty"`
	MustChangePassword *bool `json:"must_change_password,omitempty"`
}

type AnnounceReq struct {
	To      string `json:"to"`   // users | resellers | all
	From    string `json:"from"` // sender address
	Name    string `json:"name,omitempty"`
	All     bool   `json:"all,omitempty"` // users: also the customers of resellers
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func (s *Server) mountV12Accounts(r chi.Router) {
	s.opPerm(r, rbac.AccountsRead, "GET", "/admin/domains", "accounts", "Domains of every visible account (?kind=main,addon,sub,alias&q=&limit=&offset=)", nil, s.h(s.adminDomains))
	s.opPerm(r, rbac.AccountsWrite, "PUT", "/admin/accounts/{id}/flags", "accounts", "Demo mode, password change at the next login", AccountFlagsReq{}, s.h(s.putAccountFlags))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/announce", "accounts", "Send a message to every user or reseller (background job)", AnnounceReq{}, s.h(s.postAnnounce))
	s.Jobs().Register(jobAnnounce, s.runAnnounce)
	as := s.actAs()
	for _, m := range []string{"GET", "POST", "PUT", "DELETE"} {
		RoutePerm(m, "/admin/as/{id}/*", rbac.AccountsLoginAs)
		r.Method(m, "/admin/as/{id}/*", as)
	}
	s.mountV12Zones(r)
	s.mountResellers(r)
	s.mountBasic(r)
	s.mountNotices(r)
	s.mountSecPolicy(r)
}

// ---- account flags --------------------------------------------------------------

// accountFlag refuses what a demo account, or an account that must set a new
// password first, may not do. An administrator working in the account is not
// limited.
func (s *Server) accountFlag(r *http.Request, u *store.User) string {
	ss := sessionOf(r)
	if ss == nil || ss.ImpersonatorID != 0 {
		return ""
	}
	p := strings.TrimPrefix(r.URL.Path, "/api/v1")
	if teamOf(r) != nil && !u.Demo { // the owner has to do these things
		return ""
	}
	switch s.mustDo(r, u) {
	case "two_factor":
		if !strings.HasPrefix(p, "/account/totp/") && !strings.HasPrefix(p, "/account/preferences") && p != "/account/reauth" {
			return "two_factor_required"
		}
	case "questions":
		if !strings.HasPrefix(p, "/account/questions") && !strings.HasPrefix(p, "/account/preferences") && p != "/account/reauth" {
			return "questions_required"
		}
	}
	if !u.Demo && !u.MustChange {
		return ""
	}
	switch p {
	case "/account/password", "/account/preferences", "/account/reauth":
		if p == "/account/password" && u.Demo {
			return "demo_mode"
		}
		return ""
	}
	if u.MustChange && tokenOf(r) == nil {
		return "password_change_required"
	}
	if u.Demo && (r.Method != http.MethodGet && r.Method != http.MethodHead || strings.HasPrefix(p, "/user/terminal")) {
		return "demo_mode"
	}
	return ""
}

func (s *Server) putAccountFlags(w http.ResponseWriter, r *http.Request) (any, error) {
	var in AccountFlagsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	detail := []string{}
	if in.Demo != nil {
		if err := s.mustMay(r.Context(), userOf(r), "demo", "demo-setup"); err != nil {
			return nil, err
		}
		u.Demo = *in.Demo
		detail = append(detail, "demo="+strconv.FormatBool(u.Demo))
	}
	if in.MustChangePassword != nil {
		if err := s.mustMay(r.Context(), userOf(r), "must_change_password", "passwd"); err != nil {
			return nil, err
		}
		u.MustChange = *in.MustChangePassword
		detail = append(detail, "must_change_password="+strconv.FormatBool(u.MustChange))
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE users SET demo=?, must_change_password=?, version=version+1 WHERE id=?`, u.Demo, u.MustChange, u.ID); err != nil {
		return nil, err
	}
	s.audit(r, "account.flags", u.Username, strings.Join(detail, " "), true)
	return nil, nil
}

// ---- domains of the server ---------------------------------------------------------

type adminDomain struct {
	ID         int64  `db:"id" json:"id"`
	Name       string `db:"name" json:"name"`
	Kind       string `db:"kind" json:"kind"`
	Parent     string `db:"parent" json:"parent"`
	DocRoot    string `db:"docroot" json:"docroot"`
	Redirect   string `db:"redirect" json:"redirect"`
	PHPVersion string `db:"php_version" json:"php_version"`
	ZoneUser   string `db:"zone_user" json:"zone_user,omitempty"` // account a zone of the server was added for
	SSLStatus  string `db:"ssl_status" json:"ssl_status"`
	SSLExpires string `db:"ssl_expires" json:"ssl_expires"`
	UserID     int64  `db:"user_id" json:"user_id"`
	Username   string `db:"username" json:"username"` // "root" = a zone of the server itself
	Status     string `db:"status" json:"status"`
}

func (s *Server) adminDomains(w http.ResponseWriter, r *http.Request) (any, error) {
	me, q := userOf(r), r.URL.Query()
	where, args := []string{"1=1"}, []any{}
	if me.Role == "reseller" {
		where, args = append(where, "(u.owner_id=? OR u.id=?)"), append(args, me.ID, me.ID)
	}
	if k := q.Get("kind"); k != "" {
		kinds := strings.Split(k, ",")
		where = append(where, "d.kind IN (?"+strings.Repeat(",?", len(kinds)-1)+")")
		for _, x := range kinds {
			args = append(args, x)
		}
	}
	if q.Get("zones") == "" { // zones of the server itself are listed by the DNS pages only
		where, args = append(where, "u.username<>?"), append(args, rootUser)
	}
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		l := "%" + likeEscape(strings.ToLower(t)) + "%"
		where, args = append(where, `(d.name LIKE ? ESCAPE '\' OR u.username LIKE ? ESCAPE '\')`), append(args, l, l)
	}
	cond := " FROM domains d JOIN users u ON u.id=d.user_id LEFT JOIN domains p ON p.id=d.parent_id LEFT JOIN users zu ON zu.id=d.zone_user_id WHERE " + strings.Join(where, " AND ")
	var total int
	if err := s.Store.R.QueryRowContext(r.Context(), "SELECT COUNT(*)"+cond, args...).Scan(&total); err != nil {
		return nil, err
	}
	limit, offset := pageParams(r)
	rows, err := store.Select[adminDomain](r.Context(), s.Store.R, `SELECT d.id, d.name, d.kind, COALESCE(p.name,'') AS parent, COALESCE(zu.username,'') AS zone_user, d.docroot, d.redirect,
		d.php_version, d.ssl_status, d.ssl_expires, d.user_id, u.username, u.status`+cond+" ORDER BY d.name LIMIT ? OFFSET ?", append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []adminDomain{}
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	return rows, nil
}

// ---- act as an account ---------------------------------------------------------------

// actAs serves /admin/as/{id}/user/...: the functions of the user panel, done
// by an administrator (or the account's reseller) for one account. It gives no
// more than the one-time login link does (same permission); the audit log
// names both, as with that link. id of root = the DNS zones of the server.
func (s *Server) actAs() http.HandlerFunc {
	sub := chi.NewRouter()
	sub.Use(s.refuseWhileRelocating)
	s.userRoutes(sub)
	sub.NotFound(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 404, apiError{Code: "not_found"}) })
	sub.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 405, apiError{Code: "method_not_allowed"}) })
	return func(w http.ResponseWriter, r *http.Request) {
		me := userOf(r)
		_, path, ok := strings.Cut(r.URL.Path, "/user/")
		if !ok || strings.HasPrefix(path, "terminal") {
			writeJSON(w, 404, apiError{Code: "not_found"})
			return
		}
		u, err := s.actTarget(r, me, path)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		ss := store.Session{}
		if own := sessionOf(r); own != nil {
			ss = *own
			if ss.ImpersonatorID == 0 && ss.CreatedAt > ss.ReauthAt {
				ss.ReauthAt = ss.CreatedAt // the administrator's own login counts as recent
			}
		}
		ss.UserID, ss.ImpersonatorID = u.ID, me.ID
		ctx := context.WithValue(r.Context(), kUser, &u)
		ctx = context.WithValue(ctx, kSession, &ss)
		ctx = context.WithValue(ctx, chi.RouteCtxKey, chi.NewRouteContext())
		r2 := r.WithContext(ctx)
		r2.URL = new(url.URL)
		*r2.URL = *r.URL
		r2.URL.Path = "/user/" + path
		if _, raw, ok := strings.Cut(r.URL.RawPath, "/user/"); ok {
			r2.URL.RawPath = "/user/" + raw
		}
		sub.ServeHTTP(w, r2)
	}
}

func (s *Server) actTarget(r *http.Request, me *store.User, path string) (store.User, error) {
	if u, err := s.userByID(r.Context(), idParam(r, "id")); err == nil && u.Username == rootUser {
		if me.Role != "admin" || !(strings.HasPrefix(path, "dns/") || strings.HasPrefix(path, "dnsx/")) || !hasPerm(r, rbac.NetworkWrite) {
			return u, forbidden()
		}
		u.SystemUser = true // for this request: the zone handlers need no system account
		return u, nil
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return u, err
	}
	if !u.SystemUser {
		return u, bad("no_hosting_account")
	}
	return u, nil
}

// ---- messages to all users --------------------------------------------------------------

func (s *Server) postAnnounce(w http.ResponseWriter, r *http.Request) (any, error) {
	var in AnnounceReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.From, in.Subject = strings.TrimSpace(in.From), strings.TrimSpace(in.Subject)
	if in.To != "users" && in.To != "resellers" && in.To != "all" {
		return nil, badField("invalid_value", "to")
	}
	if validate.Email(in.From) != nil {
		return nil, badField("invalid_email", "from")
	}
	if in.Name = strings.TrimSpace(in.Name); len(in.Name) > 100 || strings.ContainsAny(in.Name, "\r\n") {
		return nil, badField("invalid_value", "name")
	}
	if in.Subject == "" || len(in.Subject) > 200 || strings.ContainsAny(in.Subject, "\r\n") {
		return nil, badField("invalid_value", "subject")
	}
	if strings.TrimSpace(in.Body) == "" || len(in.Body) > 100000 {
		return nil, badField("invalid_value", "body")
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobAnnounce, ActorID: userOf(r).ID, Payload: in})
	if err != nil {
		return nil, err
	}
	s.audit(r, "server.announce", in.To, in.Subject, true)
	return map[string]string{"job": id}, nil
}

func (s *Server) runAnnounce(ctx context.Context, j *jobs.Job) (any, error) {
	var in AnnounceReq
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return nil, err
	}
	role := map[string]string{"users": "role='user'", "resellers": "role='reseller'", "all": "role IN ('user','reseller')"}[in.To]
	if in.To == "users" && !in.All {
		role += ` AND (owner_id IS NULL OR owner_id IN (SELECT id FROM users WHERE role='admin'))`
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT DISTINCT lower(email) FROM users WHERE email<>'' AND status IN ('active','suspended') AND `+role)
	if err != nil {
		return nil, err
	}
	var to []string
	for rows.Next() {
		var e string
		if rows.Scan(&e) == nil && validate.Email(e) == nil {
			to = append(to, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sent, failed := 0, []string{}
	for _, addr := range to { // one message each: nobody sees the other addresses
		msg := "From: " + (&mail.Address{Name: in.Name, Address: in.From}).String() + "\r\nTo: " + addr + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", in.Subject) +
			"\r\nDate: " + s.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + wrap76(in.Body)
		if err := obsxSendMail(obsxSMTPAddr, nil, in.From, []string{addr}, []byte(msg)); err != nil {
			failed = append(failed, addr)
			if len(failed) == 1 {
				s.Log.Warn("announcement", "err", err)
			}
			continue
		}
		sent++
	}
	return map[string]any{"sent": sent, "failed": failed}, nil
}

func wrap76(s string) string {
	e := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")))
	var b strings.Builder
	for len(e) > 76 {
		b.WriteString(e[:76] + "\r\n")
		e = e[76:]
	}
	b.WriteString(e + "\r\n")
	return b.String()
}
