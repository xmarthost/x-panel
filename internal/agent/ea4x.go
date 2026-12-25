// SPDX-License-Identifier: Apache-2.0

package agent

// EasyApache 4: the packages of Apache and PHP, chosen in the panel. The
// change itself runs in a unit of its own ("xpanel ea4-apply"), so it
// survives a restart of the agent and its log can be followed.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/validate"
)

const ea4Unit = "xpanel-ea4"

var (
	ea4Call = func(ctx context.Context, cmd string, in []byte) ([]byte, error) { return ea4.Call(ctx, cmd, in, nil) }
	ea4Run  = func(ctx context.Context, argv ...string) (string, error) { return run(ctx, nil, argv...) }
)

func init() {
	for m, why := range map[string]string{
		rpc.MEA4State: "server (read-only state of the package job)", rpc.MEA4List: "server (read-only package list)", rpc.MEA4Plan: "server (dry run of a package change)",
		rpc.MEA4Apply:       "server (ea-* packages of one source only)",
		rpc.MEA4ProfileSave: "server (checked package list in a fixed folder)", rpc.MEA4ProfileDelete: "server (file in a fixed folder)",
	} {
		gateExempt[m] = why
	}
}

func (a *Agent) ea4Routes() map[string]handler {
	return map[string]handler{rpc.MEA4State: bind(a.ea4State), rpc.MEA4List: bind(a.ea4List), rpc.MEA4Plan: bind(a.ea4Plan), rpc.MEA4Apply: bind(a.ea4Apply),
		rpc.MEA4ProfileSave: bind(a.ea4ProfileSave), rpc.MEA4ProfileDelete: bind(a.ea4ProfileDelete)}
}

func (a *Agent) ea4State(ctx context.Context, _ rpc.Empty) (rpc.EA4State, error) {
	out := rpc.EA4State{Enabled: a.L.EA4, Profiles: []rpc.EA4Profile{}}
	if !out.Enabled {
		return out, nil
	}
	a.vendorProfiles(ctx)
	out.Profiles = ea4.Profiles()
	if b, err := os.ReadFile(wp(ea4.JobLog)); err == nil {
		if len(b) > 256<<10 {
			b = b[len(b)-256<<10:]
		}
		out.Log = strings.ToValidUTF8(string(b), "")
		out.Result = "failed" // until the last line says otherwise
		for _, r := range []string{"ok", "failed", "rolled_back"} {
			if strings.HasSuffix(strings.TrimSpace(out.Log), ea4.JobMark+r) {
				out.Result = r
				out.Log = strings.TrimSuffix(strings.TrimSpace(out.Log), ea4.JobMark+r)
			}
		}
	}
	if appxSystemd(a) {
		s, _ := ea4Run(ctx, "systemctl", "is-active", ea4Unit) //nolint:errcheck // the output is what counts
		if s = strings.TrimSpace(s); s == "active" || s == "activating" {
			out.Running, out.Result = true, ""
		}
	}
	return out, nil
}

