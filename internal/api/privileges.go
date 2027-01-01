// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

// What a reseller may do. A privilege opens routes; a few are asked by the
// handlers instead (packages, shell). The names are the ones billing software
// already knows, so that the compatible API can use them unchanged.
//
// Two kinds go beyond the reseller's own accounts: "wide" ones run their
// routes with the rights of a server administrator, and "all" makes the
// reseller one in the administration panel. Neither gives the root password,
// the root terminal or root's keys.
type privilege struct {
	Code  string `json:"code"`
	Group string `json:"group"`
	Level string `json:"level"` // basic | standard | package | global | super | root
	Std   bool   `json:"std"`   // a new reseller has it
	old   string // the permission that stood for it before
	wide  bool
	open  []string // "METHOD /admin/..."; "as:<part>" = that part of an account's own panel
}

var anyAccount = []string{"GET /admin/accounts", "POST /admin/accounts/usage", "GET /admin/accounts/{id}/modify"}

func acct(open ...string) []string { return append(slices.Clone(anyAccount), open...) }

var privileges = []privilege{
	{Code: "acct-summary", Group: "initial", Level: "basic", Std: true, old: rbac.AccountsRead, open: acct("GET /admin/accounts/{id}/usage", "GET /admin/accounts/{id}/limits", "GET /admin/accounts/{id}/db-limits", "GET /admin/accounts/{id}/php-fpm/{version}")},
	{Code: "create-user-session", Group: "initial", Level: "basic", Std: true, old: rbac.AccountsLoginAs, open: acct("POST /admin/accounts/{id}/login", "as:*")},
	{Code: "list-pkgs", Group: "initial", Level: "basic", Std: true, old: rbac.PackagesRead, open: []string{"GET /admin/packages", "GET /admin/news", "PUT /admin/news"}},
	{Code: "manage-api-tokens", Group: "initial", Level: "basic", Std: true, old: rbac.TokensSelf},
	{Code: "manage-dns-records", Group: "initial", Level: "basic", Std: true, old: rbac.AccountsLoginAs, open: acct("GET /admin/domains", "as:dns", "as:dnsx", "as:ddns", "as:GET domains")},
	{Code: "ns-config", Group: "initial", Level: "basic", Std: true, old: rbac.AccountsWrite, open: []string{"GET /admin/my-nameservers", "PUT /admin/my-nameservers"}},
	{Code: "track-email", Group: "initial", Level: "basic", Std: true, old: rbac.AccountsRead, open: acct("GET /admin/mail-deliverability", "as:email/track", "as:GET domains")},

	{Code: "list-accts", Group: "account_info", Level: "standard", Std: true, old: rbac.AccountsRead, open: acct("GET /admin/domains", "GET /admin/usage/top")},
	{Code: "show-bandwidth", Group: "account_info", Level: "standard", Std: true, old: rbac.AccountsRead, open: []string{"GET /admin/bandwidth"}},

	{Code: "create-acct", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsCreate, open: []string{"POST /admin/accounts", "GET /admin/accounts/defaults", "GET /admin/packages"}},
	{Code: "kill-acct", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsTerminate, open: acct("DELETE /admin/accounts/{id}")},
	{Code: "suspend-acct", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsWrite, open: acct("POST /admin/accounts/{id}/suspend", "POST /admin/accounts/{id}/unsuspend")},
	{Code: "upgrade-account", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsWrite, open: acct("PUT /admin/accounts/{id}/package", "PUT /admin/accounts/{id}/modify", "GET /admin/packages")},
	{Code: "ssl", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsLoginAs, open: acct("GET /admin/domains", "as:ssl", "as:GET domains")},
	{Code: "edit-mx", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsLoginAs, open: acct("GET /admin/domains", "as:email/routing", "as:GET domains")},
	{Code: "passwd", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsPassword, open: acct("POST /admin/accounts/{id}/password", "PUT /admin/accounts/{id}/flags", "DELETE /admin/users/{id}/sessions")},
	{Code: "file-restore", Group: "account_mgmt", Level: "standard", Std: true, old: rbac.AccountsLoginAs, open: acct("as:backups", "as:GET files")},

	{Code: "park-dns", Group: "dns", Level: "standard", Std: true, old: rbac.AccountsLoginAs, open: acct("GET /admin/domains", "as:domains", "as:redirects")},
	{Code: "edit-dns", Group: "dns", Level: "standard", Std: true, old: rbac.AccountsLoginAs, open: acct("GET /admin/domains", "as:dns", "as:dnsx", "as:GET domains")},

	{Code: "add-pkg", Group: "packages", Level: "standard", Std: true, old: rbac.PackagesWrite, open: []string{"GET /admin/packages", "POST /admin/packages", "GET /admin/feature-lists"}},
	{Code: "edit-pkg", Group: "packages", Level: "standard", Std: true, old: rbac.PackagesWrite, open: []string{"GET /admin/packages", "PUT /admin/packages/{id}", "DELETE /admin/packages/{id}",
		"GET /admin/feature-lists", "POST /admin/feature-lists", "PUT /admin/feature-lists/{name}", "DELETE /admin/feature-lists/{name}"}},

	{Code: "allow-shell", Group: "accounts", Level: "standard", old: rbac.AccountsWrite, open: acct("PUT /admin/accounts/{id}/modify")},

	{Code: "viewglobalpackages", Group: "pkg_access", Level: "global", open: []string{"GET /admin/packages"}},

	{Code: "allow-addoncreate", Group: "pkg_create", Level: "package", Std: true, old: rbac.PackagesWrite},
	{Code: "allow-parkedcreate", Group: "pkg_create", Level: "package", Std: true, old: rbac.PackagesWrite},
	{Code: "add-pkg-ip", Group: "pkg_create", Level: "package", Std: true, old: rbac.PackagesWrite},
	{Code: "add-pkg-shell", Group: "pkg_create", Level: "package"},
	{Code: "allow-unlimited-pkgs", Group: "pkg_create", Level: "package"},
	{Code: "allow-emaillimits-pkgs", Group: "pkg_create", Level: "package", Std: true, old: rbac.PackagesWrite},
	{Code: "allow-unlimited-disk-pkgs", Group: "pkg_create", Level: "package"},
	{Code: "allow-unlimited-bw-pkgs", Group: "pkg_create", Level: "package", Std: true, old: rbac.PackagesWrite},

	{Code: "status", Group: "server_info", Level: "global", wide: true, open: []string{"GET /admin/services", "GET /admin/server", "GET /admin/process-log", "GET /admin/apache-status"}},
	{Code: "stats", Group: "server_info", Level: "global", wide: true, open: []string{"GET /admin/disks"}},
	{Code: "restart", Group: "services", Level: "global", wide: true, open: []string{"GET /admin/services", "GET /admin/services/{unit}/report", "POST /admin/services/{unit}/{action}"}},
	{Code: "mailcheck", Group: "trouble", Level: "global", wide: true, open: []string{"GET /admin/mail-troubleshooter"}},

	{Code: "edit-account", Group: "account_super", Level: "super", old: rbac.AccountsWrite, Std: true, open: acct("PUT /admin/accounts/{id}/modify", "GET /admin/accounts/{id}/mail-records", "PUT /admin/accounts/{id}/mail-records", "PUT /admin/accounts/{id}/limits", "PUT /admin/accounts/{id}/db-limits", "PUT /admin/accounts/{id}/php-fpm/{version}", "POST /admin/accounts/{id}/rename", "GET /admin/limit-profiles", "GET /admin/packages")},
	{Code: "limit-bandwidth", Group: "account_super", Level: "super", old: rbac.AccountsWrite, Std: true, open: acct("PUT /admin/accounts/{id}/modify")},
	{Code: "quota", Group: "account_super", Level: "super", old: rbac.AccountsWrite, Std: true, open: acct("PUT /admin/accounts/{id}/modify")},
	{Code: "demo-setup", Group: "account_super", Level: "super", old: rbac.AccountsWrite, Std: true, open: acct("PUT /admin/accounts/{id}/flags")},
	{Code: "rearrange-accts", Group: "advanced_super", Level: "super", wide: true, open: []string{"GET /admin/partitions", "POST /admin/accounts/{id}/move"}},
	{Code: "create-dns", Group: "dns_super", Level: "super", wide: true, open: []string{"POST /admin/dns-zones"}},
	{Code: "kill-dns", Group: "dns_super", Level: "super", wide: true, open: []string{"DELETE /admin/dns-zones/{domain}"}},
	{Code: "clustering", Group: "cluster_super", Level: "super", wide: true, open: []string{"GET /admin/dns-cluster", "GET /admin/dns-cluster/status", "POST /admin/dns-cluster/apply", "POST /admin/dns-cluster/remotes", "DELETE /admin/dns-cluster/remotes/{id}",
		"POST /admin/dns-cluster/remotes/{id}/sync", "POST /admin/dns-cluster/secondaries", "DELETE /admin/dns-cluster/secondaries/{id}"}},

	{Code: privAll, Group: "everything", Level: "root", wide: true},
}

