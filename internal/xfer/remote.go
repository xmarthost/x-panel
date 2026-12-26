// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"context"
	"errors"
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

// Commands run on the other server. They are fixed; the only variable part is
// an account name that Pack has checked.
const (
	// ListCommand prints "file:KEY=value" for the account files of a cPanel server.
	ListCommand = `cd /var/cpanel/users 2>/dev/null && grep -H -E '^(DNS|PLAN|OWNER)=' -- *`
	packPrefix  = "/home/xpanel-xfer."
)

var (
	packUserRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	packOutRe  = regexp.MustCompile(`(?m)^XPDIR (/home/xpanel-xfer\.[A-Za-z0-9]{8})$`)
)

// PackCommand lets the other server write an account archive into a new
// private directory, whose name it prints.
func PackCommand(user string) (string, error) {
	if !packUserRe.MatchString(user) {
		return "", errf(ErrRemoteInvalid, "account")
	}
	return `umask 077; d=$(mktemp -d ` + packPrefix + `XXXXXXXX) || exit 3; echo "XPDIR $d"; ` +
		`/scripts/pkgacct --skipbwdata --skiplogs ` + user + ` "$d" > "$d/log" 2>&1; ` +
		`[ -s "$d/cpmove-` + user + `.tar.gz" ] || { tail -n 3 "$d/log"; exit 4; }`, nil
}

// PackDir finds the directory in the output of PackCommand.
func PackDir(out string) string {
	if m := packOutRe.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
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
	Username string `json:"username"`
	Domain   string `json:"domain"`
	Plan     string `json:"plan"`
	Owner    string `json:"owner"`
}

// ParseAccounts reads the output of ListCommand.
func ParseAccounts(out string) []RemoteAccount {
	at, list := map[string]int{}, []RemoteAccount{}
	for _, l := range strings.Split(out, "\n") {
		user, kv, ok := strings.Cut(strings.TrimSpace(l), ":")
		k, v, ok2 := strings.Cut(kv, "=")
		if !ok || !ok2 || !packUserRe.MatchString(user) || user == "root" || user == "system" || user == "nobody" || len(v) > 253 {
			continue
		}
		i, seen := at[user]
		if !seen {
			i = len(list)
			at[user] = i
			list = append(list, RemoteAccount{Username: user})
		}
		switch k {
		case "DNS":
			list[i].Domain = strings.ToLower(v)
		case "PLAN":
			list[i].Plan = v
		case "OWNER":
			list[i].Owner = v
		}
	}
	return list
}
