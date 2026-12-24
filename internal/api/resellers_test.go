// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func (e *env) privs(t *testing.T, admin *sess, id int64, body map[string]any) {
	t.Helper()
	if c, m := admin.call("PUT", fmt.Sprintf("/api/v1/admin/resellers/%d/limits", id), body); c != 200 {
		t.Fatalf("limits: %d %v", c, m)
	}
}

// Every route a privilege names must exist, and every privilege must do something.
func TestPrivilegeCatalogue(t *testing.T) {
	newEnv(t)
	asked := []string{"manage-api-tokens", "allow-addoncreate", "allow-parkedcreate", "add-pkg-ip", "add-pkg-shell", "allow-unlimited-pkgs", "allow-emaillimits-pkgs", "allow-unlimited-disk-pkgs", "allow-unlimited-bw-pkgs", privAll}
	seen := map[string]bool{}
	for _, p := range privileges {
		if seen[p.Code] {
			t.Errorf("%s twice", p.Code)
		}
		seen[p.Code] = true
		if len(p.open) == 0 && !slices.Contains(asked, p.Code) {
			t.Errorf("%s does nothing", p.Code)
		}
		if p.Std && (p.old == "" || p.wide) {
			t.Errorf("%s: standard privilege without old permission, or wide", p.Code)
		}
		for _, o := range p.open {
			if strings.HasPrefix(o, "as:") {
				continue
			}
			m, path, _ := strings.Cut(o, " ")
			if rp, ok := lookupRoutePerm(m, path); !ok {
				t.Errorf("%s: no route %s", p.Code, o)
			} else if rp.Perm == "root.access" {
				t.Errorf("%s opens a root function: %s", p.Code, o)
			}
		}
	}
}

func TestResellerCenter(t *testing.T) {
	e := newEnv(t)
	admin := mustLoginAdmin(t, e)
	a, b := e.tenant("resa", "resa.test"), e.tenant("cust", "cust.test")
	url := func(id int64) string { return fmt.Sprintf("/api/v1/admin/accounts/%d/reseller", id) }
	if c, m := admin.call("POST", url(a.ID), map[string]any{"own_self": true}); c != 200 {
		t.Fatalf("add: %d %v", c, m)
	}
	if u := e.userRow(a.ID); u.Role != "reseller" || u.OwnerID == nil || *u.OwnerID != a.ID {
		t.Fatalf("not a reseller of itself: %+v", u)
	}
	if c, m := admin.call("POST", url(a.ID), map[string]any{}); c != 409 || m["error"] != "already_reseller" {
		t.Fatalf("twice: %d %v", c, m)
	}
	e.srv.Store.DB.Exec(`UPDATE users SET owner_id=? WHERE id=?`, a.ID, b.ID)
	rs := mustLogin(t, e, e.admin, "resa", "192.0.2.71")
	_, me := rs.call("GET", "/api/v1/auth/me", nil)
	if l, _ := me["privs"].([]any); len(l) != len(standardPrivs()) {
		t.Fatalf("privs of a new reseller: %v", me["privs"])
	}
	// resellers never get to the Reseller Center
	for _, x := range [][2]string{{"POST", url(b.ID)}, {"GET", "/api/v1/admin/resellers"}} {
		if c, _ := rs.call(x[0], x[1], map[string]any{}); c != 403 {
			t.Fatalf("%v: %d", x, c)
		}
	}
	// stored lists
	if c, m := admin.call("PUT", "/api/v1/admin/privilege-lists/small", map[string]any{"privs": []string{"suspend-acct", "list-accts"}}); c != 200 || len(m["lists"].([]any)) != 1 {
		t.Fatalf("list: %d %v", c, m)
	}
	if c, _ := admin.call("PUT", "/api/v1/admin/privilege-lists/small", map[string]any{"privs": []string{"nope"}}); c != 400 {
		t.Fatalf("bad list: %d", c)
	}
	if c, _ := admin.call("DELETE", "/api/v1/admin/privilege-lists/small", nil); c != 200 {
		t.Fatal("delete list")
	}
	// taken away again: accounts go to root, the session ends
	if c, m := admin.call("DELETE", url(a.ID), nil); c != 200 || m["moved"].(float64) != 2 {
		t.Fatalf("remove: %d %v", c, m)
	}
	if u := e.userRow(b.ID); u.OwnerID != nil && *u.OwnerID == a.ID {
		t.Fatal("account still belongs to the former reseller")
	}
	if c, _ := rs.call("GET", "/api/v1/admin/accounts", nil); c != 401 && c != 403 {
		t.Fatalf("former reseller still works: %d", c)
	}
}

