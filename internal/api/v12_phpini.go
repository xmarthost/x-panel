// SPDX-License-Identifier: Apache-2.0

package api

// v1.2 MultiPHP: PHP settings per folder (.user.ini in a document root, read
// by PHP-FPM itself), server-wide defaults per PHP version, and the process
// limits of an account's PHP-FPM pool.

import (
	"context"
	"encoding/json"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

const (
	jobPHPPools   = "php.pools"
	userININame   = ".user.ini"
	maxUserINI    = 64 << 10
	userINIMarker = "; PHP settings of this folder. PHP reads changes within five minutes."
)

// DomainINIReq holds either the known settings (basic mode; "" removes one) or
// the whole file (editor mode).
type DomainINIReq struct {
	Settings map[string]string `json:"settings,omitempty"`
	Content  *string           `json:"content,omitempty"`
}

type FPMLimitsReq struct {
	MaxChildren int `json:"max_children"` // 0 = default
	IdleTimeout int `json:"idle_timeout"`
	MaxRequests int `json:"max_requests"`
}

func (s *Server) mountV12PHP(r chi.Router) {
	const tg = "usage"
	s.op(r, "GET", "/user/php-ini/locations", tg, "Places with their own PHP settings: the home directory (per PHP version) and every document root", nil, s.h(s.phpIniLocations))
	s.op(r, "GET", "/user/php-ini/domain/{id}", tg, "PHP settings of a domain's document root (.user.ini)", nil, s.h(s.getDomainINI))
	s.op(r, "PUT", "/user/php-ini/domain/{id}", tg, "Change them", DomainINIReq{}, s.h(s.putDomainINI))
}

func (s *Server) mountV12PHPAdmin(r chi.Router) {
	s.opPerm(r, rbac.SoftwareRead, "GET", "/admin/php-defaults/{version}", "server", "PHP settings every account starts with, for one PHP version", nil, s.h(s.getPHPDefaults))
	s.opPerm(r, rbac.SoftwareWrite, "PUT", "/admin/php-defaults/{version}", "server", "Change them (background job applies them to the accounts)", PHPIniReq{}, s.h(s.putPHPDefaults))
	s.opPerm(r, rbac.AccountsRead, "GET", "/admin/accounts/{id}/php-fpm/{version}", "accounts", "PHP-FPM process limits of an account", nil, s.h(s.getFPMLimits))
	s.opPerm(r, rbac.AccountsWrite, "PUT", "/admin/accounts/{id}/php-fpm/{version}", "accounts", "Change them", FPMLimitsReq{}, s.h(s.putFPMLimits))
	s.Jobs().Register(jobPHPPools, s.runPHPPools)
}

// ---- .user.ini ------------------------------------------------------------------

var iniLineRe = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_.]*)\s*=\s*(.*?)\s*$`)

// parseINI returns the known settings of a file; PHP uses the last one.
func parseINI(text string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(text, "\n") {
		if m := iniLineRe.FindStringSubmatch(strings.TrimRight(l, "\r")); m != nil {
			if _, ok := phpIniDefaults[m[1]]; ok {
				v := m[2]
				if i := strings.Index(v, ";"); i >= 0 {
					v = strings.TrimSpace(v[:i])
				}
				out[m[1]] = strings.Trim(v, `"'`)
			}
		}
	}
	return out
}

