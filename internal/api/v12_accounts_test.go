// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"net/smtp"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func (e *env) adminLogin(t *testing.T) *sess {
	t.Helper()
	s, code := e.login(e.admin, "rootadmin", "Admin-Pass-123", "", "198.51.100.41")
	if s == nil {
		t.Fatalf("admin login: %d", code)
	}
	return s
}

func TestActAsAccount(t *testing.T) {
	e := newEnv(t)
	a := e.tenant("alice", "alice.e2e.test")
	b := e.tenant("bob", "bob.e2e.test")
	s := e.adminLogin(t)
	base := "/api/v1/admin/as/" + itoa(a.ID) + "/user"
	e.ag.reset()
	if code, r := s.call("PUT", base+"/dns/alice.e2e.test/rrset", map[string]any{"name": "x", "type": "A", "ttl": 300, "records": []string{"192.0.2.9"}}); code != 200 {
		t.Fatalf("record: %d %v", code, r)
	}
	c := e.ag.find(rpc.MDNSRRSetReplace)
	if len(c) != 1 || !strings.Contains(string(c[0].Params), `"owner":"alice"`) {
		t.Fatalf("agent call: %+v", c)
	}
	// another account's domain is not reachable through alice
	if code, _ := s.call("PUT", base+"/dns/bob.e2e.test/rrset", map[string]any{"name": "x", "type": "A", "ttl": 300, "records": []string{"192.0.2.9"}}); code != 404 {
		t.Fatalf("bob's zone through alice: %d", code)
	}
	var actor string
	if err := e.srv.Store.DB.QueryRow(`SELECT actor FROM audit_log WHERE action='dns.rrset' ORDER BY id DESC LIMIT 1`).Scan(&actor); err != nil || actor != "rootadmin as alice" {
		t.Fatalf("audit actor %q %v", actor, err)
	}
	for _, p := range []string{base + "/terminal", "/api/v1/admin/as/" + itoa(a.ID) + "/admin/accounts", "/api/v1/admin/as/" + itoa(a.ID) + "/user/../../accounts"} {
		if code, _ := s.call("GET", p, nil); code == 200 {
			t.Errorf("%s: 200", p)
		}
	}
	// a reseller reaches only its own accounts
	rid := e.reseller("resi")
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET owner_id=? WHERE id=?`, rid, b.ID); err != nil {
		t.Fatal(err)
	}
	rs, code := e.login(e.admin, "resi", tPW, "", "198.51.100.42")
	if rs == nil {
		t.Fatalf("reseller login %d", code)
	}
	if code, _ := rs.call("GET", base+"/domains", nil); code != 404 {
		t.Errorf("reseller on alice: %d", code)
	}
	if code, _ := rs.call("GET", "/api/v1/admin/as/"+itoa(b.ID)+"/user/domains", nil); code != 200 {
		t.Errorf("reseller on its own account: %d", code)
	}
	if code, r := rs.call("GET", "/api/v1/admin/domains", nil); code != 200 || strings.Contains(asJSON(r), "alice") {
		t.Errorf("reseller sees other domains: %d %v", code, r)
	}
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestDemoAndForcedPassword(t *testing.T) {
	e := newEnv(t)
	a := e.tenant("alice", "alice.e2e.test")
	s := e.adminLogin(t)
	flags := "/api/v1/admin/accounts/" + itoa(a.ID) + "/flags"
	us, _ := e.login(e.user, "alice", tPW, "", "198.51.100.43")
	if code, _ := s.call("PUT", flags, map[string]any{"demo": true}); code != 200 {
		t.Fatalf("demo on: %d", code)
	}
	if code, _ := us.call("GET", "/api/v1/user/domains", nil); code != 200 {
		t.Errorf("demo read: %d", code)
	}
	for _, c := range [][2]string{{"POST", "/api/v1/user/databases"}, {"POST", "/api/v1/account/password"}, {"GET", "/api/v1/user/terminal"}} {
		if code, r := us.call(c[0], c[1], map[string]string{"name": "x"}); code != 403 || r["error"] != "demo_mode" {
			t.Errorf("demo %s %s: %d %v", c[0], c[1], code, r)
		}
	}
	if code, _ := s.call("PUT", flags, map[string]any{"demo": false, "must_change_password": true}); code != 200 {
		t.Fatal(code)
	}
	if code, r := us.call("GET", "/api/v1/user/domains", nil); code != 403 || r["error"] != "password_change_required" {
		t.Errorf("before the change: %d %v", code, r)
	}
	if code, r := us.call("POST", "/api/v1/account/password", map[string]string{"current": tPW, "new": "Another-Pass-778"}); code != 200 {
		t.Fatalf("change: %d %v", code, r)
	}
	if code, _ := us.call("GET", "/api/v1/user/domains", nil); code != 200 {
		t.Errorf("after the change: %d", code)
	}
}

func TestAnnounce(t *testing.T) {
	e := newEnv(t)
	a := e.tenant("alice", "alice.e2e.test")
	b := e.tenant("bob", "bob.e2e.test")
	for id, m := range map[int64]string{a.ID: "a@mail.e2e.test", b.ID: "b@mail.e2e.test"} {
		if _, err := e.srv.Store.DB.Exec(`UPDATE users SET email=? WHERE id=?`, m, id); err != nil {
			t.Fatal(err)
		}
	}
	old := obsxSendMail
	defer func() { obsxSendMail = old }()
	got := map[string]string{}
	obsxSendMail = func(_ string, _ smtp.Auth, _ string, to []string, msg []byte) error {
		got[strings.Join(to, ",")] = string(msg)
		return nil
	}
	s := e.adminLogin(t)
	if code, _ := s.call("POST", "/api/v1/admin/announce", map[string]string{"to": "users", "from": "r@h.e2e.test", "subject": "x\r\nBcc: y@z.test", "body": "b"}); code != 400 {
		t.Errorf("header injection: %d", code)
	}
	if code, r := s.call("POST", "/api/v1/admin/announce", map[string]string{"to": "users", "from": "r@h.e2e.test", "subject": "Hi", "body": "text"}); code != 200 {
		t.Fatalf("%d %v", code, r)
	}
	e.runJobs()
	if len(got) != 2 || strings.Contains(got["a@mail.e2e.test"], "b@mail") {
		t.Fatalf("one message per address: %v", got)
	}
}

func TestZoneTemplateRender(t *testing.T) {
	ns := []string{"ns1.x.test", "ns2.x.test"}
	r, err := renderZoneTemplate(strings.NewReplacer("{ttl}", "3600", "{nsttl}", "86400").Replace(defaultZoneTemplate), "a.test", "192.0.2.1", "", ns)
	if err != nil || len(r) != 9 {
		t.Fatalf("%v %+v", err, r)
	}
	if r[0].Type != "NS" || r[1].Content != "ns2.x.test" || r[6].Content != "10 mail.a.test" {
		t.Fatalf("%+v", r)
	}
	for _, bad := range []string{"@ 3600 A nonsense", "@ 1 A {ip}", "@ 3600 SOA x", "x 3600 A", "www 3600 A {ip}\nwww 3600 CNAME {domain}", "a.other.test. 3600 A {ip}"} {
		if _, err := renderZoneTemplate(bad, "a.test", "192.0.2.1", "", ns); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestServerZonesAndTemplate(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(context.Background(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	e.tenant("alice", "alice.e2e.test")
	s := e.adminLogin(t)
	if code, r := s.call("POST", "/api/v1/admin/dns-zones", map[string]string{"domain": "alice.e2e.test"}); code != 409 {
		t.Errorf("zone of an account: %d %v", code, r)
	}
	if code, r := s.call("POST", "/api/v1/admin/dns-zones", map[string]string{"domain": "infra.e2e.test", "ip": "192.0.2.7"}); code != 200 {
		t.Fatalf("add: %d %v", code, r)
	}
	c := e.ag.find(rpc.MDNSZoneCreate)
	if last := string(c[len(c)-1].Params); !strings.Contains(last, `"owner":"root"`) || !strings.Contains(last, "192.0.2.7") {
		t.Fatalf("%s", last)
	}
	var id int64
	if err := e.srv.Store.DB.QueryRow(`SELECT user_id FROM domains WHERE name='infra.e2e.test'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if code, r := s.call("PUT", "/api/v1/admin/as/"+itoa(id)+"/user/dns/infra.e2e.test/rrset", map[string]any{"name": "x", "type": "A", "ttl": 300, "records": []string{"192.0.2.9"}}); code != 200 {
		t.Errorf("edit a server zone: %d %v", code, r)
	}
	if code, _ := s.call("POST", "/api/v1/admin/as/"+itoa(id)+"/user/databases", map[string]string{"name": "x"}); code != 403 {
		t.Errorf("root is no hosting account: %d", code)
	}
	if code, r := s.call("PUT", "/api/v1/admin/zone-template", map[string]string{"text": "@ 300 A {ip}"}); code != 400 || r["error"] != "zone_template_needs_ns" {
		t.Errorf("template without NS: %d %v", code, r)
	}
	for _, k := range []string{"simple", "standard", "standardvirtualftp"} {
		if code, r := s.call("PUT", "/api/v1/admin/zone-template", map[string]string{"type": k, "text": "@ 300 NS {ns}\n" + k + " 300 A {ip}"}); code != 200 {
			t.Errorf("template %s: %d %v", k, code, r)
		}
	}
	if code, _ := s.call("PUT", "/api/v1/admin/zone-template", map[string]string{"type": "other", "text": ""}); code != 400 {
		t.Errorf("unknown template: %d", code)
	}
	// a zone that is added for an account: it may edit the records, it has no website
	var alice int64
	e.srv.Store.DB.QueryRow(`SELECT id FROM users WHERE username='alice'`).Scan(&alice)
	if code, r := s.call("POST", "/api/v1/admin/dns-zones", map[string]any{"domain": "extra.e2e.test", "account_id": alice}); code != 200 {
		t.Fatalf("zone for an account: %d %v", code, r)
	}
	c = e.ag.find(rpc.MDNSZoneCreate)
	if last := string(c[len(c)-1].Params); !strings.Contains(last, "standard.extra.e2e.test") {
		t.Errorf("template used: %s", last)
	}
	u := mustLogin(t, e, e.user, "alice", "")
	set := map[string]any{"name": "x", "type": "A", "ttl": 300, "records": []string{"192.0.2.9"}}
	if code, r := u.call("PUT", "/api/v1/user/dns/extra.e2e.test/rrset", set); code != 200 {
		t.Errorf("the account edits it: %d %v", code, r)
	}
	c = e.ag.find(rpc.MDNSRRSetReplace)
	if last := string(c[len(c)-1].Params); !strings.Contains(last, `"owner":"root"`) {
		t.Errorf("owner: %s", last)
	}
	if code, _ := u.call("PUT", "/api/v1/user/dns/infra.e2e.test/rrset", set); code != 404 {
		t.Errorf("a zone of the server: %d", code)
	}
	if code, r := s.call("DELETE", "/api/v1/admin/dns-zones/infra.e2e.test", nil); code != 200 {
		t.Errorf("delete: %d %v", code, r)
	}
}
