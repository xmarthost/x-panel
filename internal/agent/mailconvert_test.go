package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFormatExtra(t *testing.T) {
	q := "userdb_quota_rule=*:storage=50M"
	on := setFormatExtra(q, true)
	if on != q+" "+mdboxKV || setFormatExtra(on, true) != on || setFormatExtra(on, false) != q {
		t.Fatal(on, "|", setFormatExtra(on, false))
	}
	if got := setQuotaExtra(on, 70, false); got != mdboxKV+" userdb_quota_rule=*:storage=70M" {
		t.Fatal("a new quota lost the format: " + got)
	}
}

func TestAdoptMdbox(t *testing.T) {
	dir := t.TempDir()
	e := passwdEntry{name: "bob", uid: os.Getuid(), gid: os.Getgid(), home: dir}
	box := filepath.Join(dir, "mail/a.test/info")
	for _, d := range []string{"storage", "mailboxes/INBOX"} {
		if err := os.MkdirAll(filepath.Join(box, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root, err := openHome(e)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_ = os.WriteFile(box+"/"+cpFormatFile, []byte("maildir"), 0o600)
	if err := adoptMdbox(root, "mail/a.test/info", e); err != nil || isMdbox(root, "mail/a.test/info") {
		t.Fatal("files of an earlier format were taken", err)
	}
	_ = os.WriteFile(box+"/"+cpFormatFile, []byte("mdbox\n"), 0o600)
	if err := adoptMdbox(root, "mail/a.test/info", e); err != nil || !isMdbox(root, "mail/a.test/info") || !isDirIn(root, "mail/a.test/info/mdbox/mailboxes/INBOX") {
		t.Fatal("the mdbox was not taken", err)
	}
}

func TestMaildirSizesAndParts(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"b/cur", "b/new", "b/.Sent/cur", "b/sieve", "b/mdbox/storage", "b/" + DovecotHomeDir} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"b/cur/1.h,S=60,W=62:2,S", "b/.Sent/cur/2.h,S=5:2,", "b/new/3.h", "b/dovecot-uidlist", "b/dovecot.sieve", "b/subscriptions"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("hallo"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := fixMaildirSizes(context.Background(), root, "b"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"b/cur/1.h,S=5:2,S", "b/.Sent/cur/2.h,S=5:2,", "b/new/3.h"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	l, err := maildirParts(root, "b")
	if err != nil || len(l) != 5 { // .Sent cur new dovecot-uidlist subscriptions
		t.Fatal(l, err)
	}
}
