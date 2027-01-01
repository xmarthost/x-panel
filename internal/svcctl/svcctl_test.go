// SPDX-License-Identifier: Apache-2.0

package svcctl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLine(t *testing.T) {
	old := proc
	proc = t.TempDir()
	t.Cleanup(func() { proc = old })
	dir := filepath.Join(proc, "42")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "cmdline"), []byte("/usr/sbin/sshd\x00-D\x00"), 0o644)
	os.WriteFile(filepath.Join(dir, "status"), []byte("Name:\tsshd\nUid:\t0\t0\t0\t0\n"), 0o644)
	if got := line("sshd", "active", "running", 42); got != "sshd (/usr/sbin/sshd -D) is running as root with PID 42 (systemd+/proc check method)." {
		t.Fatal(got)
	}
	if got := line("sshd", "failed", "failed", 0); got != "sshd is not running (failed, failed)." {
		t.Fatal(got)
	}
	if got := line("postgresql", "active", "exited", 0); !strings.Contains(got, "is running") {
		t.Fatal(got)
	}
	if got := split("-- No entries --\na \n\nb"); len(got) != 2 || got[0] != "a" {
		t.Fatal(got)
	}
}