func TestResellerPrivilegesEnforced(t *testing.T) {
	e := newEnv(t)
	admin := mustLoginAdmin(t, e)
	rid := e.reseller("resb")
	c1, other := e.tenant("mine", "mine.test"), e.tenant("other", "other.test")
	e.srv.Store.DB.Exec(`UPDATE users SET owner_id=? WHERE id=?`, rid, c1.ID)
	rs := mustLogin(t, e, e.admin, "resb", "192.0.2.72")
	acc := func(id int64, p string) string { return fmt.Sprintf("/api/v1/admin/accounts/%d%s", id, p) }
	as := func(p string) string { return fmt.Sprintf("/api/v1/admin/as/%d/user/%s", c1.ID, p) }
	type try struct {
		m, url string
		body   any
	}
	for _, x := range []struct {
		privs []string
		yes   []try
		no    []try
	}{
		{[]string{}, nil, []try{{"GET", "/api/v1/admin/accounts", nil}, {"GET", "/api/v1/admin/packages", nil}, {"POST", acc(c1.ID, "/suspend"), map[string]any{}}, {"GET", as("domains"), nil}, {"GET", "/api/v1/admin/services", nil}}},
		{[]string{"list-accts"}, []try{{"GET", "/api/v1/admin/accounts", nil}, {"GET", "/api/v1/admin/domains", nil}}, []try{{"POST", acc(c1.ID, "/suspend"), map[string]any{}}, {"GET", as("domains"), nil}, {"PUT", acc(c1.ID, "/modify"), map[string]any{"email": "a@mine.test"}}}},
		{[]string{"suspend-acct"}, []try{{"POST", acc(c1.ID, "/suspend"), map[string]any{}}, {"POST", acc(c1.ID, "/unsuspend"), nil}}, []try{{"POST", acc(other.ID, "/suspend"), map[string]any{}}, {"POST", acc(c1.ID, "/password"), map[string]any{"password": tPW}}}},
		{[]string{"edit-mx"}, []try{{"GET", as("domains"), nil}, {"GET", as("email/routing"), nil}}, []try{{"POST", as("domains"), map[string]any{}}, {"GET", as("email/accounts"), nil}, {"GET", as("files"), nil}}},
		{[]string{"quota"}, []try{{"PUT", acc(c1.ID, "/modify"), map[string]any{"limits": map[string]any{"disk_mb": 500}}}}, []try{{"PUT", acc(c1.ID, "/modify"), map[string]any{"limits": map[string]any{"bandwidth_mb": 500}}}, {"PUT", acc(c1.ID, "/modify"), map[string]any{"shell": "normal"}}, {"PUT", acc(c1.ID, "/modify"), map[string]any{"email": "a@mine.test"}}}},
		{[]string{"allow-shell"}, []try{{"PUT", acc(c1.ID, "/modify"), map[string]any{"shell": "jailed"}}}, []try{{"PUT", acc(c1.ID, "/modify"), map[string]any{"limits": map[string]any{"disk_mb": 600}}}}},
		{[]string{"passwd"}, []try{{"PUT", acc(c1.ID, "/flags"), map[string]any{"must_change_password": true}}}, []try{{"PUT", acc(c1.ID, "/flags"), map[string]any{"demo": true}}}},
		{[]string{"restart"}, []try{{"GET", "/api/v1/admin/services", nil}, {"POST", "/api/v1/admin/services/nginx/restart", nil}}, []try{{"POST", "/api/v1/admin/services/nginx/stop", nil}, {"GET", "/api/v1/admin/server", nil}, {"PUT", "/api/v1/admin/hostname", map[string]any{}}}},
		{[]string{privAll}, []try{{"GET", "/api/v1/admin/server", nil}, {"GET", acc(other.ID, "/modify"), nil}, {"GET", "/api/v1/admin/tweak-settings", nil}, {"GET", "/api/v1/admin/resellers", nil}}, []try{{"POST", "/api/v1/admin/terminal", map[string]any{"password": ""}}, {"POST", "/api/v1/admin/root-password", map[string]any{"password": tPW}}, {"GET", "/api/v1/admin/root-keys", nil}}},
	} {
		e.privs(t, admin, rid, map[string]any{"privs": x.privs})
		for _, y := range x.yes {
			if c, m := rs.call(y.m, y.url, y.body); c != 200 {
				t.Errorf("%v: %s %s refused: %d %v", x.privs, y.m, y.url, c, m)
			}
		}
		for _, n := range x.no {
			if c, m := rs.call(n.m, n.url, n.body); c != 403 && c != 404 {
				t.Errorf("%v: %s %s allowed: %d %v", x.privs, n.m, n.url, c, m)
			}
		}
	}
	// "all" ends with the privilege
	e.privs(t, admin, rid, map[string]any{"privs": []string{"list-accts"}})
	if c, _ := rs.call("GET", "/api/v1/admin/server", nil); c != 403 {
		t.Fatalf("still an administrator: %d", c)
	}
}

