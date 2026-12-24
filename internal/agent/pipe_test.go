// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestPipeCmds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	run := func(src, dst string) (string, error, error) {
		d := exec.CommandContext(ctx, "sh", "-c", dst)
		var out bytes.Buffer
		d.Stdout = &out
		s, e := pipeCmds(exec.CommandContext(ctx, "sh", "-c", src), d, nil)
		return out.String(), s, e
	}
	for range 50 { // the source is long gone when the reader starts
		if out, s, d := run("echo all", "sleep 0.01; cat"); out != "all\n" || s != nil || d != nil {
			t.Fatalf("%q %v %v", out, s, d)
		}
	}
	if out, s, d := run("echo part; exit 3", "cat >/dev/null; echo complete"); s == nil || d != nil || out != "" {
		t.Errorf("a cut-off stream was taken for a complete one: %q %v %v", out, s, d)
	}
	if _, s, d := run("cat /dev/zero", "head -c 10 >/dev/null; exit 4"); s != nil || d == nil {
		t.Errorf("reader failed: %v %v", s, d)
	}
	if ctx.Err() != nil {
		t.Error("hung")
	}
}
