//go:build dev

package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/api"
	"github.com/xmarthost/x-panel/internal/mockagent"
)

// devPreflight refuses dev mode where it could be mistaken for production.
func devPreflight(cfgPath string) error {
	if os.Geteuid() == 0 {
		return errors.New("dev mode must not run as root")
	}
	if _, err := os.Stat(cfgPath); err == nil && cfgPath == "/etc/xpanel/api.json" {
		return errors.New("/etc/xpanel/api.json exists: this looks like an installed server")
	}
	return nil
}

func devAgent(devDir string) agentrpc.Caller {
	return mockagent.New(filepath.Join(devDir, "homes"))
}

func devSeed(srv *api.Server, devDir string) error { return seedDemo(srv, devDir) }