func TestResellerPackagesAndPools(t *testing.T) {
	e := newEnv(t)
	admin := mustLoginAdmin(t, e)
	rid := e.reseller("resc")
	own := e.resellerPkg(rid, "resc_own", 1000)
	db := e.srv.Store.DB
	db.Exec(`UPDATE packages SET disk_mb=1000 WHERE id=?`, own)
	res, err := db.Exec(`INSERT INTO packages(name,disk_mb,bandwidth_mb,max_domains,max_subdomains,max_aliases,max_email,max_db,max_ftp,mail_quota_mb,cpu_percent,memory_mb,max_tasks,created_at) VALUES('server_pkg',500,500,-1,-1,-1,-1,-1,-1,-1,-1,-1,-1,1)`)
	if err != nil {
		t.Fatal(err)
	}
	glob, _ := res.LastInsertId()
	ctx, n := context.Background(), 0
	create := func(pkg int64) string {
		n++
		rs := e.userRow(rid)
		_, _, err := e.srv.CreateAccount(ctx, &rs, CreateAccountReq{Username: fmt.Sprintf("rc%d", n), Domain: fmt.Sprintf("rc%d.test", n), Password: tPW, PackageID: pkg})
		if err == nil {
			return ""
		}
		ae, ok := err.(*apiError)
		if !ok {
			t.Fatal(err)
		}
		return strings.TrimSuffix(ae.Code+" "+ae.Message, " ")
	}
	want := func(got, exp string) {
		t.Helper()
		if got != exp {
			t.Fatalf("got %q, want %q", got, exp)
		}
	}
	want(create(glob), "package_not_owned")
	e.privs(t, admin, rid, map[string]any{"privs": append(standardPrivs(), "viewglobalpackages")})
	want(create(glob), "")
	// a number per package; the others are closed
	e.privs(t, admin, rid, map[string]any{"packages_on": true, "package_counts": map[string]int64{fmt.Sprint(own): 1}})
	want(create(glob), "package_not_allowed")
	want(create(own), "")
	want(create(own), "limit_reached package_accounts")
	e.privs(t, admin, rid, map[string]any{"packages_on": false})
	// 1500 MB are given away; with overselling only what is used counts
	e.privs(t, admin, rid, map[string]any{"disk_mb": 2000})
	want(create(own), "limit_reached reseller_disk")
	e.privs(t, admin, rid, map[string]any{"disk_over": true})
	want(create(own), "")
	db.Exec(`INSERT INTO account_usage(user_id,disk_bytes,updated_at) SELECT id, 2000*1048576, 1 FROM users WHERE username='rc2' ON CONFLICT(user_id) DO UPDATE SET disk_bytes=excluded.disk_bytes`)
	db.Exec(`INSERT INTO account_usage(user_id,disk_bytes,updated_at) SELECT id, 2000*1048576, 1 FROM users WHERE owner_id=? ON CONFLICT(user_id) DO UPDATE SET disk_bytes=excluded.disk_bytes`, rid)
	want(create(own), "limit_reached reseller_disk")
	// reset: only its own packages again
	if c, m := admin.call("POST", "/api/v1/admin/resellers/reset", map[string]any{"ids": []int64{rid}}); c != 200 {
		t.Fatalf("reset: %d %v", c, m)
	}
	want(create(glob), "package_not_owned")
}

