// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Redirects page and "Force HTTPS Redirect" of the Domains page.

const maxRedirects = 500

type RedirectReq struct {
	DomainID int64  `json:"domain_id"` // 0 = every domain of the account
	Path     string `json:"path,omitempty"`
	Target   string `json:"target"`
	Code     int    `json:"code,omitempty"` // 301 (default) | 302
	Www      string `json:"www,omitempty"`  // both (default) | only | no
	Wildcard bool   `json:"wildcard,omitempty"`
}

type ForceHTTPSReq struct {
	IDs []int64 `json:"ids"`
	On  bool    `json:"on"`
}

type redirectRow struct {
	ID       int64  `db:"id" json:"id"`
	DomainID int64  `db:"domain_id" json:"domain_id"`
	Domain   string `db:"domain" json:"domain"` // "" = every domain
	Path     string `db:"path" json:"path"`
	Target   string `db:"target" json:"target"`
	Code     int64  `db:"code" json:"code"`
	Www      string `db:"www" json:"www"`
	Wildcard bool   `db:"wildcard" json:"wildcard"`
}

func (s *Server) mountRedirects(r chi.Router) {
	s.op(r, "GET", "/user/redirects", "domains", "Redirects of the own domains", nil, s.h(s.listRedirects))
	s.op(r, "POST", "/user/redirects", "domains", "Add a redirect", RedirectReq{}, s.h(s.addRedirect))
	s.op(r, "DELETE", "/user/redirects/{id}", "domains", "Remove a redirect (a negative id: the whole-site redirect of domain -id)", nil, s.h(s.deleteRedirect))
	s.op(r, "POST", "/user/domains/force-https", "domains", "Send http visitors of the given domains to https, or stop doing so", ForceHTTPSReq{}, s.h(s.forceHTTPS))
}

func (s *Server) redirectsOf(ctx context.Context, uid int64) ([]redirectRow, error) {
	return store.Select[redirectRow](ctx, s.Store.DB, `SELECT r.id, COALESCE(r.domain_id,0) AS domain_id, COALESCE(d.name,'') AS domain, r.path, r.target, r.code, r.www, r.wildcard
		FROM web_redirects r LEFT JOIN domains d ON d.id=r.domain_id WHERE r.user_id=? ORDER BY r.path='' , r.id`, uid)
}

// vhostOf is the web server definition of one site of an account; doms and
// rules are all domains and redirects of the account.
func (s *Server) vhostOf(u *store.User, d store.Domain, doms []store.Domain, rules []redirectRow) rpc.Vhost {
	names := map[int64]bool{d.ID: true, 0: true}
	var al []string
	if d.Kind != "sub" {
		al = append(al, "www."+d.Name)
	}
	for _, x := range doms {
		if x.Kind == "alias" && x.ParentID != nil && *x.ParentID == d.ID {
			al = append(al, x.Name, "www."+x.Name)
			names[x.ID] = true
		}
	}
	v := rpc.Vhost{User: u.Username, Domain: d.Name, Aliases: al, DocRoot: d.DocRoot, PHPVersion: s.phpFor(u, d),
		Mode: u.WebMode, SSL: d.SSLStatus == "active", PlainHTTP: !d.ForceHTTPS, Suspended: u.Status == "suspended", Exceeded: u.BWExceeded, Redirect: d.Redirect}
	for _, r := range rules {
		if names[r.DomainID] {
			v.Redirects = append(v.Redirects, rpc.VhostRedirect{Host: r.Domain, Path: r.Path, Target: r.Target, Temp: r.Code == 302, Www: r.Www, Wildcard: r.Wildcard})
		}
	}
	return v
}

func (s *Server) listRedirects(w http.ResponseWriter, r *http.Request) (any, error) {
	rules, err := s.redirectsOf(r.Context(), userOf(r).ID)
	if err != nil {
		return nil, err
	}
	doms, err := s.domainsOf(r.Context(), userOf(r).ID)
	if err != nil {
		return nil, err
	}
	for _, d := range doms { // whole-site redirects set through the domain itself
		if d.Redirect != "" {
			rules = append(rules, redirectRow{ID: -d.ID, DomainID: d.ID, Domain: d.Name, Target: d.Redirect, Code: 301, Www: "both", Wildcard: true})
		}
	}
	return rules, nil
}

