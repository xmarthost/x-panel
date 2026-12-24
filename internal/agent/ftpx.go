// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

// More of FTP: quota changes, space used, live sessions, and the lock that
// goes with a suspended account.

func init() {
	for _, m := range []string{rpc.MFTPQuota, rpc.MFTPUsage, rpc.MFTPSessions, rpc.MFTPKill, rpc.MFTPAnonGet, rpc.MFTPAnonSet} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"user", false}
	}
}

func (a *Agent) ftpxRoutes() map[string]handler {
	return map[string]handler{
		rpc.MFTPQuota:    bind(a.ftpQuota),
		rpc.MFTPUsage:    bind(a.ftpUsage),
		rpc.MFTPSessions: bind(a.ftpSessions),
		rpc.MFTPKill:     bind(a.ftpKill),
		rpc.MFTPAnonGet:  bind(a.ftpAnonGet),
		rpc.MFTPAnonSet:  bind(a.ftpAnonSet),
	}
}

func (a *Agent) ftpQuota(ctx context.Context, p rpc.FTPAccount) (rpc.Empty, error) {
	if !reFTPLogin.MatchString(p.Login) {
		return rpc.Empty{}, errf("invalid_ftp_login", "%s", p.Login)
	}
	if p.QuotaMB < 0 {
		return rpc.Empty{}, errf("invalid_quota", "%d", p.QuotaMB)
	}
	if err := a.ownsAny(ftpDomain(p.Login), p.User, kindWeb); err != nil {
		return rpc.Empty{}, err
	}
	n := "" // an empty value takes the limit away
	if p.QuotaMB > 0 {
		n = strconv.FormatInt(p.QuotaMB, 10)
	}
	defer a.lock("ftp")()
	_, err := run(ctx, nil, a.pureArgs("usermod", p.Login, "-N", n)...)
	return rpc.Empty{}, err
}

const ftpUsageMaxFiles = 300000

// ftpUsage adds up the files below directories of the account's home. The
// walk stays inside the home (os.Root) and stops at a file or time limit;
// a directory it could not finish is left out of the answer.
func (a *Agent) ftpUsage(ctx context.Context, p rpc.FTPUsageReq) (rpc.FTPUsage, error) {
	out := rpc.FTPUsage{Bytes: map[string]int64{}}
	e, err := a.home(p.User)
	if err != nil {
		return out, err
	}
	if len(p.Dirs) > 1000 {
		return out, errf("invalid_path", "too many directories")
	}
	root, err := openHome(e)
	if err != nil {
		return out, err
	}
	defer root.Close()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	files := 0
	for _, d := range p.Dirs {
		if _, done := out.Bytes[d]; done {
			continue
		}
		dir, err := validate.FTPDir(d)
		if err != nil {
			return out, errf(err.Error(), "%q", d)
		}
		if dir == "" {
			dir = "."
		}
		var sum int64
		err = fs.WalkDir(root.FS(), filepath.ToSlash(dir), func(_ string, de fs.DirEntry, err error) error {
			if files++; files > ftpUsageMaxFiles {
				return context.DeadlineExceeded
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || !de.Type().IsRegular() {
				return nil
			}
			if fi, err := de.Info(); err == nil {
				sum += fi.Size()
			}
			return nil
		})
		if err == nil {
			out.Bytes[d] = sum
		}
	}
	return out, nil
}

// parseFTPWho reads "pure-ftpwho -s": pid|acct|time|state|file|peer|local|port|current|total|%|bandwidth.
// A "|" in a file name is written as "\|".
func parseFTPWho(out string) []rpc.FTPSession {
	l := []rpc.FTPSession{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.ReplaceAll(strings.TrimSpace(line), `\|`, "\x00"), "|")
		if len(f) < 6 {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(f[0]))
		if err != nil || pid <= 1 {
			continue
		}
		sec, _ := strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
		l = append(l, rpc.FTPSession{PID: pid, Login: strings.TrimSpace(f[1]), Seconds: sec, State: strings.TrimSpace(f[3]),
			File: strings.ReplaceAll(f[4], "\x00", "|"), Peer: strings.TrimSpace(f[5])})
	}
	return l
}

func (a *Agent) ftpSessions(ctx context.Context, p rpc.AccountRef) (rpc.FTPSessions, error) {
	out := rpc.FTPSessions{Sessions: []rpc.FTPSession{}}
	if _, err := a.home(p.User); err != nil {
		return out, err
	}
	if !have("pure-ftpwho") {
		return out, errf("not_installed", "pure-ftpwho")
	}
	// it exits with an error when nobody ever connected since the start
	txt, _ := run(ctx, nil, "pure-ftpwho", "-s", "-H")
	for _, s := range parseFTPWho(txt) {
		if s.Login == p.User || (reFTPLogin.MatchString(s.Login) && a.ownsNow(ftpDomain(s.Login), p.User)) {
			out.Sessions = append(out.Sessions, s)
		}
	}
	return out, nil
}

// ownsNow reports whether the domain is registered to the account; unlike
// ownsAny it never adopts a name.
func (a *Agent) ownsNow(name, owner string) bool {
	for _, k := range allKinds {
		if e, ok, err := a.readOwner(k, name); err == nil && ok && e.Owner == owner {
			return true
		}
	}
	return false
}

func (a *Agent) ftpKill(ctx context.Context, p rpc.FTPKill) (rpc.Empty, error) {
	l, err := a.ftpSessions(ctx, rpc.AccountRef{User: p.User})
	if err != nil {
		return rpc.Empty{}, err
	}
	for _, s := range l.Sessions {
		if s.PID != p.PID {
			continue
		}
		// the process id may have been given to something else meanwhile
		if b, err := os.ReadFile("/proc/" + strconv.Itoa(p.PID) + "/comm"); err != nil || !strings.HasPrefix(string(b), "pure-ftpd") {
			return rpc.Empty{}, nil
		}
		if err := syscall.Kill(p.PID, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
			return rpc.Empty{}, errf("internal", "%v", err)
		}
		return rpc.Empty{}, nil
	}
	return rpc.Empty{}, errf("not_found", "ftp session %d", p.PID)
}

const ftpLockPrefix = "!"

// setFTPLock locks or frees every virtual FTP login of a uid. They are not
// system users, so locking the account's own password does not stop them.
func (a *Agent) setFTPLock(ctx context.Context, uid int, lock bool) error {
	defer a.lock("ftp")()
	b, err := os.ReadFile(a.L.FTPPasswd)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	txt, changed := lockFTPLines(string(b), uid, lock)
	if !changed {
		return nil
	}
	if err := writeAtomic(a.L.FTPPasswd, []byte(txt), 0o600, -1, -1); err != nil {
		return err
	}
	_, err = run(ctx, nil, "pure-pw", "mkdb", a.L.FTPPDB, "-f", a.L.FTPPasswd)
	return err
}

func lockFTPLines(txt string, uid int, lock bool) (string, bool) {
	id, changed := strconv.Itoa(uid), false
	lines := strings.Split(txt, "\n")
	for i, l := range lines {
		f := strings.Split(l, ":") // login:hash:uid:gid:...
		if len(f) < 4 || f[2] != id || strings.HasPrefix(f[1], ftpLockPrefix) == lock {
			continue
		}
		if lock {
			f[1] = ftpLockPrefix + f[1]
		} else {
			f[1] = strings.TrimPrefix(f[1], ftpLockPrefix)
		}
		lines[i], changed = strings.Join(f, ":"), true
	}
	return strings.Join(lines, "\n"), changed
}
