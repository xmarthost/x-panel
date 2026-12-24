// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestBackupSlot(t *testing.T) {
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 30, 0, 0, time.UTC) } // the 24th is a Thursday
	p := BackupPolicy{Hour: 2, Daily: true, DailyDays: []int{4}}
	for _, x := range []struct {
		p    BackupPolicy
		now  time.Time
		want int // day of the month, 0 = none
	}{
		{p, day(24, 3), 24}, {p, day(24, 1), 0}, {p, day(25, 1), 24}, {p, day(25, 3), 24}, {p, day(26, 3), 0},
		{BackupPolicy{Hour: 2, Weekly: true, WeeklyDay: 0}, day(27, 9), 27},
		{BackupPolicy{Hour: 2, Monthly: true, MonthlyDays: []int{1, 15}}, day(15, 9), 15},
		{BackupPolicy{Hour: 2, Monthly: true, MonthlyDays: []int{1}}, day(15, 9), 0},
	} {
		got := 0
		if s := x.p.slot(x.now); !s.IsZero() {
			got = s.Day()
		}
		if got != x.want {
			t.Errorf("%+v at %s: %d, want %d", x.p, x.now, got, x.want)
		}
	}
}

func TestBackupUsersAndTargets(t *testing.T) {
	e := newEnv(t)
	withSecrets(t, e)
	bob, amy := e.tenant("bob", "bob.test"), e.tenant("amy", "amy.test")
	a := mustLoginAdmin(t, e)
	if c, m := a.call("PUT", "/api/v1/admin/backups/users", map[string]any{"accounts": []int64{bob.ID}, "enabled": false}); c != 200 || m["accounts"].([]any)[1].(map[string]any)["off"] != 1.0 {
		t.Fatal(c, m)
	}
	key := map[string]any{"name": "Off site", "kind": "s3", "endpoint": "https://s3.e2e.test", "bucket": "copies", "enabled": true}
	if c, m := a.call("POST", "/api/v1/admin/backups/targets", key); c != 400 || m["field"] != "access_key" {
		t.Fatal("saved without keys:", c, m)
	}
	key["access_key"], key["secret_key"] = "AKIDTEST", "very-secret-key"
	c, m := a.call("POST", "/api/v1/admin/backups/targets", key)
	if c != 200 || strings.Contains(mustJSON(m), "very-secret") {
		t.Fatal(c, m)
	}
	key["access_key"], key["secret_key"], key["name"] = "", "", "Copies"
	if c, m := a.call("PUT", "/api/v1/admin/backups/targets/1", key); c != 200 {
		t.Fatal(c, m)
	}
	if c, _ := a.call("POST", "/api/v1/admin/backups/targets", map[string]any{"name": "x", "kind": "sftp", "host": "-oProxyCommand=x", "path": "/b"}); c != 400 {
		t.Error("an option as host name:", c)
	}
	e.srv.Store.Set("backup_auto", "1")
	e.ag.reset()
	e.srv.backupScheduleTick(context.Background())
	if l := e.ag.find(rpc.MBackupRun); len(l) != 1 || !strings.Contains(string(l[0].Params), `"amy"`) {
		t.Fatal("backed up:", l)
	}
	l := e.ag.find(rpc.MBackupCopy)
	if len(l) != 1 {
		t.Fatal("no copy")
	}
	var cp rpc.BackupCopy
	_ = json.Unmarshal(l[0].Params, &cp)
	if cp.Target.SecretKey != "very-secret-key" || cp.Target.Bucket != "copies" || cp.Policy.Daily != 7 {
		t.Error(cp.User, cp.Policy, cp.Target.Bucket)
	}
	if c, m := a.call("DELETE", "/api/v1/admin/backups/targets/1", nil); c != 200 || len(m["targets"].([]any)) != 0 {
		t.Error(c, m)
	}
	_ = amy
}

func TestRestoreQueue(t *testing.T) {
	e := newEnv(t)
	bob := e.tenant("bob", "bob.test")
	a := mustLoginAdmin(t, e)
	id := func(c string) string { return strings.Repeat(c, 64) }
	snap := func(c, at string, tags ...string) rpc.BackupSnapshot {
		return rpc.BackupSnapshot{ID: id(c), Time: at, Tags: tags}
	}
	e.ag.mu.Lock()
	if e.ag.result == nil {
		e.ag.result = map[string]any{}
	}
	e.ag.result[rpc.MBackupList] = rpc.BackupList{Snapshots: []rpc.BackupSnapshot{ // newest first
		snap("d", "2026-12-24T02:00:09Z", "db", "bob_shop"), snap("c", "2026-12-24T02:00:00.123Z", "files"),
		snap("b", "2026-12-23T02:00:09Z", "db", "bob_old"), snap("a", "2026-12-23T02:00:00Z", "files"),
	}}
	e.ag.mu.Unlock()
	_, m := a.call("GET", "/api/v1/admin/restore/points?account="+itoa64(bob.ID), nil)
	p, _ := m["points"].([]any)
	if len(p) != 2 || mustJSON(p[0].(map[string]any)["dumps"]) != `[{"db":"bob_shop","snapshot":"`+id("d")+`"}]` {
		t.Fatal(m)
	}
	add := map[string]any{"account_id": bob.ID, "snapshot": id("d"), "home": true, "databases": true}
	if c, _ := a.call("POST", "/api/v1/admin/restore/queue", add); c != 404 {
		t.Error("a dump is not a backup of the account:", c)
	}
	add["snapshot"] = id("c")
	if c, m := a.call("POST", "/api/v1/admin/restore/queue", add); c != 200 || len(m["queue"].([]any)) != 1 {
		t.Fatal(c, m)
	}
	if c, m := a.call("POST", "/api/v1/admin/restore/queue", add); c != 409 || m["error"] != "restore_queued" {
		t.Error(c, m)
	}
	e.ag.reset()
	e.srv.runRestoreQueue(context.Background())
	got := []string{}
	for _, x := range e.ag.find(rpc.MBackupRestore) {
		var p rpc.BackupRestore
		_ = json.Unmarshal(x.Params, &p)
		if !p.InPlace || p.User != "bob" {
			t.Errorf("%+v", p)
		}
		got = append(got, p.Snapshot[:1]+" "+p.Path+strings.Join(p.Skip, ","))
	}
	if strings.Join(got, "|") != "c mail|d db:bob_shop" { // the home without the mail, then the database
		t.Error(got)
	}
	_, m = a.call("GET", "/api/v1/admin/restore/queue", nil)
	if q := m["queue"].([]any)[0].(map[string]any); q["status"] != "done" || m["running"] != false {
		t.Error(m)
	}
	if _, m := a.call("DELETE", "/api/v1/admin/restore/queue?what=done", nil); len(m["queue"].([]any)) != 0 {
		t.Error(m)
	}
	if c, m := a.call("POST", "/api/v1/admin/restore/start", nil); c != 409 || m["error"] != "restore_empty" {
		t.Error(c, m)
	}
}
