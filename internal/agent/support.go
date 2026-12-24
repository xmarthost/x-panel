// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
)

// Support and Development pages of the server administration.

func init() {
	for _, m := range []string{rpc.MCompatInfo, rpc.MCompatSet, rpc.MCompatUnhook, rpc.MSupportReport, rpc.MAccessList, rpc.MAccessGrant, rpc.MAccessRevoke, rpc.MQuotaState, rpc.MQuotaSetup} {
		gateExempt[m] = "server (administrator only; fixed commands and validated values)"
	}
}

func (a *Agent) supportRoutes() map[string]handler {
	return map[string]handler{
		rpc.MCompatInfo: bind(a.compatInfo), rpc.MCompatSet: bind(a.compatSet), rpc.MCompatUnhook: bind(a.compatUnhook),
		rpc.MSupportReport: bind(a.supportReport), rpc.MAccessList: bind(a.accessList), rpc.MAccessGrant: bind(a.accessGrant), rpc.MAccessRevoke: bind(a.accessRevoke),
		rpc.MQuotaState: bind(a.quotaState), rpc.MQuotaSetup: bind(a.quotaSetup),
	}
}

// ---- compatibility layer ------------------------------------------------------------

const compatUnit = "xpanel-compat-switch"

var (
	compatLog    = "/var/log/xpanel/compat-switch.log"
	compatBin    = "/usr/local/bin/xpanel"
	supportCmd   = func(ctx context.Context, argv ...string) (string, error) { return v11Cmd(ctx, nil, argv...) }
	sshdLocation = time.Local // sshd reads expiry-time in the time of the server
)

func (a *Agent) compatInfo(ctx context.Context, _ rpc.Empty) (rpc.CompatInfo, error) {
	out := rpc.CompatInfo{Installed: compat.Active(), Foreign: compat.Foreign(), Version: compat.Version, Apps: append(compat.Registered("whostmgr"), compat.Registered("cpaneld")...),
		Hooks: compat.Hooks(), Events: compat.HookEvents}
	if out.Hooks == nil {
		out.Hooks = []compat.Hook{}
	}
	if !a.Cfg.NoSystemd {
		o, _ := supportCmd(ctx, "systemctl", "is-active", compatUnit)
		s := strings.TrimSpace(o)
		out.Running = s == "active" || s == "activating" || s == "deactivating"
	}
	if b, err := os.ReadFile(compatLog); err == nil {
		out.Log = string(b[max(0, len(b)-20000):])
		out.Failed = !out.Running && !strings.HasSuffix(strings.TrimSpace(out.Log), "COMPLETED")
	}
	return out, nil
}

// compatSet starts the switch as a unit of its own: it installs packages and
// takes minutes.
func (a *Agent) compatSet(ctx context.Context, in rpc.CompatSet) (any, error) {
	st, err := a.compatInfo(ctx, rpc.Empty{})
	switch {
	case err != nil:
		return nil, err
	case a.Cfg.NoSystemd:
		return nil, errf("not_available", "needs systemd")
	case st.Running:
		return nil, errf("compat_running", "it is being switched")
	case in.On && st.Foreign:
		return nil, errf("compat_foreign", "another control panel is installed")
	}
	if err := os.WriteFile(compatLog, nil, 0o600); err != nil {
		return nil, err
	}
	word := map[bool]string{true: "on", false: "off"}[in.On]
	if o, err := supportCmd(ctx, "systemd-run", "--quiet", "--collect", "--unit="+compatUnit, "--property=StandardOutput=append:"+compatLog, "--property=StandardError=append:"+compatLog,
		"/bin/sh", "-c", `"$0" compat "$1" && echo COMPLETED`, compatBin, word); err != nil {
		return nil, errf("action_failed", "%s", tail(o))
	}
	return rpc.Empty{}, nil
}

func (a *Agent) compatUnhook(_ context.Context, in compat.Hook) (any, error) {
	if err := compat.Unhook(in); err != nil {
		return nil, errf("not_found", "%v", err)
	}
	return rpc.Empty{}, nil
}

// ---- report -------------------------------------------------------------------------

// reSecret finds what looks like a password, key or token.
var reSecret = regexp.MustCompile(`(?i)((?:pass(?:word|wd)?|secret|token|api[_-]?key|authorization)["']?\s*[=:]\s*(?:basic |bearer )?)("[^"]*"|'[^']*'|\S+)`)

