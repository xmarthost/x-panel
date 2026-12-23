package agent

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestLabelTree(t *testing.T) {
	home, out := t.TempDir(), t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(home, "site/sub"), 0o755))
	must(os.WriteFile(filepath.Join(home, "site/sub/a.php"), nil, 0o644))
	must(os.WriteFile(filepath.Join(out, "secret"), nil, 0o644))
	must(os.Symlink(out, filepath.Join(home, "site/link")))
	must(os.Symlink(out, filepath.Join(home, "evil")))
	must(syscall.Mkfifo(filepath.Join(home, "site/fifo"), 0o644))

	oldOn, oldGet, oldSet := selinuxOn, getLabel, setLabel
	defer func() { selinuxOn, getLabel, setLabel = oldOn, oldGet, oldSet }()
	labels := map[string]string{}
	selinuxOn = func() bool { return true }
	getLabel = func(f *os.File) string { return labels[f.Name()] }
	setLabel = func(f *os.File, l string) error { labels[f.Name()] = l; return nil }

	root, err := os.OpenRoot(home)
	must(err)
	defer root.Close()
	must(labelTree(root, "site", webLabel, os.Getuid()))
	if len(labels) != 3 {
		t.Fatalf("labelled %v, want site, site/sub and a.php only", labels)
	}
	// a labelled top folder is not walked again
	must(os.WriteFile(filepath.Join(home, "site/b.php"), nil, 0o644))
	must(labelTree(root, "site", webLabel, os.Getuid()))
	if len(labels) != 3 {
		t.Fatalf("walked an already labelled tree: %v", labels)
	}
	if labelTree(root, "evil", webLabel, os.Getuid()) == nil {
		t.Fatal("followed a symlink out of the home")
	}
	if labelTree(root, ".", webLabel, os.Getuid()) == nil {
		t.Fatal("labelled the home itself")
	}
	labels = map[string]string{}
	must(labelTree(root, "site", webLabel, os.Getuid()+1))
	if len(labels) != 0 {
		t.Fatalf("labelled files of another user: %v", labels)
	}
	selinuxOn = func() bool { return false }
	must(labelTree(root, "site", webLabel, os.Getuid()))
	if len(labels) != 0 {
		t.Fatal("labelled with SELinux off")
	}
}
