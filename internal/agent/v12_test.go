// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func swap[T any](t *testing.T, p *T, v T) {
	t.Helper()
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

func recordCmds(t *testing.T, out map[string]string) *[]string {
	var got []string
	swap(t, &v11Cmd, func(_ context.Context, _ []byte, argv ...string) (string, error) {
		l := strings.Join(argv, " ")
		got = append(got, l)
		return out[l], nil
	})
	return &got
}

func TestRootPasswordValidation(t *testing.T) {
	a := &Agent{}
	asked := 0
	swap(t, &checkRootPassword, func(context.Context, string) (bool, error) { asked++; return true, nil })
	for _, pw := range []string{"", "a\x00b", "a\nroot:x", strings.Repeat("x", 513)} {
		if r, _ := a.rootVerify(context.Background(), rpc.RootVerifyParams{Password: pw}); r.OK {
			t.Fatalf("accepted %q", pw)
		}
		if _, err := a.rootPassword(context.Background(), rpc.RootPasswordParams{Password: pw}); err == nil {
			t.Fatalf("set %q", pw)
		}
	}
	if asked != 0 {
		t.Fatal("malformed passwords must not reach the system")
	}
	swap(t, &checkRootPassword, func(context.Context, string) (bool, error) { return false, nil })
	if _, err := a.termRootOpen(context.Background(), rpc.TermRootOpen{Password: "wrong"}); err == nil {
		t.Fatal("root shell without the password")
	}
	now := time.Now()
	k := rootTickets.issue(now)
	if !rootTickets.valid(k, now) || rootTickets.valid(k+"0", now) || rootTickets.valid(k, now.Add(25*time.Hour)) {
		t.Fatal("ticket")
	}
	rootTickets.clear()
	if _, err := a.termRootOpen(context.Background(), rpc.TermRootOpen{Ticket: k}); err == nil {
		t.Fatal("a ticket from before the change of the password")
	}
	for range rootTicketMax + 20 {
		rootTickets.issue(now)
	}
	if n := len(rootTickets.m); n > rootTicketMax {
		t.Fatal(n)
	}
	rootTickets.clear()
}

