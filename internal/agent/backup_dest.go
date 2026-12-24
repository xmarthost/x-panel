// SPDX-License-Identifier: Apache-2.0

package agent

// Additional destinations of the backups: "restic copy" from the repository of
// an account on this server to one with the same password somewhere else, and
// reading from there again. The way to the target adapters is internal/backup.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/backup"
)

// probeRepo is the repository the test of a destination uses.
const probeRepo = "xpanel-check"

func (a *Agent) backupDestRoutes() map[string]handler {
	return map[string]handler{
		rpc.MBackupCopy:  bind(a.backupCopy),
		rpc.MBackupProbe: bind(a.backupProbe),
	}
}

// destRepo is the environment of restic for one repository at a destination,
// without the password.
func (a *Agent) destRepo(name string, t rpc.BackupTarget) ([]string, error) {
	bt := backup.Target{Kind: t.Kind, Path: t.Path, Host: t.Host, User: t.User, Port: t.Port, Endpoint: t.Endpoint, Bucket: t.Bucket, Region: t.Region}
	repo, err := bt.RepoURL(name)
	if err != nil {
		return nil, errf("invalid_backup_target", "%v", err)
	}
	if t.Kind == backup.KindLocal {
		// root writes there: never into a home (links), never into the backups themselves
		p := filepath.Clean(t.Path)
		own := filepath.Clean(a.Cfg.BackupRepo)
		if p == "/" || p == own || strings.HasPrefix(p+"/", own+"/") || strings.HasPrefix(own+"/", p+"/") {
			return nil, errf("invalid_backup_target", "%s", p)
		}
		for _, b := range a.homeBases() {
			if strings.HasPrefix(p+"/", b+"/") {
				return nil, errf("invalid_backup_target", "%s", p)
			}
		}
	}
	env := []string{"RESTIC_REPOSITORY=" + repo, "RESTIC_CACHE_DIR=" + a.resticCache, "PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/root"}
	return append(env, bt.Env(backup.Creds{S3AccessKey: t.AccessKey, S3SecretKey: t.SecretKey})...), nil
}

// destRun runs restic for a destination; the exit status 10 means "there is
// no repository".
func (a *Agent) destRun(ctx context.Context, env []string, t rpc.BackupTarget, stdin []byte, args ...string) (string, int, error) {
	if t.Kind == backup.KindSFTP {
		args = append([]string{"-o", "sftp.args=-oBatchMode=yes -oConnectTimeout=20 -oStrictHostKeyChecking=accept-new"}, args...)
	}
	cmd := exec.CommandContext(ctx, a.Cfg.ResticBin, args...)
	cmd.Env = env
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, serr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &serr
	err := cmd.Run()
	if err == nil {
		return out.String(), 0, nil
	}
	code := -1
	var xe *exec.ExitError
	if errors.As(err, &xe) {
		code = xe.ExitCode()
	}
	msg := lastLines(serr.String(), 5)
	for _, v := range []string{t.AccessKey, t.SecretKey} {
		if len(v) >= 4 {
			msg = strings.ReplaceAll(msg, v, "[redacted]")
		}
	}
	return out.String(), code, errf("backup_target_failed", "%s", strings.TrimSpace(msg))
}

// passwordOf takes the password entry out of the environment of the local repository.
func passwordOf(env []string) string {
	for _, v := range env {
		if strings.HasPrefix(v, "RESTIC_PASSWORD=") || strings.HasPrefix(v, "RESTIC_PASSWORD_FILE=") {
			return v
		}
	}
	return ""
}

// sourceEnv is the environment for reading backups: of this server, or of a destination.
func (a *Agent) sourceEnv(user string, from *rpc.BackupTarget) ([]string, error) {
	env, err := a.resticEnv(user)
	if err != nil || from == nil {
		return env, err
	}
	d, err := a.destRepo(user, *from)
	if err != nil {
		return nil, err
	}
	return append(d, passwordOf(env)), nil
}

