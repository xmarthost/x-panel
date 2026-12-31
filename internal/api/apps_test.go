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
		if c := post(path, "http://example.com"); c != map[bool]int{true: 204, false: 401}[realm == RealmWebmail] { // phpMyAdmin wants a session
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

// phpMyAdmin is open exactly as long as the session of the panel.
func TestPMASession(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer up.Close()
	e := newEnv(t)
	e.srv.Cfg.PMAUpstream = up.URL
	e.user = e.srv.Handler(RealmUser)
	e.tenant("alice", "alice.test")
	s := mustLogin(t, e, e.user, "alice", "")
	code, m := s.call("POST", "/api/v1/user/phpmyadmin", nil)
	if code != 200 {
		t.Fatal(code, m)
	}
	page := m["url"].(string)
	if !strings.HasPrefix(page, sessPrefix) || !strings.HasSuffix(page, pmaPath+"index.php") {
		t.Fatal(page)
	}
	get := func(p string, cookie bool) (int, string) {
		r := httptest.NewRequest("GET", p, nil)
		r.RemoteAddr = s.ip + ":4444"
		r.Header.Set("Accept", "text/html")
		if cookie {
			r.AddCookie(s.cookie)
		}
		w := httptest.NewRecorder()
		e.user.ServeHTTP(w, r)
		if w.Code == 302 && w.Header().Get("Cache-Control") != "no-store" {
			t.Error("the browser may keep a redirect")
		}
		return w.Code, w.Header().Get("Location")
	}
	if c, _ := get(page, true); c != 204 {
		t.Fatalf("open: %d", c)
	}
	for _, p := range []string{page, pmaPath + "index.php", pmaPath + "xpanel-signon.php"} {
		if c, to := get(p, false); c != 302 || to != "/" {
			t.Errorf("without the session %s: %d %s", p, c, to)
		}
	}
	// after a restart of the panel nothing has to be clicked again
	e.srv.pmaSessions.Clear()
	e.srv.pmaLogins.Clear()
	if c, _ := get(page, true); c != 204 {
		t.Errorf("after a restart: %d", c)
	}
	// a refused login is made again once, then it is an error and no endless loop
	again := strings.TrimSuffix(page, "index.php") + pmaAgain
	if c, to := get(again, true); c != 302 || to != page {
		t.Errorf("again: %d %s", c, to)
	}
	if c, _ := get(again, true); c != 502 {
		t.Errorf("again at once: %d", c)
	}
	if c, _ := s.call("POST", "/api/v1/auth/logout", nil); c != 200 {
		t.Fatal("logout")
	}
	if c, to := get(page, true); c != 302 || to != "/" {
		t.Errorf("after the logout: %d %s", c, to)
	}
}
