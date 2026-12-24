package agent

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLogChunkAcrossRotation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.log")
	put := func(name, s string) {
		if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	take := func(ino uint64, off int64) (string, uint64, int64) {
		c := openChunk(p, ino, off, 1<<20)
		if c == nil {
			t.Fatal("no log")
		}
		defer c.close()
		var b []byte
		for range 2 { // every program reads it from the start
			b, _ = io.ReadAll(c.reader())
		}
		if int64(len(b)) != c.bytes {
			t.Fatalf("bytes %d, read %d", c.bytes, len(b))
		}
		return string(b), c.inode, c.offset
	}
	put(p, "a\nb\npart")
	s, ino, off := take(0, 0)
	if s != "a\nb\n" || off != 4 {
		t.Fatalf("%q %d", s, off)
	}
	put(p, "a\nb\npartial\nc\n") // same inode
	if err := os.Rename(p, p+".1"); err != nil {
		t.Fatal(err)
	}
	put(p, "d\n")
	if s, ino, off = take(ino, off); s != "partial\nc\nd\n" || off != 2 {
		t.Fatalf("rotated: %q %d", s, off)
	}
	if s, _, _ = take(ino, off); s != "" {
		t.Fatalf("again: %q", s)
	}
	if s, _, _ = take(0, 0); s != "a\nb\npartial\nc\nd\n" {
		t.Fatalf("first run: %q", s)
	}
}
