// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
)

// A webmail session is for one mailbox: the other mailboxes of the account
// and every other function of the user panel stay out of reach.
func TestWebmailSessionLimits(t *testing.T) {
	e := newEnv(t)
	e.tenant("bob", "bob.test")
	e.tenant("eve", "eve.test")
	bs := mustLogin(t, e, e.user, "bob", "")
	ids := map[string]int64{}
	for _, l := range []string{"info", "sales"} {
		code, m := bs.call("POST", "/api/v1/user/email/accounts", map[string]any{"local": l, "domain": "bob.test", "password": tPW, "quota_mb": 100})
		if code != 200 {
			t.Fatalf("mailbox %s: %d %v", l, code, m)
		}
		ids[l] = int64(m["id"].(float64))
	}
	web := e.srv.Handler(RealmWebmail)
	open := func(s *sess, email string) (int, string) {
		code, m := s.call("POST", "/api/v1/user/webmail", map[string]any{"email": email})
		p, _ := m["path"].(string)
		return code, strings.TrimPrefix(p, "/login/once/")
	}
	if code, _ := open(mustLogin(t, e, e.user, "eve", ""), "info@bob.test"); code != 404 {
		t.Errorf("another account's mailbox: %d", code)
	}
	code, tok := open(bs, "info@bob.test")
	if code != 200 || tok == "" {
		t.Fatalf("open: %d", code)
	}
	// a webmail token is no login for the panel, and works once
	if w := e.do(e.user, req{method: "POST", path: "/api/v1/auth/once", body: map[string]string{"token": tok}}, nil); w.Code == 200 {
		t.Error("webmail token opened the user panel")
	}
	_, tok = open(bs, "info@bob.test")
	w := e.do(web, req{method: "POST", path: "/api/v1/auth/once", body: map[string]string{"token": tok}}, nil)
	if w.Code != 200 {
		t.Fatalf("once: %d %s", w.Code, w.Body)
	}
	if again := e.do(web, req{method: "POST", path: "/api/v1/auth/once", body: map[string]string{"token": tok}}, nil); again.Code == 200 {
		t.Error("the token worked twice")
	}
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	s := &sess{e: e, h: web, csrf: m["csrf"].(string), ip: "198.51.100.7", base: m["session_path"].(string), cookie: w.Result().Cookies()[0]}

	if code, m := s.call("GET", "/api/v1/webmail", nil); code != 200 || m["email"] != "info@bob.test" {
		t.Fatalf("home: %d %v", code, m)
	}
	_, m = s.call("GET", "/api/v1/user/email/accounts", nil)
	if l := m["accounts"].([]any); len(l) != 1 {
		t.Errorf("sees %d mailboxes", len(l))
	}
	sales := fmt.Sprint(ids["sales"])
	filter := func(id int64, action string, value string) map[string]any {
		return map[string]any{"mailbox_id": id, "name": "f" + action, "field": "from", "op": "is", "value": "v", "action": action, "action_value": value}
	}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"PUT", "/user/email/autoresponders/" + sales, map[string]any{"subject": "a", "body": "b", "interval_days": 1}},
		{"POST", "/user/email/filters", filter(ids["sales"], "discard", "")},
		{"POST", "/user/email/filters", filter(0, "discard", "")},
		{"POST", "/user/email/forwarders", map[string]any{"source": "sales", "domain": "bob.test", "destination": "x@out.test"}},
		{"POST", "/user/email/forwarders", map[string]any{"source": "info", "domain": "bob.test", "destination": "|cat"}},
		{"PUT", "/user/email/accounts/" + sales, map[string]any{"password": "Other-Pass-123"}},
		{"PUT", "/user/email/accounts/" + fmt.Sprint(ids["info"]), map[string]any{"quota_mb": 9999}},
		{"POST", "/user/email/accounts", map[string]any{"local": "new", "domain": "bob.test", "password": tPW}},
		{"DELETE", "/user/email/accounts/" + sales, nil},
		{"GET", "/user/domains", nil},
		{"GET", "/user/databases", nil},
		{"GET", "/user/files?path=/", nil},
		{"POST", "/user/webmail", map[string]any{"email": "sales@bob.test"}},
		{"POST", "/auth/password", map[string]any{"current": tPW, "new": "Other-Pass-123"}},
		{"GET", "/user/tokens", nil},
		{"GET", "/admin/accounts", nil},
	} {
		if code, m := s.call(c.method, "/api/v1"+c.path, c.body); code < 400 {
			t.Errorf("%s %s %v allowed: %d %v", c.method, c.path, c.body, code, m)
		}
	}
	// its own things work
	if code, m := s.call("PUT", "/api/v1/user/email/autoresponders/"+fmt.Sprint(ids["info"]), map[string]any{"subject": "a", "body": "b", "interval_days": 1}); code != 200 {
		t.Errorf("own autoresponder: %d %v", code, m)
	}
	if code, m := s.call("PUT", "/api/v1/webmail/settings", map[string]any{"open_inbox": true, "contact": "me@out.test"}); code != 200 {
		t.Errorf("settings: %d %v", code, m)
	}
	// the panel's session does not work here and the other way round
	if w := e.do(e.user, req{method: "GET", path: "/api/v1/user/domains"}, s); w.Code == 200 {
		t.Error("webmail session accepted by the user panel")
	}
	if w := e.do(web, req{method: "GET", path: "/api/v1/webmail"}, bs); w.Code == 200 {
		t.Error("panel session accepted by webmail")
	}
	// a deleted mailbox ends the session
	if code, m := bs.call("DELETE", "/api/v1/user/email/accounts/"+fmt.Sprint(ids["info"]), nil); code != 200 {
		t.Fatalf("delete: %d %v", code, m)
	}
	if code, _ := s.call("GET", "/api/v1/webmail", nil); code == 200 {
		t.Error("session outlived its mailbox")
	}
}