// mergeINI writes the settings into the text and keeps every other line.
func mergeINI(text string, set map[string]string) string {
	out, done := []string{}, map[string]bool{}
	for _, l := range strings.Split(strings.TrimRight(text, "\r\n"), "\n") {
		if m := iniLineRe.FindStringSubmatch(strings.TrimRight(l, "\r")); m != nil {
			if _, ok := phpIniDefaults[m[1]]; ok {
				if v := set[m[1]]; v != "" && !done[m[1]] {
					out, done[m[1]] = append(out, m[1]+" = "+v), true
				}
				continue
			}
		}
		out = append(out, l)
	}
	if len(out) == 1 && out[0] == "" {
		out[0] = userINIMarker
	}
	for _, k := range phpIniKeys {
		if set[k] != "" && !done[k] {
			out = append(out, k+" = "+set[k])
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func (s *Server) phpIniLocations(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	doms, err := s.domainsOf(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	type loc struct {
		ID      string `json:"id"` // home:<version> | dom:<domain id>
		Name    string `json:"name"`
		Path    string `json:"path"`
		Version string `json:"version"`
	}
	out := []loc{}
	for _, v := range s.accountPHPVersions(r.Context(), u) {
		out = append(out, loc{ID: "home:" + v, Path: u.Home, Version: v})
	}
	for _, d := range doms {
		if d.Kind != "alias" && d.DocRoot != "" {
			out = append(out, loc{ID: "dom:" + strconv.FormatInt(d.ID, 10), Name: d.Name, Path: path.Join(u.Home, d.DocRoot, userININame), Version: s.phpFor(u, d)})
		}
	}
	return map[string]any{"locations": out}, nil
}

func (s *Server) iniDomain(r *http.Request) (store.Domain, string, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		return store.Domain{}, "", notFound()
	}
	d, err := s.ownDomain(r, id)
	if err != nil {
		return d, "", err
	}
	if d.Kind == "alias" || d.DocRoot == "" {
		return d, "", notFound()
	}
	return d, path.Join(d.DocRoot, userININame), nil
}

func (s *Server) readINI(r *http.Request, p string) (string, error) {
	var res rpc.FileResult
	err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "read", Path: p}, &res)
	if err != nil && agentCode(err) == "not_found" {
		return "", nil
	}
	return res.Content, err
}

func (s *Server) getDomainINI(w http.ResponseWriter, r *http.Request) (any, error) {
	d, p, err := s.iniDomain(r)
	if err != nil {
		return nil, err
	}
	text, err := s.readINI(r, p)
	if err != nil {
		return nil, err
	}
	u := userOf(r)
	v, pkg := s.phpFor(u, d), s.packageOf(r.Context(), u)
	return map[string]any{"version": v, "path": path.Join(u.Home, p), "content": text, "keys": phpIniKeys, "settings": parseINI(text),
		"effective": s.phpEffective(r.Context(), u, v, pkg), "memory_cap_mb": memCapMB(pkg)}, nil
}

func (s *Server) putDomainINI(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DomainINIReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	d, p, err := s.iniDomain(r)
	if err != nil {
		return nil, err
	}
	var text string
	if in.Content != nil {
		text = strings.ReplaceAll(*in.Content, "\r\n", "\n")
	} else {
		clean, err := ValidatePHPIni(in.Settings, memCapMB(s.packageOf(r.Context(), userOf(r))))
		if err != nil {
			return nil, err
		}
		old, err := s.readINI(r, p)
		if err != nil {
			return nil, err
		}
		text = mergeINI(old, clean)
	}
	if len(text) > maxUserINI || strings.ContainsRune(text, 0) {
		return nil, badField("php_ini_invalid", "content")
	}
	if err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "write", Path: p, Content: text}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "php.ini", d.Name, userININame, true)
	return map[string]any{"content": text, "settings": parseINI(text)}, nil
}

// ---- defaults of the server -------------------------------------------------------

func (s *Server) serverINI(version string) map[string]string {
	out := map[string]string{}
	_ = json.Unmarshal([]byte(s.Store.Get("php_ini_defaults_"+version, "{}")), &out) // written by putPHPDefaults only
	if out == nil {
		out = map[string]string{}
	}
	return out
}

func (s *Server) installedPHP(r *http.Request) (string, error) {
	v := chi.URLParam(r, "version")
	var res rpc.PHPVersionsResult
	if err := s.agentCall(r, rpc.MPHPVersions, rpc.Empty{}, &res); err != nil {
		return "", err
	}
	for _, x := range res.Versions {
		if x.Version == v && x.Installed {
			return v, nil
		}
	}
	return "", badField("invalid_php_version", "version")
}

func (s *Server) getPHPDefaults(w http.ResponseWriter, r *http.Request) (any, error) {
	v, err := s.installedPHP(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"version": v, "keys": phpIniKeys, "settings": s.serverINI(v), "effective": phpIniDefaults}, nil
}

func (s *Server) putPHPDefaults(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PHPIniReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	v, err := s.installedPHP(r)
	if err != nil {
		return nil, err
	}
	clean, err := ValidatePHPIni(in.Settings, 1<<20)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Set("php_ini_defaults_"+v, string(b)); err != nil {
		return nil, err
	}
	s.audit(r, "php.defaults", v, strings.Join(sortedKeys(clean), ","), true)
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobPHPPools, ActorID: userOf(r).ID, Payload: map[string]string{"version": v}})
	if err != nil {
		return nil, err
	}
	return map[string]any{"settings": clean, "job": id}, nil
}

