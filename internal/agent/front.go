// SPDX-License-Identifier: Apache-2.0

package agent

// NGINX Manager: puts nginx before Apache or removes it. The change runs in a
// unit of its own ("xpanel web-front"), like the one of EasyApache.

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ea4"
)

const frontUnit = "xpanel-web-front"

func init() {
	gateExempt[rpc.MWebReload] = "server (config test and reload)"
	gateExempt[rpc.MWebFrontState] = "server (read-only state of the web server change)"
	gateExempt[rpc.MWebFrontSet] = "server (one of two fixed layouts, tested and taken back on failure)"
}

func (a *Agent) frontRoutes() map[string]handler {
	return map[string]handler{rpc.MWebFrontState: bind(a.frontState), rpc.MWebFrontSet: bind(a.frontSet), rpc.MWebReload: bind(a.webReload)}
}

// webReload tests and loads the site files written with "later".
func (a *Agent) webReload(ctx context.Context, _ rpc.Empty) (rpc.Empty, error) {
	if a.certsWait.Swap(false) {
		a.mailCertsSoon(ctx)
	}
	defer a.lock("web")()
	return rpc.Empty{}, a.testAndReloadWeb(ctx)
}

func (a *Agent) frontState(ctx context.Context, _ rpc.Empty) (rpc.WebFrontState, error) {
	out := rpc.WebFrontState{Choice: a.L.EA4 && appxSystemd(a), NGINX: a.nginxFront()}
	out.Log, out.Result = jobLog(wp(ea4.FrontLog), ea4.FrontMark)
	if out.Choice {
		s, _ := ea4Run(ctx, "systemctl", "is-active", frontUnit) //nolint:errcheck // the output is what counts
		if s = strings.TrimSpace(s); s == "active" || s == "activating" {
			out.Running, out.Result = true, ""
		}
	}
	return out, nil
}

// jobLog reads the log of a job; its last line says how it ended.
func jobLog(file, mark string) (log, result string) {
	b, err := os.ReadFile(file) // #nosec G304 -- a fixed name
	if err != nil {
		return "", ""
	}
	if len(b) > 256<<10 {
		b = b[len(b)-256<<10:]
	}
	log = strings.TrimSpace(strings.ToValidUTF8(string(b), ""))
	for _, r := range []string{"ok", "failed", "rolled_back"} {
		if s, ok := strings.CutSuffix(log, mark+r); ok {
			return s, r
		}
	}
	return log, "failed"
}

func (a *Agent) frontSet(ctx context.Context, p rpc.WebFrontSet) (rpc.Empty, error) {
	defer a.lock("packages")()
	st, err := a.frontState(ctx, rpc.Empty{})
	switch {
	case err != nil:
		return rpc.Empty{}, err
	case !st.Choice:
		return rpc.Empty{}, errf("ea4_not_used", "this server uses the packages of the distribution")
	case st.Running:
		return rpc.Empty{}, errf("ea4_running", "a change is running")
	case st.NGINX == p.NGINX:
		return rpc.Empty{}, nil
	}
	if ea, err := a.ea4State(ctx, rpc.Empty{}); err != nil || ea.Running {
		return rpc.Empty{}, errf("ea4_running", "a change is running")
	}
	log := wp(ea4.FrontLog)
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return rpc.Empty{}, err
	}
	if err := os.WriteFile(log, nil, 0o600); err != nil {
		return rpc.Empty{}, err
	}
	bin, err := os.Executable()
	if err != nil {
		return rpc.Empty{}, err
	}
	to := map[bool]string{true: "nginx", false: "apache"}[p.NGINX]
	if o, err := ea4Run(ctx, "systemd-run", "--quiet", "--collect", "--unit="+frontUnit, "--setenv=HOME=/root", "--property=StandardOutput=append:"+ea4.FrontLog,
		"--property=StandardError=append:"+ea4.FrontLog, filepath.Join(filepath.Dir(bin), "xpanel"), "web-front", to); err != nil {
		return rpc.Empty{}, errf("action_failed", "%s", tail(o))
	}
	a.Log.Info("audit", "action", "web.front", "to", to)
	return rpc.Empty{}, nil
}
