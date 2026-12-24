// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestNginxManager(t *testing.T) {
	e := newEnv(t)
	al, bo := e.tenant("alice", "alice.test"), e.tenant("bobby", "bobby.test")
	a := mustLoginAdmin(t, e)
	last := func() (p rpc.WebCacheApplyReq) {
		c := e.ag.find(rpc.MWebCacheApply)
		if len(c) > 0 {
			_ = json.Unmarshal(c[len(c)-1].Params, &p)
		}
		return
	}
	if err := e.srv.webCacheSync(context.Background(), false); err != nil || len(e.ag.find(rpc.MWebCacheApply)) != 0 {
		t.Fatal("applied although nobody is cached", err)
	}
	if c, m := a.call("PUT", "/api/v1/admin/nginx/accounts", map[string]any{"ids": []int64{al.ID}, "state": "on"}); c != 200 {
		t.Fatal(c, m)
	}
	if p := last(); len(p.Users) != 1 || p.Users[0].User != "alice" || p.Minutes != 5 {
		t.Fatalf("%+v", p)
	}
	if c, m := a.call("PUT", "/api/v1/admin/nginx", map[string]any{"default": true, "minutes": 10}); c != 200 {
		t.Fatal(c, m)
	}
	if p := last(); len(p.Users) != 2 || p.Minutes != 10 {
		t.Fatalf("%+v", p)
	}
	// NGINX refuses: the choice is taken back
	e.ag.fail[rpc.MWebCacheApply] = &rpc.Error{Code: "nginx_config_invalid", Message: "x"}
	if c, _ := a.call("PUT", "/api/v1/admin/nginx/accounts", map[string]any{"ids": []int64{bo.ID}, "state": "off"}); c < 400 {
		t.Fatal(c)
	}
	delete(e.ag.fail, rpc.MWebCacheApply)
	if l, _ := e.srv.cacheRows(context.Background(), ` AND u.id=?`, bo.ID); l[0].State != "default" {
		t.Fatal("kept", l[0].State)
	}
	if c, _ := a.call("PUT", "/api/v1/admin/nginx", map[string]any{"default": true, "minutes": 0}); c != 400 {
		t.Fatal(c)
	}
	// the account itself
	u := mustLogin(t, e, e.user, "alice", "192.0.2.40")
	if c, m := u.call("PUT", "/api/v1/user/web-cache", map[string]any{"enabled": false}); c != 200 || m["enabled"] != false {
		t.Fatal(c, m)
	}
	if p := last(); len(p.Users) != 1 || p.Users[0].User != "bobby" {
		t.Fatalf("%+v", p)
	}
	if c, _ := u.call("POST", "/api/v1/user/web-cache/clear", nil); c != 200 {
		t.Fatal(c)
	}
	var cl rpc.WebCacheClearReq
	_ = json.Unmarshal(e.ag.find(rpc.MWebCacheClear)[0].Params, &cl)
	if len(cl.Users) != 1 || cl.Users[0] != "alice" {
		t.Fatal(cl)
	}
	e.runJobs() // what account creation left
	if c, _ := a.call("POST", "/api/v1/admin/nginx/rebuild", map[string]any{"ids": []int64{al.ID}}); c != 200 {
		t.Fatal(c)
	}
	e.ag.reset()
	e.runJobs()
	if n := len(e.ag.find(rpc.MVhostApply)); n != 1 {
		t.Fatal("sites written:", n)
	}
}

func TestServerModulesAPI(t *testing.T) {
	e := newEnv(t)
	e.tenant("alice", "alice.test")
	a := mustLoginAdmin(t, e)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != "rake" {
			t.Error(r.URL)
		}
		_, _ = w.Write([]byte(`[{"name":"rake","version":"13.2.1","info":"Make-like"}]`))
	}))
	defer srv.Close()
	old := gemSearch
	gemSearch = srv.URL
	defer func() { gemSearch = old }()
	if c, m := a.call("GET", "/api/v1/admin/modules/gem/search?q=rake", nil); c != 200 || m["total"] != float64(1) {
		t.Fatal(c, m)
	}
	if c, _ := a.call("GET", "/api/v1/admin/modules/npm", nil); c != 404 {
		t.Fatal(c)
	}
	if c, _ := a.call("POST", "/api/v1/admin/modules/perl", map[string]any{"name": "--from"}); c != 400 {
		t.Fatal(c)
	}
	if c, m := a.call("POST", "/api/v1/admin/modules/pecl", map[string]any{"name": "apcu", "php": "8.3"}); c != 200 {
		t.Fatal(c, m)
	}
	if c, m := a.call("POST", "/api/v1/admin/updates/run", map[string]any{"services": true}); c != 200 {
		t.Fatal(c, m)
	}
	e.runJobs()
	var p rpc.SrvModReq
	_ = json.Unmarshal(e.ag.find(rpc.MSrvModChange)[0].Params, &p)
	if p.Kind != "pecl" || p.Name != "apcu" || p.PHP != "8.3" || p.Remove {
		t.Fatal(p)
	}
	var up rpc.UpdatesApply
	_ = json.Unmarshal(e.ag.find(rpc.MUpdatesApply)[0].Params, &up)
	if !up.Services || !up.NoKernel || up.AutoReboot {
		t.Fatal(up)
	}
	u := mustLogin(t, e, e.user, "alice", "192.0.2.41")
	if c, _ := u.call("GET", "/api/v1/admin/modules/perl", nil); c != 404 && c != 403 {
		t.Fatal(c)
	}
}