const privAll = "all"

var privRoutes, privKnown = func() (map[string][]string, map[string]privilege) {
	r, k := map[string][]string{}, map[string]privilege{}
	for _, p := range privileges {
		k[p.Code] = p
		for _, o := range p.open {
			r[o] = append(r[o], p.Code)
		}
	}
	return r, k
}()

func standardPrivs() []string {
	out := []string{}
	for _, p := range privileges {
		if p.Std {
			out = append(out, p.Code)
		}
	}
	return out
}

// privsOf returns the privileges of a reseller. Resellers from before keep
// what their list of permissions allowed.
func (s *Server) privsOf(ctx context.Context, q rowQuerier, uid int64) []string {
	var set *string
	acl := "[]"
	if err := q.QueryRowContext(ctx, `SELECT privs, acl FROM reseller_limits WHERE user_id=?`, uid).Scan(&set, &acl); err != nil {
		return standardPrivs()
	}
	out := []string{}
	if set != nil {
		if json.Unmarshal([]byte(*set), &out) != nil {
			return []string{}
		}
		return out
	}
	var perms []string
	if json.Unmarshal([]byte(acl), &perms) != nil || len(perms) == 0 {
		return standardPrivs()
	}
	for _, p := range privileges {
		if p.Std && slices.Contains(perms, p.old) {
			out = append(out, p.Code)
		}
	}
	return out
}

