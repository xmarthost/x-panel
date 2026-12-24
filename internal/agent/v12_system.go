// SPDX-License-Identifier: Apache-2.0

package agent

// v1.2 server functions: clock, resolver, reboot, processes, disks, host
// security switches, root's SSH keys, wheel users, Apache status and
// distribution packages. Every argument is validated before it reaches an
// argv or a file; nothing goes through a shell.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/netsec"
	"github.com/xmarthost/x-panel/internal/validate"
)

func init() {
	for m, why := range map[string]string{
		rpc.MTimeGet:       "server (read-only clock state)",
		rpc.MTimeSet:       "server (timedatectl with a zone from the zone list)",
		rpc.MResolverGet:   "server (read-only resolver configuration)",
		rpc.MResolverSet:   "server (validated nameserver addresses)",
		rpc.MReboot:        "server (reboot, no arguments from the caller)",
		rpc.MProcList:      "server (read-only process list)",
		rpc.MDiskInfo:      "server (read-only file system list)",
		rpc.MHostTweaksGet: "server (read-only host switches)",
		rpc.MHostTweaksSet: "server (one switch from a fixed list)",
		rpc.MRootKeysGet:   "server (read-only list of root's keys)",
		rpc.MRootKeysSet:   "server (one parsed public key of root)",
		rpc.MUserdirSet:    "server (accounts and document roots checked, generated file)",
		rpc.MModSecGet:     "server (read-only)", rpc.MModSecRules: "server (read-only)", rpc.MModSecHits: "server (read-only, bounded part of the audit log)",
		rpc.MModSecSet: "server (validated settings and rules, config test before use)", rpc.MModSecVendor: "server (checked rule files below a fixed folder)",
		rpc.MHostAccessGet: "server (read-only list of access rules)",
		rpc.MHostAccessSet: "server (validated ports, addresses and actions)",
		rpc.MWheelGet:      "server (read-only group members)",
		rpc.MWheelSet:      "server (one existing system user in the wheel group)",
		rpc.MApacheStatus:  "server (read-only status from loopback)",
		rpc.MPkgInstall:    "server (distribution packages by validated name)",
		rpc.MPkgRebuildDB:  "server (rpm --rebuilddb)",
		rpc.MProcKill:      "server (administrator only; the owner is checked per process, never PID 1 or the agent)",
		rpc.MProcTrace:     "server (administrator only; the owner is checked, strace for a few seconds)",
	} {
		gateExempt[m] = why
	}
}

func (a *Agent) v12SystemRoutes() map[string]handler {
	return map[string]handler{
		rpc.MTimeGet: bind(a.timeGet), rpc.MTimeSet: bind(a.timeSet),
		rpc.MResolverGet: bind(a.resolverGet), rpc.MResolverSet: bind(a.resolverSet),
		rpc.MReboot: bind(a.reboot), rpc.MProcList: bind(a.procList), rpc.MProcKill: bind(a.procKill), rpc.MProcTrace: bind(a.procTrace),
		rpc.MDiskInfo: bind(a.diskInfo), rpc.MHostTweaksGet: bind(a.hostTweaksGet), rpc.MHostTweaksSet: bind(a.hostTweaksSet),
		rpc.MRootKeysGet: bind(a.rootKeysGet), rpc.MRootKeysSet: bind(a.rootKeysSet),
		rpc.MUserdirSet: bind(a.userdirSet),
		rpc.MModSecGet:  bind(a.modsecGet), rpc.MModSecSet: bind(a.modsecSet), rpc.MModSecVendor: bind(a.modsecVendor),
		rpc.MModSecRules: bind(a.modsecRules), rpc.MModSecHits: bind(a.modsecHits),
		rpc.MHostAccessGet: bind(a.hostAccessGet), rpc.MHostAccessSet: bind(a.hostAccessSet),
		rpc.MWheelGet: bind(a.wheelGet), rpc.MWheelSet: bind(a.wheelSet), rpc.MApacheStatus: bind(a.apacheStatus),
		rpc.MPkgInstall: bind(a.pkgInstall), rpc.MPkgRebuildDB: bind(a.pkgRebuildDB),
	}
}

// Paths (variables for tests).
var (
	zoneinfoDir    = "/usr/share/zoneinfo"
	resolvConf     = "/etc/resolv.conf"
	nmDNSConf      = "/etc/NetworkManager/conf.d/90-xpanel-dns.conf"
	forkBombConf   = "/etc/security/limits.d/90-xpanel-shell.conf"
	sshdPanelConf  = "/etc/ssh/sshd_config.d/00-xpanel-access.conf"
	rootAuthKeys   = "/root/.ssh/authorized_keys"
	smtpNftConf    = "/etc/xpanel/smtp-restrict.nft"
	smtpNftUnit    = "/etc/systemd/system/xpanel-smtp-restrict.service"
	apacheStatusAt = "http://127.0.0.1/server-status?auto"
)

// ---- clock ----------------------------------------------------------------------

