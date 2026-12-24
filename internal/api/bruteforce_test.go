// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

func TestBruteForceProtection(t *testing.T) {
	e := newEnv(t)
	c := mustLoginAdmin(t, e)
	ctx := context.Background()
	const base = "/api/v1/admin/brute-force"
	put := func(change func(b *svcconf.Brute)) {
		t.Helper()
		b := e.srv.bruteConf()
		change(&b)
		if code, m := c.call("PUT", base+"/config", b); code != 200 {
			t.Fatalf("config: %d %v", code, m)
		}
	}
	if code, m := c.call("PUT", base+"/config", map[string]any{"ip_max": 0}); code != 400 || m["field"] != "ip_max" && m["error"] == nil {
		t.Fatalf("0 failures: %d %v", code, m)
	}
	put(func(b *svcconf.Brute) { b.IPMax, b.UserMax, b.DayMax = 3, 4, 6 })
	gate := func(ip, user string) bool { _, err := e.srv.loginGate(ctx, ip, user); return err == nil }
	fail := func(ip, user string, n int) {
		for range n {
			if _, err := e.srv.Store.DB.Exec(`INSERT INTO login_failures(ip,username,at,service) VALUES(?,?,?,'sshd')`, ip, user, time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
		}
		e.srv.bruteJudge(ctx, e.srv.bruteConf(), []string{ip}, []string{user})
	}

	// an address with too many failures, for a while and for a day
	fail("203.0.113.5", "ali", 2)
	if !gate("203.0.113.5", "ali") {
		t.Fatal("blocked too early")
	}
	fail("203.0.113.5", "veli", 1)
	if gate("203.0.113.5", "other") || !gate("203.0.113.6", "ali") {
		t.Fatal("the address has to be blocked, others not")
	}
	fail("203.0.113.5", "veli", 3)
	if n := e.srv.count(`SELECT COUNT(*) FROM bf_blocks WHERE kind='day'`); n != 1 {
		t.Fatalf("one-day blocks: %d", n)
	}
	fail("127.0.0.1", "x", 9)
	if n := e.srv.count(`SELECT COUNT(*) FROM bf_blocks WHERE value='127.0.0.1'`); n != 0 {
		t.Fatal("the server blocked itself")
	}

	// a name: only for logins from the server itself, unless chosen otherwise
	for _, ip := range []string{"203.0.113.11", "203.0.113.12", "203.0.113.13", "203.0.113.14"} {
		fail(ip, "target", 1)
		fail(ip, "root", 1)
	}
	if !gate("192.0.2.40", "target") || gate("127.0.0.1", "target") {
		t.Fatal("the name must be locked for local logins only")
	}
	put(func(b *svcconf.Brute) { b.UserRemote = true })
	if gate("192.0.2.40", "target") || !gate("192.0.2.40", "root") {
		t.Fatal("the name must be locked everywhere, root never")
	}
	if code, _ := c.call("POST", base+"/unblock", map[string]any{"user": "target"}); code != 200 || !gate("192.0.2.40", "target") {
		t.Fatalf("unblock: %d", code)
	}

	// lists
	code, m := c.call("POST", base+"/lists/deny", map[string]any{"lines": "198.51.100.0/24 # bots\n\nnonsense\n0.0.0.0/0\n2001:db8::/64"})
	if code != 200 || m["added"] != float64(2) || len(m["refused"].([]any)) != 2 || gate("198.51.100.77", "ali") || !gate("198.51.101.1", "ali") {
		t.Fatalf("deny: %d %v", code, m)
	}
	if code, m = c.call("POST", base+"/lists/allow", map[string]any{"lines": "198.51.100.77\n203.0.113.5"}); code != 200 || !gate("198.51.100.77", "ali") || !gate("203.0.113.5", "ali") {
		t.Fatalf("allow: %d %v", code, m)
	}
	id := m["entries"].([]any)[0].(map[string]any)["id"]
	if code, _ = c.call("POST", base+"/lists/allow/delete", map[string]any{"ids": []any{id}}); code != 200 || gate("198.51.100.77", "ali") {
		t.Fatalf("delete: %d", code)
	}
	own := e.srv.count(`SELECT COUNT(*) FROM bf_denylist`)
	var ip string
	_ = e.srv.Store.DB.QueryRow(`SELECT ip FROM sessions ORDER BY rowid DESC LIMIT 1`).Scan(&ip)
	if code, m = c.call("POST", base+"/lists/deny", map[string]any{"lines": ip}); code != 409 || e.srv.count(`SELECT COUNT(*) FROM bf_denylist`) != own {
		t.Fatalf("own address refused: %d %v", code, m)
	}
	var p rpc.BruteApply
	l := e.ag.find(rpc.MBruteApply)
	if len(l) == 0 || json.Unmarshal(l[len(l)-1].Params, &p) != nil || len(p.Deny) != 2 || p.Deny[0] != "198.51.100.0/24" || p.Conf.IPMax != 3 {
		t.Fatalf("agent: %+v", p)
	}

	// countries
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		z := gzip.NewWriter(w)
		_, _ = z.Write([]byte("192.0.2.0,192.0.2.255,ZZ\n198.18.0.0,198.18.0.255,DE\n198.19.0.0,198.19.255.255,TR\n2001:db8::,2001:db8:ffff:ffff:ffff:ffff:ffff:ffff,FR\n"))
		_ = z.Close()
	}))
	defer srv.Close()
	e.srv.geo.file = t.TempDir() + "/country.csv"
	old := geoURL
	geoURL = srv.URL + "/%s"
	defer func() { geoURL = old }()
	if code, m = c.call("PUT", base+"/countries", map[string]any{"codes": []string{"DE"}, "status": "deny"}); code != 200 || m["ready"] != true {
		t.Fatalf("countries: %d %v", code, m)
	}
	if gate("198.18.0.9", "ali") || !gate("198.19.4.4", "ali") || e.srv.geo.country(netip.MustParseAddr("2001:db8::9")) != "FR" || e.srv.geo.country(netip.MustParseAddr("192.0.2.1")) != "" {
		t.Fatal("countries are not told apart")
	}

	// reports
	for _, r := range []string{"failed", "users", "ips", "day"} {
		if code, m = c.call("GET", base+"/reports/"+r, nil); code != 200 || m["rows"] == nil {
			t.Fatalf("report %s: %d %v", r, code, m)
		}
	}
	if code, _ = c.call("POST", base+"/clear", nil); code != 200 || e.srv.count(`SELECT COUNT(*) FROM login_failures`)+e.srv.count(`SELECT COUNT(*) FROM bf_blocks`) != 0 {
		t.Fatalf("clear: %d", code)
	}
	put(func(b *svcconf.Brute) { b.On = false })
	if !gate("198.51.100.77", "ali") {
		t.Fatal("switched off, but still refusing")
	}
	if _, err := geoRead(bytes.NewReader([]byte("1.1.1.1,1.1.1.0,DE\n"))); err == nil {
		t.Fatal("a broken list was accepted")
	}
}
