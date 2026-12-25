// SPDX-License-Identifier: Apache-2.0

package agent

// v1.2: panel sign-in as root. The API is unprivileged and never sees the
// shadow file; it hands the password to the agent, which asks PAM's own
// helper (unix_chkpwd). That way every hash the distribution uses works
// (sha512crypt on AlmaLinux 9, yescrypt on AlmaLinux 10 and Ubuntu).

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func init() {
	gateExempt[rpc.MRootVerify] = "server (yes/no answer for the root password, rate limited by the API)"
	gateExempt[rpc.MTermRootOpen] = "server (root shell; the agent checks the root password itself)"
	gateExempt[rpc.MRootPassword] = "server (chpasswd for root only)"
}

func (a *Agent) v12RootRoutes() map[string]handler {
	return map[string]handler{rpc.MTermRootOpen: bind(a.termRootOpen), rpc.MRootVerify: bind(a.rootVerify), rpc.MRootPassword: bind(a.rootPassword)}
}

var chkpwdPaths = []string{"/usr/sbin/unix_chkpwd", "/sbin/unix_chkpwd"}

// checkRootPassword reports whether pw is root's password (replaced in tests).
var checkRootPassword = func(ctx context.Context, pw string) (bool, error) {
	bin := ""
	for _, p := range chkpwdPaths {
		if regularFile(p) {
			bin = p
			break
		}
	}
	if bin == "" {
		return false, errors.New("unix_chkpwd not found")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// "nonull": an account without a password never matches.
	cmd := exec.CommandContext(ctx, bin, "root", "nonull")
	cmd.Stdin = bytes.NewReader(append([]byte(pw), 0))
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case ctx.Err() != nil:
		return false, ctx.Err()
	case errors.As(err, &ee):
		return false, nil
	}
	return false, err
}

func validRootPassword(pw string) bool {
	return pw != "" && len(pw) <= 512 && !strings.ContainsAny(pw, "\x00\r\n")
}

func (a *Agent) rootVerify(ctx context.Context, p rpc.RootVerifyParams) (rpc.RootVerifyResult, error) {
	if !validRootPassword(p.Password) {
		return rpc.RootVerifyResult{}, nil
	}
	ok, err := checkRootPassword(ctx, p.Password)
	if err != nil {
		return rpc.RootVerifyResult{}, errf("action_failed", "the root password could not be checked")
	}
	if !ok {
		return rpc.RootVerifyResult{}, nil
	}
	return rpc.RootVerifyResult{OK: true, Ticket: rootTickets.issue(time.Now())}, nil
}

func (a *Agent) rootPassword(ctx context.Context, p rpc.RootPasswordParams) (rpc.Empty, error) {
	if !validRootPassword(p.Password) {
		return rpc.Empty{}, errf("bad_params", "invalid password")
	}
	if _, err := v11Cmd(ctx, []byte("root:"+p.Password+"\n"), "chpasswd"); err != nil {
		return rpc.Empty{}, errf("action_failed", "chpasswd failed")
	}
	rootTickets.clear()
	return rpc.Empty{}, nil
}

// rootTermIO: methods that work on an open session, which termGet binds to its
// user. term.open is not one of them: it stays for hosting accounts.
var rootTermIO = map[string]bool{rpc.MTermRead: true, rpc.MTermWrite: true, rpc.MTermResize: true, rpc.MTermClose: true}

// ticketStore keeps hashes of the tickets that rootVerify gave out, also in a
// file only root can reach: an update or a restart must not end them.
type ticketStore struct {
	mu   sync.Mutex
	m    map[[32]byte]time.Time
	read bool
}

var rootTicketFile = "/var/lib/xpanel-root/tickets.json" // tests change it

// load and save are called with the lock held.
func (t *ticketStore) load() {
	if t.read {
		return
	}
	t.read = true
	if t.m == nil {
		t.m = map[[32]byte]time.Time{}
	}
	b, err := os.ReadFile(rootTicketFile)
	if err != nil {
		return
	}
	l := map[string]int64{}
	if json.Unmarshal(b, &l) != nil {
		return
	}
	for k, end := range l {
		if h, err := hex.DecodeString(k); err == nil && len(h) == 32 {
			t.m[[32]byte(h)] = time.Unix(end, 0)
		}
	}
}

func (t *ticketStore) save() {
	l := map[string]int64{}
	for k, end := range t.m {
		l[hex.EncodeToString(k[:])] = end.Unix()
	}
	b, err := json.Marshal(l)
	if err != nil || os.MkdirAll(filepath.Dir(rootTicketFile), 0o700) != nil {
		return
	}
	tmp := rootTicketFile + ".new"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, rootTicketFile)
	}
}

var rootTickets ticketStore

const (
	rootTicketLife = 31 * 24 * time.Hour // like the longest login by default
	rootTicketMax  = 200
)

func (t *ticketStore) issue(now time.Time) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	s := hex.EncodeToString(b)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.load()
	var oldest [32]byte
	for k, end := range t.m {
		if now.After(end) {
			delete(t.m, k)
		} else if at, ok := t.m[oldest]; !ok || end.Before(at) {
			oldest = k
		}
	}
	if len(t.m) >= rootTicketMax {
		delete(t.m, oldest)
	}
	t.m[sha256.Sum256([]byte(s))] = now.Add(rootTicketLife)
	t.save()
	return s
}

func (t *ticketStore) valid(s string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.load()
	end, ok := t.m[sha256.Sum256([]byte(s))]
	return ok && now.Before(end)
}

// clear ends all tickets: the root password changed.
func (t *ticketStore) clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.read, t.m = true, map[[32]byte]time.Time{}
	t.save()
}

// termRootOpen starts a login shell of root. systemd runs it outside the
// agent's own sandbox, like a login on the console.
func (a *Agent) termRootOpen(ctx context.Context, p rpc.TermRootOpen) (rpc.TermOpenResult, error) {
	if p.Ticket != "" {
		if !rootTickets.valid(p.Ticket, time.Now()) {
			return rpc.TermOpenResult{}, errf("root_password_needed", "log in again or give the root password")
		}
	} else {
		if !validRootPassword(p.Password) {
			return rpc.TermOpenResult{}, errf("wrong_current_password", "wrong root password")
		}
		ok, err := checkRootPassword(ctx, p.Password)
		if err != nil {
			return rpc.TermOpenResult{}, errf("action_failed", "the root password could not be checked")
		}
		if !ok {
			return rpc.TermOpenResult{}, errf("wrong_current_password", "wrong root password")
		}
	}
	return a.startTerm("root", "/root", p.Cols, p.Rows, []string{"systemd-run", "--pty", "--quiet", "--collect", "--working-directory=/root",
		"--setenv=TERM=xterm-256color", "--setenv=HOME=/root", "--setenv=USER=root", "--setenv=LOGNAME=root", "--setenv=SHELL=/bin/bash", "/bin/bash", "-l"})
}