// timezones lists the zones of tzdata (zone1970.tab / zone.tab), plus UTC.
func timezones() []string {
	out := []string{"UTC"}
	for _, f := range []string{"zone1970.tab", "zone.tab"} {
		b, err := os.ReadFile(filepath.Join(zoneinfoDir, f))
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(b), "\n") {
			if c := strings.Split(l, "\t"); !strings.HasPrefix(l, "#") && len(c) >= 3 {
				out = append(out, strings.TrimSpace(c[2]))
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

func currentTimezone() string {
	if l, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, z, ok := strings.Cut(l, "zoneinfo/"); ok {
			return z
		}
	}
	return "UTC"
}

func (a *Agent) timeGet(ctx context.Context, _ rpc.Empty) (rpc.TimeInfo, error) {
	z := currentTimezone()
	now := time.Now()
	if loc, err := time.LoadLocation(z); err == nil {
		now = now.In(loc)
	}
	r := rpc.TimeInfo{Now: now.Unix(), Local: now.Format("2006-01-02 15:04:05 MST"), Timezone: z, Timezones: timezones()}
	if out, err := v11Cmd(ctx, nil, "timedatectl", "show"); err == nil {
		r.NTP = strings.Contains(out, "NTP=yes")
		r.Synced = strings.Contains(out, "NTPSynchronized=yes")
	}
	return r, nil
}

func (a *Agent) timeSet(ctx context.Context, p rpc.TimeSetParams) (rpc.TimeInfo, error) {
	if p.Timezone != "" {
		if !slices.Contains(timezones(), p.Timezone) {
			return rpc.TimeInfo{}, errf("invalid_timezone", "unknown time zone")
		}
		if _, err := v11Cmd(ctx, nil, "timedatectl", "set-timezone", p.Timezone); err != nil {
			return rpc.TimeInfo{}, errf("action_failed", "%s", lastLines(err.Error(), 2))
		}
	}
	if p.Sync {
		if _, err := v11Cmd(ctx, nil, "timedatectl", "set-ntp", "true"); err != nil {
			return rpc.TimeInfo{}, errf("action_failed", "%s", lastLines(err.Error(), 2))
		}
		if v11Have("chronyc") {
			_, _ = v11Cmd(ctx, nil, "chronyc", "makestep") // the clock keeps slewing if this fails
		}
	}
	return a.timeGet(ctx, rpc.Empty{})
}

// ---- resolver -------------------------------------------------------------------

// ParseResolvConf reads the nameserver and search lines of a resolv.conf.
func ParseResolvConf(s string) (servers, search []string) {
	servers, search = []string{}, []string{}
	for _, l := range strings.Split(s, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "nameserver":
			servers = append(servers, f[1])
		case "search":
			search = append([]string{}, f[1:]...)
		}
	}
	return servers, search
}

func (a *Agent) resolverGet(ctx context.Context, _ rpc.Empty) (rpc.ResolverConf, error) {
	b, err := os.ReadFile(resolvConf)
	if err != nil && !os.IsNotExist(err) {
		return rpc.ResolverConf{}, errf("action_failed", "resolv.conf cannot be read")
	}
	r := rpc.ResolverConf{Manager: "file"}
	r.Servers, r.Search = ParseResolvConf(string(b))
	if l, err := os.Readlink(resolvConf); err == nil && strings.Contains(l, "systemd") {
		r.Manager = "systemd-resolved"
	} else if strings.Contains(string(b), "NetworkManager") || regularFile(nmDNSConf) {
		r.Manager = "networkmanager"
	}
	return r, nil
}

func (a *Agent) resolverSet(ctx context.Context, p rpc.ResolverSetParams) (rpc.ResolverConf, error) {
	if len(p.Servers) < 1 || len(p.Servers) > 3 || len(p.Search) > 6 {
		return rpc.ResolverConf{}, errf("bad_params", "one to three nameservers are needed")
	}
	for _, s := range p.Servers {
		if ip, err := netip.ParseAddr(s); err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			return rpc.ResolverConf{}, errf("invalid_ip", "invalid nameserver address")
		}
	}
	for _, d := range p.Search {
		if validate.Domain(d) != nil {
			return rpc.ResolverConf{}, errf("invalid_domain", "invalid search domain")
		}
	}
	defer a.lock("resolver")()
	cur, err := a.resolverGet(ctx, rpc.Empty{})
	if err != nil {
		return cur, err
	}
	if cur.Manager == "systemd-resolved" {
		body := "# Written by xPanel\n[Resolve]\nDNS=" + strings.Join(p.Servers, " ") + "\nDomains=" + strings.Join(p.Search, " ") + "\n"
		if err := writeAtomic("/etc/systemd/resolved.conf.d/90-xpanel.conf", []byte(body), 0o644, 0, 0); err != nil {
			return cur, errf("action_failed", "cannot write the resolver configuration")
		}
		if _, err := v11Cmd(ctx, nil, "systemctl", "restart", "systemd-resolved"); err != nil {
			return cur, errf("action_failed", "systemd-resolved did not restart")
		}
		return rpc.ResolverConf{Servers: p.Servers, Search: append([]string{}, p.Search...), Manager: cur.Manager}, nil
	}
	if fi, err := os.Stat(filepath.Dir(filepath.Dir(nmDNSConf))); err == nil && fi.IsDir() {
		// NetworkManager must leave the file alone, or it is overwritten at the next lease
		if err := writeAtomic(nmDNSConf, []byte("# Written by xPanel: /etc/resolv.conf is set in the panel\n[main]\ndns=none\n"), 0o644, 0, 0); err != nil {
			return cur, errf("action_failed", "cannot write the resolver configuration")
		}
		_, _ = v11Cmd(ctx, nil, "systemctl", "reload", "NetworkManager")
	}
	var b strings.Builder
	b.WriteString("# Written by xPanel (Networking Setup, Resolver Configuration)\n")
	if len(p.Search) > 0 {
		b.WriteString("search " + strings.Join(p.Search, " ") + "\n")
	}
	for _, s := range p.Servers {
		b.WriteString("nameserver " + s + "\n")
	}
	if err := writeAtomic(resolvConf, []byte(b.String()), 0o644, 0, 0); err != nil {
		return cur, errf("action_failed", "resolv.conf cannot be written")
	}
	return a.resolverGet(ctx, rpc.Empty{})
}

