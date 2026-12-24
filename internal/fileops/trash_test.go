package fileops

import (
	"os"
	"path/filepath"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestTrashSearchAndTar(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	must := func(op rpc.FileOp) rpc.FileResult {
		t.Helper()
		r, err := Exec(root, op)
		if err != nil {
			t.Fatalf("%s: %v", op.Op, err)
		}
		return r
	}
	refuse := func(code string, op rpc.FileOp) {
		t.Helper()
		if _, err := Exec(root, op); err == nil || err.Error() != code {
			t.Errorf("%s %s %v: got %v, want %s", op.Op, op.Path, op.Paths, err, code)
		}
	}
	has := func(p string) bool { _, err := os.Lstat(filepath.Join(dir, p)); return err == nil }
	must(rpc.FileOp{Op: "mkdir", Path: "public_html/a"})
	must(rpc.FileOp{Op: "mkdir", Path: "public_html/b"})
	must(rpc.FileOp{Op: "write", Path: "public_html/a/Index.php", Content: "one"})
	must(rpc.FileOp{Op: "write", Path: "public_html/b/Index.php", Content: "two"})

	if r := must(rpc.FileOp{Op: "search", Path: "public_html", Content: "index"}); len(r.Entries) != 2 || r.Entries[0].Name != "public_html/a/Index.php" {
		t.Errorf("search: %+v", r.Entries)
	}
	// same name twice, then both back where they were
	must(rpc.FileOp{Op: "trash", Paths: []string{"public_html/a/Index.php"}})
	must(rpc.FileOp{Op: "trash", Paths: []string{"public_html/b/Index.php"}})
	if has("public_html/a/Index.php") || !has(".trash/Index.php") || !has(".trash/Index.php.1") {
		t.Fatal("not in the trash")
	}
	must(rpc.FileOp{Op: "restore", Paths: []string{".trash/Index.php", ".trash/Index.php.1"}})
	if r := must(rpc.FileOp{Op: "read", Path: "public_html/b/Index.php"}); r.Content != "two" {
		t.Error("restored to the wrong place")
	}
	refuse("refused", rpc.FileOp{Op: "trash", Path: ".trash"})
	refuse("refused", rpc.FileOp{Op: "trash", Path: ""})
	refuse("refused", rpc.FileOp{Op: "restore", Path: "public_html/a"})
	// never over an existing file; a forged origin stays in the home directory
	must(rpc.FileOp{Op: "trash", Path: "public_html/a/Index.php"})
	must(rpc.FileOp{Op: "write", Path: "public_html/a/Index.php", Content: "new"})
	refuse("already_exists", rpc.FileOp{Op: "restore", Path: ".trash/Index.php"})
	os.WriteFile(filepath.Join(dir, trashIndex), []byte(`{"Index.php":"../../etc/x"}`), 0o600)
	must(rpc.FileOp{Op: "restore", Path: ".trash/Index.php"})
	if !has("etc/x") { // ".." never leaves the home directory
		t.Error("forged origin")
	}
	must(rpc.FileOp{Op: "trash", Path: "etc/x"})
	must(rpc.FileOp{Op: "empty_trash"})
	if has(".trash/x") || !has(".trash") {
		t.Error("trash not emptied")
	}

	// what was moved there today stays; a trash that is not there is fine
	must(rpc.FileOp{Op: "write", Path: "fresh.txt", Content: "x"})
	must(rpc.FileOp{Op: "trash", Path: "fresh.txt"})
	must(rpc.FileOp{Op: "expire_trash", Path: ".trash", Length: 1})
	refuse("bad_params", rpc.FileOp{Op: "expire_trash", Path: ".trash"})
	must(rpc.FileOp{Op: "restore", Path: ".trash/fresh.txt"})
	must(rpc.FileOp{Op: "delete", Path: "fresh.txt"})

	os.Symlink("/etc/passwd", filepath.Join(dir, "public_html/link"))
	for _, n := range []string{"x.tar", "x.tar.gz", "x.zip"} {
		must(rpc.FileOp{Op: "zip", Paths: []string{"public_html"}, Dest: n})
		must(rpc.FileOp{Op: "unzip", Path: n, Dest: "out-" + n})
		if r := must(rpc.FileOp{Op: "read", Path: "out-" + n + "/public_html/b/Index.php"}); r.Content != "two" {
			t.Error(n, "content")
		}
		if has("out-" + n + "/public_html/link") {
			t.Error(n, "kept a symlink")
		}
	}
	refuse("invalid_path", rpc.FileOp{Op: "zip", Paths: []string{"public_html"}, Dest: "x.rar"})
	must(rpc.FileOp{Op: "write", Path: "bad.tar.gz", Content: "no archive"})
	refuse("bad_archive", rpc.FileOp{Op: "unzip", Path: "bad.tar.gz", Dest: "o"})

	must(rpc.FileOp{Op: "mkdir", Path: "dst"})
	must(rpc.FileOp{Op: "copy", Paths: []string{"public_html/a", "x.zip"}, Dest: "dst"})
	must(rpc.FileOp{Op: "move", Paths: []string{"x.tar"}, Dest: "dst"})
	if !has("dst/a/Index.php") || !has("dst/x.zip") || !has("dst/x.tar") || has("x.tar") {
		t.Error("copy/move of several items")
	}
	refuse("not_a_directory", rpc.FileOp{Op: "copy", Paths: []string{"public_html/a"}, Dest: "x.zip"})
}

// Unpacking over a read-only file (Git objects) replaces it.
func TestUnpackOverReadOnly(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := filepath.Join(dir, "obj")
	for _, n := range []string{"a.tar.gz", "a.zip"} {
		if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Exec(root, rpc.FileOp{Op: "zip", Paths: []string{"obj"}, Dest: n}); err != nil {
			t.Fatal(err)
		}
		if os.WriteFile(p, []byte("changed"), 0o644) != nil || os.Chmod(p, 0o444) != nil {
			t.Fatal("write")
		}
		if _, err := Exec(root, rpc.FileOp{Op: "unzip", Path: n, Dest: ""}); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if b, _ := os.ReadFile(p); string(b) != "old" {
			t.Fatalf("%s: %q", n, b)
		}
		_ = os.Remove(p)
	}
}
