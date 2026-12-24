package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/smtp"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

type sentMail struct {
	mu  sync.Mutex
	to  []string
	txt []string
}

func (m *sentMail) wait(t *testing.T, n int) string {
	t.Helper()
	for i := 0; i < 200; i++ {
		m.mu.Lock()
		if len(m.txt) >= n {
			defer m.mu.Unlock()
			return m.txt[n-1]
		}
		m.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("message %d never came", n)
	return ""
}

func catchMail(t *testing.T) *sentMail {
	m := &sentMail{}
	old := obsxSendMail
	obsxSendMail = func(_ string, _ smtp.Auth, _ string, to []string, msg []byte) error {
		_, body, _ := strings.Cut(string(msg), "\r\n\r\n")
		b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(body, "\r\n", ""))
		if err != nil {
			t.Error(err)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.to, m.txt = append(m.to, to...), append(m.txt, string(b))
		return nil
	}
	t.Cleanup(func() { obsxSendMail = old })
	return m
}

// anon sends a request without a session.
func (e *env) anon(h http.Handler, path string, body any) (int, map[string]any) {
	w := e.do(h, req{method: "POST", path: path, body: body}, nil)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

var reLink = regexp.MustCompile(`/login/set/([0-9a-f]+)`)

func TestResetPassword(t *testing.T) {
	e := newEnv(t)
	mail := catchMail(t)
	e.tenant("bob", "bob.test")
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET email='bob@else.test' WHERE username='bob'`); err != nil {
		t.Fatal(err)
	}
	bs := mustLogin(t, e, e.user, "bob", "")
	for _, n := range []string{"nobody", "root", "bob"} { // the same answer for all
		if code, m := e.anon(e.user, "/api/v1/auth/reset", map[string]any{"username": n}); code != 200 {
			t.Fatalf("%s: %d %v", n, code, m)
		}
	}
	txt := mail.wait(t, 1)
	tok := reLink.FindStringSubmatch(txt)
	if tok == nil || mail.to[0] != "bob@else.test" {
		t.Fatalf("mail to %v: %s", mail.to, txt)
	}
	if code, m := e.anon(e.user, "/api/v1/auth/password-link", map[string]any{"token": tok[1]}); code != 200 || m["name"] != "bob" {
		t.Fatalf("check: %d %v", code, m)
	}
	set := map[string]any{"token": tok[1], "password": "short"}
	if code, _ := e.anon(e.user, "/api/v1/auth/password-link/set", set); code != 400 {
		t.Fatal("weak password taken")
	}
	set["password"] = "Brand-New-Pass-77"
	if code, m := e.anon(e.user, "/api/v1/auth/password-link/set", set); code != 200 {
		t.Fatalf("set: %d %v", code, m)
	}
	if code, m := e.anon(e.user, "/api/v1/auth/password-link/set", set); code != 400 || m["error"] != "password_link_invalid" {
		t.Fatalf("used twice: %d %v", code, m)
	}
	if code, _ := bs.call("GET", "/api/v1/user/email/accounts", nil); code != 401 {
		t.Errorf("old session still open: %d", code)
	}
	if _, code := e.login(e.user, "bob", "Brand-New-Pass-77", "", ""); code != 200 {
		t.Errorf("login with the new password: %d", code)
	}
	mail.wait(t, 2)
	if len(mail.to) != 2 { // the link and the notice about the new password
		t.Errorf("mail sent to %v", mail.to)
	}
	if code, _ := e.anon(e.admin, "/api/v1/auth/reset", map[string]any{"username": "root"}); code != 404 {
		t.Errorf("reset on the admin panel: %d", code)
	}
}

func TestMailboxSettings(t *testing.T) {
	e := newEnv(t)
	mail := catchMail(t)
	e.tenant("bob", "bob.test")
	e.tenant("mallory", "mallory.test")
	bs := mustLogin(t, e, e.user, "bob", "")
	code, m := bs.call("POST", "/api/v1/user/email/accounts", map[string]any{"local": "info", "domain": "bob.test", "invite": "bob@else.test", "welcome": true, "plus_folders": true, "quota_mb": 100})
	if code != 200 || len(m["warnings"].([]any)) != 0 {
		t.Fatalf("create: %d %v", code, m)
	}
	id := strconv.FormatInt(int64(m["id"].(float64)), 10)
	if !strings.Contains(mail.wait(t, 1), "port 993") || mail.to[0] != "info@bob.test" {
		t.Fatalf("welcome mail: %v", mail.to)
	}
	tok := reLink.FindStringSubmatch(mail.wait(t, 2))
	if tok == nil || mail.to[1] != "bob@else.test" {
		t.Fatalf("invitation: %v", mail.to)
	}
	if code, m := e.anon(e.user, "/api/v1/auth/password-link/set", map[string]any{"token": tok[1], "password": "Mailbox-Pass-77"}); code != 200 || m["name"] != "info@bob.test" {
		t.Fatalf("set: %d %v", code, m)
	}
	p := "/api/v1/user/email/accounts/" + id
	if code, m := bs.call("PUT", p, map[string]any{"out_mode": "hold", "stop_login": true, "stop_in": true, "quota_mb": 200}); code != 200 {
		t.Fatalf("settings: %d %v", code, m)
	}
	calls := e.ag.find(rpc.MMailboxRestrict)
	if len(calls) != 1 || !strings.Contains(string(calls[0].Params), `"outgoing":"hold"`) {
		t.Fatalf("agent: %v", calls)
	}
	_, m = bs.call("GET", "/api/v1/user/email/accounts", nil)
	a := m["accounts"].([]any)[0].(map[string]any)
	if a["out_mode"] != "hold" || a["stop_in"] != true || a["stop_login"] != true || a["plus_folders"] != true || a["quota_mb"] != float64(200) {
		t.Fatalf("stored: %v", a)
	}
	if code, _ := bs.call("PUT", p, map[string]any{"out_mode": "maybe"}); code != 400 {
		t.Errorf("bad mode: %d", code)
	}
	if code, _ := mustLogin(t, e, e.user, "mallory", "").call("PUT", p, map[string]any{"out_mode": "allow"}); code != 404 {
		t.Errorf("foreign mailbox: %d", code)
	}
}