// ---- reboot ---------------------------------------------------------------------

func (a *Agent) reboot(ctx context.Context, p rpc.RebootParams) (rpc.Empty, error) {
	// a timer of systemd, so that the answer still reaches the browser
	argv := []string{"systemd-run", "--quiet", "--collect", "--on-active=3s", "systemctl", "reboot"}
	if p.Force {
		argv = append(argv, "--force")
	}
	if _, err := v11Cmd(ctx, nil, argv...); err != nil {
		return rpc.Empty{}, errf("action_failed", "%s", lastLines(err.Error(), 2))
	}
	return rpc.Empty{}, nil
}

// ---- processes ------------------------------------------------------------------

// ParsePS parses `ps -eo pid=,user:32=,ni=,pcpu=,pmem=,etimes=,args=`.
func ParsePS(out string) []rpc.Proc {
	ps := []rpc.Proc{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 7 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		cpu, _ := strconv.ParseFloat(f[3], 64)
		mem, _ := strconv.ParseFloat(f[4], 64)
		el, _ := strconv.ParseInt(f[5], 10, 64)
		cmd := strings.Join(f[6:], " ")
		if len(cmd) > 300 {
			cmd = strings.ToValidUTF8(cmd[:300], "") + "…"
		}
		ps = append(ps, rpc.Proc{PID: pid, User: f[1], Nice: f[2], CPU: cpu, Mem: mem, Elapsed: el, Command: cmd})
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].CPU > ps[j].CPU })
	return ps
}

func (a *Agent) procList(ctx context.Context, _ rpc.Empty) (rpc.ProcListResult, error) {
	out, err := v11Cmd(ctx, nil, "ps", "-eo", "pid=,user:32=,ni=,pcpu=,pmem=,etimes=,args=", "--cols", "1000")
	if err != nil {
		return rpc.ProcListResult{}, errf("action_failed", "ps failed")
	}
	return rpc.ProcListResult{Processes: ParsePS(out)}, nil
}

// procUID is the owner of a process (replaced in tests).
var procUID = func(pid int) (int, error) {
	fi, err := os.Stat("/proc/" + strconv.Itoa(pid))
	if err != nil {
		return 0, err
	}
	return int(fi.Sys().(*syscall.Stat_t).Uid), nil
}

var killPID = func(pid int, sig syscall.Signal) error { return syscall.Kill(pid, sig) }

// ownProc checks that the process still belongs to the user the administrator
// saw next to it (PIDs are used again).
func ownProc(p rpc.ProcKillParams) error {
	e, err := lookupUser(p.User)
	if err != nil {
		return errf("not_found", "no such user")
	}
	uid, err := procUID(p.PID)
	if err != nil {
		return errf("not_found", "the process has already ended")
	}
	if p.PID < 2 || p.PID == os.Getpid() || uid != e.uid {
		return errf("refused", "the process does not belong to this user")
	}
	return nil
}

// procTrace shows the system calls of a process for five seconds.
func (a *Agent) procTrace(ctx context.Context, p rpc.ProcKillParams) (rpc.ProcTraceResult, error) {
	if err := ownProc(p); err != nil {
		return rpc.ProcTraceResult{}, err
	}
	bin, err := exec.LookPath("strace")
	if err != nil {
		return rpc.ProcTraceResult{}, errf("strace_missing", "strace is not installed")
	}
	argv := []string{"/usr/bin/timeout", "-s", "INT", "5", bin, "-f", "-tt", "-s", "120", "-p", strconv.Itoa(p.PID)}
	if appxSystemd(a) { // the agent's own sandbox allows no tracing
		argv = append([]string{"/usr/bin/systemd-run", "--quiet", "--collect", "--wait", "--pipe", "--"}, argv...)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) } // detaches cleanly; the process keeps running
	cmd.WaitDelay = 2 * time.Second
	out := &capWriter{}
	cmd.Stdout, cmd.Stderr = out, out
	err = cmd.Run()
	if err != nil && ctx.Err() == nil && out.b.Len() == 0 {
		return rpc.ProcTraceResult{}, errf("action_failed", "the process could not be traced")
	}
	_, gone := procUID(p.PID)
	return rpc.ProcTraceResult{Output: strings.ToValidUTF8(out.b.String(), "?"), Ended: gone != nil}, nil
}

// procKill ends one process, or every process of a user except root.
func (a *Agent) procKill(ctx context.Context, p rpc.ProcKillParams) (rpc.ProcKillResult, error) {
	if p.PID != 0 {
		if err := ownProc(p); err != nil {
			return rpc.ProcKillResult{}, err
		}
		if err := killPID(p.PID, syscall.SIGKILL); err != nil {
			return rpc.ProcKillResult{}, errf("action_failed", "the process could not be ended")
		}
		return rpc.ProcKillResult{Killed: 1}, nil
	}
	e, err := lookupUser(p.User)
	if err != nil {
		return rpc.ProcKillResult{}, errf("not_found", "no such user")
	}
	if e.uid == 0 {
		return rpc.ProcKillResult{}, errf("refused", "this would stop the whole server")
	}
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return rpc.ProcKillResult{}, errf("action_failed", "cannot read the process list")
	}
	n := 0
	for _, d := range ents {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid < 2 {
			continue
		}
		if uid, err := procUID(pid); err == nil && uid == e.uid && killPID(pid, syscall.SIGKILL) == nil {
			n++
		}
	}
	return rpc.ProcKillResult{Killed: n}, nil
}

