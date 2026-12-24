// SPDX-License-Identifier: Apache-2.0

package api

import (
	"slices"
	"testing"
	"time"
)

func TestCronTimes(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	if c, b := a.call("PUT", "/api/v1/admin/cron-times", CronTime{Job: "backup", Time: []string{"30", "4", "*", "*", "*"}}); c != 200 {
		t.Fatalf("%d %v", c, b)
	}
	if c, _ := a.call("PUT", "/api/v1/admin/cron-times", CronTime{Job: "backup", Time: []string{"61", "4", "*", "*", "*"}}); c != 400 {
		t.Fatalf("minute 61: %d", c)
	}
	p := e.srv.backupPolicy()
	now := time.Date(2026, 12, 24, 4, 29, 0, 0, time.UTC)
	if got := p.slot(now.Add(2 * time.Minute)); got.Hour() != 4 || got.Minute() != 30 || got.Day() != 24 || p.Hour != 4 {
		t.Fatalf("%v %d", got, p.Hour)
	}
	if got := p.slot(now); got.Day() != 23 {
		t.Fatalf("before the time: %v", got)
	}
	p.Hour = 5 // the backup page sets another hour
	if c, b := a.call("PUT", "/api/v1/admin/backups/policy", p); c != 200 {
		t.Fatalf("%d %v", c, b)
	}
	if got := e.srv.backupPolicy().cron(); got != "0 5 * * *" {
		t.Fatal(got)
	}
}

func TestStatsConfig(t *testing.T) {
	e := newEnv(t)
	u := e.tenant("stat", "stat.e2e.test")
	a := mustLoginAdmin(t, e)
	c := mustLogin(t, e, e.user, "stat", "198.51.100.62")
	set := func(cfg StatsConfig) {
		t.Helper()
		if code, b := a.call("PUT", "/api/v1/admin/stats-config", cfg); code != 200 {
			t.Fatalf("%d %v", code, b)
		}
	}
	both, none := map[string]bool{"awstats": true, "webalizer": true}, map[string]bool{}
	cfg := StatsConfig{Available: both, Default: none, AllUsers: false, Users: []int64{}, Hours: 24, Bandwidth: 15, Quiet: []int{3, 3, 1}}
	set(cfg)
	off := func() []string { l, _ := e.srv.statsOff(t.Context(), "stat.e2e.test"); return l }
	if len(off()) != 2 {
		t.Fatalf("off by default: %v", off())
	}
	sw := StatsSwitch{Domain: "stat.e2e.test", Program: "awstats", On: true}
	if code, b := c.call("PUT", "/api/v1/user/stats/programs", sw); code != 403 || b["error"] != "stats_fixed" {
		t.Fatalf("%d %v", code, b)
	}
	cfg.Users = []int64{u.ID}
	set(cfg)
	if code, b := c.call("PUT", "/api/v1/user/stats/programs", sw); code != 200 || !slices.Equal(off(), []string{"webalizer"}) {
		t.Fatalf("%d %v %v", code, b, off())
	}
	if !e.srv.statsQuiet(time.Date(2026, 1, 1, 3, 5, 0, 0, time.UTC)) || e.srv.statsQuiet(time.Date(2026, 1, 1, 4, 5, 0, 0, time.UTC)) {
		t.Fatal("quiet hours")
	}
}

func TestNews(t *testing.T) {
	e := newEnv(t)
	e.tenant("reader", "reader.e2e.test")
	a := mustLoginAdmin(t, e)
	c := mustLogin(t, e, e.user, "reader", "198.51.100.63")
	all, own, whm := "for all", "own accounts", "resellers only"
	if code, b := a.call("PUT", "/api/v1/admin/news", NewsReq{All: &all, Accounts: &own, WHM: &whm}); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	_, b := c.call("GET", "/api/v1/auth/me", nil)
	if n, _ := b["news"].([]any); len(n) != 2 || n[0] != all || n[1] != own {
		t.Fatalf("%v", b["news"])
	}
}
