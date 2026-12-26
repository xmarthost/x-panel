// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebDiskDigest(t *testing.T) {
	e := newEnv(t)
	e.tenant("dig", "dig.test")
	c := mustLogin(t, e, e.user, "dig", "")
	h := e.srv.webDiskPlain()
	do := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("OPTIONS", "http://panel.test:2077/", nil)
		r.RequestURI = "/"
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	nonce := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		v := w.Header().Get("WWW-Authenticate")
		if w.Code != 401 || !strings.HasPrefix(v, "Digest ") || strings.Contains(v, "Basic") {
			t.Fatalf("%d %q", w.Code, v)
		}
		return digestParams(v[7:])["nonce"]
	}
	answer := func(user, pw, n, nc string) string {
		a := md5hex(md5hex(user+":"+digestRealm+":"+pw) + ":" + n + ":" + nc + ":cn:auth:" + md5hex("OPTIONS:/"))
		return `Digest username="` + user + `", realm="` + digestRealm + `", nonce="` + n + `", uri="/", qop=auth, nc=` + nc + `, cnonce="cn", response="` + a + `"`
	}
	if w := do(""); w.Code < 300 || w.Code > 399 {
		t.Errorf("nobody has it: %d", w.Code)
	}
	if code, _ := c.call("PUT", "/api/v1/user/webdisk/main/digest", map[string]any{"enabled": true, "password": "wrong"}); code != 400 {
		t.Errorf("wrong password: %d", code)
	}
	if code, m := c.call("PUT", "/api/v1/user/webdisk/main/digest", map[string]any{"enabled": true, "password": tPW}); code != 200 {
		t.Fatalf("on: %d %v", code, m)
	}
	n := nonce(do(""))
	if w := do(answer("dig", tPW, n, "00000001")); w.Code != http.StatusOK {
		t.Errorf("right answer: %d %s", w.Code, w.Body)
	}
	if w := do(answer("dig", tPW, n, "00000001")); w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), "stale=true") {
		t.Errorf("the same answer again: %d", w.Code)
	}
	if w := do(answer("dig", tPW, n, "00000002")); w.Code != 200 {
		t.Errorf("next answer: %d", w.Code)
	}
	for name, a := range map[string]string{"password": answer("dig", "wrong", n, "00000003"), "nonce": answer("dig", tPW, "1."+n, "00000004"), "stranger": answer("nobody", tPW, n, "00000005"),
		"other address": strings.Replace(answer("dig", tPW, n, "00000006"), `uri="/"`, `uri="/x"`, 1), "basic": "Basic ZGlnOng="} {
		if w := do(a); w.Code != 401 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	// a login without it cannot come in here, a new password keeps it
	if code, m := c.call("POST", "/api/v1/user/webdisk", map[string]any{"login": "a", "domain": "dig.test", "password": tPW, "dir": "public_html/a"}); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	if w := do(answer("a@dig.test", tPW, n, "00000007")); w.Code != 401 {
		t.Errorf("not switched on: %d", w.Code)
	}
	if code, m := c.call("PUT", "/api/v1/user/webdisk/1/digest", map[string]any{"enabled": true, "password": tPW}); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	if code, m := c.call("PUT", "/api/v1/user/webdisk/1", map[string]any{"password": tPW + "2"}); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	if w := do(answer("a@dig.test", tPW, n, "00000008")); w.Code != 401 {
		t.Errorf("old password: %d", w.Code)
	}
	if w := do(answer("a@dig.test", tPW+"2", n, "00000009")); w.Code != 200 {
		t.Errorf("new password: %d", w.Code)
	}
	// a password set by a way that does not know of it: the digest does not count any more
	if _, err := e.srv.Store.DB.Exec(`UPDATE webdisk_accounts SET hash='x' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if w := do(answer("a@dig.test", tPW+"2", n, "0000000a")); w.Code != 401 {
		t.Errorf("stale digest: %d", w.Code)
	}
	_, m := c.call("GET", "/api/v1/user/webdisk", nil)
	if m["main_digest"] != true || m["accounts"].([]any)[0].(map[string]any)["digest"] != false {
		t.Errorf("%v", m)
	}
	c.call("PUT", "/api/v1/user/webdisk/main/digest", map[string]any{"enabled": false})
	if code, m := c.call("DELETE", "/api/v1/user/webdisk/1", nil); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	if w := do(""); w.Code < 300 || w.Code > 399 {
		t.Errorf("nobody has it any more: %d", w.Code)
	}
}