// ---- disks ----------------------------------------------------------------------

var pseudoFS = map[string]bool{"tmpfs": true, "devtmpfs": true, "squashfs": true, "efivarfs": true, "ramfs": true, "iso9660": true}

// ParseDF joins `df -PT -B1` and `df -PTi`.
func ParseDF(blocks, inodes string) []rpc.Filesystem {
	in := map[string][2]uint64{}
	row := func(l string) (f []string, mount string, ok bool) {
		f = strings.Fields(l)
		if len(f) < 7 || f[0] == "Filesystem" {
			return nil, "", false
		}
		return f, strings.Join(f[6:], " "), true
	}
	num := func(s string) uint64 { n, _ := strconv.ParseUint(s, 10, 64); return n }
	for _, l := range strings.Split(inodes, "\n") {
		if f, m, ok := row(l); ok {
			in[m] = [2]uint64{num(f[2]), num(f[3])}
		}
	}
	out := []rpc.Filesystem{}
	for _, l := range strings.Split(blocks, "\n") {
		f, m, ok := row(l)
		if !ok || pseudoFS[f[1]] {
			continue
		}
		out = append(out, rpc.Filesystem{Device: f[0], Type: f[1], Mount: m, Size: num(f[2]), Used: num(f[3]), Avail: num(f[4]),
			Inodes: in[m][0], InodesUsed: in[m][1]})
	}
	return out
}

var reDisk = regexp.MustCompile(`^(sd[a-z]+|vd[a-z]+|xvd[a-z]+|nvme\d+n\d+|mmcblk\d+|md\d+|dm-\d+)$`)

type diskCount struct{ ios, rd, wr uint64 }

func readDiskStats() map[string]diskCount {
	out := map[string]diskCount{}
	b, _ := os.ReadFile("/proc/diskstats")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 10 || !reDisk.MatchString(f[2]) {
			continue
		}
		n := func(i int) uint64 { v, _ := strconv.ParseUint(f[i], 10, 64); return v }
		out[f[2]] = diskCount{ios: n(3) + n(7), rd: n(5) * 512, wr: n(9) * 512}
	}
	return out
}

func (a *Agent) diskInfo(ctx context.Context, _ rpc.Empty) (rpc.DiskInfoResult, error) {
	// df exits 1 when a single mount cannot be read; the rest is still valid
	blocks, err := v11Cmd(ctx, nil, "df", "-PT", "-B1")
	if err != nil && blocks == "" {
		return rpc.DiskInfoResult{}, errf("action_failed", "df failed")
	}
	inodes, _ := v11Cmd(ctx, nil, "df", "-PTi")
	r := rpc.DiskInfoResult{Filesystems: ParseDF(blocks, inodes), IO: []rpc.DiskIO{}}
	one := readDiskStats()
	const wait = 500 * time.Millisecond
	select {
	case <-time.After(wait):
	case <-ctx.Done():
		return r, ctx.Err()
	}
	for d, n := range readDiskStats() {
		o := one[d]
		per := func(x, y uint64) float64 { return float64(x-y) / wait.Seconds() }
		r.IO = append(r.IO, rpc.DiskIO{Device: d, TPS: per(n.ios, o.ios), ReadPerSec: per(n.rd, o.rd), WritePerSec: per(n.wr, o.wr), ReadTotal: n.rd, WrittenTotal: n.wr})
	}
	sort.Slice(r.IO, func(i, j int) bool { return r.IO[i].Device < r.IO[j].Device })
	return r, nil
}

// ---- host switches --------------------------------------------------------------

var (
	compilerBins   = []string{"/usr/bin/gcc", "/usr/bin/cc", "/usr/bin/c++", "/usr/bin/g++", "/usr/bin/clang", "/usr/bin/as", "/usr/bin/ld"}
	tracerouteBins = []string{"/usr/bin/traceroute", "/usr/bin/tracepath", "/usr/sbin/mtr", "/usr/bin/mtr"}
)