func (a *Agent) supportReport(ctx context.Context, _ rpc.Empty) (rpc.SupportReport, error) {
	b := &strings.Builder{}
	for _, x := range []struct {
		title string
		argv  []string
	}{
		{"System", []string{"uname", "-srm"}}, {"Distribution", []string{"head", "-n", "6", "/etc/os-release"}},
		{"Up since", []string{"uptime"}}, {"Memory", []string{"free", "-m"}}, {"Disks", []string{"df", "-hT", "-x", "tmpfs", "-x", "devtmpfs", "-x", "overlay"}}, {"Inodes", []string{"df", "-i", "/", "/home"}},
		{"Virtualisation", []string{"systemd-detect-virt"}}, {"Failed units", []string{"systemctl", "--failed", "--no-legend", "--plain"}},
		{"Listening ports", []string{"ss", "-Hltn"}},
		{"Panel, last messages", []string{"journalctl", "-u", "xpanel-api", "-u", "xpanel-agent", "-g", "level=(WARN|ERROR)|panic", "-n", "60", "--no-pager", "-o", "short-iso"}},
		{"System, last errors", []string{"journalctl", "-p", "err", "-n", "40", "--no-pager", "-o", "short-iso", "--since", "-2d"}},
	} {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		o, err := supportCmd(cctx, x.argv...)
		cancel()
		if o = strings.TrimSpace(o); o == "" {
			if o = "none"; err != nil {
				o = "not available"
			}
		}
		fmt.Fprintf(b, "== %s\n%s\n\n", x.title, trimLines(o, 12000))
	}
	return rpc.SupportReport{Text: reSecret.ReplaceAllString(b.String(), "${1}[hidden]")}, nil
}

func trimLines(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// ---- access for support staff ---------------------------------------------------------

// The keys are lines of root's authorized_keys with an end time that sshd
// itself checks, so they stop working even when the panel is down.

const accessMark = "xpanel-support-"

var (
	reAccessName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._@-]{0,59}$`)
	reAccessID   = regexp.MustCompile(`^[0-9a-f]{12}$`)
	reAccessLine = regexp.MustCompile(` ` + accessMark + `([0-9a-f]{12}) (.*)$`)
)

func accessOf(line string) (rpc.SupportAccess, bool) {
	m := reAccessLine.FindStringSubmatch(line)
	if m == nil {
		return rpc.SupportAccess{}, false
	}
	k, _, opts, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return rpc.SupportAccess{}, false
	}
	x := rpc.SupportAccess{ID: m[1], Name: m[2], Fingerprint: ssh.FingerprintSHA256(k)}
	for _, o := range opts {
		key, v, _ := strings.Cut(o, "=")
		switch v = strings.Trim(v, `"`); key {
		case "from":
			x.From = v
		case "expiry-time":
			if t, err := time.ParseInLocation("200601021504", v, sshdLocation); err == nil {
				x.Until = t.Unix()
			}
		}
	}
	x.Expired = x.Until <= time.Now().Unix()
	return x, true
}

// accessLines reads the file and leaves out keys that ended more than a week ago.
func accessLines() ([]string, []rpc.SupportAccess, error) {
	b, err := os.ReadFile(rootAuthKeys)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	lines, l := []string{}, []rpc.SupportAccess{}
	for _, x := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		s, ok := accessOf(x)
		if ok && s.Until < time.Now().Add(-7*24*time.Hour).Unix() {
			continue
		}
		if ok {
			l = append(l, s)
		}
		if x != "" || len(lines) > 0 {
			lines = append(lines, x)
		}
	}
	return lines, l, nil
}

func accessWrite(lines []string) error {
	dir := filepath.Dir(rootAuthKeys)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".xp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(strings.Join(lines, "\n") + "\n") // the file is 0600 from the start
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), rootAuthKeys)
}

func (a *Agent) accessList(_ context.Context, _ rpc.Empty) (rpc.SupportAccessList, error) {
	_, l, err := accessLines()
	return rpc.SupportAccessList{Access: l}, err
}

