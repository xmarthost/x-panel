package shield

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuarantineLeavesMailStore(t *testing.T) {
	d := t.TempDir()
	q, err := OpenQuarantine(filepath.Join(d, "q"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(d, "mail", "e2e.test", "info", "mdbox", "storage")
	_ = os.MkdirAll(dir, 0o700)
	p := filepath.Join(dir, "m.1")
	_ = os.WriteFile(p, []byte("many messages"), 0o600)
	if _, err := q.Put(p, "alice", nil); err == nil {
		t.Fatal("the file of a mailbox went into the quarantine")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}