func (a *Agent) backupCopy(ctx context.Context, p rpc.BackupCopy) (rpc.Empty, error) {
	if _, err := a.home(p.User); err != nil {
		return rpc.Empty{}, err
	}
	pol := backup.Retention{Last: p.Policy.Last, Daily: p.Policy.Daily, Weekly: p.Policy.Weekly, Monthly: p.Policy.Monthly, Yearly: p.Policy.Yearly}
	forget, err := pol.ForgetArgs()
	if err != nil {
		return rpc.Empty{}, errf("invalid_retention", "%v", err)
	}
	src, err := a.resticEnv(p.User)
	if err != nil {
		return rpc.Empty{}, err
	}
	env, err := a.destRepo(p.User, p.Target)
	if err != nil {
		return rpc.Empty{}, err
	}
	if _, err := os.Stat(filepath.Join(a.Cfg.BackupRepo, p.User, "config")); err != nil {
		return rpc.Empty{}, errf("no_backup", "%s", p.User)
	}
	pw := passwordOf(src)
	env = append(env, pw, "RESTIC_FROM_REPOSITORY="+filepath.Join(a.Cfg.BackupRepo, p.User), strings.Replace(pw, "RESTIC_", "RESTIC_FROM_", 1))
	defer a.lock("backup-" + p.User)()
	if _, code, err := a.destRun(ctx, env, p.Target, nil, "cat", "config"); code == 10 {
		if _, _, err = a.destRun(ctx, env, p.Target, nil, "init", "--copy-chunker-params"); err != nil {
			return rpc.Empty{}, err
		}
	} else if err != nil {
		return rpc.Empty{}, err
	}
	if _, _, err := a.destRun(ctx, env, p.Target, nil, "copy"); err != nil {
		return rpc.Empty{}, err
	}
	_, _, err = a.destRun(ctx, env, p.Target, nil, forget...)
	return rpc.Empty{}, err
}

// backupProbe writes a small backup to the destination, reads it back and
// removes it again.
func (a *Agent) backupProbe(ctx context.Context, p rpc.BackupTarget) (rpc.Empty, error) {
	env, err := a.destRepo(probeRepo, p)
	if err != nil {
		return rpc.Empty{}, err
	}
	env = append(env, "RESTIC_PASSWORD=xpanel-check-only") // nothing of value is in there
	defer a.lock("backup-probe")()
	if _, code, err := a.destRun(ctx, env, p, nil, "cat", "config"); code == 10 {
		if _, _, err = a.destRun(ctx, env, p, nil, "init"); err != nil {
			return rpc.Empty{}, err
		}
	} else if err != nil {
		return rpc.Empty{}, err
	}
	const text = "xPanel checks this destination\n"
	if _, _, err := a.destRun(ctx, env, p, []byte(text), "backup", "--stdin", "--stdin-filename", "check.txt"); err != nil {
		return rpc.Empty{}, err
	}
	out, _, err := a.destRun(ctx, env, p, nil, "dump", "latest", "/check.txt")
	if err != nil {
		return rpc.Empty{}, err
	}
	if out != text {
		return rpc.Empty{}, errf("backup_target_failed", "the file read back is not the one written")
	}
	_, _, err = a.destRun(ctx, env, p, nil, "forget", "--prune", "--group-by", "", "--keep-last", "1")
	return rpc.Empty{}, err
}

// backupSpace refuses a backup when the disk of the repositories is too full.
func (a *Agent) backupSpace(minMB int64, minPct int) error {
	if minMB <= 0 && minPct <= 0 {
		return nil
	}
	dir := a.Cfg.BackupRepo
	for dir != "/" {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		dir = filepath.Dir(dir)
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return fmt.Errorf("free space of %s: %w", dir, err)
	}
	free, total := int64(st.Bavail)*int64(st.Bsize), int64(st.Blocks)*int64(st.Bsize)
	if free < minMB<<20 || total > 0 && free*100/total < int64(minPct) {
		return errf("backup_no_space", "%d MB free", free>>20)
	}
	return nil
}