// realBins resolves symlinks (cc -> gcc) and drops what is not installed.
func realBins(paths []string) []string {
	out := []string{}
	for _, p := range paths {
		if r, err := filepath.EvalSymlinks(p); err == nil && regularFile(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func othersMayRun(bins []string) bool {
	for _, b := range bins {
		if fi, err := os.Stat(b); err == nil && fi.Mode().Perm()&0o001 != 0 {
			return true
		}
	}
	return false
}

// sshdEffective reads one setting of the running configuration (sshd -T).
func sshdEffective(ctx context.Context) map[string]string {
	out, err := v11Cmd(ctx, nil, "sshd", "-T")
	m := map[string]string{}
	if err != nil {
		return m
	}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, " "); ok {
			m[k] = v
		}
	}
	return m
}

func (a *Agent) hostTweaksGet(ctx context.Context, _ rpc.Empty) (rpc.HostTweaksResult, error) {
	cc, tr := realBins(compilerBins), realBins(tracerouteBins)
	sc := sshdEffective(ctx)
	compilers := rpc.HostTweak{Key: rpc.TweakCompilers, On: othersMayRun(cc), Available: len(cc) > 0, Programs: programModes(cc)}
	in := groupMembers(compilerGroup)
	for _, u := range shellUsers() {
		if in[u] {
			compilers.Allowed = append(compilers.Allowed, u)
		} else {
			compilers.Users = append(compilers.Users, u)
		}
	}
	return rpc.HostTweaksResult{Tweaks: []rpc.HostTweak{
		compilers,
		{Key: rpc.TweakTraceroute, On: othersMayRun(tr), Available: len(tr) > 0, Programs: programModes(tr)},
		{Key: rpc.TweakForkBomb, On: regularFile(forkBombConf), Available: true},
		{Key: rpc.TweakSMTP, On: regularFile(smtpNftConf), Available: v11Have("nft")},
		{Key: rpc.TweakSSHPassword, On: sc["passwordauthentication"] == "yes", Available: len(sc) > 0},
		{Key: rpc.TweakSSHRootPass, On: sc["permitrootlogin"] != "" && sc["permitrootlogin"] != "no", Available: len(sc) > 0},
	}}, nil
}

// compilerGroup holds the accounts that may run the compilers while everybody
// else may not.
const compilerGroup = "xpanel-compilers"

func programModes(bins []string) []rpc.HostProgram {
	out := []rpc.HostProgram{}
	for _, b := range bins {
		if fi, err := os.Stat(b); err == nil {
			out = append(out, rpc.HostProgram{Path: b, Mode: strconv.FormatUint(uint64(fi.Mode().Perm()), 8)})
		}
	}
	return out
}

func setOthersRun(bins []string, on bool, group string) error {
	gid, mode := 0, os.FileMode(0o755)
	if !on {
		mode = 0o750
		if group != "" {
			g, err := groupID(group)
			if err != nil {
				return err
			}
			gid = g
		}
	}
	for _, b := range bins {
		if err := os.Chown(b, 0, gid); err != nil {
			return err
		}
		if err := os.Chmod(b, mode); err != nil {
			return err
		}
	}
	return nil
}

// closedDir remembers which programs are closed to the accounts: an update of
// their package opens them again, and keepClosed closes them.
var closedDir = "/etc/xpanel/closed"

func closedPrograms(key string) ([]string, string) {
	if key == rpc.TweakCompilers {
		return realBins(compilerBins), compilerGroup
	}
	return realBins(tracerouteBins), ""
}

func (a *Agent) setPrograms(ctx context.Context, key string, on bool) error {
	bins, group := closedPrograms(key)
	if group != "" && !on {
		if _, err := groupID(group); err != nil {
			if _, err := v11Cmd(ctx, nil, "groupadd", "-r", "-f", group); err != nil {
				return err
			}
		}
	}
	if err := setOthersRun(bins, on, group); err != nil {
		return err
	}
	mark := filepath.Join(closedDir, key)
	if on {
		if err := os.Remove(mark); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(closedDir, 0o755); err != nil {
		return err
	}
	return writeAtomic(mark, nil, 0o644, 0, 0)
}

func (a *Agent) keepClosed(ctx context.Context) {
	for _, key := range []string{rpc.TweakCompilers, rpc.TweakTraceroute} {
		func() {
			defer a.lock("host-tweaks")()
			if !regularFile(filepath.Join(closedDir, key)) {
				return
			}
			if bins, _ := closedPrograms(key); othersMayRun(bins) {
				if err := a.setPrograms(ctx, key, false); err != nil {
					a.Log.Warn("closed programs", "key", key, "err", err)
				}
			}
		}()
	}
}

// compilerUser lets one account run the compilers, or no longer.
func compilerUser(ctx context.Context, user string, on bool) error {
	if !slices.Contains(shellUsers(), user) {
		return errf("not_found", "no such user")
	}
	if _, err := v11Cmd(ctx, nil, "groupadd", "-r", "-f", compilerGroup); err != nil {
		return err
	}
	if groupMembers(compilerGroup)[user] == on {
		return nil
	}
	how := "-d"
	if on {
		how = "-a"
	}
	_, err := v11Cmd(ctx, nil, "gpasswd", how, user, compilerGroup)
	return err
}

// shellUsers are the ordinary users of the server; the programs of an account
// without a login shell run as that user too.
func shellUsers() []string {
	out := []string{}
	b, _ := os.ReadFile("/etc/passwd")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, ":"); len(f) >= 7 {
			if uid, _ := strconv.Atoi(f[2]); uid >= 1000 && uid < 65534 {
				out = append(out, f[0])
			}
		}
	}
	sort.Strings(out)
	return out
}

const forkBombLimits = `# Written by xPanel: limits for the shells of hosting accounts
@xpanel-users soft nproc 100
@xpanel-users hard nproc 200
@xpanel-users soft nofile 1024
@xpanel-users hard nofile 4096
@xpanel-users hard core 0
`

// smtpRules lets only root, the mail server and the mailing list manager
// open connections to port 25 of other machines.
func smtpRules(uids []string) string {
	return "table inet xpanel_smtp\ndelete table inet xpanel_smtp\ntable inet xpanel_smtp {\n\tchain output {\n\t\ttype filter hook output priority 0; policy accept;\n" +
		"\t\toifname \"lo\" accept\n\t\tmeta skuid { " + strings.Join(uids, ", ") + " } accept\n\t\ttcp dport { 25, 465, 587 } reject with tcp reset\n\t}\n}\n"
}