func (s *Server) addRedirect(w http.ResponseWriter, r *http.Request) (any, error) {
	var in RedirectReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx, u := r.Context(), userOf(r)
	row := redirectRow{DomainID: in.DomainID, Path: strings.Trim(strings.TrimSpace(in.Path), "/"), Target: strings.TrimSpace(in.Target), Code: int64(in.Code), Www: in.Www, Wildcard: in.Wildcard}
	if row.Code == 0 {
		row.Code = 301
	}
	if row.Www == "" {
		row.Www = "both"
	}
	if row.Code != 301 && row.Code != 302 {
		return nil, badField("invalid_kind", "code")
	}
	if row.Www != "both" && row.Www != "only" && row.Www != "no" {
		return nil, badField("invalid_kind", "www")
	}
	if in.DomainID != 0 {
		d, err := s.ownDomain(r, in.DomainID)
		if err != nil {
			return nil, err
		}
		row.Domain = d.Name
	}
	if len(row.Path) > 1000 {
		return nil, tooLong("path", 1000)
	}
	if !validate.ConfigSafe(row.Path) || row.Path != "" && path.Clean("/"+row.Path) != "/"+row.Path {
		return nil, badField("invalid_path", "path")
	}
	if len(row.Target) > 2000 {
		return nil, tooLong("target", 2000)
	}
	to, err := url.Parse(row.Target)
	if err != nil || to.Scheme != "http" && to.Scheme != "https" || to.Hostname() == "" || !validate.ConfigSafe(row.Target) {
		return nil, badField("invalid_redirect", "target")
	}
	if in.Wildcard && (to.RawQuery != "" || to.Fragment != "") {
		return nil, badField("invalid_redirect", "target")
	}
	doms, err := s.domainsOf(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if redirectLoops(row, to, doms) {
		return nil, badField("redirect_loop", "target")
	}
	if s.count(`SELECT COUNT(*) FROM web_redirects WHERE user_id=?`, u.ID) >= maxRedirects {
		return nil, limitReached("redirects")
	}
	if s.count(`SELECT COUNT(*) FROM web_redirects WHERE user_id=? AND COALESCE(domain_id,0)=? AND path=? AND www=?`, u.ID, in.DomainID, row.Path, row.Www) > 0 {
		return nil, conflict("redirect_exists")
	}
	res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO web_redirects(user_id,domain_id,path,target,code,www,wildcard,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		u.ID, nullID(in.DomainID), row.Path, row.Target, row.Code, row.Www, boolInt(row.Wildcard), s.Now().Unix())
	if err != nil {
		return nil, err
	}
	row.ID, _ = res.LastInsertId()
	if err := s.applyWeb(ctx, u); err != nil {
		s.deleteRow(ctx, "web_redirects", row.ID)
		uctx, cancel := undoCtx(ctx)
		defer cancel()
		if uerr := s.applyWeb(uctx, u); uerr != nil {
			s.Log.Error("redirect.create undo: re-apply web", "err", uerr)
		}
		return nil, err
	}
	s.audit(r, "redirect.create", row.Domain+"/"+row.Path, row.Target, true)
	return row, nil
}

// redirectLoops reports whether the rule would catch its own target.
func redirectLoops(row redirectRow, to *url.URL, doms []store.Domain) bool {
	host := strings.ToLower(to.Hostname())
	bare := strings.TrimPrefix(host, "www.")
	switch {
	case row.Domain != "" && bare != row.Domain:
		return false
	case row.Domain == "":
		own := false
		for _, d := range doms {
			own = own || d.Name == bare || d.Name == host
		}
		if !own {
			return false
		}
	}
	if row.Www == "only" && host == bare || row.Www == "no" && host != bare {
		return false
	}
	p := strings.Trim(to.Path, "/")
	return p == row.Path || row.Wildcard && (row.Path == "" || strings.HasPrefix(p, row.Path+"/"))
}

func (s *Server) deleteRedirect(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx, u := r.Context(), userOf(r)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return nil, notFound()
	}
	q, args := `DELETE FROM web_redirects WHERE id=? AND user_id=?`, []any{id, u.ID}
	if id < 0 {
		q, args = `UPDATE domains SET redirect='' WHERE id=? AND user_id=? AND redirect<>''`, []any{-id, u.ID}
	}
	res, err := s.Store.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, notFound()
	}
	if err := s.applyWeb(ctx, u); err != nil {
		return nil, err
	}
	s.audit(r, "redirect.delete", strconv.FormatInt(id, 10), "", true)
	return nil, nil
}

func (s *Server) forceHTTPS(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ForceHTTPSReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx, u := r.Context(), userOf(r)
	var names []string
	old := map[int64]bool{}
	for _, id := range in.IDs {
		d, err := s.ownDomain(r, id)
		if err != nil {
			return nil, err
		}
		if d.Kind == "alias" {
			return nil, badField("invalid_kind", "ids")
		}
		if in.On && d.SSLStatus != "active" {
			return nil, &apiError{Status: 422, Code: "no_certificate", Message: d.Name}
		}
		if d.ForceHTTPS != in.On {
			old[d.ID] = d.ForceHTTPS
			names = append(names, d.Name)
		}
	}
	set := func(ctx context.Context, id int64, on bool) error {
		_, err := s.Store.DB.ExecContext(ctx, `UPDATE domains SET force_https=? WHERE id=?`, boolInt(on), id)
		return err
	}
	for id := range old {
		if err := set(ctx, id, in.On); err != nil {
			return nil, err
		}
	}
	if len(old) == 0 {
		return nil, nil
	}
	if err := s.applyWeb(ctx, u); err != nil {
		uctx, cancel := undoCtx(ctx)
		defer cancel()
		for id, on := range old {
			_ = set(uctx, id, on)
		}
		if uerr := s.applyWeb(uctx, u); uerr != nil {
			s.Log.Error("domain.https undo: re-apply web", "err", uerr)
		}
		return nil, err
	}
	s.audit(r, "domain.https", strings.Join(names, ","), strconv.FormatBool(in.On), true)
	return nil, nil
}
