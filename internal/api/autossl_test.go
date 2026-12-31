// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func init() { // the names of the tests are not in DNS
	reachName = func(context.Context, string, map[string]bool, string) string { return "" }
}

func TestAutoSSLNewSites(t *testing.T) {
	e := newEnv(t)
	e.srv.Cfg.Dev = false
	defer func(f func(context.Context, string, map[string]bool, string) string) { reachName = f }(reachName)
	away := map[string]bool{"www.alice.test": true, "bob.test": true}
	reachName = func(_ context.Context, n string, _ map[string]bool, _ string) string {
		if away[n] {
			return "the name points to another server"
		}
		return ""
	}
	alice, bob, carol := e.tenant("alice", "alice.test"), e.tenant("bob", "bob.test"), e.tenant("carol", "carol.test")
	a := mustLoginAdmin(t, e)
	if code, m := a.call("PUT", "/api/v1/admin/autossl/users", map[string]any{"ids": []int64{carol.ID}, "mode": "off"}); code != 200 {
		t.Fatal(code, m)
	}
	e.ag.reset()
	e.srv.autoSSLRun(context.Background())
	orders := func() (out []string) {
		for _, c := range e.ag.find(rpc.MSSLIssue) {
			if !strings.Contains(string(c.Params), `"domain":"server.example.com"`) {
				out = append(out, string(c.Params))
			}
		}
		return out
	}
	o := orders()
	if len(o) != 1 || !strings.Contains(o[0], `"domain":"alice.test"`) || strings.Contains(o[0], "www.alice.test") {
		t.Fatalf("orders %v", o)
	}
	if e.srv.count(`SELECT COUNT(*) FROM user_notices WHERE kind='autossl' AND user_id=? AND ref='bob.test warn'`, bob.ID) != 1 {
		t.Error("nobody was told about bob.test")
	}
	code, m := a.call("GET", "/api/v1/admin/autossl/logs", nil)
	runs, _ := m["runs"].([]any)
	if code != 200 || len(runs) != 1 || runs[0].(map[string]any)["issued"] != 1.0 || runs[0].(map[string]any)["problems"] != 1.0 {
		t.Fatalf("%d %v", code, m)
	}
	code, m = a.call("GET", fmt.Sprintf("/api/v1/admin/autossl/logs/%v", runs[0].(map[string]any)["id"]), nil)
	if txt := fmt.Sprint(m["lines"]); code != 200 || !strings.Contains(txt, "bob.test: put off") || !strings.Contains(txt, "switched off for this account") {
		t.Fatalf("%d %s", code, txt)
	}
	// an own certificate that ended is replaced only when that is allowed
	if _, err := e.srv.Store.DB.Exec(`UPDATE domains SET ssl_status='active', ssl_own=1, ssl_expires=?, ssl_attempt_at=0 WHERE user_id=?`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), alice.ID); err != nil {
		t.Fatal(err)
	}
	e.ag.reset()
	e.srv.autoSSLRun(context.Background())
	if len(orders()) != 0 {
		t.Error("own certificate replaced")
	}
	if code, m := a.call("PUT", "/api/v1/admin/autossl", map[string]any{"replace_own": true, "tell_user": "none"}); code != 200 || m["replace_own"] != true || m["tell_user"] != "none" {
		t.Fatal(code, m)
	}
	e.ag.reset()
	e.srv.autoSSLRun(context.Background())
	if len(orders()) != 1 {
		t.Errorf("own certificate not replaced: %v", orders())
	}
	// switched off for the server
	if code, _ := a.call("PUT", "/api/v1/admin/autossl", map[string]any{"provider": "letsencrypt"}); code != 400 {
		t.Errorf("without the terms: %d", code)
	}
	if code, m := a.call("PUT", "/api/v1/admin/autossl", map[string]any{"provider": ""}); code != 200 || m["provider"] != "" {
		t.Fatal(code, m)
	}
	if code, m := a.call("POST", "/api/v1/admin/autossl/run", map[string]any{"user_id": 0}); code != 409 {
		t.Error(code, m)
	}
	if code, m := a.call("PUT", "/api/v1/admin/autossl", map[string]any{"provider": "letsencrypt", "agree": true, "renew": true}); code != 200 || len(e.ag.find(rpc.MACMEAccount)) != 1 {
		t.Error(code, m)
	}
}