// may: administrators may, resellers with one of the privileges. A token
// needs it as well.
func (s *Server) may(ctx context.Context, u *store.User, codes ...string) bool {
	among := func(l []string) bool {
		return slices.Contains(l, privAll) || slices.ContainsFunc(codes, func(c string) bool { return slices.Contains(l, c) })
	}
	if t, _ := ctx.Value(kToken).(*tokenCtx); t != nil && t.Privs != nil && !among(t.Privs) {
		return false
	}
	return u == nil || u.Role != "reseller" || among(s.privsOf(ctx, s.Store.R, u.ID))
}

func (s *Server) mustMay(ctx context.Context, u *store.User, field string, codes ...string) error {
	if s.may(ctx, u, codes...) {
		return nil
	}
	return &apiError{Status: 403, Code: "privilege_missing", Field: field, Message: codes[0]}
}

// asAdministrator is the same person with the rights of a server administrator.
func asAdministrator(u *store.User) *store.User {
	c := *u
	c.Role, c.SecRole = "admin", rbac.ServerAdmin
	return &c
}

// wideReseller: in the administration panel a reseller with every privilege
// works as an administrator (called when a session or token is read).
func (s *Server) wideReseller(ctx context.Context, realm string, u *store.User) *store.User {
	if realm == RealmAdmin && u.Role == "reseller" && slices.Contains(s.privsOf(ctx, s.Store.R, u.ID), privAll) {
		return asAdministrator(u)
	}
	return u
}