type poolRow struct {
	Username string `json:"username"`
	Status   string `json:"status"` // applied | error code
}

// runPHPPools writes the pools of every account that uses the version again.
func (s *Server) runPHPPools(ctx context.Context, j *jobs.Job) (any, error) {
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	users, err := store.Select[store.User](ctx, s.Store.DB, `SELECT * FROM users WHERE system_user=1 AND status IN ('active','suspended') ORDER BY username`)
	if err != nil {
		return nil, err
	}
	out := []poolRow{}
	for i := range users {
		u := &users[i]
		if u.Username == rootUser || !contains(s.accountPHPVersions(ctx, u), p.Version) {
			continue
		}
		row := poolRow{Username: u.Username, Status: "applied"}
		if err := s.Agent.Call(ctx, rpc.MPHPPoolApply, s.phpPoolSpec(ctx, u, p.Version, s.packageOf(ctx, u)), nil); err != nil {
			row.Status = agentCode(err)
		}
		out = append(out, row)
	}
	return map[string]any{"accounts": out}, nil
}

// ---- process limits of a pool -------------------------------------------------------

func (s *Server) fpmLimits(ctx context.Context, uid int64, version string, p *rpc.PHPPool) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT key, value FROM php_ini_settings WHERE user_id=? AND version=? AND key LIKE 'fpm.%'`, uid, version)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) != nil || n <= 0 {
			continue
		}
		switch k {
		case "fpm.max_children":
			p.MaxChildren = n
		case "fpm.idle_timeout":
			p.IdleTimeout = n
		case "fpm.max_requests":
			p.MaxRequests = n
		}
	}
}

func (s *Server) fpmTarget(r *http.Request) (*store.User, string, error) {
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, "", err
	}
	v := chi.URLParam(r, "version")
	if !contains(s.accountPHPVersions(r.Context(), &u), v) {
		return nil, "", badField("invalid_php_version", "version")
	}
	return &u, v, nil
}

func (s *Server) getFPMLimits(w http.ResponseWriter, r *http.Request) (any, error) {
	u, v, err := s.fpmTarget(r)
	if err != nil {
		return nil, err
	}
	p := s.phpPoolSpec(r.Context(), u, v, s.packageOf(r.Context(), u))
	if p.IdleTimeout == 0 {
		p.IdleTimeout = 20
	}
	if p.MaxRequests == 0 {
		p.MaxRequests = 500
	}
	return FPMLimitsReq{MaxChildren: p.MaxChildren, IdleTimeout: p.IdleTimeout, MaxRequests: p.MaxRequests}, nil
}

func (s *Server) putFPMLimits(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FPMLimitsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, v, err := s.fpmTarget(r)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	pkg := s.packageOf(ctx, u)
	var old rpc.PHPPool
	s.fpmLimits(ctx, u.ID, v, &old)
	for _, x := range []struct {
		field  string
		n, max int
	}{{"max_children", in.MaxChildren, 200}, {"idle_timeout", in.IdleTimeout, 3600}, {"max_requests", in.MaxRequests, 100000}} {
		if x.n < 0 || x.n > x.max {
			return nil, &apiError{Status: 400, Code: "invalid_value", Field: x.field, Max: int64(x.max)}
		}
	}
	save := func(ctx context.Context, children, idle, reqs int) error {
		for k, n := range map[string]int{"fpm.max_children": children, "fpm.idle_timeout": idle, "fpm.max_requests": reqs} {
			if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM php_ini_settings WHERE user_id=? AND version=? AND key=?`, u.ID, v, k); err != nil {
				return err
			}
			if n > 0 {
				if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO php_ini_settings(user_id,version,key,value,updated_at) VALUES(?,?,?,?,?)`, u.ID, v, k, strconv.Itoa(n), s.Now().Unix()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := save(ctx, in.MaxChildren, in.IdleTimeout, in.MaxRequests); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MPHPPoolApply, s.phpPoolSpec(ctx, u, v, pkg), nil); err != nil {
		_ = save(context.WithoutCancel(ctx), old.MaxChildren, old.IdleTimeout, old.MaxRequests)
		return nil, err
	}
	s.audit(r, "php.fpm", u.Username+" "+v, strconv.Itoa(in.MaxChildren)+"/"+strconv.Itoa(in.IdleTimeout)+"/"+strconv.Itoa(in.MaxRequests), true)
	return nil, nil
}