func TestReachName(t *testing.T) {
	defer func(f func(context.Context, string) ([]string, error)) { lookupHost = f }(lookupHost)
	own := map[string]bool{"192.0.2.10": true}
	lookupHost = func(_ context.Context, n string) ([]string, error) {
		return map[string][]string{"here.test": {"192.0.2.10"}, "lan.test": {"127.0.0.1"}, "gone.test": {}}[n], nil
	}
	if w := nameReaches(context.Background(), "here.test", own, "x"); w != "" {
		t.Error(w)
	}
	for _, n := range []string{"lan.test", "gone.test"} {
		if nameReaches(context.Background(), n, own, "x") == "" {
			t.Error(n + " accepted")
		}
	}
}

func TestServerSSL(t *testing.T) {
	e := newEnv(t)
	withSecrets(t, e)
	a := mustLoginAdmin(t, e)
	form := map[string]any{"names": []string{"host.e2e.test", "www.host.e2e.test"}, "city": "Lahore", "state": "Punjab", "country": "PK", "company": "Example"}
	code, m := a.call("POST", "/api/v1/admin/ssl/generate", form)
	if code != 200 || !strings.Contains(fmt.Sprint(m["key"]), "PRIVATE KEY") || !strings.Contains(fmt.Sprint(m["csr"]), "CERTIFICATE REQUEST") {
		t.Fatal(code, m)
	}
	_, l := a.call("GET", "/api/v1/admin/ssl/store", nil)
	for _, k := range []string{"keys", "certs", "csrs"} {
		it, _ := l[k].([]any)
		if len(it) != 1 {
			t.Fatalf("%s: %v", k, l[k])
		}
		url := "/api/v1/admin/ssl/store/" + k + "/" + it[0].(map[string]any)["id"].(string)
		if code, x := a.call("GET", url, nil); code != 200 || !strings.Contains(fmt.Sprint(x["text"]), "-----BEGIN") {
			t.Errorf("%s %d %v", k, code, x)
		}
		if code, _ := a.call("DELETE", url, nil); code != 200 {
			t.Errorf("delete %s %d", k, code)
		}
		if code, _ := a.call("GET", url, nil); code != 404 {
			t.Errorf("%s is still there: %d", k, code)
		}
	}
	form["country"] = "Pakistan"
	if code, _ := a.call("POST", "/api/v1/admin/ssl/generate", form); code != 400 {
		t.Errorf("bad country: %d", code)
	}
}

// A new hostname gets its certificate at once, not a day after the last try for the old one.
func TestHostnameCertNewName(t *testing.T) {
	e := newEnv(t)
	old := reachName
	t.Cleanup(func() { reachName = old })
	why := "the name points to another server"
	reachName = func(context.Context, string, map[string]bool, string) string { return why }
	e.srv.Cfg.Dev = false
	issued := func() int { return len(e.ag.find(rpc.MSSLIssue)) }
	e.srv.renewHostnameCert(context.Background())
	if issued() != 0 {
		t.Fatal("asked for a name that leads elsewhere")
	}
	why = ""
	e.ag.fail[rpc.MSSLIssue] = &rpc.Error{Code: "acme_failed"}
	e.srv.renewHostnameCert(context.Background())
	e.srv.renewHostnameCert(context.Background())
	if n := issued(); n != 1 {
		t.Fatalf("tries after a failure: %d", n)
	}
	e.srv.Cfg.Hostname = "new.example.com"
	e.srv.renewHostnameCert(context.Background())
	if n := issued(); n != 2 {
		t.Fatalf("tries after the change: %d", n)
	}
}
