// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"testing"
)

// The cookie alone is not a session: the address must carry its token.
func TestSessionNeedsURLToken(t *testing.T) {
	e := newEnv(t)
	s, _ := e.login(e.admin, "rootadmin", "Admin-Pass-123", "", "198.51.100.21")
	if s == nil {
		t.Fatal("login")
	}
	if !reSessPath.MatchString(s.base) {
		t.Fatalf("session_path = %q", s.base)
	}
	if c, _ := s.call("GET", "/api/v1/auth/me", nil); c != 200 {
		t.Fatalf("with token: %d", c)
	}
	good := s.base
	wrong := sessPrefix + "0000000000"
	if wrong == good {
		wrong = sessPrefix + "0000000001"
	}
	for _, b := range []string{"", wrong} {
		s.base = b
		if c, _ := s.call("GET", "/api/v1/auth/me", nil); c != 401 {
			t.Fatalf("base %q: %d, want 401", b, c)
		}
	}
	other, _ := e.login(e.admin, "rootadmin", "Admin-Pass-123", "", "198.51.100.21")
	s.base = other.base
	if c, _ := s.call("GET", "/api/v1/auth/me", nil); c != 401 {
		t.Fatalf("token of another session: %d, want 401", c)
	}
}

func TestRootLogin(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(context.Background(), e.srv.Store, "root@example.com"); err != nil {
		t.Fatal(err)
	}
	e.ag.rootPW = "Server-Root-1"
	for _, pw := range []string{"wrong", "!", noPassword} {
		if s, c := e.login(e.admin, "root", pw, "", "198.51.100.22"); s != nil || c != 401 {
			t.Fatalf("login with %q: %d", pw, c)
		}
	}
	s, c := e.login(e.admin, "root", "Server-Root-1", "", "198.51.100.23")
	if s == nil {
		t.Fatalf("root login: %d", c)
	}
	if u, c := e.login(e.user, "root", "Server-Root-1", "", "198.51.100.23"); u != nil || c != 403 {
		t.Fatalf("root on the user panel: %d", c)
	}
	if c, b := s.call("POST", "/api/v1/account/password", map[string]string{"current": "Server-Root-1", "new": "New-Root-Pass-22"}); c >= 300 {
		t.Fatalf("change password: %d %v", c, b)
	}
	if e.ag.rootPW != "New-Root-Pass-22" {
		t.Fatal("the system password was not changed")
	}
}
