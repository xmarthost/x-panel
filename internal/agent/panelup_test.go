// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestPanelUpgradeStart(t *testing.T) {
	a := newTestEnv(t).a
	a.Cfg.NoSystemd = false
	d := t.TempDir()
	swap(t, &panelUpScript, filepath.Join(d, "install.sh"))
	swap(t, &panelUpLog, filepath.Join(d, "log"))
	swap(t, &panelUpKey, filepath.Join(d, "key"))
	swap(t, &panelUpFile, filepath.Join(d, "state"))
	var got []string
	active := "inactive"
	swap(t, &panelUpRun, func(_ context.Context, argv ...string) (string, error) {
		if argv[0] == "systemctl" {
			return active + "\n", nil
		}
		got = argv
		return "", nil
	})
	ctx := context.Background()
	start := func(p rpc.PanelUpStart) error { _, err := a.panelUpStart(ctx, p); return err }
	good := rpc.PanelUpStart{Version: "1.3.0", Base: "https://rel.e2e.test/x"}

	_ = os.WriteFile(panelUpFile, []byte(`{"version":"1.2.1"}`), 0o600)
	_ = os.WriteFile(panelUpScript, []byte("XPANEL_RELEASE_PUBKEY=\"UNSET\"\n"), 0o600)
	if err := start(good); !isCode(err, "panel_upgrade_unsigned") {
		t.Fatalf("no key: %v", err)
	}
	key := "RW" + strings.Repeat("A", 54)
	_ = os.WriteFile(panelUpKey, []byte("untrusted comment: x\n"+key+"\n"), 0o600)
	for _, p := range []rpc.PanelUpStart{{Version: "1.3.0", Base: "http://rel.e2e.test"}, {Version: "1.3.0", Base: "https://rel.e2e.test/$(id)"}, {Version: "1.3.0; id", Base: good.Base}, {Version: "1.2.0", Base: good.Base, Force: true}} {
		if start(p) == nil || got != nil {
			t.Fatalf("accepted: %+v", p)
		}
	}
	if err := start(good); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--setenv=XPANEL_VERSION=1.3.0", "--setenv=XPANEL_BASE_URL=https://rel.e2e.test/x/download/v1.3.0", "--setenv=XPANEL_PUBKEY=" + key} {
		if !slices.Contains(got, want) {
			t.Fatalf("missing %s in %v", want, got)
		}
	}
	active = "active"
	if err := start(good); !isCode(err, "panel_upgrade_running") {
		t.Fatalf("running: %v", err)
	}
	active = "inactive"
	for log, want := range map[string]string{"bad\n": "failed", "fine\n" + panelUpDone + "\n": "ok"} {
		_ = os.WriteFile(panelUpLog, []byte(log), 0o600)
		if st, _ := a.panelUpState(ctx, rpc.Empty{}); st.Result != want || st.Running {
			t.Fatalf("%q: %+v", log, st)
		}
	}
}
