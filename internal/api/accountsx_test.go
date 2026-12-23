package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

func fakeAccountsX(method string, params []byte) (any, bool) {
	switch method {
	case rpc.MHomePartitions:
		return rpc.HomePartitionsResult{Partitions: []rpc.HomePartition{{Path: "/home", Quota: true}, {Path: "/home2", FreeBytes: 1 << 40}}}, true
	case rpc.MAccountMove:
		var p rpc.AccountMove
		_ = json.Unmarshal(params, &p)
		return rpc.AccountRelocateResult{Home: path.Join(p.To, p.User), Bytes: 5 << 20, Warnings: []string{}}, true
	case rpc.MAccountRename:
		var p rpc.AccountRename
		_ = json.Unmarshal(params, &p)
		return rpc.AccountRelocateResult{Home: "/home/" + p.NewUser, Bytes: 5 << 20, Quota: true, Warnings: []string{}}, true
	}
	return nil, false
}

func (e *env) accounts(s *sess, query string) (names []string, rows []map[string]any) {
	e.t.Helper()
	w := e.do(s.h, req{method: "GET", path: "/api/v1/admin/accounts?" + query}, s)
	if w.Code != 200 {
		e.t.Fatalf("%s: %d %s", query, w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
		e.t.Fatal(err)
	}
	for _, r := range rows {
		names = append(names, r["username"].(string))
	}
	return names, rows
}

func (e *env) runJobs() {
	for e.srv.Jobs().RunOnce(context.Background()) {
	}
}

func (e *env) lastQuota(user string) (q rpc.AccountQuota) {
	for _, c := range e.ag.find(rpc.MAccountQuota) {
		var x rpc.AccountQuota
		_ = json.Unmarshal(c.Params, &x)
		if x.User == user {
			q = x
		}
	}
	return q
}

func TestListAccountsSearchSortColumns(t *testing.T) {
	e := newEnv(t)
	a, b := e.tenant("alpha", "one.test"), e.tenant("beta", "two.test")
	db := e.srv.Store.DB
	db.Exec(`INSERT INTO domains(user_id,name,kind,docroot,created_at) VALUES(?, 'extra-one.test','addon','extra',1)`, b.ID)
	db.Exec(`INSERT INTO account_ips(user_id,ip) VALUES(?, '192.0.2.77')`, b.ID)
	db.Exec(`UPDATE users SET home='/home2/beta' WHERE id=?`, b.ID)
	db.Exec(`INSERT INTO account_usage(user_id,disk_bytes,updated_at) VALUES(?,?,1)`, a.ID, 7<<20)
	s := adminLogin(t, e)
	for q, want := range map[string]string{
		"q=one&by=domain":                "alpha beta", // an addon domain counts too
		"q=one&by=username":              "",
		"q=alp&by=username":              "alpha",
		"q=two&by=user_domain":           "beta",
		"q=192.0.2.77&by=ip":             "beta",
		"sort=username&dir=desc":         "beta alpha",
		"sort=domain":                    "alpha beta",
		"sort=disk&dir=desc":             "alpha beta",
		"sort=username&limit=1&offset=1": "beta",
	} {
		if got, _ := e.accounts(s, q); strings.Join(got, " ") != want {
			t.Errorf("%s: got %v want %q", q, got, want)
		}
	}
	_, rows := e.accounts(s, "sort=username")
	if rows[0]["disk_bytes"].(float64) != 7<<20 || rows[1]["disk_bytes"].(float64) != -1 || rows[1]["partition"] != "/home2" ||
		rows[1]["ip"] != "192.0.2.77" || rows[1]["dedicated_ip"] != true || rows[0]["dedicated_ip"] != false || rows[0]["ip"] == "" {
		t.Fatalf("columns: %v", rows)
	}
	for _, q := range []string{"sort=password_hash", "q=x&by=nope"} {
		if c, _ := s.call("GET", "/api/v1/admin/accounts?"+q, nil); c != 400 {
			t.Errorf("%s: %d", q, c)
		}
	}
}

// "Prevent unsuspending": a reseller cannot lift an administrator's lock.
func TestSuspendLock(t *testing.T) {
	e := newEnv(t)
	rid := e.reseller("rsone")
	c1 := e.tenant("cone", "cone.test")
	e.srv.Store.DB.Exec(`UPDATE users SET owner_id=? WHERE id=?`, rid, c1.ID)
	admin, rs := adminLogin(t, e), mustLogin(t, e, e.admin, "rsone", "192.0.2.41")
	p := fmt.Sprintf("/api/v1/admin/accounts/%d/", c1.ID)
	if c, m := rs.call("POST", p+"suspend", map[string]any{"reason": "x", "lock": true}); c != 403 {
		t.Fatalf("reseller sets the lock: %d %v", c, m)
	}
	if c, m := admin.call("POST", p+"suspend", map[string]any{"reason": "abuse", "lock": true}); c >= 300 {
		t.Fatalf("suspend: %d %v", c, m)
	}
	u := e.userRow(c1.ID)
	if u.Status != "suspended" || !u.SuspendLocked || u.SuspendedAt == 0 || u.SuspendReason != "abuse" {
		t.Fatalf("row: %+v", u)
	}
	if c, m := rs.call("POST", p+"unsuspend", nil); c != 403 || m["error"] != "suspension_locked" {
		t.Fatalf("reseller unsuspends: %d %v", c, m)
	}
	if c, _ := rs.call("POST", p+"suspend", map[string]any{"reason": "mine"}); c != 403 {
		t.Fatalf("reseller replaces the lock: %d", c)
	}
	if c, m := admin.call("POST", p+"unsuspend", nil); c >= 300 {
		t.Fatalf("admin unsuspends: %d %v", c, m)
	}
	if u := e.userRow(c1.ID); u.Status != "active" || u.SuspendLocked || u.SuspendedAt != 0 {
		t.Fatalf("row after: %+v", u)
	}
	// without the lock the reseller does both
	if c, _ := rs.call("POST", p+"suspend", map[string]any{"reason": "late"}); c >= 300 {
		t.Fatal(c)
	}
	if c, _ := rs.call("POST", p+"unsuspend", nil); c >= 300 {
		t.Fatal(c)
	}
}

func TestCustomLimits(t *testing.T) {
	e := newEnv(t)
	c1 := e.tenant("cone", "cone.test")
	s := adminLogin(t, e)
	p := fmt.Sprintf("/api/v1/admin/accounts/%d/", c1.ID)
	if c, m := s.call("PUT", p+"modify", map[string]any{"limits": map[string]any{"disk_mb": 777, "max_email": 3, "bandwidth_mb": -1}}); c != 200 {
		t.Fatalf("modify: %d %v", c, m)
	}
	u := e.userRow(c1.ID)
	pk := e.srv.packageOf(context.Background(), &u)
	if pk.DiskMB != 777 || pk.MaxEmail != 3 || pk.BandwidthMB != -1 {
		t.Fatalf("limits: %+v", pk)
	}
	if q := e.lastQuota("cone"); q.QuotaMB != 777 {
		t.Fatalf("quota not applied: %+v", q)
	}
	if _, rows := e.accounts(s, "q=cone"); rows[0]["quota_mb"].(float64) != 777 {
		t.Fatalf("list: %v", rows[0]["quota_mb"])
	}
	for _, bad := range []map[string]any{{"disk_mb": 0}, {"disk_mb": -5}, {"max_email": -2}, {"password_hash": 1}} {
		if c, _ := s.call("PUT", p+"modify", map[string]any{"limits": bad}); c != 400 {
			t.Errorf("%v: %d", bad, c)
		}
	}
	// null = the package value again; the others stay
	if c, _ := s.call("PUT", p+"modify", map[string]any{"limits": map[string]any{"max_email": nil}}); c != 200 {
		t.Fatal(c)
	}
	if o := e.srv.overridesOf(context.Background(), e.srv.Store.DB, c1.ID); len(o.Limits) != 2 || o.Limits["disk_mb"] != 777 {
		t.Fatalf("overrides: %v", o.Limits)
	}
	// an edited package must not wipe the custom quota
	if ws := e.srv.applyQuotas(httptest.NewRequest("GET", "/", nil), []store.User{u}, e.srv.plainPackage(context.Background(), &u)); len(ws) != 0 {
		t.Fatal(ws)
	}
	var batch rpc.AccountQuotaBatch
	cs := e.ag.find(rpc.MAccountQuotaBatch)
	_ = json.Unmarshal(cs[len(cs)-1].Params, &batch)
	if batch.Items[0].QuotaMB != 777 {
		t.Fatalf("package edit overwrote the custom quota: %+v", batch)
	}
	// a new plan replaces custom limits
	if c, m := s.call("PUT", p+"package", map[string]any{"package_id": *u.PackageID}); c >= 300 {
		t.Fatalf("%d %v", c, m)
	}
	if o := e.srv.overridesOf(context.Background(), e.srv.Store.DB, c1.ID); len(o.Limits) != 0 {
		t.Fatalf("kept after plan change: %v", o.Limits)
	}
}

func TestResellerCustomLimits(t *testing.T) {
	e := newEnv(t)
	rid := e.reseller("rsone") // disk pool 5000 MB
	pk := e.resellerPkg(rid, "rsone_small", 100)
	c1 := e.tenant("cone", "cone.test")
	e.srv.Store.DB.Exec(`UPDATE users SET owner_id=?, package_id=? WHERE id=?`, rid, pk, c1.ID)
	rs := mustLogin(t, e, e.admin, "rsone", "192.0.2.41")
	p := fmt.Sprintf("/api/v1/admin/accounts/%d/modify", c1.ID)
	if c, m := rs.call("PUT", p, map[string]any{"limits": map[string]any{"max_email": -1}}); c != 403 || m["error"] != "reseller_unlimited_not_allowed" {
		t.Fatalf("unlimited: %d %v", c, m)
	}
	if c, m := rs.call("PUT", p, map[string]any{"limits": map[string]any{"disk_mb": 6000}}); c != 409 {
		t.Fatalf("beyond the pool: %d %v", c, m)
	}
	if c, m := rs.call("PUT", p, map[string]any{"limits": map[string]any{"disk_mb": 4000}}); c != 200 {
		t.Fatalf("within the pool: %d %v", c, m)
	}
}

func TestMoveAccount(t *testing.T) {
	e := newEnv(t)
	rid := e.reseller("rsone")
	c1 := e.tenant("cone", "cone.test")
	e.srv.Store.DB.Exec(`UPDATE users SET owner_id=? WHERE id=?`, rid, c1.ID)
	s, rs := adminLogin(t, e), mustLogin(t, e, e.admin, "rsone", "192.0.2.41")
	p := fmt.Sprintf("/api/v1/admin/accounts/%d/", c1.ID)
	if c, _ := rs.call("POST", p+"move", map[string]any{"partition": "/home2"}); c != 403 {
		t.Fatalf("reseller moves: %d", c)
	}
	if c, _ := rs.call("GET", "/api/v1/admin/partitions", nil); c != 403 {
		t.Fatalf("reseller lists partitions: %d", c)
	}
	if c, m := s.call("POST", p+"move", map[string]any{"partition": "/home9"}); c != 400 {
		t.Fatalf("unknown partition: %d %v", c, m)
	}
	if c, m := s.call("POST", p+"move", map[string]any{"partition": "/home"}); c != 409 {
		t.Fatalf("same partition: %d %v", c, m)
	}
	c, m := s.call("POST", p+"move", map[string]any{"partition": "/home2"})
	if c != 200 || m["job_id"] == nil {
		t.Fatalf("move: %d %v", c, m)
	}
	// busy while the job waits or runs
	if c, m := s.call("POST", p+"suspend", nil); c != 409 || m["error"] != "account_busy" {
		t.Fatalf("suspend while moving: %d %v", c, m)
	}
	if _, rows := e.accounts(s, "q=cone"); rows[0]["busy"] != true {
		t.Fatal("not shown as busy")
	}
	e.runJobs()
	c, m = s.call("GET", "/api/v1/jobs/"+m["job_id"].(string), nil)
	if c != 200 || m["status"] != "succeeded" || !strings.Contains(fmt.Sprint(m["result"]), "/home2/cone") {
		t.Fatalf("job: %d %v", c, m)
	}
	if u := e.userRow(c1.ID); u.Home != "/home2/cone" {
		t.Fatal(u.Home)
	}
	if len(e.ag.find(rpc.MAccountQuota)) == 0 {
		t.Fatal("quota not set on the new partition")
	}
	// a failing agent leaves the account as it was, and usable
	e.ag.fail[rpc.MAccountMove] = &rpc.Error{Code: "not_enough_space"}
	_, m = s.call("POST", p+"move", map[string]any{"partition": "/home"})
	e.runJobs()
	if _, m = s.call("GET", "/api/v1/jobs/"+m["job_id"].(string), nil); m["status"] != "failed" || !strings.Contains(fmt.Sprint(m["error"]), "not_enough_space") {
		t.Fatalf("failed job: %v", m)
	}
	if u := e.userRow(c1.ID); u.Home != "/home2/cone" || e.srv.relocating(context.Background(), c1.ID) {
		t.Fatalf("after failure: %s", u.Home)
	}
}

func TestRenameAccount(t *testing.T) {
	e := newEnv(t)
	c1 := e.tenant("cone", "cone.test")
	e.tenant("ctwo", "ctwo.test")
	s := adminLogin(t, e)
	p := fmt.Sprintf("/api/v1/admin/accounts/%d/rename", c1.ID)
	e.ag.exists["osuser"] = true
	for name, code := range map[string]int{"ctwo": 409, "cone": 409, "osuser": 409, "Bad_Name": 400, "root": 400} {
		if c, m := s.call("POST", p, map[string]any{"username": name}); c != code {
			t.Errorf("%s: %d %v", name, c, m)
		}
	}
	e.ag.calls = nil
	c, m := s.call("POST", p, map[string]any{"username": "cnew"})
	if c != 200 {
		t.Fatalf("%d %v", c, m)
	}
	e.runJobs()
	if _, m = s.call("GET", "/api/v1/jobs/"+m["job_id"].(string), nil); m["status"] != "succeeded" {
		t.Fatalf("%v", m)
	}
	if u := e.userRow(c1.ID); u.Username != "cnew" || u.Home != "/home/cnew" {
		t.Fatalf("%+v", u)
	}
	// everything the panel renders is written again under the new name
	for _, method := range []string{rpc.MPHPPoolApply, rpc.MVhostApply, rpc.MAccountQuota} {
		cs := e.ag.find(method)
		if len(cs) == 0 || !strings.Contains(string(cs[len(cs)-1].Params), `"cnew"`) {
			t.Errorf("%s not repeated for the new name", method)
		}
	}
	// the account may take its old name back, nobody else may
	e.ag.exists["cone"] = true
	if c, _ := s.call("POST", p, map[string]any{"username": "cone"}); c != 200 {
		t.Errorf("old name back: %d", c)
	}
}
