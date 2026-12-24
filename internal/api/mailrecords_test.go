// SPDX-License-Identifier: Apache-2.0

package api

import (
	"fmt"
	"net/smtp"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestMailRecordsAndModifyExtras(t *testing.T) {
	e := newEnv(t)
	st := dnsxOn(e.ag)
	a := e.tenant("alice", "alice.e2e.test")
	zone := a.PrimaryDomain
	st.zones[zone] = []rpc.DNSRecord{{Name: zone, Type: "TXT", TTL: 300, Content: `"v=spf1 a ~all"`}, {Name: zone, Type: "TXT", TTL: 300, Content: `"site-check=1"`}}
	s := e.adminLogin(t)
	base := fmt.Sprintf("/api/v1/admin/accounts/%d", a.ID)
	code, r := s.call("GET", base+"/mail-records", nil)
	if code != 200 || r["zone"] != true || r["spf"] != true || r["dkim"] != false || r["dmarc"] != false || r["spf_value"] != "v=spf1 a ~all" {
		t.Fatalf("read: %d %v", code, r)
	}
	has := func(part string) bool {
		for _, x := range st.zones[zone] {
			if strings.Contains(x.Name+" "+x.Content, part) {
				return true
			}
		}
		return false
	}
	if code, r := s.call("PUT", base+"/mail-records", map[string]any{"spf": false, "dkim": true, "dmarc": true}); code != 200 {
		t.Fatalf("write: %d %v", code, r)
	}
	if has("v=spf1") || !has("site-check=1") || !has("xpanel._domainkey") || !has("v=DMARC1; p=none") {
		t.Fatalf("zone: %+v", st.zones[zone])
	}
	if code, _ := s.call("PUT", base+"/mail-records", map[string]any{"spf": true, "dmarc": false}); code != 200 || !has("v=spf1 +a +mx +ip4:") || !has("site-check=1") || has("_dmarc") || len(e.ag.find(rpc.MDNSRRSetDelete)) != 1 || strings.Contains(string(e.ag.find(rpc.MDNSRRSetDelete)[0].Params), "ttl") {
		t.Fatalf("back: %d %+v", code, st.zones[zone])
	}

	// language, start date, every mailbox
	db := e.srv.Store.DB
	var dom int64
	_ = db.QueryRow(`SELECT id FROM domains WHERE name=?`, zone).Scan(&dom)
	if _, err := db.Exec(`INSERT INTO mailboxes(user_id,domain_id,email,quota_mb,created_at) VALUES(?,?,?,100,1)`, a.ID, dom, "info@"+zone); err != nil {
		t.Fatal(err)
	}
	if code, r := s.call("PUT", base+"/modify", map[string]any{"lang": "tr", "created_at": 1000000000, "mail_quotas": true, "limits": map[string]any{"mail_quota_mb": 777}}); code != 200 {
		t.Fatalf("modify: %d %v", code, r)
	}
	var lang string
	var at, quota int64
	_ = db.QueryRow(`SELECT lang, created_at, (SELECT quota_mb FROM mailboxes WHERE user_id=users.id) FROM users WHERE id=?`, a.ID).Scan(&lang, &at, &quota)
	if lang != "tr" || at != 1000000000 || quota != 777 || len(e.ag.find(rpc.MMailboxQuota)) != 1 {
		t.Fatalf("%q %d %d", lang, at, quota)
	}
	if code, _ := s.call("PUT", base+"/modify", map[string]any{"lang": "../x"}); code != 400 {
		t.Errorf("bad language: %d", code)
	}

	// a new primary domain does not count against the addon domains; the account itself cannot skip its limit
	if _, err := db.Exec(`UPDATE packages SET max_domains=0`); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"name": "fresh.e2e.test", "kind": "addon", "docroot": "public_html", "primary": true}
	us := mustLogin(t, e, e.user, "alice", "")
	if code, _ := us.call("POST", "/api/v1/user/domains", body); code == 200 {
		t.Fatal("the account went past its limit")
	}
	if code, r := s.call("POST", fmt.Sprintf("/api/v1/admin/as/%d/user/domains", a.ID), body); code != 200 {
		t.Fatalf("new domain: %d %v", code, r)
	}
	if code, r := s.call("PUT", base+"/modify", map[string]any{"primary_domain": "fresh.e2e.test"}); code != 200 {
		t.Fatalf("primary: %d %v", code, r)
	}

	// a reseller sees and changes only its own accounts, and no start date
	rid := e.reseller("resi")
	rs, _ := e.login(e.admin, "resi", tPW, "", "198.51.100.43")
	if code, _ := rs.call("GET", base+"/mail-records", nil); code != 404 {
		t.Errorf("other account: %d", code)
	}
	if _, err := db.Exec(`UPDATE users SET owner_id=? WHERE id=?`, rid, a.ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := rs.call("PUT", base+"/modify", map[string]any{"created_at": 5}); code != 403 {
		t.Errorf("start date by a reseller: %d", code)
	}
}

func TestAnnounceResellerCustomers(t *testing.T) {
	e := newEnv(t)
	a, b := e.tenant("alice", "alice.e2e.test"), e.tenant("bob", "bob.e2e.test")
	rid := e.reseller("resi")
	for _, q := range []string{fmt.Sprintf(`UPDATE users SET email='a@m.e2e.test' WHERE id=%d`, a.ID), fmt.Sprintf(`UPDATE users SET email='b@m.e2e.test', owner_id=%d WHERE id=%d`, rid, b.ID)} {
		if _, err := e.srv.Store.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old := obsxSendMail
	defer func() { obsxSendMail = old }()
	got := map[string]string{}
	obsxSendMail = func(_ string, _ smtp.Auth, _ string, to []string, msg []byte) error {
		got[to[0]] = string(msg)
		return nil
	}
	s := e.adminLogin(t)
	msg := map[string]any{"to": "users", "from": "r@h.e2e.test", "name": "Support Team", "subject": "Hi", "body": "text"}
	for _, want := range []int{1, 2} {
		clear(got)
		msg["all"] = want == 2
		if code, r := s.call("POST", "/api/v1/admin/announce", msg); code != 200 {
			t.Fatalf("%d %v", code, r)
		}
		e.runJobs()
		if len(got) != want || !strings.Contains(got["a@m.e2e.test"], `From: "Support Team" <r@h.e2e.test>`) {
			t.Fatalf("want %d: %v", want, got)
		}
	}
	msg["name"] = "x\r\nBcc: y@z.test"
	if code, _ := s.call("POST", "/api/v1/admin/announce", msg); code != 400 {
		t.Errorf("header injection: %d", code)
	}
}