// phpUsers lists the accounts with sites of one PHP version.
func (a *Agent) phpUsers(v string) []string {
	out := poolsInUse(a.L.PHPFor(v))
	m, _ := filepath.Glob(a.phpValuesFile("*", v)) //nolint:errcheck
	for _, f := range m {
		u := strings.TrimSuffix(filepath.Base(f), "-"+strings.ReplaceAll(v, ".", "")+".conf")
		if validate.Username(u) == nil && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// vendorProfiles brings the profiles of CloudLinux to a server that was
// converted to it: CloudLinux's own package with nothing but these files.
func (a *Agent) vendorProfiles(ctx context.Context) {
	now, last := time.Now().Unix(), a.vendorTry.Load()
	if !appxSystemd(a) || now-last < 24*3600 || !ea4.WantVendorProfiles() || !a.vendorTry.CompareAndSwap(last, now) {
		return
	}
	if o, err := ea4Run(ctx, "systemd-run", "--quiet", "--collect", "--unit=xpanel-ea4-profiles", "/usr/bin/dnf", "-y", "-q", "install", ea4.VendorProfiles); err != nil {
		a.Log.Warn("profiles of CloudLinux", "err", tail(o))
	}
}

func ea4Err(err error) error {
	var h *ea4.HelperError
	if errors.As(err, &h) {
		for _, c := range []string{"ea4_no_source", "ea4_source_failed"} {
			if strings.HasSuffix(h.Text, c) {
				return errf(c, "%s", tail(strings.TrimSuffix(h.Text, c)))
			}
		}
	}
	return errf("ea4_source_failed", "%s", tail(err.Error()))
}

func (a *Agent) ea4List(ctx context.Context, _ rpc.Empty) (rpc.EA4ListResult, error) {
	out := rpc.EA4ListResult{Packages: []rpc.EA4Package{}}
	if !a.L.EA4 {
		return out, errf("ea4_not_used", "this server uses the packages of the distribution")
	}
	b, err := ea4Call(ctx, "list", nil)
	if err != nil {
		return out, ea4Err(err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, errf("ea4_source_failed", "unexpected answer")
	}
	for i := range out.Packages {
		p := &out.Packages[i]
		p.Kind, p.PHP = ea4.Kind(p.Name)
		p.Needed = slices.Contains(ea4.Needed, p.Name) || a.ea4Base(p.Name)
	}
	return out, nil
}

// ea4Base: the default PHP version also runs the webmail and phpMyAdmin.
func (a *Agent) ea4Base(name string) bool {
	n := distro.EAName(a.L.DefaultPHP)
	return name == n || slices.Contains(a.L.PHPPackages(a.L.DefaultPHP), name) || name == n+"-php-common" || name == n+"-runtime"
}

func (a *Agent) ea4Resolve(ctx context.Context, p rpc.EA4Change) (rpc.EA4PlanResult, []byte, error) {
	var out rpc.EA4PlanResult
	if !a.L.EA4 {
		return out, nil, errf("ea4_not_used", "this server uses the packages of the distribution")
	}
	if len(p.Install)+len(p.Remove) > 20000 {
		return out, nil, errf("bad_params", "too many packages")
	}
	for _, n := range slices.Concat(p.Install, p.Remove) {
		if !ea4.ValidPackage(n) {
			return out, nil, errf("bad_params", "package name")
		}
	}
	in, _ := json.Marshal(p) //nolint:errcheck
	b, err := ea4Call(ctx, "plan", in)
	if err != nil {
		return out, nil, ea4Err(err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, nil, errf("ea4_source_failed", "unexpected answer")
	}
	for _, x := range out.Remove { // also what goes because something else goes
		if slices.Contains(ea4.Needed, x.Name) || a.ea4Base(x.Name) {
			return out, nil, errf("ea4_needed", "%s", x.Name)
		}
		if k, v := ea4.Kind(x.Name); v != "" && (k == "php" || strings.HasSuffix(x.Name, "-php-fpm") || strings.HasPrefix(x.Name, "alt-") && strings.HasSuffix(x.Name, "-cli")) {
			if users := a.phpUsers(v); len(users) > 0 {
				return out, nil, errf("php_version_in_use", "PHP %s still serves: %s", v, strings.Join(users, ", "))
			}
		}
	}
	return out, in, nil
}

func (a *Agent) ea4Plan(ctx context.Context, p rpc.EA4Change) (rpc.EA4PlanResult, error) {
	out, _, err := a.ea4Resolve(ctx, p)
	return out, err
}

func (a *Agent) ea4Apply(ctx context.Context, p rpc.EA4Change) (rpc.Empty, error) {
	defer a.lock("packages")()
	st, err := a.ea4State(ctx, rpc.Empty{})
	if err != nil {
		return rpc.Empty{}, err
	}
	if st.Running {
		return rpc.Empty{}, errf("ea4_running", "a change is running")
	}
	plan, in, err := a.ea4Resolve(ctx, p)
	switch {
	case err != nil:
		return rpc.Empty{}, err
	case plan.Conflict != "":
		return rpc.Empty{}, errf("ea4_conflict", "%s", tail(plan.Conflict))
	case len(plan.Missing) > 0:
		return rpc.Empty{}, errf("ea4_unknown_package", "%s", strings.Join(plan.Missing, ", "))
	case !appxSystemd(a):
		return rpc.Empty{}, errf("not_available", "needs systemd")
	}
	if err := os.MkdirAll(filepath.Dir(wp(ea4.JobFile)), 0o700); err != nil {
		return rpc.Empty{}, err
	}
	if err := writeAtomic(wp(ea4.JobFile), in, 0o600, -1, -1); err != nil {
		return rpc.Empty{}, err
	}
	if err := os.WriteFile(wp(ea4.JobLog), nil, 0o600); err != nil {
		return rpc.Empty{}, err
	}
	bin, err := os.Executable()
	if err != nil {
		return rpc.Empty{}, err
	}
	if o, err := ea4Run(ctx, "systemd-run", "--quiet", "--collect", "--unit="+ea4Unit, "--property=StandardOutput=append:"+ea4.JobLog, "--property=StandardError=append:"+ea4.JobLog,
		filepath.Join(filepath.Dir(bin), "xpanel"), "ea4-apply"); err != nil {
		return rpc.Empty{}, errf("action_failed", "%s", tail(o))
	}
	a.Log.Info("audit", "action", "ea4.apply", "install", len(plan.Install), "remove", len(plan.Remove), "upgrade", len(plan.Upgrade))
	return rpc.Empty{}, nil
}

func (a *Agent) ea4ProfileSave(_ context.Context, p rpc.EA4ProfileSave) (rpc.Empty, error) {
	if !a.L.EA4 {
		return rpc.Empty{}, errf("ea4_not_used", "this server uses the packages of the distribution")
	}
	switch err := ea4.SaveProfile(p.Profile, p.Overwrite); {
	case errors.Is(err, os.ErrExist):
		return rpc.Empty{}, errf("ea4_profile_exists", "%s", p.Profile.ID)
	case errors.Is(err, ea4.ErrProfile):
		return rpc.Empty{}, errf("ea4_profile_invalid", "%s", p.Profile.ID)
	default:
		return rpc.Empty{}, err
	}
}

func (a *Agent) ea4ProfileDelete(_ context.Context, p rpc.EA4ProfileDelete) (rpc.Empty, error) {
	if err := ea4.DeleteProfile(p.ID); err != nil {
		return rpc.Empty{}, errf("not_found", "%s", p.ID)
	}
	return rpc.Empty{}, nil
}
