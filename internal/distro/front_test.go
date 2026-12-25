// SPDX-License-Identifier: Apache-2.0

package distro

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNginxFront(t *testing.T) {
	d := t.TempDir()
	SetFrontRoot(d)
	defer SetFrontRoot("")
	if !(&Layout{}).NginxFront() {
		t.Error("other layouts need nginx")
	}
	l := &Layout{EA4: true}
	if l.NginxFront() {
		t.Error("a new server has Apache alone")
	}
	f := filepath.Join(d, nginxConf)
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, nil, 0o644)
	if !l.NginxFront() {
		t.Error("an older server keeps nginx")
	}
	for _, on := range []bool{false, true} {
		if err := SetNginxFront(on); err != nil || l.NginxFront() != on {
			t.Error(on, err)
		}
	}
}
