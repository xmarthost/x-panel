// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

var (
	bruteJail    = "/etc/fail2ban/jail.d/xpanel.local"
	bruteCountry = "/var/lib/xpanel/db/country.csv"
	bruteJournal = func(ctx context.Context, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "journalctl", args...)
	}

	reJailPort = regexp.MustCompile(`(?m)^\[sshd\]\n(?:[a-z]+ = .*\n)*?port = ([0-9,]+)$`)
	reCursor   = regexp.MustCompile(`^[A-Za-z0-9=;_-]{10,400}$`)
	reCC       = regexp.MustCompile(`^[A-Z]{2}$`)
)

func init() {
	for _, m := range []string{rpc.MBruteApply, rpc.MBruteScan, rpc.MBruteBan, rpc.MBruteBans, rpc.MBruteClear} {
		gateExempt[m] = "server (brute-force protection; typed settings, addresses checked)"
	}
}

func (a *Agent) bruteRoutes() map[string]handler {
	return map[string]handler{rpc.MBruteApply: bind(a.bruteApply), rpc.MBruteScan: bind(a.bruteScan), rpc.MBruteBan: bind(a.bruteBan),
		rpc.MBruteBans: bind(a.bruteBans), rpc.MBruteClear: bind(a.bruteClear)}
}

func bruteRanges(l []string) ([]svcconf.Range, []string, error) {
	r, n := []svcconf.Range{}, []string{}
	for _, v := range l {
		ip, err := f2bIP(v)
		if err != nil {
			return nil, nil, err
		}
		x, ok := svcconf.ToRange(ip)
		if !ok {
			return nil, nil, errf("invalid_ip", "%s", v)
		}
		r, n = append(r, x), append(n, ip)
	}
	return r, n, nil
}

// bruteCountries reads the blocks of the wanted countries. The panel's own user
// writes the file: only addresses are taken from it.
func bruteCountries(allow, deny []string) (a, d []svcconf.Range, err error) {
	if len(allow)+len(deny) == 0 {
		return
	}
	for _, c := range append(append([]string{}, allow...), deny...) {
		if !reCC.MatchString(c) {
			return nil, nil, errf("bad_params", "unknown country")
		}
	}
	fi, err := os.Lstat(bruteCountry)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, nil, errf("no_countries", "the list of countries is not there")
	}
	f, err := os.Open(bruteCountry)
	if err != nil {
		return nil, nil, errf("no_countries", "the list of countries cannot be read")
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, 256<<20))
	for sc.Scan() {
		p := strings.Split(sc.Text(), ",")
		if len(p) != 3 {
			continue
		}
		in, out := slices.Contains(allow, p[2]), slices.Contains(deny, p[2])
		if !in && !out {
			continue
		}
		x, e1 := netip.ParseAddr(p[0])
		y, e2 := netip.ParseAddr(p[1])
		if e1 != nil || e2 != nil || x.Zone() != "" || y.Zone() != "" || x.Is4() != y.Is4() || x.Is4In6() || y.Is4In6() || y.Less(x) {
			continue
		}
		if in {
			a = append(a, svcconf.Range{From: x, To: y})
		} else {
			d = append(d, svcconf.Range{From: x, To: y})
		}
	}
	return a, d, sc.Err()
}