func TestRootTerminalGate(t *testing.T) {
	a := &Agent{}
	for _, m := range []string{rpc.MTermRead, rpc.MTermWrite, rpc.MTermResize, rpc.MTermClose} {
		if err := a.gate(m, []byte(`{"user":"root","id":"x"}`)); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	if a.gate(rpc.MTermOpen, []byte(`{"user":"root"}`)) == nil {
		t.Fatal("term.open for root without the password")
	}
	if _, err := a.termRead(context.Background(), rpc.TermIO{User: "root", ID: "of-somebody-else"}); err == nil {
		t.Fatal("unknown session")
	}
}

func TestProcKillOwnership(t *testing.T) {
	dir := t.TempDir()
	pw := filepath.Join(dir, "passwd")
	if err := os.WriteFile(pw, []byte("root:x:0:0::/root:/bin/bash\nmysql:x:27:27::/:/sbin/nologin\nalice:x:1001:1001::/home/alice:/bin/bash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	swap(t, &passwdFile, pw)
	swap(t, &procUID, func(pid int) (int, error) { return map[int]int{500: 0, 600: 1001}[pid], nil })
	var killed []int
	swap(t, &killPID, func(pid int, _ syscall.Signal) error { killed = append(killed, pid); return nil })
	a := &Agent{}
	for _, p := range []rpc.ProcKillParams{{PID: 0, User: "root"}, {PID: 1, User: "root"}, {PID: os.Getpid(), User: "root"}, {PID: 500, User: "mysql"}, {PID: 500, User: "alice"}, {PID: 1, User: "alice"}, {PID: 600, User: "nobodyhere"}} {
		if _, err := a.procKill(context.Background(), p); err == nil {
			t.Fatalf("killed %+v", p)
		}
	}
	if _, err := a.procKill(context.Background(), rpc.ProcKillParams{PID: 600, User: "alice"}); err != nil || len(killed) != 1 || killed[0] != 600 {
		t.Fatalf("alice's own process: %v %v", err, killed)
	}
	if _, err := a.procKill(context.Background(), rpc.ProcKillParams{PID: 500, User: "root"}); err != nil || len(killed) != 2 {
		t.Fatalf("a single process of root: %v %v", err, killed)
	}
	if _, err := a.procTrace(context.Background(), rpc.ProcKillParams{PID: 500, User: "alice"}); err == nil {
		t.Fatal("traced a process of another user")
	}
}

func TestParseSystemOutput(t *testing.T) {
	ps := ParsePS("    1 root       0  0.0  0.1 100 /sbin/init splash\n  42 alice  0 12.5  1.0 7 php-fpm: pool alice\nbroken\n")
	if len(ps) != 2 || ps[0].PID != 42 || ps[0].Command != "php-fpm: pool alice" || ps[1].Elapsed != 100 {
		t.Fatalf("%+v", ps)
	}
	fs := ParseDF("Filesystem Type 1-blocks Used Available Capacity Mounted on\n/dev/vda4 xfs 1000 400 600 40% /\ntmpfs tmpfs 10 0 10 0% /run\n",
		"Filesystem Type Inodes IUsed IFree IUse% Mounted on\n/dev/vda4 xfs 50 5 45 10% /\n")
	if len(fs) != 1 || fs[0].Used != 400 || fs[0].InodesUsed != 5 {
		t.Fatalf("%+v", fs)
	}
	ns, se := ParseResolvConf("# x\nsearch a.test b.test\nnameserver 192.0.2.1\nnameserver 2001:db8::1\n")
	if len(ns) != 2 || len(se) != 2 {
		t.Fatal(ns, se)
	}
}

func TestSSHPasswordNeedsRootKey(t *testing.T) {
	dir := t.TempDir()
	swap(t, &rootAuthKeys, filepath.Join(dir, ".ssh", "authorized_keys"))
	swap(t, &sshdPanelConf, filepath.Join(dir, "00-xpanel-access.conf"))
	cmds := recordCmds(t, map[string]string{"sshd -T": "passwordauthentication yes\npermitrootlogin yes\n"})
	a := &Agent{}
	off := rpc.HostTweakSetParams{Key: rpc.TweakSSHPassword}
	if _, err := a.hostTweaksSet(context.Background(), off); err == nil {
		t.Fatal("passwords switched off without a key: lock-out")
	}
	if os.Geteuid() != 0 {
		return // writeAtomic changes the owner to root
	}
	_ = cmds
}

func TestRootKeyRejectsOptions(t *testing.T) {
	swap(t, &rootAuthKeys, filepath.Join(t.TempDir(), "authorized_keys"))
	const k = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl x@e2e.test"
	a := &Agent{}
	for _, bad := range []string{"nonsense", `command="id" ` + k, k + "\n" + k} {
		if _, err := a.rootKeysSet(context.Background(), rpc.RootKeysSetParams{Add: bad}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestPkgNames(t *testing.T) {
	a := &Agent{}
	for _, n := range []string{"-y", "../x", "a b", "http://x/y.rpm", "x.rpm", ""} {
		if _, err := a.pkgInstall(context.Background(), rpc.PkgInstallParams{Names: []string{n}}); err == nil {
			t.Fatalf("accepted %q", n)
		}
	}
}

func TestResolverSetValidation(t *testing.T) {
	a := &Agent{}
	for _, p := range []rpc.ResolverSetParams{{}, {Servers: []string{"x"}}, {Servers: []string{"0.0.0.0"}}, {Servers: []string{"192.0.2.1"}, Search: []string{"a b"}}, {Servers: []string{"192.0.2.1\nx"}}} {
		if _, err := a.resolverSet(context.Background(), p); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
}

func TestServerZoneGate(t *testing.T) {
	e := newTestEnv(t)
	owner := []byte(`{"owner":"root","zone":"infra.e2e.test"}`)
	if err := e.a.gate(rpc.MDNSZoneGet, owner); err != nil {
		t.Errorf("zone of the server: %v", err)
	}
	if err := e.a.gate(rpc.MMailDomainOn, []byte(`{"user":"root","domain":"infra.e2e.test"}`)); err == nil {
		t.Error("root must stay out of every other function")
	}
	if err := e.a.claim(kindZone, "stray.e2e.test", "alice", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.dnsZonePurge(context.Background(), rpc.ZoneRef{Zone: "stray.e2e.test"}); err == nil {
		t.Error("purged a zone that has an owner")
	}
}