// nftUnit loads one table of the panel at every start of the server.
func nftUnit(what, conf, table string) string {
	return "[Unit]\nDescription=xPanel: " + what + "\nAfter=network-pre.target nftables.service\nBefore=network-online.target\n\n" +
		"[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/usr/sbin/nft -f " + conf + "\nExecStop=-/usr/sbin/nft delete table inet " + table + "\n\n" +
		"[Install]\nWantedBy=multi-user.target\n"
}

// nftLoad checks, stores and loads a table; empty rules take it away.
func (a *Agent) nftLoad(ctx context.Context, conf, unitFile, what, table, rules string) error {
	unit := filepath.Base(unitFile)
	if rules == "" {
		_, _ = v11Cmd(ctx, nil, "systemctl", "disable", "--now", unit)
		for _, f := range []string{conf, unitFile} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		_, err := v11Cmd(ctx, nil, "systemctl", "daemon-reload")
		return err
	}
	old, rerr := os.ReadFile(conf)
	if err := writeAtomic(conf, []byte(rules), 0o644, 0, 0); err != nil {
		return err
	}
	if _, err := v11Cmd(ctx, nil, "nft", "-c", "-f", conf); err != nil {
		if rerr == nil {
			_ = writeAtomic(conf, old, 0o644, 0, 0)
		} else {
			_ = os.Remove(conf)
		}
		return err
	}
	if err := writeAtomic(unitFile, []byte(nftUnit(what, conf, table)), 0o644, 0, 0); err != nil {
		return err
	}
	if _, err := v11Cmd(ctx, nil, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if _, err := v11Cmd(ctx, nil, "systemctl", "enable", "--now", unit); err != nil {
		return err
	}
	// a unit that ran before does not run again; the file replaces the table at once
	_, err := v11Cmd(ctx, nil, "nft", "-f", conf)
	return err
}

func (a *Agent) smtpRestrict(ctx context.Context, on bool) error {
	rules := ""
	if on {
		uids := []string{"0"}
		for _, u := range []string{"postfix", "exim", "mlmmj", "mailman", "rspamd"} {
			if e, err := lookupUser(u); err == nil {
				uids = append(uids, strconv.Itoa(e.uid))
			}
		}
		rules = smtpRules(uids)
	}
	return a.nftLoad(ctx, smtpNftConf, smtpNftUnit, "only the mail server may send mail to other servers", "xpanel_smtp", rules)
}

// ---- Host Access Control ----------------------------------------------------------

var (
	accessList = "/etc/xpanel/host-access.json"
	accessConf = "/etc/xpanel/host-access.nft"
	accessUnit = "/etc/systemd/system/xpanel-host-access.service"
)

func (a *Agent) hostAccessGet(context.Context, rpc.Empty) (rpc.HostAccess, error) {
	r := rpc.HostAccess{Available: v11Have("nft"), Rules: []netsec.HostRule{}}
	b, err := os.ReadFile(accessList)
	if err == nil {
		err = json.Unmarshal(b, &r.Rules)
	}
	if err != nil && !os.IsNotExist(err) {
		return r, errf("action_failed", "the access rules cannot be read")
	}
	return r, nil
}

func (a *Agent) hostAccessSet(ctx context.Context, p rpc.HostAccessSetParams) (rpc.HostAccess, error) {
	defer a.lock("host-access")()
	if !v11Have("nft") {
		return rpc.HostAccess{}, errf("not_installed", "nftables is not installed")
	}
	if len(p.Rules) > netsec.MaxHostRules {
		return rpc.HostAccess{}, errf("bad_params", "too many rules")
	}
	list, rules := []netsec.HostRule{}, ""
	for _, r := range p.Rules {
		c, err := netsec.CleanHostRule(r)
		if err != nil {
			return rpc.HostAccess{}, errf("bad_params", "%v", err)
		}
		list = append(list, c)
	}
	if len(list) > 0 {
		var err error
		if rules, err = netsec.RenderHost(list); err != nil {
			return rpc.HostAccess{}, errf("bad_params", "%v", err)
		}
	}
	if err := a.nftLoad(ctx, accessConf, accessUnit, "Host Access Control", netsec.HostTable, rules); err != nil {
		return rpc.HostAccess{}, errf("action_failed", "%s", lastLines(err.Error(), 2))
	}
	b, _ := json.MarshalIndent(list, "", " ")
	if err := writeAtomic(accessList, b, 0o600, 0, 0); err != nil {
		return rpc.HostAccess{}, err
	}
	return a.hostAccessGet(ctx, rpc.Empty{})
}

// sshdSet writes the panel's sshd snippet. It sorts first, and sshd uses the
// first value it reads. The old snippet comes back when sshd rejects the new one.
func (a *Agent) sshdSet(ctx context.Context, key, val string) error {
	old, rerr := os.ReadFile(sshdPanelConf)
	set := map[string]string{}
	for _, l := range strings.Split(string(old), "\n") {
		if f := strings.Fields(l); len(f) == 2 && !strings.HasPrefix(l, "#") {
			set[f[0]] = f[1]
		}
	}
	set[key] = val
	if key == "PasswordAuthentication" {
		set["KbdInteractiveAuthentication"] = val
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b := "# Written by xPanel (Security Center)\n"
	for _, k := range keys {
		b += k + " " + set[k] + "\n"
	}
	if err := writeAtomic(sshdPanelConf, []byte(b), 0o600, 0, 0); err != nil {
		return err
	}
	if _, err := v11Cmd(ctx, nil, "sshd", "-t"); err != nil {
		if rerr == nil {
			_ = writeAtomic(sshdPanelConf, old, 0o600, 0, 0)
		} else {
			_ = os.Remove(sshdPanelConf)
		}
		return err
	}
	if _, err := v11Cmd(ctx, nil, "systemctl", "reload", "sshd"); err != nil {
		_, err = v11Cmd(ctx, nil, "systemctl", "reload", "ssh") // Debian family
		return err
	}
	return nil
}

func (a *Agent) hostTweaksSet(ctx context.Context, p rpc.HostTweakSetParams) (rpc.HostTweaksResult, error) {
	defer a.lock("host-tweaks")()
	var err error
	switch p.Key {
	case rpc.TweakCompilers:
		err = a.setPrograms(ctx, p.Key, p.On)
	case rpc.TweakTraceroute:
		err = a.setPrograms(ctx, p.Key, p.On)
	case rpc.TweakCompilerFor:
		err = compilerUser(ctx, p.User, p.On)
	case rpc.TweakForkBomb:
		if p.On {
			err = writeAtomic(forkBombConf, []byte(forkBombLimits), 0o644, 0, 0)
		} else if err = os.Remove(forkBombConf); os.IsNotExist(err) {
			err = nil
		}
	case rpc.TweakSMTP:
		err = a.smtpRestrict(ctx, p.On)
	case rpc.TweakSSHPassword:
		if !p.On && len(readRootKeys()) == 0 {
			return rpc.HostTweaksResult{}, errf("no_root_key", "root has no SSH key: switching passwords off would lock you out")
		}
		err = a.sshdSet(ctx, "PasswordAuthentication", map[bool]string{true: "yes", false: "no"}[p.On])
	case rpc.TweakSSHRootPass:
		if !p.On {
			if w, werr := a.wheelGet(ctx, rpc.Empty{}); werr != nil || len(w.Members) == 0 {
				return rpc.HostTweaksResult{}, errf("no_wheel_user", "no wheel user exists: switching root logins off would lock you out")
			}
		}
		err = a.sshdSet(ctx, "PermitRootLogin", map[bool]string{true: "yes", false: "no"}[p.On])
	default:
		return rpc.HostTweaksResult{}, errf("bad_params", "unknown switch")
	}
	if re := (*rpc.Error)(nil); errors.As(err, &re) {
		return rpc.HostTweaksResult{}, err
	}
	if err != nil {
		return rpc.HostTweaksResult{}, errf("action_failed", "%s", lastLines(err.Error(), 2))
	}
	return a.hostTweaksGet(ctx, rpc.Empty{})
}

// ---- root's SSH keys ------------------------------------------------------------

type rootKeyLine struct {
	line string
	key  rpc.RootKey
}

func readRootKeys() []rootKeyLine {
	out := []rootKeyLine{}
	b, _ := os.ReadFile(rootAuthKeys)
	for _, l := range strings.Split(string(b), "\n") {
		k, c, _, _, err := ssh.ParseAuthorizedKey([]byte(l))
		if err != nil {
			continue
		}
		out = append(out, rootKeyLine{l, rpc.RootKey{Fingerprint: ssh.FingerprintSHA256(k), Type: k.Type(), Comment: c}})
	}
	return out
}

func (a *Agent) rootKeysGet(_ context.Context, _ rpc.Empty) (rpc.RootKeysResult, error) {
	r := rpc.RootKeysResult{Keys: []rpc.RootKey{}}
	for _, k := range readRootKeys() {
		r.Keys = append(r.Keys, k.key)
	}
	return r, nil
}

func (a *Agent) rootKeysSet(ctx context.Context, p rpc.RootKeysSetParams) (rpc.RootKeysResult, error) {
	defer a.lock("root-keys")()
	b, err := os.ReadFile(rootAuthKeys)
	if err != nil && !os.IsNotExist(err) {
		return rpc.RootKeysResult{}, errf("action_failed", "root's keys cannot be read")
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	switch {
	case p.Add != "" && p.Remove == "":
		k, c, opts, rest, err := ssh.ParseAuthorizedKey([]byte(p.Add))
		if err != nil || len(opts) > 0 || len(strings.TrimSpace(string(rest))) > 0 {
			return rpc.RootKeysResult{}, errf("invalid_ssh_key", "this is not one public key")
		}
		for _, x := range readRootKeys() {
			if x.key.Fingerprint == ssh.FingerprintSHA256(k) {
				return rpc.RootKeysResult{}, errf("key_exists", "the key is already there")
			}
		}
		c = strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return -1
			}
			return r
		}, c)
		lines = append(lines, strings.TrimSpace(strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))+" "+c))
	case p.Remove != "" && p.Add == "":
		n := len(lines)
		for _, x := range readRootKeys() {
			if x.key.Fingerprint == p.Remove {
				lines = slices.DeleteFunc(lines, func(l string) bool { return l == x.line })
			}
		}
		if len(lines) == n {
			return rpc.RootKeysResult{}, errf("not_found", "no such key")
		}
		if len(readRootKeys()) == 1 && sshdEffective(ctx)["passwordauthentication"] == "no" {
			return rpc.RootKeysResult{}, errf("no_root_key", "this is the last key and password logins are off")
		}
	default:
		return rpc.RootKeysResult{}, errf("bad_params", "add or remove one key")
	}
	if err := os.MkdirAll(filepath.Dir(rootAuthKeys), 0o700); err != nil {
		return rpc.RootKeysResult{}, errf("action_failed", "root's .ssh directory cannot be created")
	}
	out := ""
	if len(lines) > 0 {
		out = strings.Join(lines, "\n") + "\n"
	}
	if err := writeAtomic(rootAuthKeys, []byte(out), 0o600, 0, 0); err != nil {
		return rpc.RootKeysResult{}, errf("action_failed", "root's keys cannot be written")
	}
	return a.rootKeysGet(ctx, rpc.Empty{})
}

