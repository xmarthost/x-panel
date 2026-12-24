// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"golang.org/x/net/websocket"
)

// The root terminal opens for a browser, which always accepts gzip, and a
// shell no browser came for is ended.
func TestRootTerminalWS(t *testing.T) {
	e := newEnv(t)
	a, _ := e.login(e.admin, "rootadmin", "Admin-Pass-123", "", "198.51.100.31")
	if a == nil {
		t.Fatal("login")
	}
	if err := e.srv.Store.Set("session_ip_check", "disabled"); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(e.admin)
	defer ts.Close()
	defer func(d time.Duration) { rootTermWait = d }(rootTermWait)
	dial := func(id string) error {
		cfg, _ := websocket.NewConfig(strings.Replace(ts.URL, "http", "ws", 1)+a.base+"/api/v1/admin/terminal/ws?id="+id, ts.URL)
		cfg.Header = http.Header{"Cookie": {a.cookie.Name + "=" + a.cookie.Value}, "Accept-Encoding": {"gzip, deflate, br"}}
		ws, err := websocket.DialConfig(cfg)
		if err == nil {
			defer ws.Close()
			err = websocket.Message.Send(ws, `{"t":"i","d":"id\r"}`)
			for i := 0; i < 100 && len(e.ag.find(rpc.MTermWrite)) == 0; i++ {
				time.Sleep(20 * time.Millisecond)
			}
		}
		return err
	}
	hash := auth.SHA256Hex(a.cookie.Value)
	e.srv.keepRootTerm(rpc.TermOpenResult{ID: "one"}, hash)
	if err := dial("one"); err != nil || len(e.ag.find(rpc.MTermWrite)) != 1 {
		t.Fatalf("dial: %v", err)
	}
	if dial("one") == nil {
		t.Fatal("a shell was given to a second browser")
	}
	e.srv.keepRootTerm(rpc.TermOpenResult{ID: "other"}, "another session")
	if dial("other") == nil {
		t.Fatal("a shell was given to another session")
	}
	closed := len(e.ag.find(rpc.MTermClose))
	rootTermWait = 10 * time.Millisecond
	e.srv.keepRootTerm(rpc.TermOpenResult{ID: "left"}, hash)
	for i := 0; i < 100 && len(e.ag.find(rpc.MTermClose)) == closed; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if len(e.ag.find(rpc.MTermClose)) != closed+1 {
		t.Fatal("a shell without a browser stays open")
	}
}

// Root functions are for the server's owner: not for a reseller, not for a
// staff administrator, not without a recent password check.
func TestRootFunctionsPermissions(t *testing.T) {
	e := newEnv(t)
	s, _ := e.login(e.admin, "rootadmin", "Admin-Pass-123", "", "198.51.100.31")
	if s == nil {
		t.Fatal("login")
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET sec_role='server_admin' WHERE username='rootadmin'`); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"POST", "/admin/root-password"}, {"POST", "/admin/terminal"}, {"POST", "/admin/root-keys/generate"}, {"POST", "/admin/root-keys/x/show"}, {"GET", "/admin/root-keys"}, {"PUT", "/admin/wheel"}, {"POST", "/admin/distro-packages"}} {
		if code, _ := s.call(c[0], "/api/v1"+c[1], map[string]string{}); code != 403 {
			t.Errorf("server_admin %s %s: %d, want 403", c[0], c[1], code)
		}
	}
	if len(e.ag.find("root.password")) != 0 {
		t.Fatal("the agent was asked")
	}
	if code, _ := s.call("GET", "/api/v1/admin/terminal/ws?id=x", nil); code != 403 {
		t.Errorf("terminal ws: %d", code)
	}
}
