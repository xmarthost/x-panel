// SPDX-License-Identifier: Apache-2.0

package api

import (
	"strings"
	"testing"
)

func TestLocales(t *testing.T) {
	e := newEnv(t)
	u := e.tenant("langone", "langone.e2e.test")
	c := mustLoginAdmin(t, e)
	call := func(want int, m, p string, body any) string {
		t.Helper()
		code, out := c.call(m, "/api/v1/admin/locales"+p, body)
		if code != want {
			t.Fatalf("%s %s: %d %v", m, p, code, out)
		}
		return mustJSON(out)
	}
	ur := LocaleReq{From: "en", Code: "ur", Name: "Urdu", Dir: "rtl"}
	call(400, "POST", "", LocaleReq{From: "en", Code: "../x", Name: "x", Dir: "ltr"})
	call(400, "POST", "", LocaleReq{From: "xx", Code: "ur", Name: "x", Dir: "ltr"})
	call(409, "POST", "", LocaleReq{From: "en", Code: "tr", Name: "x", Dir: "ltr"})
	call(200, "PUT", "/en/phrases", PhrasesReq{Set: map[string]string{"common.save": "Store"}})
	call(200, "POST", "", ur)
	call(409, "POST", "", ur)
	defer e.srv.loadLocales(t.Context())
	if out := call(200, "PUT", "/ur/phrases", PhrasesReq{Set: map[string]string{"common.back": "Wapas"}}); !strings.Contains(out, `"common.save":"Store"`) || !strings.Contains(out, "Wapas") {
		t.Fatalf("texts of the copy: %s", out)
	}
	if out := call(200, "PUT", "/ur/phrases", PhrasesReq{Clear: []string{"common.save"}}); strings.Contains(out, "Store") {
		t.Fatalf("taken back: %s", out)
	}
	for _, bad := range []map[string]string{{"save": "x"}, {"common.save": " "}, {"_meta.name": "x"}, {"common.save": strings.Repeat("x", maxPhraseBytes+1)}} {
		call(400, "PUT", "/ur/phrases", PhrasesReq{Set: bad})
	}
	call(404, "PUT", "/xx/phrases", PhrasesReq{})

	// people can choose it, and lose it when it goes
	me := mustLogin(t, e, e.user, "langone", "192.0.2.91")
	if code, out := me.call("PUT", "/api/v1/account/preferences", map[string]any{"lang": "ur"}); code != 200 {
		t.Fatalf("choose: %d %v", code, out)
	}
	if code, _ := me.call("PUT", "/api/v1/account/preferences", map[string]any{"lang": "fr"}); code != 400 {
		t.Fatalf("unknown language: %d", code)
	}
	call(400, "PUT", "", LocaleConfig{Default: "ur", Off: []string{"ur"}})
	call(200, "PUT", "", LocaleConfig{Default: "ur", Off: []string{"en", "tr"}})
	if w := e.do(e.user, req{method: "GET", path: "/api/v1/locales/ur"}, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Wapas") {
		t.Fatalf("public texts: %d %s", w.Code, w.Body)
	}
	call(409, "DELETE", "/en", nil)
	out := call(200, "DELETE", "/ur", nil)
	if !strings.Contains(out, `"default":"en"`) || strings.Contains(out, `"code":"ur"`) {
		t.Fatalf("after delete: %s", out)
	}
	var lang string
	_ = e.srv.Store.DB.QueryRow(`SELECT lang FROM users WHERE id=?`, u.ID).Scan(&lang)
	if lang != "en" || e.srv.Store.Get("locales_off", "") != "tr" {
		t.Fatalf("account %q, off %q", lang, e.srv.Store.Get("locales_off", ""))
	}
}
