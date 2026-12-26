package agent

import (
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/fileops"
	"github.com/xmarthost/x-panel/internal/validate"
)

var (
	rePartID     = regexp.MustCompile(`^[0-9a-f]{24}$`)
	reFullBackup = regexp.MustCompile(`^backup-[0-9]{1,2}\.[0-9]{1,2}\.[0-9]{4}_[0-9]{2}-[0-9]{2}-[0-9]{2}_[a-z0-9_-]+\.tar\.gz$`)
)

func init() {
	for m, key := range map[string]string{rpc.MBackupPart: "user", rpc.MBackupPartRead: "user", rpc.MBackupPartDrop: "user",
		rpc.MBackupDeliver: "user", rpc.MBackupFind: "user", rpc.MDBLoadFile: "owner"} {
		accountField[m] = struct {
			key      string
			optional bool
		}{key, false}
	}
}

func (a *Agent) backupPartRoutes() map[string]handler {
	return map[string]handler{
		rpc.MBackupPart: bind(a.backupPart), rpc.MBackupPartRead: bind(a.backupPartRead), rpc.MBackupPartDrop: bind(a.backupPartDrop),
		rpc.MBackupDeliver: bind(a.backupDeliver), rpc.MBackupFind: bind(a.backupFind), rpc.MDBLoadFile: bind(a.dbLoadFile),
	}
}

// partPath is a root-owned temporary file of one account.
func partPath(user, id string) (string, error) {
	if !rePartID.MatchString(id) || validate.Username(user) != nil {
		return "", errf("bad_params", "id")
	}
	return filepath.Join(xferDir, ".part-"+user+"-"+id), nil
}

func (a *Agent) backupPart(ctx context.Context, p rpc.BackupPart) (rpc.BackupPartData, error) {
	var res rpc.BackupPartData
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	dst, err := partPath(p.User, p.ID)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(xferDir, 0o700); err != nil {
		return res, xferErr(err)
	}
	// what an interrupted download left behind
	if old, _ := filepath.Glob(filepath.Join(xferDir, ".part-*")); len(old) > 0 {
		for _, f := range old {
			if fi, err := os.Lstat(f); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
				_ = os.Remove(f)
			}
		}
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return res, xferErr(err)
	}
	done := false
	defer func() {
		f.Close()
		if !done {
			_ = os.Remove(dst)
		}
	}()
	switch p.Kind {
	case "home":
		// as the account: nothing it could not read itself gets in
		cmd := userCmd(ctx, e, "tar", "-C", e.home, "--exclude=./backup-*_"+p.User+".tar.gz", "--ignore-failed-read", "--warning=no-file-changed", "-czf", "-", ".")
		cmd.Stdout = f
		var stderr strings.Builder
		cmd.Stderr = &stderr
		// 1: a file changed while it was read
		var xe *exec.ExitError
		if err := cmd.Run(); err != nil && !(errors.As(err, &xe) && xe.ExitCode() == 1) {
			return res, errf("backup_failed", "tar: %v %s", err, lastLines(stderr.String(), 2))
		}
	case "db":
		if err := checkOwned(p.User, p.Name, "invalid_db_name"); err != nil {
			return res, err
		}
		bin := mysqlClient("mariadb-dump", "mysqldump")
		if bin == "" {
			return res, errf("not_installed", "mariadb-dump is not installed")
		}
		gz := gzip.NewWriter(f)
		cmd := dumpCmd(ctx, bin, p.Name)
		cmd.Stdout = gz
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return res, errf("xfer_db_export_failed", "%s: %s", p.Name, strings.TrimSpace(lastLines(stderr.String(), 2)))
		}
		if err := gz.Close(); err != nil {
			return res, xferErr(err)
		}
	default:
		return res, errf("bad_params", "kind")
	}
	fi, err := f.Stat()
	if err != nil {
		return res, xferErr(err)
	}
	done, res.Size = true, fi.Size()
	return res, nil
}

func (a *Agent) backupPartRead(_ context.Context, p rpc.BackupPartRead) (rpc.BackupPartData, error) {
	var res rpc.BackupPartData
	src, err := partPath(p.User, p.ID)
	if err != nil {
		return res, err
	}
	f, err := os.Open(src)
	if err != nil {
		return res, errf("not_found", "archive")
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return res, xferErr(err)
	}
	if p.Offset < 0 || p.Offset > fi.Size() {
		return res, errf("bad_params", "offset")
	}
	b, err := io.ReadAll(io.NewSectionReader(f, p.Offset, fileops.MaxChunkBytes))
	if err != nil {
		return res, xferErr(err)
	}
	res.Content, res.Size = base64.StdEncoding.EncodeToString(b), fi.Size()
	return res, nil
}

func (a *Agent) backupPartDrop(_ context.Context, p rpc.BackupPartRead) (rpc.Empty, error) {
	f, err := partPath(p.User, p.ID)
	if err != nil {
		return rpc.Empty{}, err
	}
	if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
		return rpc.Empty{}, xferErr(err)
	}
	return rpc.Empty{}, nil
}

