// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeHome(t *testing.T) {
	e := newTestEnv(t)
	ent, err := e.a.home("tenant")
	if err != nil {
		t.Fatal(err)
	}
	box := filepath.Join(e.home, "mail", "a.test", "info")
	for _, d := range []string{filepath.Join(box, "cur"), filepath.Join(box, ".Sent", "cur"), filepath.Join(e.home, "mail", "a.test", "nobox")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(box, "subscriptions"), []byte("Mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := e.a.upgradeHome(ent); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{".ssh", ".trash", "ssl/keys", "public_ftp/incoming", "mail/a.test/info/.Drafts/new", "mail/a.test/info/.Archive/maildirfolder"} {
		if _, err := os.Lstat(filepath.Join(e.home, d)); err != nil {
			t.Error(err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(box, "subscriptions")); string(b) != "Mine\n" {
		t.Errorf("own subscriptions were changed: %q", b)
	}
	if _, err := os.Lstat(filepath.Join(e.home, "mail", "a.test", "nobox", ".Sent")); err == nil {
		t.Error("a folder that is no mailbox was changed")
	}

	// a link to somewhere else is never followed
	out := filepath.Join(e.outside, "ssl")
	_ = os.RemoveAll(filepath.Join(e.home, "ssl"))
	if err := os.Symlink(e.outside, filepath.Join(e.home, "ssl")); err != nil {
		t.Fatal(err)
	}
	if err := e.a.upgradeHome(ent); err == nil {
		t.Error("a link was accepted")
	}
	if _, err := os.Lstat(out + "/certs"); err == nil {
		t.Error("made a folder outside")
	}
}
