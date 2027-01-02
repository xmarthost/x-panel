// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// Remote pull: fetch an archive from another server over SFTP (scp -s) with
// argv only. The remote path is validated strictly and SFTP mode is forced,
// so the remote side never expands it in a shell.

var (
	ErrRemoteInvalid = errors.New("xfer_remote_invalid")
	ErrRemoteBlocked = errors.New("xfer_remote_blocked")
)

type Remote struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	RemotePath string `json:"remote_path"`
	Auth       string `json:"auth"` // key | password
	// Escalate is how a login that is not root becomes root: sudo, su or "".
	Escalate string `json:"escalate,omitempty"`
}

var (
	hostRe  = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	userRe  = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)
	rpathRe = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]+$`)
)

// Validate checks the shape of a remote spec (not reachability).
func (r *Remote) Validate() error {
	r.Host = strings.TrimSpace(strings.Trim(r.Host, "[]"))
	if r.Port == 0 {
		r.Port = 22
	}
	if ip := net.ParseIP(r.Host); ip == nil && !hostRe.MatchString(r.Host) {
		return errf(ErrRemoteInvalid, "host")
	}
	if r.Port < 1 || r.Port > 65535 {
		return errf(ErrRemoteInvalid, "port")
	}
	if !userRe.MatchString(r.User) {
		return errf(ErrRemoteInvalid, "user")
	}
	if len(r.RemotePath) > 1024 || !rpathRe.MatchString(r.RemotePath) || strings.Contains(r.RemotePath, "..") || strings.Contains(r.RemotePath, "//") {
		return errf(ErrRemoteInvalid, "remote_path")
	}
	if !strings.HasSuffix(r.RemotePath, ".tar.gz") && !strings.HasSuffix(r.RemotePath, ".tgz") && !strings.HasSuffix(r.RemotePath, ".tar") {
		return errf(ErrRemoteInvalid, "remote_path must be a .tar.gz, .tgz or .tar archive")
	}
	if r.Auth != "key" && r.Auth != "password" {
		return errf(ErrRemoteInvalid, "auth")
	}
	if r.Escalate != "" && r.Escalate != "sudo" && r.Escalate != "su" {
		return errf(ErrRemoteInvalid, "escalate")
	}
	return nil
}

// Resolver is net.DefaultResolver in production (tests replace it).
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// blockedIP reports addresses a pull must never reach (SSRF guard):
// loopback, link-local (incl. cloud metadata), unspecified, multicast and,
// unless allowPrivate, RFC1918/ULA/CGNAT ranges.
func blockedIP(ip net.IP, allowPrivate bool) bool {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() ||
		ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 0 {
		return true
	}
	if !allowPrivate {
		if ip.IsPrivate() {
			return true
		}
		_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
		if cgnat.Contains(ip) {
			return true
		}
	}
	return false
}

// ResolveSafe resolves the host and returns one permitted IP to connect to
// (pinning it defeats DNS rebinding between check and connect).
func ResolveSafe(ctx context.Context, res Resolver, host string, allowPrivate bool) (string, error) {
	if ip := net.ParseIP(host); ip != nil {
		if blockedIP(ip, allowPrivate) {
			return "", errf(ErrRemoteBlocked, "address not allowed")
		}
		return ip.String(), nil
	}
	addrs, err := res.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return "", errf(ErrRemoteInvalid, "host does not resolve")
	}
	for _, a := range addrs {
		if blockedIP(a.IP, allowPrivate) {
			return "", errf(ErrRemoteBlocked, "host resolves to a forbidden address")
		}
	}
	return addrs[0].IP.String(), nil
}

// ScpArgv builds the argv for fetching r.RemotePath from the pinned ip into
// dest. keyFile is used for key auth; for password auth the caller runs the
// argv under `sshpass -e` with SSHPASS in the environment (never argv).
func ScpArgv(r Remote, ip, keyFile, knownHosts, dest string, timeoutSec int) []string {
	host := ip
	if strings.Contains(ip, ":") {
		host = "[" + ip + "]"
	}
	argv := append([]string{"scp", "-s", "-q", "-P", strconv.Itoa(r.Port)}, sshOptions(r, keyFile, knownHosts, timeoutSec)...)
	return append(argv, "--", r.User+"@"+host+":"+r.RemotePath, dest)
}

func sshOptions(r Remote, keyFile, knownHosts string, timeoutSec int) []string {
	o := []string{
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile=" + knownHosts,
		"-o", "ConnectTimeout=" + strconv.Itoa(timeoutSec),
		"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=4",
		"-o", "HostKeyAlias=" + r.Host,
	}
	if r.Auth == "key" {
		return append(o, "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "PasswordAuthentication=no", "-i", keyFile)
	}
	return append(o, "-o", "PubkeyAuthentication=no", "-o", "PreferredAuthentications=password,keyboard-interactive", "-o", "NumberOfPasswordPrompts=1")
}

// AsRoot wraps a command for a login that is not root. The password of sudo
// or su is read from standard input.
func AsRoot(how, command string) string {
	q := "'" + strings.ReplaceAll(command, "'", `'\''`) + "'"
	switch how {
	case "sudo":
		return "sudo -S -p '' -- /bin/sh -c " + q
	case "su":
		return "su root -s /bin/sh -c " + q
	}
	return command
}

// Commands run on the other server. They are fixed; the only variable part is
// an account name that Pack has checked.
const (
	// ScanCommand describes a server that has the commands of cPanel: one line
	// for each fact, and "file:KEY=value" for the account files.
	ScanCommand = `echo; echo "XPHOST $(hostname)"; echo "XPVER $(head -c 40 /usr/local/cpanel/version 2>/dev/null)"; w=/usr/local/cpanel/bin/whmapi1; ` +
		`if [ -d /var/cpanel/users ]; then echo XPUSERS; cd /var/cpanel/users && grep -H -E '^(DNS[0-9]*|PLAN|OWNER|IP)=' -- * 2>/dev/null; cd /; fi; ` +
		`if [ -x $w ]; then echo "XPACCT $($w --output=json listaccts want=user,diskused,suspended 2>/dev/null | tr -d '\n')"; ` +
		`echo "XPPKG $($w --output=json listpkgs 2>/dev/null | tr -d '\n')"; ` +
		`for l in white black; do echo "XPHULK$l $($w --output=json read_cphulk_records list_name=$l 2>/dev/null | tr -d '\n')"; done; fi; ` +
		`sed -n '/^[a-z]/s/^/XPRES /p' /var/cpanel/resellers 2>/dev/null; echo "XPSQL $(mysql --version 2>/dev/null | head -n 1)"; rpm -qa --qf 'XPEA %{NAME} %{VERSION}\n' 'ea-*' 2>/dev/null; echo XPEND`
	packPrefix = "/home/xpanel-xfer."
)

var (
	packUserRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	packOutRe  = regexp.MustCompile(`(?m)^XPDIR (/home/xpanel-xfer\.[A-Za-z0-9]{8})$`)
	packAtRe   = regexp.MustCompile(`(?m)^XPAT ([0-9]{9,11})$`)
	packSumRe  = regexp.MustCompile(`(?m)^XPSUM ([0-9]{1,18}) ([0-9a-f]{64})$`)
)

// PackOptions change how the other server packs an account.
type PackOptions struct {
	// MailSince packs only the messages that arrived since then (seconds since 1970).
	MailSince   int64 `json:"mail_since,omitempty"`
	SkipHome    bool  `json:"skip_home,omitempty"`
	LowPriority bool  `json:"low_priority,omitempty"`
}

// PackCommand lets the other server write an account archive into a new
// private directory, whose name it prints.
func PackCommand(user string, o PackOptions) (string, error) {
	if !packUserRe.MatchString(user) {
		return "", errf(ErrRemoteInvalid, "account")
	}
	if o.MailSince > 0 {
		return mailCommand(user, o.MailSince), nil
	}
	nice, flags := "", "--skipbwdata --skiplogs "
	if o.LowPriority {
		nice = "nice -n 19 "
	}
	if o.SkipHome {
		flags += "--skiphomedir "
	}
	return `umask 077; echo; d=$(mktemp -d ` + packPrefix + `XXXXXXXX) || exit 3; echo "XPDIR $d"; echo "XPAT $(date +%s)"; ` +
		nice + `/scripts/pkgacct ` + flags + user + ` "$d" 2>&1; f="$d/cpmove-` + user + `.tar.gz"; ` +
		`[ -s "$f" ] || exit 4; echo "XPSUM $(stat -c %s "$f") $(sha256sum < "$f" | cut -c1-64)"`, nil
}

// PackDir finds the directory in the output of PackCommand.
func PackDir(out string) string {
	if m := packOutRe.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

// PackTime finds when the other server began, by its own clock.
func PackTime(out string) int64 {
	if m := packAtRe.FindStringSubmatch(out); m != nil {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return n
	}
	return 0
}

// PackNone is what the other server says when there is no newer mail.
func PackNone(out string) bool { return packNoneRe.MatchString(out) }

var packNoneRe = regexp.MustCompile(`(?m)^XPNONE$`)

// mailCommand packs the messages that arrived since then, in the layout of an
// archive. Only mailboxes with a file for each message can be completed so.
func mailCommand(user string, since int64) string {
	return `umask 077; echo; d=$(mktemp -d ` + packPrefix + `XXXXXXXX) || exit 3; echo "XPDIR $d"; f="$d/cpmove-` + user + `.tar.gz"; ` +
		`h=$(getent passwd ` + user + ` | cut -d: -f6); [ -d "$h/mail" ] && cd "$h" || { echo XPNONE; exit 0; }; ` +
		`find mail -type f \( -path '*/cur/*' -o -path '*/new/*' \) -newermt @` + strconv.FormatInt(since, 10) + ` -print0 > "$d/list"; ` +
		`[ -s "$d/list" ] || { echo XPNONE; exit 0; }; echo "Messages since then: $(tr -cd '\0' < "$d/list" | wc -c)"; ` +
		`tar --null --no-recursion --ignore-failed-read --transform 's,^,cpmove-` + user + `/homedir/,' -czf "$f" -T "$d/list"; ` +
		`[ -s "$f" ] || exit 4; echo "XPSUM $(stat -c %s "$f") $(sha256sum < "$f" | cut -c1-64)"`
}

// Live is what the other server does when its account works here: DNS, mail
// and visitors go on to this server and nobody signs in there any more.
type Live struct {
	User      string   `json:"user"`
	Domain    string   `json:"domain"`
	From      string   `json:"from"` // the address the account has there
	To        string   `json:"to"`
	NS        []string `json:"ns"`
	DNS       bool     `json:"dns"`
	Suspended bool     `json:"suspended"` // its logins are off already
}

var liveStepRe = regexp.MustCompile(`^XPSTEP ([a-z]+) ([0-9]+)$`)

// LiveStep reads the line that ends a step: its name and its exit status.
func LiveStep(line string) (name string, ok, is bool) {
	m := liveStepRe.FindStringSubmatch(line)
	if m == nil {
		return "", false, false
	}
	return m[1], m[2] == "0", true
}

// LiveCommand is that as one command. This panel has the plain form of
// xferpoint, a WHM server does the same with two calls of xfertool. Only a WHM
// server can pass on its visitors.
func LiveCommand(o Live) (string, error) {
	ip := func(v string) bool {
		a := net.ParseIP(v)
		return a != nil && a.To4() != nil && !strings.Contains(v, ":")
	}
	if !packUserRe.MatchString(o.User) || !hostRe.MatchString(o.Domain) || !ip(o.To) || o.From != "" && !ip(o.From) {
		return "", errf(ErrRemoteInvalid, "account")
	}
	for _, n := range o.NS {
		if !hostRe.MatchString(n) {
			return "", errf(ErrRemoteInvalid, "name server")
		}
	}
	ns := strings.Join(o.NS, " ")
	c := `echo; u=` + o.User + `; to=` + o.To + `; t=/scripts/xfertool; w=/usr/local/cpanel/bin/whmapi1; x=0; [ -d /usr/local/xpanel ] && x=1; `
	if o.DNS {
		c += `if [ $x = 1 ]; then /scripts/xferpoint $u -1 $to ` + o.Domain + ` ` + ns + ` 2>&1; r=$?; else from=` + o.From + `; ` +
			`p=$(awk -v i="$from" '$1==i{print $2; exit}' /var/cpanel/cpnat 2>/dev/null); ` +
			`if [ -z "$from" ]; then echo "The address of the account there is not known."; r=1; else $t --swapip $u "${p:-$from}" $to 2>&1; r=$?; fi; `
		if ns != "" {
			c += `[ $r = 0 ] && { $t --changenameservers $u ` + ns + ` 2>&1; r=$?; }; `
		}
		c += `fi; echo; echo "XPSTEP dns $r"; `
	}
	c += `if grep -qxF ` + o.Domain + ` /etc/remotedomains 2>/dev/null; then echo "The mail of the domain is on another server; its routing was not changed."; r=0; ` +
		`else $t --setupmaildest $u secondary 2>&1; r=$?; fi; echo; echo "XPSTEP mail $r"; ` +
		`if [ $x = 0 ]; then a=$($w set_service_proxy_backends username=$u general=$to 2>&1); case "$a" in *"result: 1"*) r=0;; *) r=1; echo "$a" | tail -n 5;; esac; echo "XPSTEP proxy $r"; fi`
	if !o.Suspended {
		c += `; $t --disallowlogins $u 2>&1; r=$?; echo; echo "XPSTEP logins $r"`
	}
	return c, nil
}

// PackSum finds the size and the SHA-256 of the archive there.
func PackSum(out string) (int64, string) {
	m := packSumRe.FindStringSubmatch(out)
	if m == nil {
		return 0, ""
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	return n, m[2]
}

// CleanCommand removes the directory PackDir returned.
func CleanCommand(dir string) string { return "rm -rf -- " + dir }

var pushNameRe = regexp.MustCompile(`^(?:cpmove-|backup-[0-9.]{10}_[0-9-]{8}_)([a-z][a-z0-9_]{0,31})\.tar\.gz$`)

// PushPath is where the archive of an account is put on the other server.
func PushPath(archive, user string) (string, error) {
	if m := pushNameRe.FindStringSubmatch(archive); m == nil || m[1] != user {
		return "", errf(ErrRemoteInvalid, "archive")
	}
	return "/home/" + archive, nil
}

// PushCheck looks at the other server before anything is sent.
func PushCheck(user string, size int64) string {
	return `[ -x /scripts/restorepkg ] || { echo XPNO; exit 5; }; [ -e /var/cpanel/users/` + user + ` ] && echo XPTAKEN; ` +
		`[ "$(df -Pk /home | awk 'NR==2 {print $4}')" -gt ` + strconv.FormatInt(size/512+102400, 10) + ` ] || echo XPFULL; echo XPOK`
}

// PushRestore lets the other server make the account, says whether it is
// there, and takes the archive away.
func PushRestore(file, user string, force bool) string {
	f := ""
	if force {
		f = "--force "
	}
	return `chmod 600 ` + file + `; /scripts/restorepkg ` + f + file + ` 2>&1; echo "XPRC $?"; rm -f -- ` + file + `; [ -e /var/cpanel/users/` + user + ` ] && echo XPDONE; true`
}

// PushList makes a mailing list; the members are read from standard input.
func PushList(user string, l MailList, password string) (string, error) {
	n, d, ok := strings.Cut(l.Address, "@")
	if !packUserRe.MatchString(user) || !ok || !pushListRe.MatchString(n) || !okDomain(d) || !pushListRe.MatchString(password) {
		return "", errf(ErrRemoteInvalid, "list")
	}
	priv := "0"
	if l.Private {
		priv = "1"
	}
	return `/usr/local/cpanel/bin/uapi --user=` + user + ` Email add_list list=` + n + ` domain=` + d + ` password=` + password + ` private=` + priv + ` 2>&1 | grep -q 'status: 1' || exit 6; ` +
		`/usr/local/cpanel/3rdparty/mailman/bin/add_members -r - -w n -a n ` + n + `_` + d + ` >/dev/null`, nil
}

var pushListRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ScpToArgv is ScpArgv in the other direction.
func ScpToArgv(r Remote, ip, keyFile, knownHosts, src, dest string, timeoutSec int) []string {
	r.RemotePath = dest
	a := ScpArgv(r, ip, keyFile, knownHosts, src, timeoutSec)
	n := len(a)
	a[n-1], a[n-2] = a[n-2], a[n-1]
	return a
}

// SSHArgv builds the argv that runs one of the commands above.
func SSHArgv(r Remote, ip, keyFile, knownHosts, command string, timeoutSec int) []string {
	argv := append([]string{"ssh", "-T", "-p", strconv.Itoa(r.Port)}, sshOptions(r, keyFile, knownHosts, timeoutSec)...)
	return append(argv, "-l", r.User, "--", ip, command)
}

// RemoteAccount is an account of the other server.
type RemoteAccount struct {
	Username  string   `json:"username"`
	Domain    string   `json:"domain"`
	Domains   []string `json:"domains,omitempty"` // the other domains
	Plan      string   `json:"plan"`
	Owner     string   `json:"owner"`
	IP        string   `json:"ip,omitempty"`
	DiskMB    int64    `json:"disk_mb"` // -1 = not known
	Suspended bool     `json:"suspended,omitempty"`
	Reseller  bool     `json:"reseller,omitempty"`
	ACLs      []string `json:"acls,omitempty"` // what the reseller may do there; none = not known
}

// RemoteInfo is what ScanCommand says about a server.
type RemoteInfo struct {
	Host     string                       `json:"host"`
	Version  string                       `json:"version"`
	Accounts []RemoteAccount              `json:"accounts"`
	Packages []map[string]string          `json:"packages"`
	EA       map[string]string            `json:"ea"`   // packages of EasyApache with their versions
	SQL      string                       `json:"sql"`  // what "mysql --version" says
	Hulk     map[string]map[string]string `json:"hulk"` // white, black: address -> comment
}

// ParseScan reads the output of ScanCommand.
func ParseScan(out string) RemoteInfo {
	in := RemoteInfo{Accounts: []RemoteAccount{}, Packages: []map[string]string{}, EA: map[string]string{}, Hulk: map[string]map[string]string{}}
	at := map[string]int{}
	flag := func(v any) bool { s := fmt.Sprint(v); return s == "1" || s == "true" }
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		k, v, _ := strings.Cut(l, " ")
		switch k {
		case "XPHOST":
			if hostRe.MatchString(v) {
				in.Host = v
			}
		case "XPVER":
			in.Version = strings.TrimPrefix(v, "11.")
		case "XPSQL":
			if len(v) < 200 {
				in.SQL = v
			}
		case "XPRES":
			u, acls, _ := strings.Cut(v, ":")
			if i, ok := at[strings.TrimSpace(u)]; ok {
				in.Accounts[i].Reseller = true
				for _, a := range strings.Split(acls, ",") {
					if a = strings.TrimSpace(a); a != "" && len(a) < 64 {
						in.Accounts[i].ACLs = append(in.Accounts[i].ACLs, a)
					}
				}
			}
		case "XPEA":
			if n, ver, ok := strings.Cut(v, " "); ok && strings.HasPrefix(n, "ea-") {
				in.EA[n] = ver
			}
		case "XPACCT":
			var r struct {
				Data struct {
					Acct []struct {
						User      string `json:"user"`
						Disk      any    `json:"diskused"`
						Suspended any    `json:"suspended"`
					} `json:"acct"`
				} `json:"data"`
			}
			_ = json.Unmarshal([]byte(v), &r)
			for _, a := range r.Data.Acct {
				if i, ok := at[a.User]; ok {
					in.Accounts[i].DiskMB, in.Accounts[i].Suspended = sizeMB(fmt.Sprint(a.Disk)), flag(a.Suspended)
				}
			}
		case "XPPKG":
			var r struct {
				Data struct {
					Pkg []map[string]any `json:"pkg"`
				} `json:"data"`
			}
			_ = json.Unmarshal([]byte(v), &r)
			for _, p := range r.Data.Pkg {
				m := map[string]string{}
				for k, v := range p {
					if v != nil {
						m[k] = fmt.Sprint(v)
					}
				}
				if m["name"] != "" {
					in.Packages = append(in.Packages, m)
				}
			}
		case "XPHULKwhite", "XPHULKblack":
			var r struct {
				Data struct {
					List map[string]any `json:"ips_in_list"`
				} `json:"data"`
			}
			_ = json.Unmarshal([]byte(v), &r)
			m := map[string]string{}
			for ip, note := range r.Data.List {
				m[ip] = ""
				if note != nil {
					m[ip] = fmt.Sprint(note)
				}
			}
			in.Hulk[strings.TrimPrefix(k, "XPHULK")] = m
		default:
			accountLine(&in, at, l)
		}
	}
	return in
}

// sizeMB reads the sizes of listaccts: 794M, 2.1G, 512K, none.
func sizeMB(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "none" {
		return 0
	}
	f, err := strconv.ParseFloat(strings.TrimRight(s, "KMGTkmgt"), 64)
	if err != nil {
		return -1
	}
	switch s[len(s)-1] {
	case 'K', 'k':
		f /= 1024
	case 'G', 'g':
		f *= 1024
	case 'T', 't':
		f *= 1 << 20
	}
	return int64(math.Ceil(f))
}

func accountLine(in *RemoteInfo, at map[string]int, l string) {
	user, kv, ok := strings.Cut(l, ":")
	k, v, ok2 := strings.Cut(kv, "=")
	if !ok || !ok2 || !packUserRe.MatchString(user) || user == "root" || user == "system" || user == "nobody" || len(v) > 253 {
		return
	}
	i, seen := at[user]
	if !seen {
		i = len(in.Accounts)
		at[user] = i
		in.Accounts = append(in.Accounts, RemoteAccount{Username: user, DiskMB: -1})
	}
	a := &in.Accounts[i]
	switch {
	case k == "DNS":
		a.Domain = strings.ToLower(v)
	case strings.HasPrefix(k, "DNS"):
		a.Domains = append(a.Domains, strings.ToLower(v))
	case k == "PLAN":
		a.Plan = v
	case k == "OWNER":
		a.Owner = v
	case k == "IP":
		a.IP = v
	}
}
