// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What security software reads: failed logins of the panel, the log of every
// site by its name, and whether the brute-force protection is on.

const (
	LoginLog  = Base + "/logs/login_log"
	LoginFile = "/var/log/xpanel/api/login_log" // the panel does not run as root and writes here
	hulkOn    = Var + "/hulkd/enabled"
	domlogs   = "/var/log/apache2/domlogs"
	siteLogs  = "/var/log/xpanel/domlogs"
	loginMax  = 20 << 20
)

func loginLog() error {
	if _, err := os.Lstat(p(LoginLog)); err == nil {
		return nil
	}
	return os.Symlink(LoginFile, p(LoginLog))
}

// LoginFailed writes one line about a wrong login. service is whostmgrd,
// cpaneld or webmaild.
func LoginFailed(at time.Time, service, ip, user, reason string) error {
	if !Active() {
		return nil
	}
	word := func(s string) string { // the name comes from the visitor: it must not look like another line or field
		s = strings.Map(func(r rune) rune {
			if r <= ' ' || r > '~' || r == '"' || r == '\\' {
				return -1
			}
			return r
		}, s)
		return orS(s[:min(len(s), 64)], "-")
	}
	name := p(LoginFile)
	if fi, err := os.Stat(name); err == nil && fi.Size() > loginMax {
		if err := os.Rename(name, name+".1"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "[%s] info [%s] %s - %s \"POST /login/?login_only=1 HTTP/1.1\" FAILED LOGIN %s: %s\n", at.Format("2006-01-02 15:04:05 -0700"), service, word(ip), word(user), service, reason)
	return errors.Join(err, f.Close())
}

// linkDomlogs: the log of a site is domlogs/example.com for other software.
func linkDomlogs(l []Account) error {
	if fi, err := os.Lstat(p(domlogs)); err != nil || !fi.IsDir() { // no EasyApache, or not converted yet
		return nil
	}
	keep := []string{}
	for _, a := range l {
		for _, d := range a.Domains {
			if d.Kind == "alias" { // in the log of its site
				continue
			}
			keep = append(keep, d.Name)
			name, to := p(domlogs+"/"+d.Name), siteLogs+"/"+d.Name+".access.log"
			if t, err := os.Readlink(name); err == nil && t == to {
				continue
			}
			if _, err := os.Lstat(name); err == nil {
				continue // of somebody else
			}
			if err := os.Symlink(to, name); err != nil {
				return err
			}
		}
	}
	cleanDomlogs(keep)
	return nil
}

func cleanDomlogs(keep []string) {
	l, _ := os.ReadDir(p(domlogs)) //nolint:errcheck // not there: nothing to remove
	for _, e := range l {
		if t, err := os.Readlink(p(domlogs + "/" + e.Name())); err == nil && !slices.Contains(keep, e.Name()) && filepath.Dir(t) == siteLogs {
			_ = os.Remove(p(domlogs + "/" + e.Name()))
		}
	}
}

func writeHulk(on bool) error {
	if on {
		if _, err := os.Stat(p(hulkOn)); err == nil {
			return nil
		}
		return write(hulkOn, nil, 0o644)
	}
	if err := os.Remove(p(hulkOn)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