// backupDeliver copies the archive into the home as the account, so its quota
// counts and a planted link leads nowhere the account could not write.
func (a *Agent) backupDeliver(ctx context.Context, p rpc.BackupDeliver) (rpc.Empty, error) {
	e, err := a.home(p.User)
	if err != nil {
		return rpc.Empty{}, err
	}
	src, err := xferPath(p.Archive)
	if err != nil {
		return rpc.Empty{}, err
	}
	if !reFullBackup.MatchString(p.Name) || !strings.HasSuffix(p.Name, "_"+p.User+".tar.gz") {
		return rpc.Empty{}, errf("bad_params", "name")
	}
	f, err := os.Open(src)
	if err != nil {
		return rpc.Empty{}, errf("xfer_archive_not_found", "%s", p.Archive)
	}
	defer f.Close()
	defer os.Remove(src)
	dst := filepath.Join(e.home, p.Name)
	cmd := userCmd(ctx, e, "/bin/sh", "-c", `umask 077; set -C; exec cat > "$1"`, "sh", dst)
	cmd.Stdin = f
	if out, err := cmd.CombinedOutput(); err != nil {
		_, _ = runAs(context.WithoutCancel(ctx), e, "rm", "-f", "--", dst)
		if s := string(out); strings.Contains(s, "quota") || strings.Contains(s, "No space") {
			return rpc.Empty{}, errf("quota_exceeded", "%s", p.Name)
		}
		return rpc.Empty{}, errf("backup_failed", "%v %s", err, lastLines(string(out), 2))
	}
	return rpc.Empty{}, nil
}

func (a *Agent) backupFind(ctx context.Context, p rpc.BackupFind) (rpc.BackupVersions, error) {
	res := rpc.BackupVersions{Versions: []rpc.BackupVersion{}}
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	rel, err := validate.FilePath(p.Path)
	if err != nil || rel == "" || strings.ContainsAny(rel, "*?[]\\") {
		return res, errf("invalid_path", "%q", p.Path)
	}
	env, err := a.resticEnv(p.User)
	if err != nil {
		return res, err
	}
	if _, err := os.Stat(filepath.Join(a.Cfg.BackupRepo, p.User, "config")); err != nil {
		return res, nil
	}
	want := filepath.Join(e.home, rel)
	out, err := a.restic(ctx, env, "find", "--json", want)
	if err != nil {
		return res, err
	}
	res.Versions, err = parseFind(out, want)
	return res, err
}

func parseFind(out, want string) ([]rpc.BackupVersion, error) {
	l := []rpc.BackupVersion{}
	i := strings.Index(out, "[")
	if i < 0 {
		return l, nil
	}
	var found []struct {
		Snapshot string `json:"snapshot"`
		Matches  []struct {
			Path  string `json:"path"`
			Type  string `json:"type"`
			Size  int64  `json:"size"`
			MTime string `json:"mtime"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(out[i:]), &found); err != nil {
		return l, errf("restic_output", "find: %v", err)
	}
	for _, s := range found {
		for _, m := range s.Matches {
			if m.Path == want {
				l = append(l, rpc.BackupVersion{Snapshot: s.Snapshot, Dir: m.Type == "dir", Size: m.Size, ModTime: m.MTime})
				break
			}
		}
	}
	return l, nil
}

// dbLoadFile runs an SQL file as the account's Unix user, through a temporary
// login that reaches this one database.
func (a *Agent) dbLoadFile(ctx context.Context, p rpc.DBLoadFile) (rpc.Empty, error) {
	if err := dbxOwner(p.Owner); err != nil {
		return rpc.Empty{}, err
	}
	if err := checkOwned(p.Owner, p.DB, "invalid_db_name"); err != nil {
		return rpc.Empty{}, err
	}
	e, err := a.home(p.Owner)
	if err != nil {
		return rpc.Empty{}, err
	}
	rel, err := validate.FilePath(p.Path)
	if err != nil || rel == "" {
		return rpc.Empty{}, errf("invalid_path", "%q", p.Path)
	}
	bin := mysqlClient("mariadb", "mysql")
	if bin == "" {
		return rpc.Empty{}, errf("not_installed", "the database client is not installed")
	}
	login, pw, done, err := a.dbLoader(ctx, p.Owner, p.DB)
	if err != nil {
		return rpc.Empty{}, errf("xfer_db_import_failed", "temporary login: %v", err)
	}
	defer done()
	rd := []string{"cat", "--"}
	if strings.HasSuffix(rel, ".gz") {
		rd = []string{"gzip", "-dc", "--"}
	}
	src := userCmd(ctx, e, append(rd, filepath.Join(e.home, rel))...)
	pipe, err := src.StdoutPipe()
	if err != nil {
		return rpc.Empty{}, err
	}
	imp := userCmd(ctx, e, bin, "--no-defaults", "--user="+login, "--database="+p.DB,
		"--local-infile=0", "--binary-mode", "--default-character-set=utf8mb4")
	imp.Args = append(imp.Args, dbClientArgs()...)
	imp.Env = append(imp.Env, "MYSQL_PWD="+pw)
	imp.Stdin = withoutDefiner(pipe)
	var ierr strings.Builder
	imp.Stderr = &ierr
	if err := src.Start(); err != nil {
		return rpc.Empty{}, errf("io_error", "%v", err)
	}
	err = imp.Run()
	if err != nil {
		_ = src.Process.Kill()
	}
	serr := src.Wait()
	if err != nil {
		return rpc.Empty{}, errf("xfer_db_import_failed", "%s: %s", p.DB, strings.ReplaceAll(strings.TrimSpace(lastLines(ierr.String(), 3)), pw, "***"))
	}
	if serr != nil {
		return rpc.Empty{}, errf("bad_archive", "%s", rel)
	}
	return rpc.Empty{}, nil
}
