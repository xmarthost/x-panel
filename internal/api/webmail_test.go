// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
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
