// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
	"github.com/xmarthost/x-panel/internal/xfer"
)

// v0.4 xfer (spec §10): account transfer archives. Everything here treats
// an archive strictly as data: names are canonicalised, links leaving the
// root, hard links and device nodes are refused (internal/xfer), homes are
// written through os.Root with the account's uid/gid, SQL dumps are loaded by
// the mysql client running as the account's Unix user with a temporary
// MariaDB login that only holds privileges on the target database.

// xferDir holds archives (root-owned 0700). Variable for tests.
var xferDir = "/var/lib/xpanel/xfer"

// xferRelease is a release of this panel somebody downloaded, not an account
var xferRelease = regexp.MustCompile(`^xpanel-\d+\.\d+\.\d+[A-Za-z0-9.-]*-linux-[a-z0-9]+\.tar\.gz$`)

var xferNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}\.(tar\.gz|tgz|tar)$`)

// Archives that an administrator put into these directories are found too, as
// long as they belong to root and have the usual name.
var (
	xferMore  = []string{"/home", "/root"}
	xferFound = regexp.MustCompile(`^(?:cpmove-|backup-|xpanel-|account-)`)
	rootOwned = func(fi fs.FileInfo) bool {
		st, ok := fi.Sys().(*syscall.Stat_t)
		return ok && st.Uid == 0
	}
)

func xferPath(name string) (string, error) {
	if !xferNameRe.MatchString(name) || strings.Contains(name, "..") {
		return "", errf("xfer_invalid_archive", "invalid archive name")
	}
	p := filepath.Join(xferDir, name)
	fi, err := os.Lstat(p)
	for _, d := range xferMore {
		if err == nil || !xferFound.MatchString(name) {
			break
		}
		p = filepath.Join(d, name)
		if fi, err = os.Lstat(p); err == nil && !rootOwned(fi) {
			err = os.ErrNotExist
		}
	}
	if err != nil {
		return filepath.Join(xferDir, name), errf("xfer_archive_not_found", "archive not found")
	}
	if !fi.Mode().IsRegular() {
		return p, errf("xfer_invalid_archive", "archive is not a regular file")
	}
	return p, nil
}

func xferErr(err error) error {
	var xe *xfer.Error
	if errors.As(err, &xe) {
		return errf(xe.Code.Error(), "%s", xe.Detail)
	}
	if err == nil {
		return nil
	}
	var re *rpc.Error
	if errors.As(err, &re) {
		return err
	}
	return errf("action_failed", "%v", err)
}

func (a *Agent) xferList(ctx context.Context, _ rpc.Empty) (rpc.XferArchiveList, error) {
	out := rpc.XferArchiveList{Archives: []rpc.XferArchive{}, Dir: xferDir}
	seen := map[string]bool{}
	for _, d := range append([]string{xferDir}, xferMore...) {
		ents, err := os.ReadDir(d)
		if err != nil {
			if d == xferDir && !os.IsNotExist(err) {
				return out, xferErr(err)
			}
			continue
		}
		for _, e := range ents {
			if !e.Type().IsRegular() || xferRelease.MatchString(e.Name()) || !xferNameRe.MatchString(e.Name()) || seen[e.Name()] || d != xferDir && !xferFound.MatchString(e.Name()) {
				continue
			}
			if fi, err := e.Info(); err == nil && (d == xferDir || rootOwned(fi)) {
				seen[e.Name()] = true
				out.Archives = append(out.Archives, rpc.XferArchive{Name: e.Name(), Bytes: fi.Size(), ModTime: fi.ModTime().Unix(), Dir: d})
			}
		}
	}
	sort.Slice(out.Archives, func(i, j int) bool { return out.Archives[i].ModTime > out.Archives[j].ModTime })
	return out, nil
}

func (a *Agent) xferAnalyse(ctx context.Context, p rpc.XferArchiveRef) (rpc.XferAnalyseResult, error) {
	ap, err := xferPath(p.Archive)
	if err != nil {
		return rpc.XferAnalyseResult{}, err
	}
	m, err := xfer.Analyse(ap, xfer.DefaultLimits)
	if err != nil {
		return rpc.XferAnalyseResult{}, xferErr(err)
	}
	res := rpc.XferAnalyseResult{Model: *m, MailHashes: map[string]string{}, ZoneTexts: map[string]string{}, Secrets: m.Secrets}
	for _, z := range m.Zones {
		if z.Text != "" {
			res.ZoneTexts[z.Domain] = z.Text
		}
	}
	for _, mb := range m.Mailboxes {
		if mb.Hash != "" {
			res.MailHashes[mb.Address] = mb.Hash
		}
	}
	return res, nil
}

func (a *Agent) xferDelete(ctx context.Context, p rpc.XferArchiveRef) (rpc.Empty, error) {
	ap, err := xferPath(p.Archive)
	if err != nil {
		return rpc.Empty{}, err
	}
	_ = os.Remove(xferLogFile(p.Archive))
	return rpc.Empty{}, xferErr(os.Remove(ap))
}

func xferRandHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// sshSession is a checked connection to another server. The credential only
// lives in a 0600 file or in the environment of the child process.
type sshSession struct {
	r      xfer.Remote
	ip     string
	tmp    string
	secret string
	root   string // password for sudo or su
	runner []string
	log    io.Writer // gets the output as it comes
}

func openSSH(ctx context.Context, r xfer.Remote, secret string, allowPrivate bool) (*sshSession, error) {
	if err := r.Validate(); err != nil {
		return nil, xferErr(err)
	}
	if secret == "" {
		return nil, errf("xfer_remote_invalid", "credential missing")
	}
	for _, p := range []string{"scp", "ssh"} {
		if _, err := exec.LookPath(p); err != nil {
			return nil, errf("not_installed", "%s (openssh-client) is not installed", p)
		}
	}
	s := &sshSession{r: r, secret: secret, root: secret}
	if r.Auth == "password" {
		if _, err := exec.LookPath("sshpass"); err != nil {
			return nil, errf("not_installed", "sshpass is not installed; use key authentication")
		}
		s.runner = []string{"sshpass", "-e"}
	}
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	ip, err := xfer.ResolveSafe(rctx, net.DefaultResolver, r.Host, allowPrivate)
	cancel()
	if err != nil {
		return nil, xferErr(err)
	}
	s.ip = ip
	if err := os.MkdirAll(xferDir, 0o700); err != nil {
		return nil, xferErr(err)
	}
	if s.tmp, err = os.MkdirTemp(xferDir, ".fetch-"); err != nil {
		return nil, xferErr(err)
	}
	if r.Auth == "key" {
		if err := os.WriteFile(s.key(), []byte(strings.TrimRight(secret, "\n")+"\n"), 0o600); err != nil {
			s.close()
			return nil, xferErr(err)
		}
	}
	return s, nil
}

func (s *sshSession) key() string   { return filepath.Join(s.tmp, "id") }
func (s *sshSession) hosts() string { return filepath.Join(xferDir, ".known_hosts") }
func (s *sshSession) close()        { _ = os.RemoveAll(s.tmp) }

func (s *sshSession) exec(ctx context.Context, argv []string) (string, error) {
	return s.feed(ctx, argv, "")
}

func (s *sshSession) feed(ctx context.Context, argv []string, stdin string) (string, error) {
	argv = append(append([]string{}, s.runner...), argv...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HOME=/root"}
	if s.r.Auth == "password" {
		cmd.Env = append(cmd.Env, "SSHPASS="+s.secret)
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if s.log != nil {
		cmd.Stdout = io.MultiWriter(&buf, s.log)
	}
	cmd.Stderr = cmd.Stdout
	err := cmd.Run()
	out := buf.String()
	if err != nil {
		msg := strings.ReplaceAll(strings.TrimSpace(lastLines(out, 3)), s.secret, "***")
		if s.root != "" {
			msg = strings.ReplaceAll(msg, s.root, "***")
		}
		return out, sshError(fmt.Sprintf("%s: %v: %s", argv[len(s.runner)], err, msg))
	}
	return out, nil
}

// sshError tells a wrong password and an address without SSH from the rest.
func sshError(msg string) error {
	has := func(l ...string) bool {
		return slices.ContainsFunc(l, func(x string) bool { return strings.Contains(msg, x) })
	}
	switch {
	case has("Permission denied (", "Too many authentication failures"):
		return errf("xfer_remote_login", "%s", msg)
	case has("Connection refused", "Connection timed out", "No route to host", "Network is unreachable", "port 22: Operation timed out"):
		return errf("xfer_remote_unreachable", "%s", msg)
	}
	return errf("xfer_remote_failed", "%s", msg)
}

// run runs a command as root there.
func (s *sshSession) run(ctx context.Context, command string) (string, error) {
	in := ""
	if s.r.Escalate != "" {
		in = s.root + "\n"
	}
	return s.feed(ctx, xfer.SSHArgv(s.r, s.ip, s.key(), s.hosts(), xfer.AsRoot(s.r.Escalate, command), 20), in)
}

// receive writes what a command there prints into a file.
func (s *sshSession) receive(ctx context.Context, command, dest string) error {
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return xferErr(err)
	}
	defer f.Close()
	argv := append(append([]string{}, s.runner...), xfer.SSHArgv(s.r, s.ip, s.key(), s.hosts(), xfer.AsRoot(s.r.Escalate, command), 20)...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HOME=/root", "SSHPASS=" + s.secret}
	var msg bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(s.root+"\n"), f, &msg
	if err := cmd.Run(); err != nil {
		m := strings.TrimSpace(lastLines(msg.String(), 2))
		return sshError(fmt.Sprintf("%v: %s", err, m))
	}
	return nil
}

// anyArchive satisfies Remote.Validate when no path is given.
const anyArchive = "/none.tar.gz"

func (a *Agent) xferRemote(ctx context.Context, p rpc.XferRemote) (xfer.RemoteInfo, error) {
	p.Remote.RemotePath = anyArchive
	s, err := openSSH(ctx, p.Remote, p.Secret, p.AllowPrivate)
	if err != nil {
		return xfer.RemoteInfo{}, err
	}
	defer s.close()
	if p.RootSecret != "" {
		s.root = p.RootSecret
	}
	cctx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	out, err := s.run(cctx, xfer.ScanCommand)
	info := xfer.ParseScan(out)
	if err == nil && info.Version == "" {
		err = errf("xfer_remote_unsupported", "the server has neither WHM nor this panel")
	}
	if err != nil && len(info.Accounts) == 0 {
		return xfer.RemoteInfo{}, err
	}
	return info, nil
}

// xferLive lets the other server point an account at this one.
func (a *Agent) xferLive(ctx context.Context, p rpc.XferLive) (rpc.XferLiveResult, error) {
	res := rpc.XferLiveResult{Steps: []rpc.XferLiveStep{}}
	cmd, err := xfer.LiveCommand(p.Live)
	if err != nil {
		return res, xferErr(err)
	}
	p.Remote.RemotePath = anyArchive
	s, err := openSSH(ctx, p.Remote, p.Secret, p.AllowPrivate)
	if err != nil {
		return res, err
	}
	defer s.close()
	if p.RootSecret != "" {
		s.root = p.RootSecret
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	out, err := s.run(cctx, cmd)
	out = strings.ToValidUTF8(strings.ReplaceAll(out, s.secret, "***"), "?")
	log := []string{}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r ")
		if name, ok, is := xfer.LiveStep(l); is {
			res.Steps = append(res.Steps, rpc.XferLiveStep{Name: name, OK: ok, Log: strings.Join(log[max(0, len(log)-40):], "\n")})
			log = log[:0]
		} else if l != "" && len(l) < 2000 {
			log = append(log, l)
		}
	}
	if err != nil && len(res.Steps) == 0 {
		return res, err
	}
	return res, nil
}

func xferLogFile(archive string) string { return filepath.Join(xferDir, ".log-"+archive) }

// xferLog reads the log of a fetch that is running.
func (a *Agent) xferLog(_ context.Context, p rpc.XferLog) (rpc.XferLogResult, error) {
	if !xferNameRe.MatchString(p.Archive) || p.Offset < 0 {
		return rpc.XferLogResult{}, errf("xfer_invalid_archive", "invalid archive name")
	}
	f, err := os.Open(xferLogFile(p.Archive))
	if err != nil {
		return rpc.XferLogResult{Next: p.Offset}, nil // not begun, or over
	}
	defer f.Close()
	b := make([]byte, 256<<10)
	n, _ := f.ReadAt(b, p.Offset)
	if i := bytes.LastIndexByte(b[:n], '\n'); i >= 0 || n < len(b) {
		n = i + 1 // whole lines
	}
	return rpc.XferLogResult{Text: strings.ToValidUTF8(string(b[:n]), "?"), Next: p.Offset + int64(n)}, nil
}

// xferFetch pulls an archive over SFTP. With Pack the other server writes it
// first; its copy there is removed again.
func (a *Agent) xferFetch(ctx context.Context, p rpc.XferFetch) (rpc.XferFetchResult, error) {
	if !xferNameRe.MatchString(p.Archive) {
		return rpc.XferFetchResult{}, errf("xfer_remote_invalid", "archive name")
	}
	pack := ""
	if p.Pack != "" {
		var err error
		if pack, err = xfer.PackCommand(p.Pack, p.PackOptions); err != nil {
			return rpc.XferFetchResult{}, xferErr(err)
		}
		p.Remote.RemotePath = anyArchive
	}
	dest := filepath.Join(xferDir, p.Archive)
	if _, err := os.Lstat(dest); err == nil {
		return rpc.XferFetchResult{}, errf("already_exists", "archive exists")
	}
	var say io.Writer = io.Discard
	if f, err := os.OpenFile(xferLogFile(p.Archive), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); err == nil {
		defer func() {
			f.Close()
			if ctx.Err() != nil { // aborted: nobody reads it any more
				_ = os.Remove(f.Name())
			}
		}()
		say = f
	}
	s, err := openSSH(ctx, p.Remote, p.Secret, p.AllowPrivate)
	if err != nil {
		return rpc.XferFetchResult{}, err
	}
	defer s.close()
	if p.RootSecret != "" {
		s.root = p.RootSecret
	}
	size, sum, at := int64(0), "", int64(0)
	if pack != "" {
		pctx, cancel := context.WithTimeout(ctx, 5*time.Hour)
		s.log = say
		out, err := s.run(pctx, pack)
		s.log = nil
		cancel()
		dir := xfer.PackDir(out)
		if dir != "" {
			defer func() {
				cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
				defer cancel()
				if _, err := s.run(cctx, xfer.CleanCommand(dir)); err != nil {
					a.Log.Warn("transfer: the archive stays on the other server", "host", s.r.Host, "dir", dir, "err", err)
				}
			}()
		}
		if err != nil || dir == "" {
			return rpc.XferFetchResult{}, errf("xfer_pack_failed", "%s: %v", p.Pack, err)
		}
		if xfer.PackNone(out) {
			return rpc.XferFetchResult{}, nil
		}
		at = xfer.PackTime(out)
		s.r.RemotePath = dir + "/cpmove-" + p.Pack + ".tar.gz"
		size, sum = xfer.PackSum(out)
		if free := freeBytes(xferDir); size > 0 && free >= 0 {
			fmt.Fprintf(say, "“%s” on this server has %s free and the archive needs %s.\n", xferDir, humanSize(free), humanSize(size))
			if free < size+(100<<20) {
				return rpc.XferFetchResult{}, errf("xfer_disk_full", "%s has %s free, the archive needs %s", xferDir, humanSize(free), humanSize(size))
			}
		}
	}
	part := filepath.Join(s.tmp, "archive.part")
	fmt.Fprintf(say, "Fetching “%s” from “%s” ...\n", s.r.RemotePath, s.r.Host)
	stop := watchCopy(say, part, size)
	cctx, cancel := context.WithTimeout(ctx, 5*time.Hour)
	defer cancel()
	if s.r.Escalate != "" {
		err = s.receive(cctx, "cat -- "+s.r.RemotePath, part)
	} else {
		argv := xfer.ScpArgv(s.r, s.ip, s.key(), s.hosts(), part, 20)
		if p.Compressed {
			argv = append([]string{argv[0], "-C"}, argv[1:]...)
		}
		_, err = s.exec(cctx, argv)
	}
	stop()
	if err != nil {
		return rpc.XferFetchResult{}, err
	}
	fi, err := os.Lstat(part)
	if err != nil || !fi.Mode().IsRegular() {
		return rpc.XferFetchResult{}, errf("xfer_remote_failed", "no archive received")
	}
	if p.MaxBytes > 0 && fi.Size() > p.MaxBytes {
		return rpc.XferFetchResult{}, errf("xfer_archive_too_large", "archive exceeds %d bytes", p.MaxBytes)
	}
	if sum != "" {
		fmt.Fprintln(say, "Checking the archive ...")
		if got, err := fileSHA256(part); err != nil || got != sum {
			return rpc.XferFetchResult{}, errf("xfer_checksum_mismatch", "the archive arrived damaged")
		}
		fmt.Fprintln(say, "The checksum matches:", sum)
	}
	if err := os.Rename(part, dest); err != nil {
		return rpc.XferFetchResult{}, xferErr(err)
	}
	fmt.Fprintf(say, "Copied to “%s”.\n", dest)
	return rpc.XferFetchResult{Bytes: fi.Size(), At: at}, nil
}

// watchCopy writes how far a download is until the returned function is called.
func watchCopy(w io.Writer, file string, size int64) func() {
	done, over := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		begin, last := time.Now(), int64(-1)
		line := func() {
			fi, err := os.Stat(file)
			if err != nil || fi.Size() == last {
				return
			}
			last = fi.Size()
			rate := humanSize(int64(float64(last)/max(time.Since(begin).Seconds(), 0.001))) + "/s"
			if size > 0 {
				fmt.Fprintf(w, "...%d %% @ %s ...\n", min(last*100/size, 100), rate)
			} else {
				fmt.Fprintf(w, "...%s @ %s ...\n", humanSize(last), rate)
			}
		}
		for {
			select {
			case <-done:
				line()
				return
			case <-t.C:
				line()
			}
		}
	}()
	return func() { close(done); <-over }
}

func humanSize(n int64) string {
	f, u := float64(n), 0
	for f >= 1024 && u < 4 {
		f, u = f/1024, u+1
	}
	return strings.TrimSuffix(strconv.FormatFloat(f, 'f', 2, 64), ".00") + " " + []string{"bytes", "KB", "MB", "GB", "TB"}[u]
}

func freeBytes(dir string) int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

func fileSHA256(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// xferUpload adds one part to an archive the administrator uploads.
func (a *Agent) xferUpload(_ context.Context, p rpc.XferUpload) (rpc.Empty, error) {
	if !xferNameRe.MatchString(p.Archive) || strings.Contains(p.Archive, "..") {
		return rpc.Empty{}, errf("xfer_invalid_archive", "invalid archive name")
	}
	defer a.lock("xfer-upload")()
	dest := filepath.Join(xferDir, p.Archive)
	if _, err := os.Lstat(dest); err == nil {
		return rpc.Empty{}, errf("already_exists", "archive exists")
	}
	if err := os.MkdirAll(xferDir, 0o700); err != nil {
		return rpc.Empty{}, xferErr(err)
	}
	part := filepath.Join(xferDir, ".upload-"+p.Archive)
	flags := os.O_WRONLY | os.O_CREATE | syscall.O_NOFOLLOW
	if p.Offset == 0 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(part, flags, 0o600)
	if err != nil {
		return rpc.Empty{}, xferErr(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return rpc.Empty{}, xferErr(err)
	}
	if fi.Size() != p.Offset {
		return rpc.Empty{}, errf("bad_params", "offset")
	}
	if _, err := f.WriteAt(p.Data, p.Offset); err != nil {
		return rpc.Empty{}, xferErr(err)
	}
	if !p.Done {
		return rpc.Empty{}, nil
	}
	return rpc.Empty{}, xferErr(os.Rename(part, dest))
}

var systemHash = regexp.MustCompile(`^\$(?:6|5|y|2[aby])\$[A-Za-z0-9./$=,]{20,200}$`)

// xferPassword sets a password by its hash, so that an account that moves
// here keeps its passwords.
func (a *Agent) xferPassword(ctx context.Context, p rpc.XferPassword) (rpc.Empty, error) {
	switch p.Kind {
	case "account":
		if _, err := a.managedHome(p.User); err != nil {
			return rpc.Empty{}, err
		}
		if !systemHash.MatchString(p.Hash) {
			return rpc.Empty{}, errf("invalid_password_hash", "account")
		}
		if _, err := run(ctx, []byte(p.User+":"+p.Hash+"\n"), "chpasswd", "-e"); err != nil {
			return rpc.Empty{}, err
		}
		a.trySystemBox(p.User)
		return rpc.Empty{}, nil
	case "db":
		if err := checkOwned(p.User, p.Name, "invalid_db_user"); err != nil {
			return rpc.Empty{}, err
		}
		if len(p.Name) > 32 || !nativeHash.MatchString(p.Hash) {
			return rpc.Empty{}, errf("invalid_password_hash", "database user")
		}
		hosts, err := dbHosts("")
		if err != nil {
			return rpc.Empty{}, err
		}
		db, err := a.mysql(ctx)
		if err != nil {
			return rpc.Empty{}, err
		}
		defer db.Close()
		for _, h := range hosts {
			if _, err := db.ExecContext(ctx, "ALTER USER ?@? "+a.byHash("mysql_native_password"), p.Name, h, p.Hash); err != nil {
				return rpc.Empty{}, err
			}
		}
		return rpc.Empty{}, nil
	case "pg":
		return rpc.Empty{}, a.pgSetHash(ctx, p.User, p.Name, p.Hash)
	case "ftp":
		if !reFTPLogin.MatchString(p.Name) {
			return rpc.Empty{}, errf("invalid_ftp_login", "%s", p.Name)
		}
		if err := a.ownsAny(ftpDomain(p.Name), p.User, kindWeb); err != nil {
			return rpc.Empty{}, err
		}
		if !systemHash.MatchString(p.Hash) {
			return rpc.Empty{}, errf("invalid_password_hash", "ftp")
		}
		defer a.lock("ftp")()
		b, err := os.ReadFile(a.L.FTPPasswd)
		if err != nil {
			return rpc.Empty{}, xferErr(err)
		}
		lines, found := strings.Split(string(b), "\n"), false
		for i, l := range lines {
			if f := strings.SplitN(l, ":", 3); len(f) == 3 && f[0] == p.Name {
				lines[i], found = f[0]+":"+p.Hash+":"+f[2], true
			}
		}
		if !found {
			return rpc.Empty{}, errf("not_found", "%s", p.Name)
		}
		if err := writeAtomic(a.L.FTPPasswd, []byte(strings.Join(lines, "\n")), 0o600, -1, -1); err != nil {
			return rpc.Empty{}, err
		}
		_, err = run(ctx, nil, "pure-pw", "mkdb", a.L.FTPPDB, "-f", a.L.FTPPasswd)
		return rpc.Empty{}, err
	}
	return rpc.Empty{}, errf("bad_params", "kind")
}

var nativeHash = regexp.MustCompile(`^\*[0-9A-F]{40}$`)

// xferSecrets collects what an account needs to keep its passwords and
// certificates on another xPanel.
func (a *Agent) xferSecrets(ctx context.Context, user string, man *xfer.Manifest) xfer.Secrets {
	s := xfer.Secrets{Mail: map[string]string{}, DB: map[string]string{}, FTP: map[string]string{}, Certs: map[string]string{}}
	for _, l := range fileLines(shadowFile) {
		if f := strings.SplitN(l, ":", 3); len(f) == 3 && f[0] == user {
			if h := strings.TrimLeft(f[1], "!"); systemHash.MatchString(h) { // "!": the logins are off
				s.Account = h
			}
		}
	}
	names := map[string]bool{}
	for _, d := range man.Domains {
		names[d.Name] = true
	}
	if m, err := readMap(a.dovecotPasswd(), ":"); err == nil {
		for _, kv := range m {
			_, d, _ := strings.Cut(kv[0], "@")
			if !names[d] || a.mustOwn(kindMail, d, user) != nil {
				continue
			}
			f, _, _ := strings.Cut(kv[1], ":")
			_, _, h := passwordLocks(f)
			if i := strings.IndexByte(h, '}'); i > 0 && reImportedHash.MatchString(h[i+1:]) {
				s.Mail[kv[0]] = h[i+1:]
			}
		}
	}
	for _, x := range man.FTP {
		for _, l := range fileLines(a.L.FTPPasswd) {
			if f := strings.SplitN(l, ":", 3); len(f) == 3 && f[0] == x.Login && systemHash.MatchString(f[1]) {
				s.FTP[x.Login] = f[1]
			}
		}
	}
	if len(man.DBUsers) > 0 {
		if db, err := a.mysql(ctx); err == nil {
			for _, u := range man.DBUsers {
				var plugin, h string
				if checkOwned(user, u.Name, "invalid_db_user") == nil &&
					db.QueryRowContext(ctx, "SELECT plugin, authentication_string FROM mysql.user WHERE User=? AND Host=?", u.Name, dbMain()).Scan(&plugin, &h) == nil && nativeHash.MatchString(h) {
					s.DB[u.Name] = h
				}
			}
			db.Close()
		}
	}
	s.PG = a.pgHashes(ctx, user, man.PGUsers)
	for _, d := range man.Domains {
		if n, err := a.sslOwn(user, d.Name); err == nil {
			c, k := a.certPaths(n)
			chain, e1 := os.ReadFile(c)
			key, e2 := os.ReadFile(k)
			if e1 == nil && e2 == nil {
				s.Certs[n] = strings.TrimSpace(string(key)) + "\n" + string(chain)
			}
		}
	}
	return s
}

func fileLines(p string) []string {
	b, _ := os.ReadFile(p)
	return strings.Split(string(b), "\n")
}

func (a *Agent) xferRestoreHome(ctx context.Context, p rpc.XferRestoreHome) (rpc.XferRestoreResult, error) {
	ap, err := xferPath(p.Archive)
	if err != nil {
		return rpc.XferRestoreResult{}, err
	}
	e, err := lookupUser(p.User)
	if err != nil {
		return rpc.XferRestoreResult{}, err
	}
	pre, err := xfer.CleanName(p.Prefix)
	if err != nil || pre == "." || path.Base(pre) != "homedir" {
		return rpc.XferRestoreResult{}, errf("xfer_archive_unsafe", "invalid home prefix")
	}
	skip := func(rel string) bool { // never import SSH trust from another server
		// CageFS and the panel make the other two anew on every server
		return rel == ".ssh" || strings.HasPrefix(rel, ".ssh/") || rel == ".cagefs" || strings.HasPrefix(rel, ".cagefs/") || rel == "access-logs"
	}
	res := rpc.XferRestoreResult{}
	left := func(rel string) {
		if res.SkippedN++; len(res.Skipped) < 20 {
			res.Skipped = append(res.Skipped, strings.ToValidUTF8(rel, "?"))
		}
	}
	homes := []string{p.User}
	if top, _, _ := strings.Cut(pre, "/"); top != pre { // cpmove-USER, backup-DATE_USER
		if _, was, ok := strings.Cut(strings.TrimPrefix(top, "backup-"), map[bool]string{true: "-", false: "_"}[strings.HasPrefix(top, "cpmove-")]); ok {
			homes = append(homes, was)
		}
	}
	n, b, err := xfer.Extract(ap, e.home, xfer.DefaultLimits, xfer.ExtractOptions{Prefix: pre, Skip: skip, UID: e.uid, GID: e.gid, Chown: os.Geteuid() == 0, Homes: homes, Skipped: left})
	res.Files, res.Bytes = n, b
	if err != nil {
		return res, xferErr(err)
	}
	if err := a.adoptSystemMdbox(ctx, e); err != nil {
		a.Log.Warn("system mailbox of a restored account stays in mail/"+mdboxOld, "user", e.name, "err", err)
	}
	return res, nil
}

func mysqlClient(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// xferRestoreDB streams one dump into db through a temporary login limited
// to that database, as the account's Unix user.
func (a *Agent) xferRestoreDB(ctx context.Context, p rpc.XferRestoreDB) (rpc.XferRestoreResult, error) {
	if err := dbxOwner(p.Owner); err != nil {
		return rpc.XferRestoreResult{}, err
	}
	if err := checkOwned(p.Owner, p.DB, "invalid_db_name"); err != nil {
		return rpc.XferRestoreResult{}, err
	}
	member, err := xfer.CleanName(p.Member)
	if err == nil && path.Base(path.Dir(member)) == "psql" {
		return a.xferRestorePG(ctx, p, member)
	}
	if err != nil || !strings.HasSuffix(member, ".sql") || path.Base(path.Dir(member)) != "mysql" {
		return rpc.XferRestoreResult{}, errf("xfer_archive_unsafe", "invalid dump member")
	}
	ap, err := xferPath(p.Archive)
	if err != nil {
		return rpc.XferRestoreResult{}, err
	}
	e, err := lookupUser(p.Owner)
	if err != nil {
		return rpc.XferRestoreResult{}, err
	}
	bin := mysqlClient("mariadb", "mysql")
	if bin == "" {
		return rpc.XferRestoreResult{}, errf("not_installed", "MariaDB client is not installed")
	}
	login, pw, done, err := a.dbLoader(ctx, p.Owner, p.DB)
	if err != nil {
		return rpc.XferRestoreResult{}, errf("xfer_db_import_failed", "temporary login: %v", err)
	}
	defer done()
	var res rpc.XferRestoreResult
	found := false
	err = xfer.WalkFile(ap, xfer.DefaultLimits, func(en xfer.Entry, body io.Reader) error {
		if en.Name != member || found {
			return nil
		}
		found = true
		cctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
		defer cancel()
		cmd := userCmd(cctx, e, bin, "--no-defaults", "--user="+login, "--database="+p.DB,
			"--local-infile=0", "--binary-mode", "--force", "--default-character-set=utf8mb4")
		cmd.Args = append(cmd.Args, dbClientArgs()...)
		cmd.Env = append(cmd.Env, "MYSQL_PWD="+pw)
		cr := &countReader{r: body}
		cmd.Stdin = withoutDefiner(cr)
		out, err := cmd.CombinedOutput()
		res.Bytes = cr.n
		res.Files = 1
		if err != nil {
			return errf("xfer_db_import_failed", "%s: %s", p.DB, strings.ReplaceAll(strings.TrimSpace(lastLines(string(out), 3)), pw, "***"))
		}
		return nil
	})
	if err != nil {
		return res, xferErr(err)
	}
	if !found {
		return res, errf("xfer_archive_not_found", "dump not in archive")
	}
	return res, nil
}

// xferRestorePG loads a dump of PostgreSQL into an own, empty database. The
// dump comes from somewhere else, so it is loaded by a login that is made for
// it and has nothing but this database.
func (a *Agent) xferRestorePG(ctx context.Context, p rpc.XferRestoreDB, member string) (rpc.XferRestoreResult, error) {
	var res rpc.XferRestoreResult
	if err := pgName(p.Owner, p.DB); err != nil {
		return res, err
	}
	bin := pgFind("pg_restore")
	if bin == "" {
		return res, errf("pg_not_installed", "pg_restore was not found")
	}
	ap, err := xferPath(p.Archive)
	if err != nil {
		return res, err
	}
	e, err := lookupUser(p.Owner)
	if err != nil {
		return res, err
	}
	tok := make([]byte, 20)
	if _, err := rand.Read(tok); err != nil {
		return res, err
	}
	login, pw := p.Owner+"_xf"+hex.EncodeToString(tok[:4]), hex.EncodeToString(tok[4:])
	if _, err := a.pgUser(ctx, rpc.PGDB{Owner: p.Owner, Name: login, Password: pw}); err != nil {
		return res, err
	}
	grant := rpc.PGGrant{Owner: p.Owner, User: login, DBs: []string{p.DB}}
	defer func() {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		_, _ = a.pgUserDrop(dctx, grant)
	}()
	if _, err := a.pgGrant(ctx, grant); err != nil {
		return res, err
	}
	found, newer := false, false
	err = xfer.WalkFile(ap, xfer.DefaultLimits, func(en xfer.Entry, body io.Reader) error {
		if en.Name != member || found {
			return nil
		}
		found = true
		cctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
		defer cancel()
		cmd := userCmd(cctx, e, bin, "--no-owner", "--no-privileges", "--clean", "--if-exists", "-w", "-h", "127.0.0.1", "-U", login, "-d", p.DB)
		cmd.Env = append(cmd.Env, "PGPASSWORD="+pw)
		cr := &countReader{r: body}
		cmd.Stdin = cr
		out, err := cmd.CombinedOutput()
		res.Bytes, res.Files = cr.n, 1
		if m := pgIgnored.FindStringSubmatch(string(out)); err != nil && m != nil {
			res.Note = m[1] + " statements failed: " + lastLines(string(out), 6)
			return nil // e.g. the schema "public", which belongs to the server
		}
		if err != nil && strings.Contains(string(out), "unsupported version") {
			newer = true // written by a later PostgreSQL than the one here
			return nil
		}
		if err != nil {
			return errf("xfer_db_import_failed", "%s: %s", p.DB, strings.ReplaceAll(lastLines(string(out), 3), pw, "***"))
		}
		return nil
	})
	if err != nil {
		return res, xferErr(err)
	}
	if !found {
		return res, errf("xfer_archive_not_found", "dump not in archive")
	}
	if newer {
		err = xfer.WalkFile(ap, xfer.DefaultLimits, func(en xfer.Entry, body io.Reader) error {
			if en.Name != member {
				return nil
			}
			note, err := a.pgPlainRestore(ctx, e, body, login, pw, p.DB)
			res.Note = note
			return err
		})
		if err != nil {
			return res, xferErr(err)
		}
	}
	return res, nil
}

var pgIgnored = regexp.MustCompile(`errors ignored on restore: (\d+)`)

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	return n, err
}

// xferExport writes <archive> = homedir/ + mysql/<db>.sql + blobs + manifest.
func (a *Agent) xferExport(ctx context.Context, p rpc.XferExport) (rpc.XferExportResult, error) {
	if !xferNameRe.MatchString(p.Archive) || !strings.HasSuffix(p.Archive, ".tar.gz") {
		return rpc.XferExportResult{}, errf("xfer_invalid_archive", "invalid archive name")
	}
	var man xfer.Manifest
	if err := json.Unmarshal(p.Manifest, &man); err != nil || len(p.Paths) == 0 && man.Account.Username != p.User {
		return rpc.XferExportResult{}, errf("bad_params", "manifest")
	}
	e, err := lookupUser(p.User)
	if err != nil {
		return rpc.XferExportResult{}, err
	}
	for _, d := range p.Databases {
		if err := checkOwned(p.User, d, "invalid_db_name"); err != nil {
			return rpc.XferExportResult{}, err
		}
	}
	for _, d := range p.PG {
		if err := pgName(p.User, d); err != nil {
			return rpc.XferExportResult{}, err
		}
	}
	for _, b := range p.Blobs {
		c, err := xfer.CleanName(b.Name)
		if err != nil || !(strings.HasPrefix(c, "dnszones/") || strings.HasPrefix(c, "mail/") || strings.HasPrefix(c, "ssl/")) || len(b.Content) > 4<<20 {
			return rpc.XferExportResult{}, errf("bad_params", "blob %q", b.Name)
		}
	}
	if err := os.MkdirAll(xferDir, 0o700); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	dest := filepath.Join(xferDir, p.Archive)
	if _, err := os.Lstat(dest); err == nil {
		return rpc.XferExportResult{}, errf("already_exists", "archive exists")
	}
	tmp, err := os.MkdirTemp(xferDir, ".export-")
	if err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	defer os.RemoveAll(tmp)
	f, err := os.OpenFile(filepath.Join(tmp, "a.tar.gz"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	defer f.Close()
	say := func(string, ...any) {}
	if p.Log {
		lf, err := os.OpenFile(xferLogFile(p.Archive), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return rpc.XferExportResult{}, xferErr(err)
		}
		defer lf.Close()
		say = func(t string, v ...any) {
			fmt.Fprintf(lf, "[%s] %s\n", time.Now().Format("2006-01-02 15:04:05 -0700"), fmt.Sprintf(t, v...))
		}
	}
	say("pkgacct started.")
	say("pkgacct - user : %s - domains: %d - mysql: %d - postgres: %d - mailboxes: %d - homedir: %t", p.User, len(man.Domains), len(p.Databases), len(p.PG), len(p.Boxes), !p.SkipHome)
	gz := gzip.NewWriter(f)
	w := xfer.NewWriter(gz)
	files := 0
	if p.Root != "" {
		say("Copying the account's settings, domains, mail configuration, FTP accounts, cron jobs, certificates and DKIM keys...")
		if err := a.xferCPanel(ctx, w, e, &p, &man, &files); err != nil {
			say("Failed: %v", err)
			return rpc.XferExportResult{}, err
		}
		for _, d := range man.Domains {
			say("...%s...", d.Name)
		}
		say("Done")
	}
	paths := []rpc.XferPath{{From: ".", To: "."}}
	if len(p.Paths) > 0 {
		paths = p.Paths
	}
	for _, x := range paths {
		if !fs.ValidPath(x.From) || !fs.ValidPath(x.To) || len(p.Paths) > 0 && (x.From == "." || x.To == ".") {
			return rpc.XferExportResult{}, errf("bad_params", "path")
		}
	}
	if p.SkipHome {
		paths = nil
		say("The home directory is left out.")
	} else {
		say("Copying the home directory %s ...", e.home)
	}
	was := files
	if err := xferAddHome(ctx, w, e, paths, &files); err != nil {
		say("Failed: %v", err)
		return rpc.XferExportResult{}, xferErr(err)
	}
	if !p.SkipHome {
		say("%d files", files-was)
		say("Done")
	}
	w.Time = time.Now()
	if len(p.Databases) > 0 {
		dump := mysqlClient("mariadb-dump", "mysqldump")
		if dump == "" {
			return rpc.XferExportResult{}, errf("not_installed", "mariadb-dump is not installed")
		}
		say("Storing MySQL databases...")
		for _, d := range p.Databases {
			say("Storing database %s", d)
			if err := xferAddDump(ctx, w, dump, d, tmp); err != nil {
				say("Failed: %v", err)
				return rpc.XferExportResult{}, err
			}
			files++
		}
		say("Done")
	}
	for _, d := range p.PG {
		say("Storing PostgreSQL database %s", d)
		if err := xferAddPG(ctx, w, d, tmp, p.Root != ""); err != nil {
			say("Failed: %v", err)
			return rpc.XferExportResult{}, err
		}
		files++
	}
	for _, b := range p.Blobs {
		if p.Root != "" {
			if !strings.HasPrefix(b.Name, "dnszones/") {
				continue
			}
			b.Content = xfer.ZoneWithSOA(b.Content)
			say("Copying the DNS zone %s", strings.TrimSuffix(strings.TrimPrefix(b.Name, "dnszones/"), ".db"))
		}
		if err := w.AddBytes(b.Name, []byte(b.Content)); err != nil {
			return rpc.XferExportResult{}, xferErr(err)
		}
		files++
	}
	var sec xfer.Secrets
	if p.Root == "" {
		sec = a.xferSecrets(ctx, p.User, &man)
	}
	sec.Panel = p.PanelHash
	if len(p.Paths) > 0 {
		sec.Panel, sec.Account = "", p.PanelHash
	}
	if p.Root != "" {
		// already in the layout of that archive
	} else if b, err := json.Marshal(sec); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	} else if err := w.AddBytes("secrets/secrets.json", b); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	for d := range sec.Certs {
		man.Certs = append(man.Certs, xfer.Cert{Domain: d, HasKey: true})
	}
	man.CreatedAt = time.Now().Unix()
	man.SourceHost = a.Cfg.Hostname
	if err := w.Close(man); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	if err := gz.Close(); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	if err := f.Close(); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	if err := os.Rename(f.Name(), dest); err != nil {
		return rpc.XferExportResult{}, xferErr(err)
	}
	fi, _ := os.Stat(dest)
	var sz int64
	if fi != nil {
		sz = fi.Size()
	}
	say("size is: %d", sz)
	return rpc.XferExportResult{Archive: p.Archive, Bytes: sz, Files: files}, nil
}

// xferAddHome adds the home below homedir/. Only files owned by the account
// are read (a hard link to a foreign file is skipped); symlinks are stored as
// links (never followed) and only when they stay inside the home.
// xferCPanel writes everything of an archive for WHM besides the home
// directory, the dumps and the zones.
func (a *Agent) xferCPanel(ctx context.Context, w *xfer.Writer, e passwdEntry, p *rpc.XferExport, man *xfer.Manifest, files *int) error {
	if ok, _ := regexp.MatchString(`^(cpmove-|backup-[0-9.]{10}_[0-9-]{8}_)`+regexp.QuoteMeta(p.User)+`$`, p.Root); !ok || len(p.Paths) > 0 {
		return errf("bad_params", "root")
	}
	w.Root = p.Root + "/"
	sec := a.xferSecrets(ctx, p.User, man)
	for i := range p.Boxes {
		p.Boxes[i].Hash = sec.Mail[p.Boxes[i].Address]
	}
	sec.DKIM = map[string]string{}
	for _, d := range man.Domains {
		if d.Kind == "sub" || validate.Domain(d.Name) != nil || a.mustOwn(kindMail, d.Name, p.User) != nil {
			continue
		}
		if b, err := os.ReadFile(dkimFile(d.Name, dkimInUse(d.Name))); err == nil {
			sec.DKIM[d.Name] = pkcs1(b)
		}
	}
	host := a.Cfg.Hostname
	if host == "" {
		host, _ = os.Hostname()
	}
	for _, d := range xfer.CPDirs {
		if err := w.AddDir(d, 0o700); err != nil {
			return xferErr(err)
		}
	}
	for _, f := range xfer.CPanelFiles(man, p.Boxes, sec, xfer.CPEnv{UID: e.uid, GID: e.gid, Hostname: host, Now: time.Now()}) {
		if err := w.AddFile(f.Name, f.Mode, int64(len(f.Body)), strings.NewReader(f.Body)); err != nil {
			return xferErr(err)
		}
		*files++
	}
	return nil
}

// pkcs1 turns a signing key into the older form ("RSA PRIVATE KEY").
func pkcs1(b []byte) string {
	if blk, _ := pem.Decode(b); blk != nil && blk.Type == "PRIVATE KEY" {
		if k, err := x509.ParsePKCS8PrivateKey(blk.Bytes); err == nil {
			if r, ok := k.(*rsa.PrivateKey); ok {
				return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(r)}))
			}
		}
	}
	return string(b)
}

func xferAddHome(ctx context.Context, w *xfer.Writer, e passwdEntry, paths []rpc.XferPath, files *int) error {
	root, err := os.OpenRoot(e.home)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := w.AddDir("homedir", 0o750); err != nil {
		return err
	}
	made := map[string]bool{".": true}
	var parents func(d string) error
	parents = func(d string) error {
		if made[d] {
			return nil
		}
		if err := parents(path.Dir(d)); err != nil {
			return err
		}
		made[d] = true
		return w.AddDir("homedir/"+d, 0o750)
	}
	for _, p := range paths {
		if err := parents(path.Dir(p.To)); err != nil {
			return err
		}
		made[p.To] = true
		if err := xferWalk(ctx, w, root, e, p, files); err != nil {
			return err
		}
	}
	return nil
}

func xferWalk(ctx context.Context, w *xfer.Writer, root *os.Root, e passwdEntry, p rpc.XferPath, files *int) error {
	return fs.WalkDir(root.FS(), p.From, func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable subtree: skipped
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if rel == "." {
			return nil
		}
		if rel == ".ssh" {
			return fs.SkipDir
		}
		if reFullBackup.MatchString(rel) { // not the backups inside the backup
			return nil
		}
		name := "homedir/" + rel
		// other servers keep these files in the folder of the mailbox itself
		if m := reMdboxPath.FindStringSubmatch(rel); m != nil && p.From == "." {
			if m[2] == "" {
				if !d.IsDir() || !isDirIn(root, rel+"/storage") {
					return nil
				}
				return w.AddBytes("homedir/"+m[1]+"/"+cpFormatFile, []byte("mdbox"))
			}
			if top, _, _ := strings.Cut(m[2][1:], "/"); top != "mailboxes" && top != "storage" {
				if _, err := root.Lstat(m[1] + "/subscriptions"); top != "subscriptions" || err == nil {
					return nil
				}
			}
			name = "homedir/" + m[1] + m[2]
		}
		if p.From != "." {
			name = "homedir/" + p.To + strings.TrimPrefix(rel, p.From)
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			t, err := root.Readlink(rel)
			if err == nil {
				return w.AddSymlink(name, t)
			}
			return nil
		case d.IsDir():
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			w.Time = fi.ModTime()
			return w.AddDir(name, int64(fi.Mode().Perm()))
		case !d.Type().IsRegular():
			return nil // sockets, fifos, devices
		}
		fh, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return nil
		}
		defer fh.Close()
		fi, err := fh.Stat()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 && int(st.Uid) != e.uid {
			return nil
		}
		if w.Has(name) { // written from the settings of the account
			return nil
		}
		w.Time = fi.ModTime()
		if err := w.AddFile(name, int64(fi.Mode().Perm()), fi.Size(), fh); err != nil {
			return err
		}
		*files++
		return nil
	})
}

// dumpCmd writes one database without --databases: the dump carries no
// CREATE DATABASE / USE statements.
func dumpCmd(ctx context.Context, bin, dbName string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, "--single-transaction", "--quick", "--routines", "--triggers", "--events",
		"--no-tablespaces", "--skip-lock-tables", "--default-character-set=utf8mb4", "--", dbName)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HOME=/root"}
	return dbRootDump(cmd)
}

func xferAddPG(ctx context.Context, w *xfer.Writer, db, tmp string, tarred bool) error {
	bin := pgFind("pg_dump")
	if bin == "" {
		return errf("pg_not_installed", "pg_dump was not found")
	}
	out := filepath.Join(tmp, "dump.pg")
	f, err := os.OpenFile(out, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return xferErr(err)
	}
	defer os.Remove(out)
	defer f.Close()
	cctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()
	format, ext := "-Fc", ".dump"
	if tarred {
		format, ext = "-Ft", ".tar"
	}
	cmd := exec.CommandContext(cctx, runuserBin(), "-u", "postgres", "--", bin, format, "--no-owner", "--no-privileges", "-d", db)
	cmd.Dir, cmd.Env = "/", []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent"}
	var stderr strings.Builder
	cmd.Stdout, cmd.Stderr = f, &stderr
	if err := cmd.Run(); err != nil {
		return errf("xfer_db_export_failed", "%s: %s", db, strings.TrimSpace(lastLines(stderr.String(), 2)))
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return xferErr(err)
	}
	fi, err := f.Stat()
	if err != nil {
		return xferErr(err)
	}
	return xferErr(w.AddFile("psql/"+db+ext, 0o600, fi.Size(), f))
}

func xferAddDump(ctx context.Context, w *xfer.Writer, bin, dbName, tmp string) error {
	out := filepath.Join(tmp, "dump.sql")
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return xferErr(err)
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()
	cmd := dumpCmd(cctx, bin, dbName)
	cmd.Stdout = f
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err = cmd.Run()
	f.Close()
	if err != nil {
		return errf("xfer_db_export_failed", "%s: %s", dbName, strings.TrimSpace(lastLines(stderr.String(), 2)))
	}
	r, err := os.Open(out)
	if err != nil {
		return xferErr(err)
	}
	defer r.Close()
	fi, _ := r.Stat()
	if err := w.AddFile("mysql/"+dbName+".sql", 0o600, fi.Size(), r); err != nil {
		return xferErr(err)
	}
	return os.Remove(out)
}
