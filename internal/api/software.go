// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

// The Software group: NGINX Manager, Module Installers, System Update and
// Update Server Software.

const (
	jobSrvMods    = "mods.server"
	jobWebRebuild = "web.rebuild"
	cacheMinutes  = 5
)

var gemSearch = "https://rubygems.org/api/v1/search.json" // tests

func (s *Server) mountSoftware(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/nginx", "web", "NGINX Manager: cache settings and accounts", nil, s.h(s.nginxGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/nginx", "web", "Default of the cache and how long pages are kept", NginxReq{}, s.h(s.nginxSet))
	s.opPerm(r, rbac.RootAccess, "PUT", "/admin/nginx/server", "web", "Install NGINX before Apache, or remove it", rpc.WebFrontSet{}, s.h(s.nginxInstall))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/nginx/accounts", "web", "Switch the cache of accounts on, off or back to the default", NginxUsersReq{}, s.h(s.nginxUsers))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/nginx/clear", "web", "Clear the cache of accounts (none = all)", NginxUsersReq{}, s.h(s.nginxClear))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/nginx/rebuild", "web", "Write the web server files of accounts again (none = all); answers with a job", NginxUsersReq{}, s.h(s.nginxRebuild))

	s.opPerm(r, rbac.ServerRead, "GET", "/admin/modules/{kind}", "php", "Modules of the server: pear, pecl (?php=), perl or gem; ?all=1 with those of the distribution", nil, s.h(s.srvModsGet))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/modules/{kind}/search", "php", "Search the public catalogue (?q=)", nil, s.h(s.srvModsSearch))
	s.opPerm(r, rbac.RootAccess, "POST", "/admin/modules/{kind}", "php", "Install or remove a module for the whole server; answers with a job", SrvModReq{}, s.h(s.srvModsChange))

	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/updates/run", "server", "System Update or Update Server Software now; answers with a job", UpdatesRunReq{}, s.h(s.postUpdatesRun))
	s.Jobs().Register(jobSrvMods, s.srvModsRun)
	s.Jobs().Register(jobWebRebuild, s.runWebRebuild)
}

func (s *Server) mountSoftwareUser(r chi.Router) {
	s.op(r, "GET", "/user/web-cache", "web", "NGINX Caching of the account", nil, s.h(s.userCacheGet))
	s.op(r, "PUT", "/user/web-cache", "web", "Switch the cache on or off", WebCacheReq{}, s.h(s.userCacheSet))
	s.op(r, "POST", "/user/web-cache/clear", "web", "Clear the cache", nil, s.h(s.userCacheClear))
}

// ---- NGINX ------------------------------------------------------------------------

type NginxReq struct {
	Default bool `json:"default"` // accounts without a choice of their own
	Minutes int  `json:"minutes"`
}

type NginxUsersReq struct {
	IDs   []int64 `json:"ids"`
	State string  `json:"state,omitempty"` // on | off | default
}

type WebCacheReq struct {
	Enabled bool `json:"enabled"`
}

type cacheRow struct {
	ID       int64  `db:"id" json:"id"`
	Username string `db:"username" json:"username"`
	Domain   string `db:"primary_domain" json:"domain"`
	Mode     string `db:"web_mode" json:"-"`
	Status   string `db:"status" json:"status"`
	Own      *int64 `db:"own" json:"-"`
	State    string `db:"-" json:"state"` // default | on | off
	Enabled  bool   `db:"-" json:"enabled"`
	Bytes    int64  `db:"-" json:"bytes"`
}

func (s *Server) cacheRows(ctx context.Context, where string, args ...any) ([]cacheRow, error) {
	l, err := store.Select[cacheRow](ctx, s.Store.DB, `SELECT u.id, u.username, u.primary_domain, u.web_mode, u.status, c.enabled AS own
		FROM users u LEFT JOIN account_web_cache c ON c.user_id=u.id WHERE u.system_user=1`+where+` ORDER BY u.username`, args...)
	def := s.Store.Get("nginx_cache", "0") == "1"
	for i := range l {
		x := &l[i]
		x.State, x.Enabled = "default", def
		if x.Own != nil {
			x.Enabled = *x.Own == 1
			x.State = map[bool]string{true: "on", false: "off"}[x.Enabled]
		}
	}
	return l, err
}

