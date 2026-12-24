//go:build linux

package shield

import (
	"os"
	"testing"
)

func TestWatchBudget(t *testing.T) {
	dir := t.TempDir()
	w, err := NewWatcher([]string{dir}, nil, nil)
	if err != nil {
		t.Skip(err)
	}
	defer w.Close()
	w.mu.Lock()
	w.cov.MaxUserWatches = 4 // budget 3, one is in use
	w.mu.Unlock()
	for _, d := range []string{"a", "b", "c", "d"} {
		if err := os.Mkdir(dir+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.addRecursive(dir, false)
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.wds) > 3 || !w.cov.Degraded {
		t.Fatalf("%d watches, degraded %v", len(w.wds), w.cov.Degraded)
	}
}