// An installed webmail program is the default; it runs for the mailbox of the
// session only, and its requests keep their own headers.
func TestWebmailPrograms(t *testing.T) {
	e := newEnv(t)
	old := compat.Root
	compat.Root = t.TempDir()
	t.Cleanup(func() { compat.Root = old })
	put := func(f, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(compat.Root+f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(compat.Root+f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("/usr/local/bin/x", "")
	e.tenant("bob", "bob.test")
	if err := compat.On(); err != nil {
		t.Fatal(err)
	}
	put(compat.Web+"/m1/index.php", "<?php")
	put(compat.Web+"/m1/logo.svg", "<svg/>")
	put(compat.Web+"/m2/index.php", "<?php")
	put(compat.WebReg+"/webmail_m1.yaml", "---\ndisplayname: \"Mail One\"\nicon: /3rdparty/m1/logo.svg\nurl: /3rdparty/m1/index.php\n")
	e.ag.result = map[string]any{rpc.MCompatRun: rpc.CompatPage{Status: 200, Header: [][2]string{{"Content-Type", "text/html"}}, Body: []byte("page")}}

	bs := mustLogin(t, e, e.user, "bob", "")
	if code, m := bs.call("POST", "/api/v1/user/email/accounts", map[string]any{"local": "info", "domain": "bob.test", "password": tPW, "quota_mb": 100}); code != 200 {
		t.Fatalf("mailbox: %d %v", code, m)
	}
	_, m := bs.call("POST", "/api/v1/user/webmail", map[string]any{"email": "info@bob.test"})
	tok := strings.TrimPrefix(m["path"].(string), "/login/once/")
	web := e.srv.Handler(RealmWebmail)
	w := e.do(web, req{method: "POST", path: "/api/v1/auth/once", body: map[string]string{"token": tok}}, nil)
	if w.Code != 200 {
		t.Fatalf("once: %d %s", w.Code, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	s := &sess{e: e, h: web, csrf: m["csrf"].(string), ip: "198.51.100.7", base: m["session_path"].(string), cookie: w.Result().Cookies()[0]}
	at := strings.Replace(s.base, "/xpsess", "/cpsess", 1) + "/3rdparty/m1/"

	if code, m := s.call("GET", "/api/v1/webmail", nil); code != 200 || dig(m, "apps", 0, "name") != "Mail One" || dig(m, "apps", 0, "icon") != at+"logo.svg" || dig(m, "apps", 1, "id") != roundcubeID {
		t.Errorf("programs: %d %v", code, m["apps"])
	}
	// a login without the cookie for plugins gets it with the next page
	if l := e.do(web, req{method: "GET", path: "/api/v1/auth/me"}, s).Result().Cookies(); len(l) != 1 || l[0].Value != s.cookie.Value || l[0].Path != strings.Replace(s.base, "/xpsess", "/cpsess", 1) || !l[0].HttpOnly || l[0].MaxAge <= 0 {
		t.Errorf("cookie for plugins: %v", l)
	}
	if code, m := s.call("POST", "/api/v1/webmail/inbox", map[string]any{}); code != 200 || m["url"] != at+"index.php" {
		t.Errorf("default: %d %v", code, m)
	}
	if code, m := s.call("POST", "/api/v1/webmail/inbox", map[string]any{"app": "none"}); code != 400 && code != 422 {
		t.Errorf("unknown program: %d %v", code, m)
	}
	hit := func(s *sess, method, path string) int {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.AddCookie(s.cookie)
		r.RemoteAddr = s.ip + ":9"
		r.Header.Set("X-App", "1")
		r.Header.Set("X-Forwarded-For", "192.0.2.7")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.h.ServeHTTP(w, r)
		return w.Code
	}
	if c := hit(s, "POST", at+"index.php?a=1"); c != 200 {
		t.Fatalf("page: %d", c)
	}
	var run rpc.CompatRun
	_ = json.Unmarshal(e.ag.find(rpc.MCompatRun)[0].Params, &run)
	if run.User != "bob" || run.Mailbox != "info@bob.test" || run.Header["X-App"] != "1" || run.Header["X-Forwarded-For"] != "" {
		t.Errorf("request: %+v", run)
	}
	if c := hit(s, "GET", at+"logo.svg"); c != 200 {
		t.Errorf("picture: %d", c)
	}
	if c := hit(s, "GET", strings.Replace(at, "/m1/", "/m2/", 1)+"index.php"); c != 404 {
		t.Errorf("not registered: %d", c)
	}
	if c := hit(bs, "GET", strings.Replace(bs.base, "/xpsess", "/cpsess", 1)+"/3rdparty/m1/index.php"); c == 200 {
		t.Error("opened with a login of the account panel")
	}
}