func bruteSSHPorts(ctx context.Context, jail string) []string {
	out := []string{}
	add := func(p string) {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	t, _ := v11Cmd(ctx, nil, "sshd", "-T")
	for _, l := range strings.Split(t, "\n") {
		if p, ok := strings.CutPrefix(l, "port "); ok {
			add(strings.TrimSpace(p))
		}
	}
	if m := reJailPort.FindStringSubmatch(jail); m != nil && len(out) == 0 {
		for _, p := range strings.Split(m[1], ",") {
			add(p)
		}
	}
	if len(out) == 0 {
		out = []string{"22"}
	}
	return out
}

func (a *Agent) bruteApply(ctx context.Context, p rpc.BruteApply) (rpc.BruteApplied, error) {
	var res rpc.BruteApplied
	if err := p.Conf.Check(); err != nil {
		return res, confErr(err)
	}
	if len(p.Allow)+len(p.Deny) > 20000 || len(p.AllowCC)+len(p.DenyCC) > 300 {
		return res, errf("bad_params", "too many entries")
	}
	allow, names, err := bruteRanges(p.Allow)
	if err != nil {
		return res, err
	}
	deny, _, err := bruteRanges(p.Deny)
	if err != nil {
		return res, err
	}
	okCC, noCC, err := bruteCountries(p.AllowCC, p.DenyCC)
	if err != nil {
		return res, err
	}
	defer a.lock("brute")()

	old, _ := os.ReadFile(bruteJail)
	ssh := bruteSSHPorts(ctx, string(old))
	if _, err := f2bBin(); err != nil {
		res.Status = "not_installed"
	} else {
		res.Status = "done"
		full := strings.Contains(string(old), "\n[dovecot]\n")
		if n := p.Conf.Jails(ssh, full, true, names); n != string(old) {
			back := func() {
				if len(old) > 0 {
					_ = writeAtomic(bruteJail, old, 0o644, 0, 0)
				} else {
					_ = os.Remove(bruteJail)
				}
			}
			if err := writeAtomic(bruteJail, []byte(n), 0o644, 0, 0); err != nil {
				return res, errf("action_failed", "the jails cannot be written")
			}
			if o, err := f2bRun(ctx, "--test"); err != nil {
				back()
				return res, errf("action_failed", "%s", lastLines(o, 2))
			}
			if o, err := v11Cmd(ctx, nil, "systemctl", "restart", "fail2ban"); err != nil {
				back()
				_, _ = v11Cmd(ctx, nil, "systemctl", "restart", "fail2ban")
				return res, errf("action_failed", "%s", lastLines(o, 2))
			}
			res.Changed = true
		}
	}

	if !p.Conf.On {
		deny, noCC = nil, nil
	}
	if nftBin() == "" {
		res.Guard = "unsupported"
		return res, nil
	}
	res.Guard = "done"
	script := svcconf.Guard(svcconf.LoginPorts(ssh), allow, deny, okCC, noCC)
	file := a.netsecDir() + "/guard.nft"
	was, _ := os.ReadFile(file)
	_, lerr := a.nft(ctx, "list", "chain", "inet", "xpanel_guard", "input")
	if string(was) == script && (lerr == nil) == strings.Contains(script, "chain input") {
		return res, nil
	}
	path, err := a.fwWriteScript("guard.new", script)
	if err != nil {
		return res, err
	}
	if o, err := a.nft(ctx, "-f", path); err != nil {
		_ = os.Remove(path)
		return res, errf("fw_apply_failed", "%s", lastLines(o+err.Error(), 2))
	}
	res.Changed = true
	return res, os.Rename(path, file)
}

// ---- failed logins in the journal ------------------------------------------------

var bruteUnits = map[string]string{"sshd.service": "sshd", "ssh.service": "sshd", "dovecot.service": "dovecot", "postfix.service": "postfix",
	"postfix@-.service": "postfix", "pure-ftpd.service": "pure-ftpd"}

// The address is always taken from the part a client cannot write: the name it
// sends may hold anything, also something that looks like an address.
var (
	reFailSSH  = regexp.MustCompile(`^Failed (\S+) for (?:invalid user )?(.*) from ([0-9A-Fa-f.:]+) port \d+(?: ssh2)?$`)
	reFailMail = regexp.MustCompile(`^(imap|pop3|submission|managesieve)-login: .*auth failed, \d+ attempts.*?user=<(.*)>, .*rip=([0-9A-Fa-f.:]+), lip=`)
	reFailSMTP = regexp.MustCompile(`^warning: \S+\[([0-9A-Fa-f.:]+)\]: SASL (\S+) authentication failed:(?:.*, sasl_username=(.*))?`)
	reFailFTP  = regexp.MustCompile(`^\([^()@]*@([0-9A-Fa-f.:]+)\) \[WARNING\] Authentication failed for user \[(.*)\]`)
)

func bruteLine(service, uid, msg string) (f rpc.BruteFailure, ok bool) {
	f.Service = service
	switch service {
	case "sshd":
		if m := reFailSSH.FindStringSubmatch(msg); m != nil && uid == "0" { // programs of an account may write to this unit too
			f.Auth, f.User, f.IP = m[1], m[2], m[3]
		}
	case "dovecot":
		if m := reFailMail.FindStringSubmatch(msg); m != nil {
			f.Auth, f.User, f.IP = m[1], m[2], m[3]
		}
	case "postfix":
		if m := reFailSMTP.FindStringSubmatch(msg); m != nil {
			f.IP, f.Auth, f.User = m[1], "smtp", m[3]
		}
	case "pure-ftpd":
		if m := reFailFTP.FindStringSubmatch(msg); m != nil {
			f.IP, f.User, f.Auth = m[1], m[2], "ftp"
		}
	}
	ip, err := netip.ParseAddr(f.IP)
	if err != nil {
		return f, false
	}
	f.IP = ip.Unmap().String()
	f.User = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, f.User)
	if r := []rune(f.User); len(r) > 200 {
		f.User = string(r[:200])
	}
	return f, true
}

const bruteMax = 5000