func (a *Agent) accessGrant(_ context.Context, in rpc.SupportGrant) (rpc.SupportAccess, error) {
	var none rpc.SupportAccess
	if in.Name = strings.TrimSpace(in.Name); !reAccessName.MatchString(in.Name) {
		return none, errf("invalid_name", "name")
	}
	if in.Hours < 1 || in.Hours > 720 {
		return none, errf("invalid_hours", "hours")
	}
	if in.From = strings.TrimSpace(in.From); in.From != "" {
		_, e1 := netip.ParseAddr(in.From)
		_, e2 := netip.ParsePrefix(in.From)
		if e1 != nil && e2 != nil {
			return none, errf("invalid_ip", "from")
		}
	}
	k, _, opts, rest, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(in.Key)))
	if err != nil || len(opts) > 0 || strings.TrimSpace(string(rest)) != "" {
		return none, errf("ssh_invalid_key", "key")
	}
	a.supportMu.Lock()
	defer a.supportMu.Unlock()
	lines, _, err := accessLines()
	if err != nil {
		return none, err
	}
	for _, l := range lines {
		if have, _, _, _, err := ssh.ParseAuthorizedKey([]byte(l)); err == nil && string(have.Marshal()) == string(k.Marshal()) {
			return none, errf("ssh_key_exists", "this key may log in already")
		}
	}
	id := make([]byte, 6)
	if _, err := rand.Read(id); err != nil {
		return none, err
	}
	opt := `expiry-time="` + time.Now().Add(time.Duration(in.Hours)*time.Hour).In(sshdLocation).Format("200601021504") + `"`
	if in.From != "" {
		opt += `,from="` + in.From + `"`
	}
	line := opt + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) + " " + accessMark + hex.EncodeToString(id) + " " + in.Name
	x, ok := accessOf(line)
	if !ok {
		return none, errf("ssh_invalid_key", "key")
	}
	return x, accessWrite(append(lines, line))
}

func (a *Agent) accessRevoke(_ context.Context, in rpc.SupportRevoke) (any, error) {
	if !reAccessID.MatchString(in.ID) {
		return nil, errf("not_found", "id")
	}
	a.supportMu.Lock()
	defer a.supportMu.Unlock()
	lines, _, err := accessLines()
	if err != nil {
		return nil, err
	}
	keep := []string{}
	for _, l := range lines {
		if x, ok := accessOf(l); !ok || x.ID != in.ID {
			keep = append(keep, l)
		}
	}
	if len(keep) == len(lines) {
		return nil, errf("not_found", "id")
	}
	return rpc.Empty{}, accessWrite(keep)
}

// ---- disk quotas ----------------------------------------------------------------------

var (
	procMounts  = "/proc/mounts"
	reHomeMount = regexp.MustCompile(`^/home[1-9][0-9]?$`)
)

// quotaMounts tells for each partition with homes whether disk quotas work.
func quotaMounts() []rpc.QuotaMount {
	b, _ := os.ReadFile(procMounts)
	at := map[string]rpc.QuotaMount{} // the last mount on a path is the visible one
	home, order := "/", []string{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 4 || f[1] != "/" && f[1] != "/home" && !reHomeMount.MatchString(f[1]) {
			continue
		}
		if f[1] == "/home" {
			home = "/home"
		} else if f[1] != "/" && !slices.Contains(order, f[1]) {
			order = append(order, f[1])
		}
		o := strings.Split(f[3], ",")
		at[f[1]] = rpc.QuotaMount{Mount: f[1], Type: f[2], Supported: f[2] == "ext4" || f[2] == "xfs", On: slices.Contains(o, "usrquota") || slices.Contains(o, "uquota")}
	}
	out := []rpc.QuotaMount{}
	for _, m := range append([]string{home}, order...) {
		if x, ok := at[m]; ok {
			out = append(out, x)
		}
	}
	return out
}

func (a *Agent) quotaState(context.Context, rpc.Empty) (rpc.QuotaState, error) {
	return rpc.QuotaState{Mounts: quotaMounts()}, nil
}

// quotaSetup runs the installer's step again, outside the agent's sandbox.
func (a *Agent) quotaSetup(ctx context.Context, _ rpc.Empty) (rpc.QuotaSetup, error) {
	if a.Cfg.NoSystemd {
		return rpc.QuotaSetup{}, errf("not_available", "needs systemd")
	}
	o, err := supportCmd(ctx, "systemd-run", "--quiet", "--pipe", "--wait", "--collect", "-p", "RuntimeMaxSec=1500", compatBin, "quota-setup")
	if err != nil {
		return rpc.QuotaSetup{}, errf("action_failed", "%s", tail(o+err.Error()))
	}
	out := rpc.QuotaSetup{Log: strings.TrimSpace(o)}
	for _, m := range quotaMounts() {
		out.Reboot = out.Reboot || m.Supported && !m.On
	}
	return out, nil
}
