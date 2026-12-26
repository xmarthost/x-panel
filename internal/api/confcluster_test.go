// SPDX-License-Identifier: Apache-2.0

package api

import (
	"crypto/tls"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigCluster(t *testing.T) {
	e, o := newEnv(t), newEnv(t) // this server and the other one
	e.srv.Cfg.SecretKeyFile = filepath.Join(t.TempDir(), "secret.key")
	a, oa := adminLogin(t, e), adminLogin(t, o)
	other := httptest.NewTLSServer(o.admin)
	defer other.Close()
	host := strings.TrimPrefix(other.URL, "https://")
	e.srv.confTLS = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // certificate of httptest
	code, m := oa.call("POST", "/api/v1/account/tokens", map[string]any{"name": "cluster", "privs": []string{"all"}})
	tok, _ := m["token"].(string)
	if tok == "" {
		t.Fatalf("token: %d %v", code, m)
	}
	_, me := oa.call("GET", "/api/v1/auth/me", nil)
	user := me["user"].(map[string]any)["username"].(string)
	req := map[string]any{"server": host, "user": user, "token": tok}
	if code, m := a.call("POST", "/api/v1/admin/config-cluster", req); code != 422 || m["error"] != "webhook_url_blocked" {
		t.Fatalf("a private address must be refused: %d %v", code, m)
	}
	if code, m := a.call("PUT", "/api/v1/admin/webhooks/settings", map[string]any{"allow_private": true}); code != 200 {
		t.Fatal(code, m)
	}
	for _, bad := range []map[string]any{{"server": host, "user": "someone", "token": tok}, {"server": "a b", "user": user, "token": tok}, {"server": host, "user": user, "token": "x"},
		{"server": host, "user": user, "token": "xpt_" + strings.Repeat("0", 64)}} {
		if code, m := a.call("POST", "/api/v1/admin/config-cluster", bad); code < 400 {
			t.Errorf("%v accepted: %v", bad, m)
		}
	}
	if code, m := a.call("POST", "/api/v1/admin/config-cluster", req); code != 200 {
		t.Fatalf("add: %d %v", code, m)
	}
	if code, m := a.call("PUT", "/api/v1/admin/config-cluster/1", map[string]any{"server": "other.e2e.test", "user": user}); code != 400 {
		t.Errorf("the stored token must not go to another server: %d %v", code, m)
	}
	if code, m := a.call("PUT", "/api/v1/admin/tweak-settings", map[string]any{"values": map[string]string{"default_lang": "tr"}}); code != 200 {
		t.Fatal(code, m)
	}
	if code, m := a.call("PUT", "/api/v1/admin/password-strength", map[string]any{"default": 75, "kinds": map[string]any{}}); code != 200 {
		t.Fatal(code, m)
	}
	code, m = a.call("POST", "/api/v1/admin/config-cluster/copy", map[string]any{"groups": []string{"tweaks", "strength", "mail", "greylisting", "brute", "updates", "backups"}})
	if code != 200 {
		t.Fatal(code, m)
	}
	r := m["results"].([]any)[0].(map[string]any)
	if len(r["failed"].(map[string]any)) != 0 || r["done"].(map[string]any)["tweaks"] == 0.0 {
		t.Errorf("%v", r)
	}
	if o.srv.tweakStr("default_lang") != "tr" || o.srv.settingInt("minpw_default", 0) != 75 {
		t.Error("the settings did not arrive")
	}
	if _, m := a.call("GET", "/api/v1/admin/config-cluster", nil); strings.Contains(mustJSON(m), tok) {
		t.Error("the token is shown")
	}
	if code, _ := a.call("DELETE", "/api/v1/admin/config-cluster/1", nil); code != 200 {
		t.Error("delete", code)
	}
}
