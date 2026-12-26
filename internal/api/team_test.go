// SPDX-License-Identifier: Apache-2.0

package api

import (
	"fmt"
	"strings"
	"testing"
)

func TestTeamUsers(t *testing.T) {
	e := newEnv(t)
	e.tenant("tma", "tma.test")
	e.tenant("tmb", "tmb.test")
	c, o := mustLogin(t, e, e.user, "tma", ""), mustLogin(t, e, e.user, "tmb", "")
	add := func(name string, roles ...string) {
		t.Helper()
		if code, m := c.call("POST", "/api/v1/user/team", map[string]any{"name": name, "password": tPW, "roles": roles}); code != 200 {
			t.Fatalf("%s: %d %v", name, code, m)
		}
	}
	add("dba", "database")
	add("post", "email")
	add("web", "web")
	add("boss", "admin")
	add("none")
	if code, _ := c.call("POST", "/api/v1/user/team", map[string]any{"name": "dba", "password": tPW}); code != 409 {
		t.Errorf("taken name: %d", code)
	}
	for _, b := range []map[string]any{{"name": "a b", "password": tPW}, {"name": "x", "password": "short"}, {"name": "x", "password": tPW, "roles": []string{"root"}}, {"name": "x", "password": tPW, "expires_at": 5}} {
		if code, m := c.call("POST", "/api/v1/user/team", b); code != 400 && code != 422 {
			t.Errorf("%v: %d %v", b, code, m)
		}
	}
	in := map[string]*sess{}
	try := func(who, method, path string, body any) int {
		t.Helper()
		s := in[who]
		if s == nil {
			var code int
			if s, code = e.login(e.user, who+"@tma.test", tPW, "", ""); s == nil {
				t.Fatalf("login %s: %d", who, code)
			}
			in[who] = s
		}
		code, _ := s.call(method, "/api/v1"+path, body)
		return code
	}
	const no = 403
	for _, x := range []struct {
		who, method, path string
		ok                bool
	}{
		{"dba", "GET", "/user/databases", true}, {"dba", "POST", "/user/databases", true}, {"dba", "GET", "/user/databases/remote", true}, {"dba", "GET", "/user/files", false}, {"dba", "GET", "/user/files/download", false},
		{"dba", "GET", "/user/email/forwarders", false}, {"dba", "POST", "/user/email/accounts", false}, {"dba", "GET", "/user/team", false}, {"dba", "GET", "/user/cron", false}, {"dba", "GET", "/user/terminal/ws", false},
		{"dba", "PUT", "/user/contact", false}, {"dba", "GET", "/account/tokens", false}, {"dba", "POST", "/account/tokens", false}, {"dba", "POST", "/account/totp/setup", false}, {"dba", "PUT", "/user/domains/1", false},
		{"dba", "GET", "/user/backups", false}, {"dba", "GET", "/account/sessions", false},
		{"post", "GET", "/user/email/forwarders", true}, {"post", "GET", "/user/email/filters", true}, {"post", "POST", "/user/databases", false}, {"post", "GET", "/user/dns/1", false},
		{"web", "GET", "/user/redirects", true}, {"web", "GET", "/user/email/forwarders", false}, {"web", "GET", "/user/ssh-keys", false}, {"web", "GET", "/user/cron", false}, {"web", "GET", "/user/web/1/privacy", true},
		{"boss", "GET", "/user/cron", true}, {"boss", "GET", "/user/team", false}, {"boss", "GET", "/account/tokens", false}, {"boss", "POST", "/user/team", false}, {"boss", "GET", "/user/contact", true},
		{"none", "GET", "/user/summary", true}, {"none", "GET", "/user/redirects", false}, {"none", "GET", "/auth/me", true},
	} {
		body := any(nil)
		if x.method != "GET" {
			body = map[string]any{}
		}
		if code := try(x.who, x.method, x.path, body); (code != no) != x.ok {
			t.Errorf("%s %s %s: %d", x.who, x.method, x.path, code)
		}
	}
	// every route of the account that changes something and is not named by a rule is closed
	for _, x := range e.srv.ops {
		p := strings.TrimPrefix(x.Path, "/api/v1")
		if (&teamUser{Roles: ""}).allows(x.Method, p) && x.Method != "GET" && !strings.HasPrefix(p, "/auth") && p != "/account/password" && p != "/account/reauth" {
			t.Errorf("a team user without roles may %s %s", x.Method, p)
		}
	}
	s, _ := e.login(e.user, "dba@tma.test", tPW, "", "")
	_, m := s.call("GET", "/api/v1/auth/me", nil)
	f := m["features"].(map[string]any)
	if m["team"].(map[string]any)["login"] != "dba@tma.test" || f["tool:cron_jobs"] != false || f["tool:manage_team"] != false || f["tool:mysql_databases"] == false {
		t.Errorf("%v", m["team"])
	}
	// plugins and the commands of the account stay closed
	if code, _ := s.call("GET", "/execute/Email/list_pops", nil); code != no {
		t.Errorf("execute: %d", code)
	}
	// own password
	if code, m := s.call("POST", "/api/v1/account/password", map[string]any{"current": "wrong", "new": tPW + "x"}); code != 400 {
		t.Errorf("wrong current: %d %v", code, m)
	}
	if code, m := s.call("POST", "/api/v1/account/password", map[string]any{"current": tPW, "new": tPW + "x"}); code != 200 {
		t.Errorf("own password: %d %v", code, m)
	}
	if again, _ := e.login(e.user, "tma", tPW, "", ""); again == nil {
		t.Error("the password of the account changed")
	}
	// the owner: another account cannot touch them; suspending ends the session
	_, l := c.call("GET", "/api/v1/user/team", nil)
	id := int64(0)
	for _, x := range l["users"].([]any) {
		if x := x.(map[string]any); x["login"] == "dba@tma.test" {
			id = int64(x["id"].(float64))
		}
	}
	path := fmt.Sprintf("/api/v1/user/team/%d", id)
	if code, _ := o.call("DELETE", path, nil); code != 404 {
		t.Errorf("foreign delete: %d", code)
	}
	if code, m := c.call("PUT", path, map[string]any{"roles": []string{"database"}, "suspended": true}); code != 200 {
		t.Errorf("suspend: %d %v", code, m)
	}
	if code, _ := s.call("GET", "/api/v1/user/databases", nil); code != 401 {
		t.Errorf("session of a suspended user: %d", code)
	}
	if x, code := e.login(e.user, "dba@tma.test", tPW+"x", "", ""); x != nil || code != no {
		t.Errorf("login of a suspended user: %d", code)
	}
	if code, _ := c.call("DELETE", path, nil); code != 200 {
		t.Error("delete")
	}
	add("six")
	add("seven")
	add("eight")
}

