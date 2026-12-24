// SPDX-License-Identifier: Apache-2.0

package api

import "testing"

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