// ---- wheel ----------------------------------------------------------------------

func wheelGroup() string {
	if _, err := groupID("wheel"); err == nil {
		return "wheel"
	}
	return "sudo"
}

func (a *Agent) wheelGet(_ context.Context, _ rpc.Empty) (rpc.WheelResult, error) {
	g := wheelGroup()
	r := rpc.WheelResult{Group: g, Members: []string{}, Users: []string{}}
	mem := groupMembers(g)
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return r, errf("action_failed", "users cannot be read")
	}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 7 || f[0] == "root" {
			continue
		}
		uid, _ := strconv.Atoi(f[2])
		shell := f[6] != "" && !strings.HasSuffix(f[6], "nologin") && !strings.HasSuffix(f[6], "/false")
		switch {
		case mem[f[0]]:
			r.Members = append(r.Members, f[0])
		case uid >= 1000 && uid != 65534 && shell:
			r.Users = append(r.Users, f[0])
		}
	}
	sort.Strings(r.Members)
	sort.Strings(r.Users)
	return r, nil
}

func (a *Agent) wheelSet(ctx context.Context, p rpc.WheelSetParams) (rpc.WheelResult, error) {
	cur, err := a.wheelGet(ctx, rpc.Empty{})
	if err != nil {
		return cur, err
	}
	from := cur.Users
	argv := []string{"gpasswd", "-a", p.User, cur.Group}
	if !p.Member {
		from, argv[1] = cur.Members, "-d"
	}
	if !slices.Contains(from, p.User) {
		return cur, errf("not_found", "no such user")
	}
	if _, err := v11Cmd(ctx, nil, argv...); err != nil {
		return cur, errf("action_failed", "%s", lastLines(err.Error(), 2))
	}
	return a.wheelGet(ctx, rpc.Empty{})
}

