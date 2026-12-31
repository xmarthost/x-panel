// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

func TestPasswordStrength(t *testing.T) {
	for pw, want := range map[string]int{"": 0, "short1A": 30, "abcdefghij12": 65, "Abcdefghijklmn12": 90, "Abcdefghijklm-12": 100, "aaaaaaaaaaaaaaa1": 50} {
		if got := validate.Strength(pw); got != want {
			t.Errorf("%q: %d, want %d", pw, got, want)
		}
	}
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	if c, _ := a.call("PUT", "/api/v1/admin/password-strength", map[string]any{"default": 101}); c != 400 {
		t.Fatal(c)
	}
	if c, m := a.call("PUT", "/api/v1/admin/password-strength", map[string]any{"default": 40, "kinds": map[string]any{"mysql": 95}}); c != 200 || m["kinds"].(map[string]any)["mysql"] != 95.0 {
		t.Fatal(c, m)
	}
	if e.srv.passwordErr("mysql", "Abcdefghijklmn12", "password") == nil || e.srv.passwordErr("ftp", "Abcdefghijklmn12", "password") != nil {
		t.Fatal("strength per service")
	}
	if c, m := a.call("PUT", "/api/v1/admin/password-strength", map[string]any{"default": 40, "kinds": map[string]any{"mysql": nil}}); c != 200 || m["kinds"].(map[string]any)["mysql"] != nil {
		t.Fatal(c, m)
	}
}

func setPolicy(t *testing.T, a *sess, p map[string]any) {
	t.Helper()
	in := map[string]any{"max_age": 90}
	for k, v := range p {
		in[k] = v
	}
	if c, m := a.call("PUT", "/api/v1/admin/security-policy", in); c != 200 {
		t.Fatal(c, m)
	}
}

func TestSecurityQuestions(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	e.tenant("bob", "bob.test")
	setPolicy(t, a, map[string]any{"known_ip": true})
	if c, _ := a.call("GET", "/api/v1/admin/accounts", nil); c != 200 {
		t.Fatal("the administrator is locked out of the own policy:", c)
	}
	b := mustLogin(t, e, e.user, "bob", "192.0.2.61")
	if c, m := b.call("GET", "/api/v1/user/domains", nil); c != 403 || m["error"] != "questions_required" {
		t.Fatal(c, m)
	}
	if _, m := b.call("GET", "/api/v1/auth/me", nil); m["must"] != "questions" {
		t.Fatal(m)
	}
	items := []map[string]any{}
	for _, x := range []string{"one", "two", "three", "four"} {
		items = append(items, map[string]any{"question": x + "?", "answer": "  The  " + strings.ToUpper(x) + " "})
	}
	if c, m := b.call("PUT", "/api/v1/account/questions", map[string]any{"items": items[:3]}); c != 400 {
		t.Fatal(c, m)
	}
	if c, m := b.call("PUT", "/api/v1/account/questions", map[string]any{"items": items}); c != 200 || len(m["ips"].([]any)) != 1 {
		t.Fatal(c, m)
	}
	if c, _ := b.call("GET", "/api/v1/user/domains", nil); c != 200 {
		t.Fatal(c)
	}
	n := &sess{e: e, h: e.user, cookie: &http.Cookie{}, ip: "192.0.2.99"}
	in := map[string]any{"username": "bob", "password": tPW}
	c, m := n.call("POST", "/api/v1/auth/login", in)
	qs, _ := m["questions"].([]any)
	if c != 200 || len(qs) != 2 || m["csrf"] != nil {
		t.Fatal(c, m)
	}
	in["answers"] = []string{"the wrong", "answers"}
	if c, m := n.call("POST", "/api/v1/auth/login", in); c != 401 || m["error"] != "wrong_answer" {
		t.Fatal(c, m)
	}
	good := []string{}
	for _, q := range qs {
		good = append(good, "the "+strings.TrimSuffix(q.(string), "?"))
	}
	in["answers"] = good
	if c, m := n.call("POST", "/api/v1/auth/login", in); c != 200 || m["csrf"] == nil {
		t.Fatal(c, m)
	}
	delete(in, "answers") // the address is known now
	if c, m := n.call("POST", "/api/v1/auth/login", in); c != 200 || m["csrf"] == nil {
		t.Fatal(c, m)
	}
	if e.srv.count(`SELECT COUNT(*) FROM security_questions WHERE answer_hash LIKE '%the one%'`) != 0 {
		t.Fatal("answers in plain text")
	}
}

func TestLoginPolicies(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	e.tenant("bob", "bob.test")
	must := func() any {
		_, m := mustLogin(t, e, e.user, "bob", "192.0.2.61").call("GET", "/api/v1/auth/me", nil)
		return m["must"]
	}
	setPolicy(t, a, map[string]any{"age": true, "max_age": 30})
	if must() != "" {
		t.Fatal("a new password is too old")
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET password_changed_at=unixepoch()-31*86400 WHERE username='bob'`); err != nil {
		t.Fatal(err)
	}
	if must() != "password" {
		t.Fatal("an old password was accepted")
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET password_hash=password_hash||' ', must_change_password=0 WHERE username='bob'`); err != nil {
		t.Fatal(err)
	}
	if e.srv.count(`SELECT COUNT(*) FROM users WHERE username='bob' AND password_changed_at>unixepoch()-60`) != 1 {
		t.Fatal("the time of the change is not kept")
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET password_hash=trim(password_hash) WHERE username='bob'`); err != nil {
		t.Fatal(err)
	}
	setPolicy(t, a, map[string]any{"two_factor": true})
	if must() != "two_factor" {
		t.Fatal("second factor not required")
	}
	if c, m := a.call("GET", "/api/v1/admin/accounts", nil); c != 403 || m["error"] != "two_factor_required" {
		t.Fatal(c, m)
	}
	if c, _ := a.call("POST", "/api/v1/account/totp/setup", nil); c != 200 {
		t.Fatal("cannot set it up:", c)
	}
}

func TestHostAccess(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	rule := func(port int, ip, act string) map[string]any {
		return map[string]any{"port": port, "ip": ip, "proto": "tcp", "action": act}
	}
	put := func(l ...map[string]any) (int, map[string]any) {
		return a.call("PUT", "/api/v1/admin/host-access", map[string]any{"rules": l})
	}
	if c, m := put(rule(22, "ALL", "reject")); c != 400 || m["error"] != "fw_lockout" {
		t.Fatal(c, m)
	}
	if c, m := put(rule(22, "nonsense", "accept")); c != 400 || m["error"] != "invalid_access_rule" {
		t.Fatal(c, m)
	}
	if c, m := put(rule(22, a.ip, "accept"), rule(22, "ALL", "reject"), rule(3306, "ALL", "drop")); c != 200 {
		t.Fatal(c, m)
	}
	if len(e.ag.find(rpc.MHostAccessSet)) != 1 {
		t.Fatal("agent not called once")
	}
}

func TestAdvisorEnds(t *testing.T) {
	if n, _ := dbEnded("mysqld Ver 8.0.36 for Linux", "2026-12-24"); n != "MySQL 8.0" {
		t.Error(n)
	}
	if n, _ := dbEnded("mariadbd Ver 10.11.6-MariaDB", "2026-12-24"); n != "" {
		t.Error(n)
	}
	if !phpEnded("8.1", "2026-12-24") || phpEnded("8.2", "2026-12-24") || !phpEnded("7.2", "2026-12-24") {
		t.Error("php")
	}
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	if c, m := a.call("GET", "/api/v1/admin/security-advisor", nil); c != 200 || len(m["items"].([]any)) < 5 {
		t.Fatal(c, m)
	}
}
