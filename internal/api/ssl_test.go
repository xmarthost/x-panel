// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

func TestSiteNames(t *testing.T) {
	id := int64(4)
	d := store.Domain{ID: id, Name: "a.e2e.test", Kind: "main"}
	got := siteNames(d, []store.Domain{d, {Name: "b.e2e.test", Kind: "alias", ParentID: &id}, {Name: "x.a.e2e.test", Kind: "sub", ParentID: &id}})
	if len(got) != 4 {
		t.Fatal(got)
	}
	for _, n := range got {
		if n == "x.a.e2e.test" {
			t.Fatal("a subdomain is a site of its own", got)
		}
	}
}

func TestSSLChosenNames(t *testing.T) {
	e := newEnv(t)
	e.tenant("alice", "alice.test")
	a := mustLogin(t, e, e.user, "alice", "")
	var id int64
	_ = e.srv.Store.DB.QueryRow(`SELECT id FROM domains WHERE name='alice.test'`).Scan(&id)
	if code, m := a.call("POST", "/api/v1/user/ssl/autossl", map[string]any{"domain_id": id, "names": []string{"www.alice.test"}}); code != 400 || m["error"] != "ssl_main_name" {
		t.Fatal(code, m)
	}
	if code, _ := a.call("POST", "/api/v1/user/ssl/autossl", map[string]any{"domain_id": id, "names": []string{"alice.test", "other.test"}}); code != 400 {
		t.Fatal("a foreign name was accepted")
	}
	e.ag.reset()
	if code, m := a.call("POST", "/api/v1/user/ssl/autossl", map[string]any{"domain_id": id, "names": []string{"alice.test"}}); code != 200 {
		t.Fatal(code, m)
	}
	var p rpc.SSLIssue
	if c := e.ag.find(rpc.MSSLIssue); len(c) != 1 || json.Unmarshal(c[0].Params, &p) != nil || len(p.SANs) != 0 {
		t.Fatalf("%+v", p)
	}
	if code, m := a.call("POST", "/api/v1/user/ssl/install", map[string]any{"domain_id": id, "cert": "no certificate"}); code != 400 || m["error"] != "ssl_bad_cert" {
		t.Fatal(code, m)
	}
}
