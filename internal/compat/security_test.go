// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoginLog(t *testing.T) {
	at(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = os.MkdirAll(filepath.Dir(p(LoginFile)), 0o755)
	if err := LoginFailed(now, "cpaneld", "192.0.2.9", "x", "y"); err != nil || have(LoginFile) {
		t.Error("written while switched off", err)
	}
	if err := On(); err != nil {
		t.Fatal(err)
	}
	if l, _ := os.Readlink(p(LoginLog)); l != LoginFile {
		t.Errorf("login_log -> %q", l)
	}
	if err := LoginFailed(now, "whostmgrd", "192.0.2.9", "root\"\nx 1", "user password incorrect"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p(LoginFile))
	if want := "[2026-01-02 03:04:05 +0000] info [whostmgrd] 192.0.2.9 - rootx1 \"POST /login/?login_only=1 HTTP/1.1\" FAILED LOGIN whostmgrd: user password incorrect\n"; string(b) != want {
		t.Errorf("%s", b)
	}
	if err := Off(); err != nil || have(LoginLog) {
		t.Error("left behind", err)
	}
}

func TestSiteLogs(t *testing.T) {
	at(t)
	_ = os.MkdirAll(p(domlogs), 0o755)
	_ = os.WriteFile(p(domlogs+"/other"), nil, 0o644)
	a := Account{User: "alice", Domain: "alice.e2e.test", Domains: []Domain{{Name: "alice.e2e.test", Kind: "main", DocRoot: "/home/alice/public_html"}, {Name: "old.e2e.test", Kind: "alias", DocRoot: "/home/alice/public_html"}}}
	if err := Write([]Account{a}); err != nil {
		t.Fatal(err)
	}
	if l, _ := os.Readlink(p(domlogs + "/alice.e2e.test")); l != siteLogs+"/alice.e2e.test.access.log" || have(domlogs+"/old.e2e.test") {
		t.Errorf("link %q", l)
	}
	if err := Write(nil); err != nil || have(domlogs+"/alice.e2e.test") || !have(domlogs+"/other") {
		t.Error("not cleaned, or too much", err)
	}
}

func TestAppCopies(t *testing.T) {
	at(t)
	if err := On(); err != nil {
		t.Fatal(err)
	}
	conf := "name=guard\nservice=whostmgr\nurl=/cgi/guard/\nuser=root\nacls=all\ndisplayname=Guard\nentryurl=guard/index.cgi\n"
	f, c := p(Apps+"/guard.conf"), appCopies+"/guard.conf"
	_ = os.WriteFile(f, []byte(conf), 0o600)
	if err := WriteServer(Server{BruteForce: true}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p(c)); string(b) != conf || !have(hulkOn) {
		t.Errorf("no copy: %s", b)
	}
	if l := Registered("whostmgr"); len(l) != 1 || l[0].Name != "guard" {
		t.Errorf("%+v", l)
	}
	b := &strings.Builder{}
	if code, _ := Tool("unregister_appconfig", []string{"guard"}, b); code != 0 || have(c) || len(Registered("whostmgr")) != 0 {
		t.Error("still registered", b)
	}
	if err := WriteServer(Server{}); err != nil || have(hulkOn) {
		t.Error("shown as switched on", err)
	}
}

func TestAsksFrame(t *testing.T) {
	at(t)
	_ = os.MkdirAll(p(Theme+"/a"), 0o755)
	_ = os.WriteFile(p(Theme+"/a/index.live.php"), []byte("<?php $c = new CPANEL(); print $c->header('A');"), 0o644)
	_ = os.WriteFile(p(Theme+"/a/own.live.php"), []byte("<html>"), 0o644)
	if !asksFrame(ThemePath+"/a/index.live.php?x=1") || asksFrame(ThemePath+"/a/own.live.php") || asksFrame(ThemePath+"/a/none.live.php") {
		t.Error("asksFrame")
	}
}