func TestAccountEnhancements(t *testing.T) {
	e := newEnv(t)
	a := adminLogin(t, e)
	e.tenant("ena", "ena.test")
	c := mustLogin(t, e, e.user, "ena", "")
	u, _ := e.srv.userByName(t.Context(), "ena")
	must := func(want int, s *sess, method, path string, b any) map[string]any {
		t.Helper()
		code, m := s.call(method, "/api/v1"+path, b)
		if code != want {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}
	must(200, a, "PUT", "/admin/feature-lists/default", map[string]any{"off": []string{"cron_jobs", "redirects"}})
	must(403, c, "GET", "/user/cron", nil)
	must(400, a, "POST", "/admin/enhancements", map[string]any{"name": "Extra", "features": []string{}})
	must(200, a, "POST", "/admin/enhancements", map[string]any{"name": "Extra", "features": []string{"cron_jobs"}})
	must(409, a, "POST", "/admin/enhancements", map[string]any{"name": "extra", "features": []string{"cron_jobs"}})
	must(403, c, "GET", "/user/cron", nil)
	must(400, a, "PUT", "/admin/enhancements/1/accounts", map[string]any{"accounts": []int64{99999}})
	must(200, a, "PUT", "/admin/enhancements/1/accounts", map[string]any{"accounts": []int64{u.ID}})
	must(200, c, "GET", "/user/cron", nil)
	must(403, c, "GET", "/user/redirects", nil)
	must(200, a, "PUT", "/admin/feature-lists/disabled", map[string]any{"off": []string{"cron_jobs"}}) // off for the whole server
	must(403, c, "GET", "/user/cron", nil)
	must(200, a, "DELETE", "/admin/enhancements/1", nil)
}
