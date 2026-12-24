// SPDX-License-Identifier: Apache-2.0

package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/modsec"
)

func TestModSecAPI(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	st := modsec.Default()
	set := func(m string, v any) {
		e.ag.mu.Lock()
		defer e.ag.mu.Unlock()
		if e.ag.result == nil {
			e.ag.result = map[string]any{}
		}
		e.ag.result[m] = v
	}
	set(rpc.MModSecGet, rpc.ModSec{Available: true, Version: "2.9.6", State: st, Files: map[string][]string{}})
	set(rpc.MModSecSet, rpc.ModSec{Available: true, State: st})
	set(rpc.MModSecVendor, rpc.ModSec{Available: true, State: st})
	cfg := map[string]any{"engine": "On", "audit": "RelevantOnly", "plain": false, "httpbl": "", "pcre": 1000, "pcre_rec": 1000}
	if c, m := a.call("PUT", "/api/v1/admin/modsec/config", cfg); c != 200 {
		t.Fatal(c, m)
	}
	cfg["engine"] = "Maybe"
	if c, m := a.call("PUT", "/api/v1/admin/modsec/config", cfg); c != 400 || m["error"] != "modsec_invalid" {
		t.Fatal(c, m)
	}
	if c, _ := a.call("POST", "/api/v1/admin/modsec/rules", map[string]any{"text": "Include /etc/passwd", "on": true}); c != 400 {
		t.Fatal(c)
	}
	if c, m := a.call("POST", "/api/v1/admin/modsec/rules", map[string]any{"text": `SecRule ARGS x "id:77,deny"`, "on": true}); c != 200 {
		t.Fatal(c, m)
	}
	if c, _ := a.call("DELETE", "/api/v1/admin/modsec/rules/77", nil); c != 404 {
		t.Fatal(c)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("ACME/a.conf")
	_, _ = w.Write([]byte("SecRule ARGS x \"id:5\"\n"))
	_ = z.Close()
	h := sha512.Sum512(b.Bytes())
	old := modsecFetch
	defer func() { modsecFetch = old }()
	modsecFetch = func(_ context.Context, u string, _ int64) ([]byte, error) {
		if strings.HasSuffix(u, ".zip") {
			return b.Bytes(), nil
		}
		if strings.Contains(u, "gone") {
			return nil, errors.New("HTTP 404")
		}
		return []byte("---\n2.9.0:\n  distribution: d1\n  url: https://rules.example/a.zip\n  SHA512: " + hex.EncodeToString(h[:]) + "\nattributes:\n  name: Acme\n"), nil
	}
	const u = "https://rules.example/meta_ACME.yaml"
	if c, m := a.call("POST", "/api/v1/admin/modsec/vendors/check", map[string]any{"url": u}); c != 200 || m["name"] != "Acme" {
		t.Fatal(c, m)
	}
	if c, m := a.call("POST", "/api/v1/admin/modsec/vendors", map[string]any{"url": u}); c != 200 {
		t.Fatal(c, m)
	}
	if n := len(e.ag.find(rpc.MModSecVendor)); n != 1 {
		t.Fatal(n)
	}
	for _, x := range []string{"http://rules.example/meta_ACME.yaml", "https://rules.example/gone/meta_ACME.yaml"} {
		if c, _ := a.call("POST", "/api/v1/admin/modsec/vendors", map[string]any{"url": x}); c != 400 {
			t.Error(x, c)
		}
	}
	if c, _ := a.call("DELETE", "/api/v1/admin/modsec/vendors/OWASP_CRS", nil); c != 404 {
		t.Fatal(c)
	}
	// addresses of the server itself and its network are out of reach
	if _, err := old(context.Background(), "http://127.0.0.1:1/x", 10); !errors.Is(err, errBlockedTarget) {
		t.Fatal(err)
	}
	// a site without a choice shows what the server really does
	e.tenant("bob", "bob.test")
	bob := mustLogin(t, e, e.user, "bob", "192.0.2.61")
	set(rpc.MNetsecWafStatus, rpc.NetsecWafStatusResult{Status: "installed", Engine: "Off"})
	_, m := bob.call("GET", "/api/v1/user/waf", nil)
	if d := m["domains"].([]any)[0].(map[string]any); d["mode"] != "off" {
		t.Fatal(d)
	}
}
