// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// Upgrade of the panel: the installer script of the installed release fetches
// the new one, checks its signature and upgrades. It runs in a unit of its
// own, because it restarts the agent and the API.

const (
	panelUpUnit = "xpanel-upgrade"
	panelUpDone = "== upgrade finished"
)

var (
	panelUpScript = "/usr/local/lib/xpanel/get/install.sh"
	panelUpLog    = "/var/log/xpanel/upgrade.log"
	panelUpKey    = "/etc/xpanel/release.pub" // for releases signed by somebody else than the script expects
	panelUpFile   = "/var/lib/xpanel/install-state.json"
	panelUpRun    = func(ctx context.Context, argv ...string) (string, error) { return run(ctx, nil, argv...) }

	panelVersionRe = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)
	panelPubRe     = regexp.MustCompile(`^RW[A-Za-z0-9+/]{54}$`)
	panelKeyRe     = regexp.MustCompile(`(?m)^XPANEL_RELEASE_PUBKEY="(RW[A-Za-z0-9+/]{54})"`)
)

func init() {
	for _, m := range []string{rpc.MPanelUpState, rpc.MPanelUpStart} {
		gateExempt[m] = "server (upgrade of the panel, signed releases only)"
	}
}

// panelPub is the administrator's own release key, the last line of the file.
func panelPub() string {
	b, _ := os.ReadFile(panelUpKey)
	f := strings.Fields(string(b))
	if len(f) > 0 && panelPubRe.MatchString(f[len(f)-1]) {
		return f[len(f)-1]
	}
	return ""
}

func panelOlder(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m < n
		}
	}
	return false
}

func (a *Agent) panelUpState(ctx context.Context, _ rpc.Empty) (rpc.PanelUpState, error) {
	var out rpc.PanelUpState
	if b, err := os.ReadFile(panelUpScript); err == nil {
		out.Installer = true
		out.Key = panelKeyRe.Match(b) || panelPub() != ""
	}
	if b, err := os.ReadFile(panelUpFile); err == nil {
		var st struct {
			Version string `json:"version"`
		}
		_ = json.Unmarshal(b, &st)
		out.Version = st.Version
	}
	if !a.Cfg.NoSystemd {
		o, _ := panelUpRun(ctx, "systemctl", "is-active", panelUpUnit)
		s := strings.TrimSpace(o)
		out.Running = s == "active" || s == "activating" || s == "deactivating"
	}
	if b, err := os.ReadFile(panelUpLog); err == nil {
		out.Log = string(b[max(0, len(b)-60000):])
		if !out.Running {
			out.Result = "failed"
			if strings.HasSuffix(strings.TrimSpace(out.Log), panelUpDone) {
				out.Result = "ok"
			}
		}
	}
	return out, nil
}

func (a *Agent) panelUpStart(ctx context.Context, p rpc.PanelUpStart) (rpc.Empty, error) {
	defer a.lock("panel-upgrade")()
	u, err := url.Parse(p.Base)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(p.Base, " \t\r\n\"'\\$`") {
		return rpc.Empty{}, errf("invalid_url", "%s", p.Base)
	}
	if !panelVersionRe.MatchString(p.Version) {
		return rpc.Empty{}, errf("bad_params", "version")
	}
	st, err := a.panelUpState(ctx, rpc.Empty{})
	if err != nil {
		return rpc.Empty{}, err
	}
	switch {
	case a.Cfg.NoSystemd:
		return rpc.Empty{}, errf("not_available", "needs systemd")
	case st.Running:
		return rpc.Empty{}, errf("panel_upgrade_running", "an upgrade is running")
	case !st.Installer || !st.Key:
		return rpc.Empty{}, errf("panel_upgrade_unsigned", "this server has no key to check a release with")
	case panelOlder(p.Version, st.Version):
		return rpc.Empty{}, errf("panel_upgrade_older", "%s is older than %s", p.Version, st.Version)
	}
	if err := os.WriteFile(panelUpLog, nil, 0o600); err != nil {
		return rpc.Empty{}, err
	}
	argv := []string{"systemd-run", "--quiet", "--collect", "--unit=" + panelUpUnit,
		"--property=StandardOutput=append:" + panelUpLog, "--property=StandardError=append:" + panelUpLog,
		"--setenv=XPANEL_NO_LOGIN_LINK=1", "--setenv=XPANEL_VERSION=" + p.Version, "--setenv=XPANEL_BASE_URL=" + strings.TrimRight(p.Base, "/") + "/download/v" + p.Version}
	if k := panelPub(); k != "" {
		argv = append(argv, "--setenv=XPANEL_PUBKEY="+k)
	}
	force := ""
	if p.Force {
		force = " --force"
	}
	argv = append(argv, "/bin/bash", "-c", `bash "$0" upgrade --yes`+force+` && echo "`+panelUpDone+`"`, panelUpScript)
	if out, err := panelUpRun(ctx, argv...); err != nil {
		return rpc.Empty{}, errf("action_failed", "%s", tail(out))
	}
	return rpc.Empty{}, nil
}
