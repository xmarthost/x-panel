// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// phpMyAdmin and Roundcube post forms without the token of the panel.
func TestAppForms(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer up.Close()
	e := newEnv(t)
	e.srv.Cfg.PMAUpstream, e.srv.Cfg.RoundcubeUpstream = up.URL, up.URL
	for realm, path := range map[string]string{RealmUser: "/3rdparty/phpMyAdmin/index.php", RealmAdmin: "/3rdparty/phpMyAdmin/index.php", RealmWebmail: "/3rdparty/roundcube/index.php"} {
		h := e.srv.Handler(realm)
		post := func(p, origin string) int {
			r := httptest.NewRequest("POST", p, strings.NewReader("a=1"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", origin)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w.Code
		}
		if c := post(path, "http://example.com"); c != 204 {
			t.Errorf("%s: %d", realm, c)
		}
		if c := post(path, "http://evil.e2e.test"); c != 403 {
			t.Errorf("%s from elsewhere: %d", realm, c)
		}
		if c := post("/api/v1/auth/login", "http://example.com"); c != 415 {
			t.Errorf("%s login as a form: %d", realm, c)
		}
	}
}
