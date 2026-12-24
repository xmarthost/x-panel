// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestKindOf(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("programs of root are not read")
	}
	proc, bin := t.TempDir(), t.TempDir()
	mk := func(pid, comm, exe, body string) string {
		d := filepath.Join(proc, pid)
		p := filepath.Join(bin, pid+exe)
		for _, err := range []error{os.MkdirAll(d, 0o755), os.WriteFile(p, []byte(body), 0o755), os.WriteFile(filepath.Join(d, "comm"), []byte(comm+"\n"), 0o644),
			os.WriteFile(filepath.Join(d, "cmdline"), []byte("/home/x/"+exe+"\x00-c\x00conf"), 0o644), os.Symlink(p, filepath.Join(d, "exe"))} {
			if err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	asMe := func(argv ...string) (string, error) {
		out, err := exec.Command(argv[0], argv[1:]...).Output()
		return string(out), err
	}
	all := []string{}
	for k := range unwanted {
		all = append(all, k)
	}
	slices.Sort(all)
	for _, x := range []struct{ pid, comm, exe, body, want string }{
		{"10", "psybnc", "psybnc", "x", "psyBNC"}, {"11", "pine", "pine", "\x7fELF psyBNC2.3", "psyBNC"}, {"12", "php-fpm", "php-fpm", "\x7fELF", ""}, {"13", "services", "services", "\x7fELF own program", ""},
	} {
		if got := kindOf(mk(x.pid, x.comm, x.exe, x.body), all, map[string]string{}, asMe); got != x.want {
			t.Errorf("%s: %q, want %q", x.exe, got, x.want)
		}
	}
	if got := kindOf(filepath.Join(proc, "11"), []string{"ircd"}, map[string]string{}, asMe); got != "" {
		t.Error("a program that was not chosen:", got)
	}
}

func TestMailPermsFix(t *testing.T) {
	home := t.TempDir()
	box := filepath.Join(home, "mail", "a.test", "info")
	if err := os.MkdirAll(filepath.Join(box, "cur"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(home, "public.txt")
	msg := filepath.Join(box, "cur", "1:2,S")
	hard := filepath.Join(box, "cur", "2:2,S")
	for p, m := range map[string]os.FileMode{msg: 0o666, outside: 0o644} {
		if err := os.WriteFile(p, []byte("x"), m); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(p, m)
	}
	_ = os.Chmod(filepath.Join(box, "cur"), 0o500)
	_ = os.Chmod(filepath.Join(box, "cur"), 0o777)
	if err := os.Link(outside, hard); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(box, "link")); err != nil {
		t.Fatal(err)
	}
	e := passwdEntry{name: "x", uid: os.Getuid(), gid: os.Getgid(), home: home}
	if _, n, err := mailPermsFix(context.Background(), e); err != nil || n == 0 {
		t.Fatal(n, err)
	}
	mode := func(p string) os.FileMode {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode().Perm()
	}
	if mode(msg) != 0o640 || mode(filepath.Join(box, "cur")) != 0o750 || mode(outside) != 0o644 {
		t.Fatalf("%o %o %o", mode(msg), mode(filepath.Join(box, "cur")), mode(outside))
	}
	if _, n, _ := mailPermsFix(context.Background(), e); n != 0 {
		t.Fatal("not settled:", n)
	}
}
