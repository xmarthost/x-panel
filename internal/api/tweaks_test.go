// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

func TestTweakCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, x := range tweakCatalogue {
		if seen[x.Key] {
			t.Errorf("%s is listed twice", x.Key)
		}
		seen[x.Key] = true
		if !x.check(x.Default) {
			t.Errorf("%s: its default %q is refused", x.Key, x.Default)
		}
	}
	for _, c := range []struct {
		key, v string
		ok     bool
	}{{"logout_url", "https://example.test/bye", true}, {"logout_url", "javascript:alert(1)", false}, {"logout_url", "//example.test", false}, {"logout_url", "", true},
		{"obsx_ret_audit_days", "", false}, {"trash_days", "", true}, {"trash_days", "0", false}, {"session_ip_check", "maybe", false}, {"notify_quota", "yes", false}} {
		if got := tweakByKey[c.key].check(c.v); got != c.ok {
			t.Errorf("%s=%q: %v", c.key, c.v, got)
		}
	}
}

func TestSameNetwork(t *testing.T) {
	for _, c := range []struct {
		mode, a, b string
		ok         bool
	}{{"disabled", "192.0.2.1", "198.51.100.1", true}, {"loose", "192.0.2.1", "192.0.2.200", true}, {"loose", "192.0.2.1", "198.51.100.1", false},
		{"strict", "192.0.2.1", "192.0.2.2", false}, {"strict", "::ffff:192.0.2.1", "192.0.2.1", true}, {"loose", "2001:db8::1", "2001:db8::ffff", true},
		{"loose", "2001:db8::1", "192.0.2.1", false}, {"strict", "2001:db8::1", "2001:db8::2", true}, {"strict", "2001:db8::1", "2001:db8:1::1", false}, {"strict", "", "192.0.2.1", false}} {
		if got := sameNetwork(c.mode, c.a, c.b); got != c.ok {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestTweaksOnDomains(t *testing.T) {
	e := newEnv(t)
	dnsxOn(e.ag)
	e.tenant("twone", "twone.example.org")
	set := func(k, v string) {
		t.Helper()
		if err := e.srv.Store.Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	old := lookupNS
	defer func() { lookupNS = old }()
	var answer []*net.NS
	var lookErr error
	lookupNS = func(context.Context, string) ([]*net.NS, error) { return answer, lookErr }
	ctx := context.Background()
	code := func(name string) string {
		if err := e.srv.checkNewDomain(ctx, name); err != nil {
			return err.(*apiError).Code
		}
		return ""
	}
	if c := code("mail.paypal.com"); c != "domain_common" {
		t.Error("common", c)
	}
	set("block_common_domains", "0")
	if c := code("paypal.com"); c != "" {
		t.Error("common allowed", c)
	}
	set("allow_unregistered_domains", "0")
	lookErr = &net.DNSError{IsNotFound: true}
	if c := code("new.example.net"); c != "domain_unregistered" {
		t.Error("unregistered", c)
	}
	lookErr = &net.DNSError{IsTimeout: true}
	if c := code("new.example.net"); c != "dns_lookup_failed" {
		t.Error("a failed lookup must not pass", c)
	}
	lookErr, answer = nil, []*net.NS{{Host: "ns1.elsewhere.test."}}
	if c := code("new.example.net"); c != "" {
		t.Error("registered", c)
	}
	oldHost := lookupHost
	defer func() { lookupHost = oldHost }()
	lookupHost = func(context.Context, string) ([]string, error) { return []string{"198.51.100.9"}, nil }
	set("allow_remote_domains", "0")
	if c := code("new.example.net"); c != "domain_remote" {
		t.Error("remote", c)
	}
	set("remote_dns_ips", "198.51.100.9")
	if c := code("new.example.net"); c != "" {
		t.Error("a server of the cluster", c)
	}

	recs := []rpc.DNSRecord{{Name: "a.test", Type: "TXT", Content: "v=spf1 -all"}, {Name: "_dmarc.a.test", Type: "TXT", Content: "v=DMARC1"}, {Name: "default._domainkey.a.test", Type: "TXT"}, {Name: "a.test", Type: "A"}}
	set("new_spf", "0")
	if got := e.srv.newZoneRecords("a.test", append([]rpc.DNSRecord(nil), recs...), false); len(got) != 2 {
		t.Errorf("records %v", got)
	}
	set("docroot_public_only", "1")
	if e.srv.publicOnly("blog") == nil || e.srv.publicOnly("public_html/blog") != nil || e.srv.publicOnly("public_htmlx") == nil {
		t.Error("document root")
	}
}

func TestMayEnter(t *testing.T) {
	e := newEnv(t)
	reseller := int64(7)
	root, res := &store.User{ID: 1, Role: "admin"}, &store.User{ID: 7, Role: "reseller"}
	his, ours := &store.User{ID: 9, OwnerID: &reseller}, &store.User{ID: 10}
	for _, c := range []struct {
		mode string
		by   *store.User
		u    *store.User
		ok   bool
	}{{"root_owner_user", root, his, true}, {"owner_user", root, his, false}, {"owner_user", res, his, true}, {"owner_user", root, ours, true}, {"user", res, his, false}, {"user", root, ours, false}} {
		if err := e.srv.Store.Set("account_login_access", c.mode); err != nil {
			t.Fatal(err)
		}
		if got := e.srv.mayEnter(c.by, c.u); got != c.ok {
			t.Errorf("%s by %d on %d: %v", c.mode, c.by.ID, c.u.ID, got)
		}
	}
}

// Two logins in one browser do not end each other, and a session that turns
// up at another address is over.
func TestSessionCookieAndAddress(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	var hash, ip string
	var exp int64
	if err := e.srv.Store.DB.QueryRow(`SELECT id_hash, ip, expires_at FROM sessions ORDER BY created_at DESC LIMIT 1`).Scan(&hash, &ip, &exp); err != nil {
		t.Fatal(err)
	}
	if left := exp - e.srv.Now().Unix(); left < 29*86400 {
		t.Errorf("session lasts %d s", left)
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE sessions SET last_seen=last_seen-20*3600`); err != nil {
		t.Fatal(err)
	}
	if code, _ := a.call("GET", "/api/v1/auth/me", nil); code != 200 {
		t.Fatalf("idle for 20 hours: %d", code)
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE sessions SET ip='192.0.2.77'`); err != nil {
		t.Fatal(err)
	}
	if code, _ := a.call("GET", "/api/v1/auth/me", nil); code != 401 {
		t.Fatalf("another address: %d", code)
	}
	if e.srv.count(`SELECT COUNT(*) FROM sessions WHERE id_hash=?`, hash) != 0 || e.srv.count(`SELECT COUNT(*) FROM audit_log WHERE action='auth.address_changed'`) != 1 {
		t.Error("the session is still there")
	}
}