func (a *Agent) bruteScan(ctx context.Context, p rpc.BruteScan) (rpc.BruteFailures, error) {
	res := rpc.BruteFailures{Cursor: p.Cursor, Failures: []rpc.BruteFailure{}}
	args := []string{"-o", "json", "--no-pager", "-q", "--output-fields=MESSAGE,_SYSTEMD_UNIT,_UID"}
	if p.Cursor == "" {
		args = append(args, "--since=-10min")
	} else if !reCursor.MatchString(p.Cursor) {
		return res, errf("bad_params", "cursor")
	} else {
		args = append(args, "--after-cursor="+p.Cursor)
	}
	for _, u := range sortedNames(bruteUnits) {
		args = append(args, "_SYSTEMD_UNIT="+u)
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := bruteJournal(ctx, args...)
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return res, errf("action_failed", "the journal cannot be read")
	}
	d, n := json.NewDecoder(out), 0
	for {
		var e struct {
			Cursor string          `json:"__CURSOR"`
			At     string          `json:"__REALTIME_TIMESTAMP"`
			Unit   string          `json:"_SYSTEMD_UNIT"`
			UID    string          `json:"_UID"`
			Msg    json.RawMessage `json:"MESSAGE"`
		}
		if d.Decode(&e) != nil {
			break
		}
		if n++; n > 40*bruteMax || len(res.Failures) >= bruteMax {
			res.More = true
			cancel()
			break
		}
		if reCursor.MatchString(e.Cursor) {
			res.Cursor = e.Cursor
		}
		var msg string
		if json.Unmarshal(e.Msg, &msg) != nil { // not UTF-8: a list of bytes
			var raw []int
			_ = json.Unmarshal(e.Msg, &raw)
			for _, c := range raw {
				msg += string(rune(c & 0x7f))
			}
		}
		if f, ok := bruteLine(bruteUnits[e.Unit], e.UID, msg); ok {
			us, _ := strconv.ParseInt(e.At, 10, 64)
			f.At = us / 1e6
			res.Failures = append(res.Failures, f)
		}
	}
	if err := cmd.Wait(); err != nil && !res.More && n == 0 && p.Cursor != "" {
		res.Cursor = "" // the journal was rotated away: start again
	}
	return res, nil
}

func sortedNames(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// ---- blocked addresses -----------------------------------------------------------

func (a *Agent) bruteBan(ctx context.Context, p rpc.BruteBan) (rpc.F2BActionResult, error) {
	ip, err := f2bIP(p.IP)
	if err != nil || strings.Contains(ip, "/") {
		return rpc.F2BActionResult{}, errf("invalid_ip", "%s", p.IP)
	}
	if x := netip.MustParseAddr(ip); x.IsLoopback() || x.IsUnspecified() {
		return rpc.F2BActionResult{}, errf("invalid_ip", "%s", p.IP)
	}
	jail := svcconf.JailIP
	if p.Day {
		jail = svcconf.JailDay
	}
	if _, err := f2bRun(ctx, "set", jail, "banip", ip); err != nil {
		st, why := f2bErrStatus(err)
		return rpc.F2BActionResult{Status: st, Reason: why}, nil
	}
	return rpc.F2BActionResult{Status: "done"}, nil
}

var reBanTime = regexp.MustCompile(`^(\S+)\s+(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) \+ (-?\d+) =`)

func parseBans(jail, out string) []rpc.BruteBanned {
	l := []rpc.BruteBanned{}
	for _, s := range strings.Split(out, "\n") {
		m := reBanTime.FindStringSubmatch(strings.TrimSpace(s))
		if m == nil {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", m[2], time.Local)
		if _, e := netip.ParseAddr(m[1]); err != nil || e != nil {
			continue
		}
		n, _ := strconv.ParseInt(m[3], 10, 64)
		b := rpc.BruteBanned{Jail: jail, IP: m[1], Since: t.Unix()}
		if n >= 0 {
			b.Until = b.Since + n
		}
		l = append(l, b)
	}
	return l
}

func (a *Agent) bruteBans(ctx context.Context, _ rpc.Empty) (rpc.BruteBans, error) {
	res := rpc.BruteBans{Status: "ok", Bans: []rpc.BruteBanned{}}
	out, err := f2bRun(ctx, "status")
	if err != nil {
		res.Status, _ = f2bErrStatus(err)
		return res, nil
	}
	for _, j := range ParseF2BJailList(out) {
		if !jailRe.MatchString(j) {
			continue
		}
		if o, err := f2bRun(ctx, "get", j, "banip", "--with-time"); err == nil {
			res.Bans = append(res.Bans, parseBans(j, o)...)
		}
	}
	return res, nil
}

func (a *Agent) bruteClear(ctx context.Context, _ rpc.Empty) (rpc.F2BActionResult, error) {
	if _, err := f2bRun(ctx, "unban", "--all"); err != nil {
		st, why := f2bErrStatus(err)
		return rpc.F2BActionResult{Status: st, Reason: why}, nil
	}
	return rpc.F2BActionResult{Status: "done"}, nil
}
