// SPDX-License-Identifier: Apache-2.0

package api

import (
	"slices"
	"testing"
)

func TestFeatureLists(t *testing.T) {
	e := newEnv(t)
	u := e.tenant("feat", "feat.e2e.test")
	a := mustLoginAdmin(t, e)
	c := mustLogin(t, e, e.user, "feat", "198.51.100.61")
	must := func(want int, s *sess, m, p string, body any) map[string]any {
		t.Helper()
		code, b := s.call(m, "/api/v1"+p, body)
		if code != want {
			t.Fatalf("%s %s: %d %v", m, p, code, b)
		}
		return b
	}
	must(200, c, "GET", "/user/cron", nil)
	must(200, a, "POST", "/admin/feature-lists", FeatureListReq{Name: "small", Off: []string{"cron_jobs", "calendars", "pear", "mysql_databases"}})
	must(409, a, "POST", "/admin/feature-lists", FeatureListReq{Name: "Small", Off: []string{}})
	must(400, a, "POST", "/admin/feature-lists", FeatureListReq{Name: "bad", Off: []string{"nothing"}})
	b := must(200, a, "POST", "/admin/packages", map[string]any{"name": "Small", "feature_list": "small"})
	must(400, a, "POST", "/admin/packages", map[string]any{"name": "Off", "feature_list": "disabled"})
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET package_id=? WHERE id=?`, int64(b["id"].(float64)), u.ID); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/user/cron", "/user/calendars/shares", "/user/modules/pear"} {
		if r := must(403, c, "GET", p, nil); r["error"] != "feature_off" {
			t.Errorf("%s: %v", p, r)
		}
	}
	must(200, c, "GET", "/user/databases", nil) // other functions read the list
	must(403, c, "POST", "/user/databases", map[string]any{"name": "x"})
	must(200, a, "GET", "/admin/as/"+itoa64(u.ID)+"/user/cron", nil) // the administrator is not bound
	f := must(200, c, "GET", "/auth/me", nil)["features"].(map[string]any)
	if f["tool:cron_jobs"] != false || f["tool:db_wizard"] != false || f["tool:calendars_manage"] != false || f["tool:git"] != nil {
		t.Errorf("tools: %v", f)
	}
	doms := e.domainID(t, "feat.e2e.test")
	must(200, a, "PUT", "/admin/feature-lists/small", FeatureListReq{Off: []string{"multiphp"}})
	must(403, c, "PUT", "/user/domains/"+doms, map[string]any{"php_version": "8.3"})
	must(200, a, "PUT", "/admin/feature-lists/small", FeatureListReq{Off: []string{"domains"}})
	must(403, c, "PUT", "/user/domains/"+doms, map[string]any{"docroot": "other"})
	must(200, a, "PUT", "/admin/feature-lists/disabled", FeatureListReq{Off: []string{"git"}})
	must(403, c, "GET", "/user/git", nil)
	must(403, a, "DELETE", "/admin/feature-lists/default", nil)
	must(200, a, "DELETE", "/admin/feature-lists/small", nil)
	must(200, c, "GET", "/user/cron", nil)
}

// Every path of a function names a route, so none of them is only hidden.
func TestPanelFeaturesHaveRoutes(t *testing.T) {
	e := newEnv(t)
	seen := map[string]bool{"pear": true, "perl_modules": true, "terminal": true, "multiphp": true}
	for _, o := range e.srv.ops {
		seen[featureFor(o.Method, o.Path)] = true
	}
	ids := []string{}
	for _, f := range panelFeatures {
		if !seen[f.ID] {
			t.Errorf("%s has no route", f.ID)
		}
		if slices.Contains(ids, f.ID) {
			t.Errorf("%s twice", f.ID)
		}
		ids = append(ids, f.ID)
	}
}

func (e *env) domainID(t *testing.T, name string) (id string) {
	t.Helper()
	if err := e.srv.Store.DB.QueryRow(`SELECT id FROM domains WHERE name=?`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
