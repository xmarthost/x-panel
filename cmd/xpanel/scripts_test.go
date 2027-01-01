package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/xmarthost/x-panel/internal/compat"
)

// Every file made for a command has code, and no code is without a file.
func TestEveryScriptHasCode(t *testing.T) {
	for _, n := range slices.Concat(compat.Scripts, compat.BinScripts) {
		if _, ok := scripts[n]; !ok {
			t.Error("no code for", n)
		}
	}
	for n, s := range scripts {
		if !compat.Known(n) {
			t.Error("no file for", n)
		}
		if s.run == nil {
			t.Error("no function for", n)
		}
	}
}

func TestParseScript(t *testing.T) {
	o := parseScript([]string{"a", "--user=x", "--quota", "5", "--force", "b", "--user", "y", "--", "-z"}, "user quota")
	if !slices.Equal(o.words, []string{"a", "b", "-z"}) || !slices.Equal(o.opt["user"], []string{"x", "y"}) || o.get("quota") != "5" || !o.has("force") || o.has("bg") {
		t.Fatalf("%+v", o)
	}
}

func TestReadCDB(t *testing.T) {
	rec := []byte{1, 0, 0, 0, 3, 0, 0, 0, 'k', 'a', 'b', 'c'}
	b := make([]byte, 2048)
	for i := range 256 {
		binary.LittleEndian.PutUint32(b[i*8:], uint32(2048+len(rec)))
	}
	f := filepath.Join(t.TempDir(), "x.cdb")
	_ = os.WriteFile(f, append(b, rec...), 0o600)
	l, err := readCDB(f)
	if err != nil || len(l) != 1 || l[0] != [2]string{"k", "abc"} {
		t.Fatal(l, err)
	}
	_ = os.WriteFile(f, append(b, rec[:9]...), 0o600)
	if _, err := readCDB(f); err == nil {
		t.Fatal("a cut file was read")
	}
}

func TestSpanAndIndex(t *testing.T) {
	if d, err := parseSpan("4d"); err != nil || d != 96*time.Hour {
		t.Fatal(d, err)
	}
	for _, s := range []string{"", "x", "-1", "0h"} {
		if _, err := parseSpan(s); err == nil {
			t.Error(s)
		}
	}
	if !reIndex.MatchString("dovecot.index.cache") || reIndex.MatchString("dovecot-uidlist") || reIndex.MatchString("dovecot.sieve") || !reMdbox.MatchString("mail/a/b/mdbox/storage/dovecot.map.index") {
		t.Fatal("index files")
	}
	if !hasDeletedCode("7f-8f r-xp 00000000 fd:01 5 /usr/lib64/libssl.so.3 (deleted)") || hasDeletedCode("7f-8f rw-s 00000000 fd:01 5 /dev/zero (deleted)") {
		t.Fatal("outdated programs")
	}
}
