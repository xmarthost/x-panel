// SPDX-License-Identifier: Apache-2.0

package api

import "testing"

func TestVirusScanConfig(t *testing.T) {
	e := newEnv(t)
	a := adminLogin(t, e)
	e.tenant("vsa", "vsa.test")
	c := mustLogin(t, e, e.user, "vsa", "")
	put := func(want int, b map[string]any) {
		t.Helper()
		if code, m := a.call("PUT", "/api/v1/admin/virus-scan/config", b); code != want {
			t.Fatalf("%v: %d %v", b, code, m)
		}
	}
	scan := func(want int, scope string) {
		t.Helper()
		if code, m := c.call("POST", "/api/v1/user/virus-scan", map[string]any{"scope": scope}); code != want {
			t.Fatalf("scan %s: %d %v", scope, code, m)
		}
	}
	put(400, map[string]any{"scopes": []string{"etc"}})
	put(400, map[string]any{"scopes": []string{"mail"}, "user": "nobody1"})
	put(200, map[string]any{"scopes": []string{}})
	scan(403, "mail")
	put(200, map[string]any{"scopes": []string{"mail"}, "user": "vsa"})
	scan(403, "home")
	if _, m := c.call("GET", "/api/v1/user/virus-scan", nil); len(m["scopes"].([]any)) != 1 {
		t.Errorf("%v", m)
	}
	put(200, map[string]any{"scopes": []string{}, "user": "vsa", "global": true})
	scan(403, "mail")
}
