// SPDX-License-Identifier: Apache-2.0

package agent

// v1.2: panel sign-in as root. The API is unprivileged and never sees the
// shadow file; it hands the password to the agent, which asks PAM's own
// helper (unix_chkpwd). That way every hash the distribution uses works
// (sha512crypt on AlmaLinux 9, yescrypt on AlmaLinux 10 and Ubuntu).

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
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
	return rpc.RootVerifyResult{OK: ok}, nil
}

func (a *Agent) rootPassword(ctx context.Context, p rpc.RootPasswordParams) (rpc.Empty, error) {
	if !validRootPassword(p.Password) {
		return rpc.Empty{}, errf("bad_params", "invalid password")
	}
	if _, err := v11Cmd(ctx, []byte("root:"+p.Password+"\n"), "chpasswd"); err != nil {
		return rpc.Empty{}, errf("action_failed", "chpasswd failed")
	}
	return rpc.Empty{}, nil
}

// termRootOpen starts a login shell of root. systemd runs it outside the
// agent's own sandbox, like a login on the console.
func (a *Agent) termRootOpen(ctx context.Context, p rpc.TermRootOpen) (rpc.TermOpenResult, error) {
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
	return a.startTerm("root", "/root", p.Cols, p.Rows, []string{"systemd-run", "--pty", "--quiet", "--collect", "--working-directory=/root",
		"--setenv=TERM=xterm-256color", "--setenv=HOME=/root", "--setenv=USER=root", "--setenv=LOGNAME=root", "--setenv=SHELL=/bin/bash", "/bin/bash", "-l"})
}