// asPart is the part of an account's panel a request is for: "dns", "email/track".
func asPart(method, path string) []string {
	_, p, _ := strings.Cut(path, "/user/")
	f := strings.SplitN(p, "/", 3)
	out := []string{"as:*", "as:" + f[0], "as:" + method + " " + f[0]}
	if len(f) > 1 {
		out = append(out, "as:"+f[0]+"/"+f[1])
	}
	return out
}

// privGuard refuses what the reseller, or the API token, has no privilege
// for. It runs before permGuard, which then sees the rights a wide privilege
// gives.
func (s *Server) privGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, tok := userOf(r), tokenOf(r)
		reseller := u != nil && u.Role == "reseller"
		narrow := tok != nil && tok.Privs != nil && !slices.Contains(tok.Privs, privAll)
		if !reseller && !narrow {
			next.ServeHTTP(w, r)
			return
		}
		path := routePath(r)
		keys := []string{r.Method + " " + path}
		if r.Method == http.MethodHead {
			keys[0] = "GET " + path
		}
		if path == "/admin/as/{id}/*" {
			keys = asPart(r.Method, r.URL.Path)
		}
		var need []string
		for _, k := range keys {
			need = append(need, privRoutes[k]...)
		}
		if len(need) == 0 { // not covered by a privilege: the role decides, a token may not
			if narrow && keys[0] != "GET /admin/summary" {
				permDenied(w)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		var have []string
		if reseller {
			have = s.privsOf(r.Context(), s.Store.R, u.ID)
		}
		ok, wide := false, false
		for _, c := range need {
			if (!reseller || slices.Contains(have, c)) && (!narrow || slices.Contains(tok.Privs, c)) {
				ok, wide = true, wide || privKnown[c].wide
			}
		}
		if ok && path == "/admin/services/{unit}/{action}" && !strings.HasSuffix(r.URL.Path, "/restart") {
			ok = false
		}
		if !ok {
			permDenied(w)
			return
		}
		if wide && reseller {
			r = r.WithContext(context.WithValue(r.Context(), kUser, asAdministrator(u)))
		}
		next.ServeHTTP(w, r)
	})
}

// packagePrivs: what a reseller may put into a package.
func (s *Server) packagePrivs(ctx context.Context, u *store.User, p store.Package) error {
	if u == nil || u.Role != "reseller" {
		return nil
	}
	have := s.privsOf(ctx, s.Store.R, u.ID)
	has := func(c string) bool { return slices.Contains(have, c) || slices.Contains(have, privAll) }
	for _, x := range []struct {
		on         bool
		code, name string
	}{
		{p.MaxDomains != 0, "allow-addoncreate", "max_domains"},
		{p.MaxAliases != 0, "allow-parkedcreate", "max_aliases"},
		{p.DedicatedIP, "add-pkg-ip", "dedicated_ip"},
		{p.Shell != "none" && p.Shell != "", "add-pkg-shell", "shell"},
		{limited(p.HourlyMail), "allow-emaillimits-pkgs", "hourly_mail"},
	} {
		if x.on && !has(x.code) {
			return &apiError{Status: 403, Code: "privilege_missing", Field: x.name, Message: x.code}
		}
	}
	if !limited(p.BandwidthMB) && !has("allow-unlimited-bw-pkgs") && !has("allow-unlimited-pkgs") {
		return &apiError{Status: 403, Code: "reseller_unlimited_not_allowed", Message: "bandwidth_mb", Field: "bandwidth_mb"}
	}
	return nil
}

// unlimitedOK: the limits of a package a reseller may leave open.
func (s *Server) unlimitedOK(ctx context.Context, q rowQuerier, u *store.User) func(key string) bool {
	have := s.privsOf(ctx, q, u.ID)
	all := slices.Contains(have, "allow-unlimited-pkgs") || slices.Contains(have, privAll)
	disk := all || slices.Contains(have, "allow-unlimited-disk-pkgs")
	return func(k string) bool { return all || disk && k == "disk_mb" }
}