// ---- Apache status --------------------------------------------------------------

func (a *Agent) apacheStatus(ctx context.Context, _ rpc.Empty) (rpc.ApacheStatusResult, error) {
	r := rpc.ApacheStatusResult{Status: "ok", Fields: map[string]string{}}
	if !v11Have("httpd") && !v11Have("apache2") {
		r.Status = "not_installed"
		return r, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(cctx, "GET", apacheStatusAt, nil)
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cl.Do(req)
	if err != nil {
		r.Status = "stopped"
		return r, nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, ": "); ok && len(r.Fields) < 60 {
			if k == "Scoreboard" {
				r.Board = v
			} else {
				r.Fields[k] = v
			}
		}
	}
	if res.StatusCode != 200 || r.Board == "" {
		r.Status, r.Fields = "no_module", map[string]string{}
	}
	return r, nil
}

// ---- distribution packages ------------------------------------------------------

var rePkgName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._-]{0,99}$`)

func (a *Agent) pkgInstall(ctx context.Context, p rpc.PkgInstallParams) (rpc.PkgResult, error) {
	if len(p.Names) == 0 || len(p.Names) > 20 {
		return rpc.PkgResult{}, errf("bad_params", "name one to twenty packages")
	}
	for _, n := range p.Names {
		if !rePkgName.MatchString(n) || strings.HasSuffix(n, ".rpm") || strings.HasSuffix(n, ".deb") {
			return rpc.PkgResult{}, errf("invalid_package", "invalid package name")
		}
	}
	mgr, bin := updManager()
	defer a.lock("system-updates")()
	var argv []string
	switch mgr {
	case "dnf":
		argv = append([]string{bin, "-y", "install", "--"}, p.Names...)
	case "apt":
		argv = append([]string{bin, "-y", "install", "--"}, p.Names...)
	default:
		return rpc.PkgResult{Status: "not_installed"}, nil
	}
	out, code, err := updRun(ctx, updApplyTimeout, argv...)
	r := rpc.PkgResult{Status: "ok", Output: lastLines(out, 60)}
	if err != nil || code != 0 {
		r.Status = "failed"
	}
	return r, nil
}

func (a *Agent) pkgRebuildDB(ctx context.Context, _ rpc.Empty) (rpc.PkgResult, error) {
	if !v11Have("rpm") {
		return rpc.PkgResult{Status: "not_installed"}, nil
	}
	defer a.lock("system-updates")()
	if out, err := v11Cmd(ctx, nil, "rpm", "--rebuilddb"); err != nil {
		return rpc.PkgResult{Status: "failed", Output: lastLines(out+"\n"+err.Error(), 20)}, nil
	}
	return rpc.PkgResult{Status: "ok"}, nil
}