// webCacheSync hands the agent the accounts with a cache. It does nothing when
// they are the same as last time, so it can run often.
func (s *Server) webCacheSync(ctx context.Context, force bool) error {
	if !nginxFront() {
		return nil // done when nginx comes back
	}
	rows, err := s.cacheRows(ctx, ` AND u.status='active'`)
	if err != nil {
		return err
	}
	p := rpc.WebCacheApplyReq{Minutes: s.settingInt("nginx_cache_minutes", cacheMinutes), Users: []rpc.WebCacheUser{}}
	for _, x := range rows {
		if x.Enabled {
			p.Users = append(p.Users, rpc.WebCacheUser{User: x.Username, FastCGI: x.Mode == "nginx"})
		}
	}
	want := mustJSON(p)
	have := s.Store.Get("nginx_cache_applied", "")
	if have == want || have == "" && len(p.Users) == 0 && !force {
		return nil
	}
	if err := s.Agent.Call(ctx, rpc.MWebCacheApply, p, nil); err != nil {
		return err
	}
	return s.Store.Set("nginx_cache_applied", want)
}

func (s *Server) nginxGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var front rpc.WebFrontState
	if err := s.agentCall(r, rpc.MWebFrontState, rpc.Empty{}, &front); err != nil {
		return nil, err
	}
	if front.NGINX && !front.Running {
		if err := s.webCacheSync(r.Context(), false); err != nil { // changed while nginx was not there
			s.Log.Warn("nginx cache", "err", err)
		}
	}
	rows, err := s.cacheRows(r.Context(), "")
	if err != nil {
		return nil, err
	}
	var info rpc.WebCacheResult
	if err := s.agentCall(r, rpc.MWebCacheInfo, rpc.Empty{}, &info); err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Bytes = info.Bytes[rows[i].Username]
	}
	return map[string]any{"front": front, "version": info.NGINX, "default": s.Store.Get("nginx_cache", "0") == "1",
		"minutes": s.settingInt("nginx_cache_minutes", cacheMinutes), "accounts": rows}, nil
}

// nginxFront tells whether nginx is on the public ports.
var nginxFront = func() bool {
	l, err := distro.Detect()
	return err != nil || l.NginxFront()
}

func (s *Server) nginxInstall(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.WebFrontSet
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	err := s.agentCall(r, rpc.MWebFrontSet, in, nil)
	s.audit(r, map[bool]string{true: "nginx.install", false: "nginx.uninstall"}[in.NGINX], "", "", err == nil)
	return nil, err
}

func (s *Server) nginxSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in NginxReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Minutes < 1 || in.Minutes > 1440 {
		return nil, badField("bad_params", "minutes")
	}
	old := map[string]string{"nginx_cache": s.Store.Get("nginx_cache", "0"), "nginx_cache_minutes": s.Store.Get("nginx_cache_minutes", strconv.Itoa(cacheMinutes))}
	keys := []string{"nginx_cache", "nginx_cache_minutes"}
	if err := s.setAll(keys, map[string]string{"nginx_cache": map[bool]string{true: "1", false: "0"}[in.Default], "nginx_cache_minutes": strconv.Itoa(in.Minutes)}); err != nil {
		return nil, err
	}
	if err := s.webCacheSync(r.Context(), false); err != nil {
		_ = s.setAll(keys, old)
		return nil, err
	}
	s.audit(r, "nginx.settings", "", "default="+strconv.FormatBool(in.Default)+" minutes="+strconv.Itoa(in.Minutes), true)
	return s.nginxGet(w, r)
}