func TestResellerNameserversAndIPs(t *testing.T) {
	e := newEnv(t)
	admin := mustLoginAdmin(t, e)
	rid := e.reseller("resd")
	pkg := e.resellerPkg(rid, "resd_own", 1000)
	e.ag.result = map[string]any{rpc.MNetIPs: rpc.NetIPsResult{Interfaces: []rpc.NetIface{{Name: "eth0", Addrs: []rpc.NetAddr{{IP: "192.0.2.10"}, {IP: "192.0.2.11"}, {IP: "192.0.2.12"}}}}}}
	if c, m := admin.call("PUT", fmt.Sprintf("/api/v1/admin/resellers/%d/limits", rid), map[string]any{"main_ip": "198.51.100.1"}); c == 200 {
		t.Fatalf("foreign address: %v", m)
	}
	e.privs(t, admin, rid, map[string]any{"nameservers": []string{"ns1.resd.test", "ns2.resd.test"}, "main_ip": "192.0.2.10", "ips_on": true, "ips": []string{"192.0.2.12"}})
	ctx := context.Background()
	mk := func(name string, own bool) string {
		rs := e.userRow(rid)
		u, _, err := e.srv.CreateAccount(ctx, &rs, CreateAccountReq{Username: name, Domain: name + ".test", Password: tPW, PackageID: pkg, DedicatedIP: &own})
		if err != nil {
			if ae, ok := err.(*apiError); ok {
				return ae.Code
			}
			t.Fatal(err)
		}
		return e.srv.accountIP(ctx, u.ID)
	}
	e.ag.reset()
	for _, x := range []struct {
		name string
		own  bool
		ip   string
	}{{"ipone", false, "192.0.2.10"}, {"iptwo", false, "192.0.2.10"}, {"ipthree", true, "192.0.2.12"}, {"ipfour", true, "no_free_ip"}} {
		if got := mk(x.name, x.own); got != x.ip {
			t.Fatalf("%s: %s, want %s", x.name, got, x.ip)
		}
	}
	found := false
	for _, c := range e.ag.find(rpc.MDNSZoneCreate) {
		s := string(c.Params)
		found = strings.Contains(s, "ns1.resd.test") && strings.Contains(s, "192.0.2.10")
		if !found && strings.Contains(s, "ipone") {
			t.Fatalf("zone without the reseller's name servers or address: %s", s)
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no zone with the reseller's name servers")
	}
	rs := mustLogin(t, e, e.admin, "resd", "192.0.2.73")
	if c, m := rs.call("PUT", "/api/v1/admin/my-nameservers", map[string]any{"nameservers": []string{"a.resd.test", "b.resd.test"}}); c != 200 || m["nameservers"].([]any)[0] != "a.resd.test" {
		t.Fatalf("own name servers: %d %v", c, m)
	}
}

func TestAdminAPITokens(t *testing.T) {
	e := newEnv(t)
	admin := mustLoginAdmin(t, e)
	c1 := e.tenant("tokone", "tokone.test")
	rid := e.reseller("tokres")
	bearer := func(tok, m, path string, body any) int {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(m, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+tok)
		r.RemoteAddr = "192.0.2.80:1000"
		w := httptest.NewRecorder()
		e.admin.ServeHTTP(w, r)
		return w.Code
	}
	mk := func(s *sess, privs ...string) (int, string, float64) {
		c, m := s.call("POST", "/api/v1/account/tokens", map[string]any{"name": "billing", "privs": privs})
		tok, _ := m["token"].(string)
		id, _ := m["id"].(float64)
		return c, tok, id
	}
	acc := fmt.Sprintf("/api/v1/admin/accounts/%d", c1.ID)
	c, tok, id := mk(admin, "list-accts", "suspend-acct", "restart")
	if c != 200 || tok == "" {
		t.Fatalf("create: %d", c)
	}
	for _, x := range []struct {
		m, p string
		code int
	}{
		{"GET", "/api/v1/admin/accounts", 200}, {"POST", acc + "/suspend", 200}, {"POST", acc + "/unsuspend", 200}, {"POST", "/api/v1/admin/services/nginx/restart", 200},
		{"POST", "/api/v1/admin/services/nginx/stop", 403}, {"DELETE", acc, 403}, {"GET", "/api/v1/admin/tweak-settings", 403}, {"GET", "/api/v1/admin/packages", 403},
		{"GET", fmt.Sprintf("/api/v1/admin/as/%d/user/domains", c1.ID), 403}, {"GET", "/api/v1/account/tokens", 403}, {"POST", "/api/v1/admin/root-password", 403},
	} {
		if got := bearer(tok, x.m, x.p, map[string]any{}); got != x.code {
			t.Errorf("%s %s: %d, want %d", x.m, x.p, got, x.code)
		}
	}
	// changed: other privileges, then an address it does not come from
	put := func(body map[string]any) {
		t.Helper()
		if c, m := admin.call("PUT", fmt.Sprintf("/api/v1/account/tokens/%d", int64(id)), body); c != 200 {
			t.Fatalf("change: %d %v", c, m)
		}
	}
	put(map[string]any{"name": "billing2", "privs": []string{"kill-acct"}})
	if a, b := bearer(tok, "POST", acc+"/suspend", map[string]any{}), bearer(tok, "DELETE", acc, nil); a != 403 || b != 200 {
		t.Fatalf("after the change: suspend %d, terminate %d", a, b)
	}
	put(map[string]any{"name": "billing2", "privs": []string{privAll}, "ip_allow": []string{"198.51.100.0/24"}})
	if a := bearer(tok, "GET", "/api/v1/admin/accounts", nil); a != 401 {
		t.Fatalf("foreign address: %d", a)
	}
	put(map[string]any{"name": "billing2", "privs": []string{privAll}})
	if a, b := bearer(tok, "GET", "/api/v1/admin/tweak-settings", nil), bearer(tok, "POST", "/api/v1/admin/root-password", map[string]any{"password": tPW}); a != 200 || b != 403 {
		t.Fatalf("all: settings %d, root password %d", a, b)
	}
	// a reseller gives only what it has, and a token ends with the privilege
	e.privs(t, admin, rid, map[string]any{"privs": []string{"list-accts", "manage-api-tokens"}})
	rs := mustLogin(t, e, e.admin, "tokres", "192.0.2.81")
	if c, _, _ := mk(rs, "kill-acct"); c != 403 {
		t.Fatalf("privilege the reseller lacks: %d", c)
	}
	c, tok, _ = mk(rs, "list-accts")
	if c != 200 || bearer(tok, "GET", "/api/v1/admin/accounts", nil) != 200 {
		t.Fatalf("reseller token: %d", c)
	}
	e.privs(t, admin, rid, map[string]any{"privs": []string{}})
	if a := bearer(tok, "GET", "/api/v1/admin/accounts", nil); a != 403 {
		t.Fatalf("token outlives the privilege: %d", a)
	}
	if c, _, _ := mk(rs, "list-accts"); c != 403 {
		t.Fatalf("token without the privilege for tokens: %d", c)
	}
}
