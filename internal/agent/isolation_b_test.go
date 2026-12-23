// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// fakeSSHD installs an sshd that fails when the jail file contains marker.
func fakeSSHD(t *testing.T, conf string, fail bool) {
	dir := t.TempDir()
	code := "0"
	if fail {
		code = "1"
	}
	script := "#!/bin/sh\n[ \"$1\" = -t ] || exit 2\ngrep -q 'Match User' " + conf + " || exit 3\nexit " + code + "\n"
	bin := filepath.Join(dir, "sshd")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := sshdBin
	sshdBin = bin
	t.Cleanup(func() { sshdBin = old })
}

// stubLoginShell records usermod --shell calls instead of running them.
func stubLoginShell(t *testing.T) *[]string {
	var calls []string
	old := setLoginShell
	setLoginShell = func(_ context.Context, user, shell string) error {
		calls = append(calls, user+"="+shell)
		return nil
	}
	t.Cleanup(func() { setLoginShell = old })
	return &calls
}

func TestIsolationSSHApplyValidateRollback(t *testing.T) {
	e, _, _ := isoEnv(t)
	stubLoginShell(t)
	conf := filepath.Join(t.TempDir(), "60-xpanel-jail.conf")
	old, oldBW, oldCS := sshJailConf, bwrapBin, cageShellBin
	sshJailConf, bwrapBin, cageShellBin = conf, "/bin/sh", filepath.Join(t.TempDir(), "xpanel-cage-shell")
	t.Cleanup(func() { sshJailConf, bwrapBin, cageShellBin = old, oldBW, oldCS })

	fakeSSHD(t, conf, false)
	out, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "cage"})
	if err != nil || out.(rpc.IsolationSSHResult).Status != "applied" {
		t.Fatal(out, err)
	}
	good, _ := os.ReadFile(conf)
	if !strings.Contains(string(good), "Match User tenant") || !strings.Contains(string(good), "AllowTcpForwarding no") {
		t.Fatal(string(good))
	}
	fakeSSHD(t, conf, true) // sshd -t rejects: previous file must come back
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "sftp"}); err == nil {
		t.Fatal("rejected config accepted")
	}
	now, _ := os.ReadFile(conf)
	if string(now) != string(good) {
		t.Fatalf("not rolled back:\n%s", now)
	}
	os.Remove(conf) // no previous file: a rejected one must be removed
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "cage"}); err == nil {
		t.Fatal("accepted")
	}
	if _, err := os.Stat(conf); !os.IsNotExist(err) {
		t.Fatal("rejected file left in place")
	}
	for _, p := range []rpc.IsolationSSHApply{{Users: []string{"root"}, Mode: "cage"}, {Users: []string{"opsuser"}, Mode: "cage"},
		{Users: []string{"tenant"}, Mode: "shell"}, {Users: []string{"tenant\nMatch all"}, Mode: "cage"}} {
		if _, err := callIso(t, e, rpc.MIsolationSSHApply, p); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
}

func TestIsolationHidepidStatus(t *testing.T) {
	e, _, _ := isoEnv(t)
	dir := t.TempDir()
	mi, fs := filepath.Join(dir, "mountinfo"), filepath.Join(dir, "fstab")
	oldM, oldF := hidepidMountinfo, hidepidFstabPath
	hidepidMountinfo, hidepidFstabPath = mi, fs
	t.Cleanup(func() { hidepidMountinfo, hidepidFstabPath = oldM, oldF })
	gr, _ := os.ReadFile(groupFile)
	os.WriteFile(groupFile, append(gr, []byte("xpanel-proc:x:4100:xpanel\n")...), 0o644)

	check := func(mount, fstab, want string) {
		t.Helper()
		os.WriteFile(mi, []byte("23 22 0:5 / /proc rw,nosuid - proc proc "+mount+"\n"), 0o644)
		os.WriteFile(fs, []byte(fstab), 0o644)
		out, err := callIso(t, e, rpc.MIsolationHidepidStatus, struct{}{})
		if err != nil {
			t.Fatal(err)
		}
		if r := out.(rpc.HidepidStatus); r.Status != want {
			t.Fatalf("want %s got %+v", want, r)
		}
	}
	line := "proc /proc proc defaults,nosuid,nodev,noexec,hidepid=2,gid=4100 0 0\n"
	check("rw,hidepid=invisible,gid=4100", line, "active")
	check("rw", line, "configured_reboot_pending")
	check("rw", "proc /proc proc defaults 0 0\n", "not_configured")
	check("rw,hidepid=invisible,gid=1", "", "not_configured")
}

// Granting shell access must give the account a real login shell (the
// terminal and ssh refuse nologin); taking it away in sftp mode restores
// nologin. Cage mode keeps a real shell for jailed accounts because sshd runs
// the ForceCommand through it.
func TestIsolationSSHApplyLoginShells(t *testing.T) {
	e, _, _ := isoEnv(t)
	calls := stubLoginShell(t)
	conf := filepath.Join(t.TempDir(), "60-xpanel-jail.conf")
	old := sshJailConf
	sshJailConf = conf
	t.Cleanup(func() { sshJailConf = old })
	okSSHD := filepath.Join(t.TempDir(), "sshd")
	if err := os.WriteFile(okSSHD, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldBin := sshdBin
	sshdBin = okSSHD
	oldBW, oldCS := bwrapBin, cageShellBin
	bwrapBin, cageShellBin = okSSHD, filepath.Join(t.TempDir(), "xpanel-cage-shell")
	t.Cleanup(func() { sshdBin = oldBin; bwrapBin, cageShellBin = oldBW, oldCS })
	// tenant has /usr/sbin/nologin in the fake passwd
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{}, Mode: "sftp", Shell: []string{"tenant"}}); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0] != "tenant=/bin/bash" {
		t.Fatalf("grant: %v", *calls)
	}
	*calls = nil
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "sftp"}); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 { // already nologin: nothing to change
		t.Fatalf("sftp jail: %v", *calls)
	}
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "cage"}); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0] != "tenant=/bin/bash" {
		t.Fatalf("cage jail: %v", *calls)
	}
	// a jailed shell: login shell, ForceCommand and the program itself; no longer in the SFTP-only group
	*calls = nil
	sftp, oldSFTP := []string{}, setSFTPOnly
	setSFTPOnly = func(_ context.Context, user string, on bool) error {
		sftp = append(sftp, fmt.Sprint(user, on))
		return nil
	}
	t.Cleanup(func() { setSFTPOnly = oldSFTP })
	jail := rpc.IsolationSSHApply{Users: []string{}, Mode: "sftp", Cage: []string{"tenant"}}
	bwrapBin = filepath.Join(t.TempDir(), "missing")
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, jail); err == nil {
		t.Fatal("jailed shell without bubblewrap accepted")
	}
	bwrapBin = okSSHD
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, jail); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(conf)
	if len(*calls) != 1 || (*calls)[0] != "tenant=/bin/bash" || !strings.Contains(string(b), "ForceCommand ") {
		t.Fatalf("jailed shell: %v %s", *calls, b)
	}
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "sftp"}); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sftp) != "[tenantfalse tenanttrue]" {
		t.Fatalf("SFTP-only group: %v", sftp)
	}
	if fi, err := os.Stat(cageShellBin); err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("cage shell: %v %v", fi, err)
	}
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{"tenant"}, Mode: "sftp", Shell: []string{"tenant"}}); err == nil {
		t.Fatal("jailed and shell at once accepted")
	}
	if _, err := callIso(t, e, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: []string{}, Mode: "sftp", Shell: []string{"root"}}); err == nil {
		t.Fatal("root accepted")
	}
}
