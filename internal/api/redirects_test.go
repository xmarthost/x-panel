// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"fmt"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func (e *env) lastVhost(domain string) rpc.Vhost {
	var out rpc.Vhost
	for _, c := range e.ag.find(rpc.MVhostApply) {
		var v rpc.Vhost
		_ = json.Unmarshal(c.Params, &v)
		if v.Domain == domain {
			out = v
		}
	}
	return out
}

func TestDomainKindFromName(t *testing.T) {
	e := newEnv(t)
	e.tenant("bob", "bob.test")
	s := mustLogin(t, e, e.user, "bob", "")
	for _, c := range []struct {
		name  string
		share bool
		kind  string
		root  string
	}{
		{"blog.bob.test", false, "sub", "blog.bob.test"},
		{"same.bob.test", true, "sub", "public_html"},
		{"other.test", false, "addon", "other.test"},
		{"shop.other.test", false, "sub", "shop.other.test"},
		{"twin.test", true, "alias", "public_html"},
	} {
		if code, m := s.call("POST", "/api/v1/user/domains", map[string]any{"name": c.name, "share_docroot": c.share}); code != 200 {
			t.Fatalf("%s: %d %v", c.name, code, m)
		}
		var kind, root string
		_ = e.srv.Store.DB.QueryRow(`SELECT kind, docroot FROM domains WHERE name=?`, c.name).Scan(&kind, &root)
		if kind != c.kind || root != c.root {
			t.Errorf("%s: %s %s, want %s %s", c.name, kind, root, c.kind, c.root)
		}
	}
}

func TestRedirects(t *testing.T) {
	e := newEnv(t)
	e.tenant("bob", "bob.test")
	e.tenant("eve", "eve.test")
	s, x := mustLogin(t, e, e.user, "bob", ""), mustLogin(t, e, e.user, "eve", "")
	var id int64
	_ = e.srv.Store.DB.QueryRow(`SELECT id FROM domains WHERE name='bob.test'`).Scan(&id)
	add := func(s *sess, m map[string]any) (int, map[string]any) {
		return s.call("POST", "/api/v1/user/redirects", m)
	}
	code, m := add(s, map[string]any{"domain_id": id, "path": "/old/", "target": "https://out.test/new", "code": 302, "www": "only", "wildcard": true})
	if code != 200 {
		t.Fatalf("add: %d %v", code, m)
	}
	want := rpc.VhostRedirect{Host: "bob.test", Path: "old", Target: "https://out.test/new", Temp: true, Www: "only", Wildcard: true}
	if v := e.lastVhost("bob.test"); len(v.Redirects) != 1 || v.Redirects[0] != want {
		t.Errorf("vhost: %+v", v.Redirects)
	}
	for _, bad := range []map[string]any{
		{"domain_id": id, "path": "old", "target": "https://out.test/x", "www": "only"}, // twice
		{"domain_id": id, "target": "https://bob.test/dir", "wildcard": true},           // loop
		{"target": "http://www.bob.test/", "path": ""},                                  // loop, all domains
		{"domain_id": id, "path": "a", "target": "javascript:alert(1)"},                 // no web address
		{"domain_id": id, "path": "a", "target": "https://out.test/\"; return 200 \"x"}, // injection
		{"domain_id": id, "path": "a;}", "target": "https://out.test/"},                 // injection
		{"domain_id": id, "path": "a/../b", "target": "https://out.test/"},              // not a clean path
		{"domain_id": id, "path": "a", "target": "https://out.test/", "code": 200},      // no redirect
	} {
		if code, m := add(s, bad); code < 400 {
			t.Errorf("accepted %v: %v", bad, m)
		}
	}
	if code, _ := add(x, map[string]any{"domain_id": id, "target": "https://out.test/"}); code != 404 {
		t.Errorf("another account's domain: %d", code)
	}
	del := "/api/v1/user/redirects/" + fmt.Sprint(int64(m["id"].(float64)))
	if code, _ := x.call("DELETE", del, nil); code != 404 {
		t.Errorf("another account's redirect: %d", code)
	}
	if code, _ := s.call("DELETE", del, nil); code != 200 {
		t.Errorf("delete: %d", code)
	}
	if v := e.lastVhost("bob.test"); len(v.Redirects) != 0 {
		t.Errorf("still in the vhost: %+v", v.Redirects)
	}
	// Force HTTPS needs a certificate and can be switched off
	on := func(v bool) int {
		c, _ := s.call("POST", "/api/v1/user/domains/force-https", map[string]any{"ids": []int64{id}, "on": v})
		return c
	}
	if c := on(true); c != 422 {
		t.Errorf("without certificate: %d", c)
	}
	_, _ = e.srv.Store.DB.Exec(`UPDATE domains SET ssl_status='active' WHERE id=?`, id)
	if c := on(false); c != 200 || !e.lastVhost("bob.test").PlainHTTP {
		t.Errorf("off: %d", c)
	}
	if c := on(true); c != 200 || e.lastVhost("bob.test").PlainHTTP {
		t.Errorf("on: %d", c)
	}
}
