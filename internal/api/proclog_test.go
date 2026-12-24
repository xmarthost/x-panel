// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"strconv"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestTopThree(t *testing.T) {
	l := topThree([]procTop{{1, "a"}, {9, "b"}, {5, "b"}, {4, "c"}, {3, "d"}})
	if len(l) != 3 || l[0] != (procTop{9, "b"}) || l[2] != (procTop{3, "d"}) {
		t.Fatalf("%+v", l)
	}
}

func TestProcessLogAndTasks(t *testing.T) {
	e := newEnv(t)
	for range 2 {
		if err := e.srv.procLogSample(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	a := mustLoginAdmin(t, e)
	c, m := a.call("GET", "/api/v1/admin/process-log", nil)
	if c != 200 || len(m["days"].([]any)) != 1 {
		t.Fatalf("%d %v", c, m)
	}
	if n := e.srv.count(`SELECT samples FROM process_days`); n != 2 {
		t.Fatal(n)
	}
	if c, _ := a.call("GET", "/api/v1/admin/process-log?day=yesterday", nil); c != 400 {
		t.Fatal(c)
	}
	if c, m := a.call("GET", "/api/v1/admin/tasks", nil); c != 200 || m["open"] == nil {
		t.Fatalf("%d %v", c, m)
	}
}

func TestTerminateKeepsDNS(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(context.Background(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	dnsxOn(e.ag)
	x := e.tenant("alice", "alice.test")
	a := mustLoginAdmin(t, e)
	c, m := a.call("DELETE", "/api/v1/admin/accounts/"+strconv.FormatInt(x.ID, 10)+"?keep_dns=1", nil)
	if c != 200 {
		t.Fatalf("%d %v", c, m)
	}
	if e.srv.count(`SELECT COUNT(*) FROM users WHERE username='alice'`) != 0 {
		t.Fatal("account still there")
	}
	if e.srv.count(`SELECT COUNT(*) FROM domains d JOIN users u ON u.id=d.user_id WHERE d.name='alice.test' AND u.username='root'`) != 1 {
		t.Fatalf("zone not kept: %v", m)
	}
	if e.srv.count(`SELECT COUNT(*) FROM settings WHERE key LIKE 'keep_dns_%'`) != 0 {
		t.Fatal("records left behind")
	}
	if l := e.ag.find(rpc.MDNSZoneCreate); len(l) != 2 {
		t.Fatalf("%d zone calls", len(l))
	}
}