// setCache changes accounts and takes the change back when NGINX refuses it.
func (s *Server) setCache(ctx context.Context, ids []int64, state string) error {
	type old struct {
		id  int64
		own *int64
	}
	var before []old
	write := func(tx *sql.Tx, id int64, own *int64) error {
		if own == nil {
			_, err := tx.ExecContext(ctx, `DELETE FROM account_web_cache WHERE user_id=?`, id)
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO account_web_cache(user_id,enabled) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET enabled=excluded.enabled`, id, *own)
		return err
	}
	var own *int64
	if state != "default" {
		v := int64(0)
		if state == "on" {
			v = 1
		}
		own = &v
	}
	for _, id := range ids {
		rows, err := s.cacheRows(ctx, ` AND u.id=?`, id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound()
		}
		before = append(before, old{id, rows[0].Own})
	}
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if err := write(tx, id, own); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	err := s.webCacheSync(ctx, false)
	if err != nil {
		if e := s.Store.Tx(ctx, func(tx *sql.Tx) error {
			for _, o := range before {
				if err := write(tx, o.id, o.own); err != nil {
					return err
				}
			}
			return nil
		}); e != nil {
			s.Log.Warn("nginx cache: undo", "err", e)
		}
	}
	return err
}

func (s *Server) nginxUsers(w http.ResponseWriter, r *http.Request) (any, error) {
	var in NginxUsersReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.IDs) == 0 || len(in.IDs) > 5000 || !slices.Contains([]string{"on", "off", "default"}, in.State) {
		return nil, badField("bad_params", "ids")
	}
	if err := s.setCache(r.Context(), in.IDs, in.State); err != nil {
		return nil, err
	}
	s.audit(r, "nginx.cache", strconv.Itoa(len(in.IDs))+" accounts", in.State, true)
	return s.nginxGet(w, r)
}

func (s *Server) cacheNames(ctx context.Context, ids []int64) ([]string, error) {
	names := []string{}
	for _, id := range ids {
		n, err := s.cacheRows(ctx, ` AND u.id=?`, id)
		if err != nil {
			return nil, err
		}
		if len(n) == 0 {
			return nil, notFound()
		}
		names = append(names, n[0].Username)
	}
	return names, nil
}

func (s *Server) nginxClear(w http.ResponseWriter, r *http.Request) (any, error) {
	var in NginxUsersReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	names, err := s.cacheNames(r.Context(), in.IDs)
	if err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MWebCacheClear, rpc.WebCacheClearReq{Users: names}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "nginx.clear", strings.Join(names, " "), "", true)
	return s.nginxGet(w, r)
}

func (s *Server) nginxRebuild(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in NginxUsersReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if _, err := s.cacheNames(r.Context(), in.IDs); err != nil {
		return nil, err
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobWebRebuild, ActorID: userOf(r).ID, Payload: in})
	if err != nil {
		return nil, err
	}
	s.audit(r, "nginx.rebuild", strconv.Itoa(len(in.IDs))+" accounts", "", true)
	return map[string]any{"job": id}, nil
}

func (s *Server) runWebRebuild(ctx context.Context, j *jobs.Job) (any, error) {
	var in NginxUsersReq
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return nil, err
	}
	rows, err := s.cacheRows(ctx, "")
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, x := range rows {
		if len(in.IDs) > 0 && !slices.Contains(in.IDs, x.ID) || x.Status != "active" && x.Status != "suspended" {
			continue
		}
		ids = append(ids, x.ID)
	}
	done, failed := s.applyWebAll(ctx, ids)
	if err := s.webCacheSync(ctx, true); err != nil {
		return nil, err
	}
	return map[string]any{"done": done, "failed": failed}, nil
}

func (s *Server) userCacheGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.cacheRows(r.Context(), ` AND u.id=?`, userOf(r).ID)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, notFound()
	}
	return map[string]any{"enabled": l[0].Enabled, "minutes": s.settingInt("nginx_cache_minutes", cacheMinutes)}, nil
}

func (s *Server) userCacheSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebCacheReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, state := userOf(r), map[bool]string{true: "on", false: "off"}[in.Enabled]
	if err := s.setCache(r.Context(), []int64{u.ID}, state); err != nil {
		return nil, err
	}
	s.audit(r, "nginx.cache", u.Username, state, true)
	return s.userCacheGet(w, r)
}

func (s *Server) userCacheClear(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	if err := s.agentCall(r, rpc.MWebCacheClear, rpc.WebCacheClearReq{Users: []string{u.Username}}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "nginx.clear", u.Username, "", true)
	return s.userCacheGet(w, r)
}

// ---- modules of the server ----------------------------------------------------------

type SrvModReq struct {
	Name   string `json:"name"`
	Remove bool   `json:"remove"`
	PHP    string `json:"php,omitempty"`
}

func srvModKind(r *http.Request) (string, error) {
	k := chi.URLParam(r, "kind")
	if !slices.Contains([]string{rpc.ModPEAR, rpc.ModPECL, rpc.ModPerl, rpc.ModGem}, k) {
		return "", notFound()
	}
	return k, nil
}

func (s *Server) srvModsGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	k, err := srvModKind(r)
	if err != nil {
		return nil, err
	}
	var res rpc.ModListResult
	return &res, s.agentCall(r, rpc.MSrvModList, rpc.SrvModReq{Kind: k, PHP: r.URL.Query().Get("php"), All: r.URL.Query().Get("all") == "1"}, &res)
}

func (s *Server) srvModsSearch(_ http.ResponseWriter, r *http.Request) (any, error) {
	k, err := srvModKind(r)
	if err != nil {
		return nil, err
	}
	if k != rpc.ModGem {
		return s.modSearch(r, k)
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 100 {
		return nil, badField("bad_params", "q")
	}
	hits := []modHit{}
	for page := 1; page <= 3; page++ { // thirty on each
		b, err := modFetch(r.Context(), gemSearch+"?page="+strconv.Itoa(page)+"&query="+url.QueryEscape(q))
		if err != nil {
			s.Log.Warn("module catalogue", "kind", k, "err", err)
			return nil, &apiError{Status: 502, Code: "mod_catalogue"}
		}
		var l []modHit
		err = json.NewDecoder(io.LimitReader(b, 8<<20)).Decode(&l)
		b.Close()
		if err != nil {
			return nil, &apiError{Status: 502, Code: "mod_catalogue"}
		}
		hits = append(hits, l...)
		if len(l) < 30 {
			break
		}
	}
	return map[string]any{"items": hits, "total": len(hits)}, nil
}

func (s *Server) srvModsChange(_ http.ResponseWriter, r *http.Request) (any, error) {
	k, err := srvModKind(r)
	if err != nil {
		return nil, err
	}
	var in SrvModReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 200 || strings.HasPrefix(in.Name, "-") {
		return nil, badField("mod_invalid_name", "name")
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobSrvMods, ActorID: userOf(r).ID, Payload: rpc.SrvModReq{Kind: k, Name: in.Name, Remove: in.Remove, PHP: in.PHP}})
	if err != nil {
		return nil, err
	}
	s.audit(r, "mods.server", k+" "+in.Name, map[bool]string{true: "remove", false: "install"}[in.Remove], true)
	return map[string]any{"job": id}, nil
}

func (s *Server) srvModsRun(ctx context.Context, j *jobs.Job) (any, error) {
	var p rpc.SrvModReq
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	var out rpc.ModOutput
	if err := s.Agent.Call(ctx, rpc.MSrvModChange, p, &out); err != nil {
		var ae *rpc.Error
		if errors.As(err, &ae) && (ae.Code == "mod_failed" || ae.Code == "mod_not_loaded") {
			return map[string]any{"ok": false, "code": ae.Code, "output": ae.Message}, nil
		}
		return map[string]any{"ok": false, "code": agentCode(err)}, nil
	}
	return map[string]any{"ok": true, "output": out.Output}, nil
}

// ---- updates ------------------------------------------------------------------------

type UpdatesRunReq struct {
	Services bool `json:"services"` // only the programs behind the services
	Kernel   bool `json:"kernel"`   // include kernel packages
}

func (s *Server) postUpdatesRun(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	var in UpdatesRunReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	pl := updatesApplyPayload{Services: in.Services, NoKernel: !in.Kernel, ActorID: userOf(r).ID}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobUpdatesApply, ActorID: userOf(r).ID, Payload: pl})
	if err != nil {
		return nil, err
	}
	_ = s.Store.Set("update_last_job", id)
	s.audit(r, "server.updates_apply", id, "services="+strconv.FormatBool(in.Services)+" kernel="+strconv.FormatBool(in.Kernel), true)
	return map[string]any{"job": id}, nil
}
