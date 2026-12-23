// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/xmarthost/x-panel/internal/distro"
)

// A renewed hostname certificate needs an nginx reload although the hostname
// has no vhost of its own: webmail (2096) serves the panel certificate.
func TestReloadForHostnameCert(t *testing.T) {
	if _, err := user.LookupGroup("xpanel"); err == nil && os.Geteuid() != 0 {
		t.Skip("needs root where the xpanel group exists")
	}
	d := t.TempDir()
	tests := 0
	a := &Agent{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	a.L = &distro.Layout{NginxUnit: "nginx", NginxVhosts: filepath.Join(d, "vhosts")}
	a.Cfg.Hostname, a.Cfg.SSLDir, a.Cfg.NoSystemd, a.Cfg.Profile = "panel.example.test", filepath.Join(d, "ssl"), true, "minimal"
	a.configTestFn = func(_ context.Context, unit string) error {
		if unit == "nginx" {
			tests++
		}
		return nil
	}
	for _, h := range []string{"panel.example.test", "customer.example.test"} {
		if err := a.installCert(h, []byte("chain"), []byte("key")); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.reloadForCert(context.Background(), "customer.example.test"); err != nil || tests != 0 {
		t.Fatalf("no vhost: err=%v tests=%d", err, tests)
	}
	if err := a.reloadForCert(context.Background(), "panel.example.test"); err != nil || tests != 1 {
		t.Fatalf("hostname: err=%v, nginx reloads=%d, want 1", err, tests)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "ssl", "panel", "fullchain.pem")); string(b) != "chain" {
		t.Fatalf("panel certificate not replaced: %q", b)
	}
}
