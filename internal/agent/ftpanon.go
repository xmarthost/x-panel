// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

// Anonymous FTP of an account: visitors get ~/public_ftp without a password.
//
// Pure-FTPd knows one anonymous folder for the whole server only. It asks the
// agent (ExtAuth) about names it does not know, and the agent answers for
// "anonymous@<domain>", or plain "anonymous" on the account's own address.
//
// The server follows links that lead out of the folder, so the visitor never
// runs with the rights of the account or of the web server: every account has
// a visitor uid of its own, and only that uid may pass through its home.
const anonBase = 0x60000000

func anonUID(uid int) int { return anonBase + uid }

const (
	anonDir      = "public_ftp"
	anonIncoming = anonDir + "/incoming"
	anonBanner   = anonDir + "/.banner"
)

type anonState struct {
	Uploads bool `json:"uploads"`
}

type ftpServerState struct {
	Anonymous bool              `json:"anonymous"`
	Uploads   bool              `json:"uploads"`
	IPs       map[string]string `json:"ips"` // address -> the only account on it
}

func (a *Agent) etcDir() string { return filepath.Dir(filepath.Clean(a.Cfg.AccountsDir)) }

// anonFile is named after the uid, which stays the same when an account gets another name.
func (a *Agent) anonFile(uid int) string {
	return filepath.Join(a.etcDir(), "ftp-anon", strconv.Itoa(uid)+".json")
}

func (a *Agent) ftpServerFile() string { return filepath.Join(a.etcDir(), "svc-ftp.json") }

func (a *Agent) ftpServer() (st ftpServerState) {
	if b, err := os.ReadFile(a.ftpServerFile()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func (a *Agent) anonState(uid int) (st anonState, on bool) {
	b, err := os.ReadFile(a.anonFile(uid))
	return st, err == nil && json.Unmarshal(b, &st) == nil
}

func (a *Agent) ftpAnonGet(_ context.Context, p rpc.AccountRef) (rpc.FTPAnon, error) {
	var out rpc.FTPAnon
	e, err := a.home(p.User)
	if err != nil {
		return out, err
	}
	st, on := a.anonState(e.uid)
	out.On, out.Uploads = on, on && st.Uploads
	root, err := openHome(e)
	if err != nil {
		return out, err
	}
	defer root.Close()
	if b, err := readSmall(root, anonBanner); err == nil && len(b) <= 8000 {
		out.Message = strings.TrimRight(string(b), "\n")
	}
	return out, nil
}

func (a *Agent) ftpAnonSet(_ context.Context, p rpc.FTPAnonSet) (rpc.Empty, error) {
	e, err := a.home(p.User)
	if err != nil {
		return rpc.Empty{}, err
	}
	if len(p.Message) > 4000 || strings.ContainsRune(p.Message, 0) {
		return rpc.Empty{}, errf("bad_params", "message")
	}
	defer a.lock("ftpanon")()
	root, err := openHome(e)
	if err != nil {
		return rpc.Empty{}, err
	}
	defer root.Close()
	if err := addHomeFolders(root, e); err != nil {
		return rpc.Empty{}, err
	}
	if msg := strings.TrimRight(strings.ReplaceAll(p.Message, "\r", ""), "\n"); msg == "" {
		if err := root.Remove(anonBanner); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return rpc.Empty{}, mapFSErr(err, anonBanner)
		}
	} else if err := replaceOwned(root, anonBanner, []byte(msg+"\n"), 0o644, e.uid, e.gid); err != nil {
		return rpc.Empty{}, err
	}
	f := a.anonFile(e.uid)
	if !p.On {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return rpc.Empty{}, err
		}
		return rpc.Empty{}, a.anonClose(root, e)
	}
	if err := a.anonOpen(root, e, p.Uploads && a.ftpServer().Uploads); err != nil {
		return rpc.Empty{}, err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return rpc.Empty{}, err
	}
	b, _ := json.Marshal(anonState{Uploads: p.Uploads})
	return rpc.Empty{}, writeAtomic(f, b, 0o600, -1, -1)
}

// anonOpen gives the visitor the way to the folder; it may write to "incoming"
// at the most, and nobody sees there what others uploaded.
func (a *Agent) anonOpen(root *os.Root, e passwdEntry, uploads bool) error {
	in := os.FileMode(0o700)
	if uploads {
		in = 0o733 | os.ModeSticky
	}
	for _, d := range []struct {
		name string
		mode os.FileMode
	}{{anonDir, 0o755}, {anonIncoming, in}} {
		if err := mkdirOwned(root, d.name, d.mode.Perm(), e.uid, e.gid, false); err != nil {
			return err
		}
		if err := root.Chmod(d.name, d.mode); err != nil {
			return mapFSErr(err, d.name)
		}
	}
	if err := setHomeACL(e.home, anonUID(e.uid)); err != nil {
		return errf("acl_unsupported", "%v", err)
	}
	return nil
}

func (a *Agent) anonClose(root *os.Root, e passwdEntry) error {
	a.anonSweep(root, e, 0)
	if err := checkNoSymlinks(root, anonIncoming); err == nil {
		_ = root.Chmod(anonIncoming, 0o700)
		_ = root.Chmod(anonDir, 0o750)
	}
	return setHomeACL(e.home, 0)
}

// anonSweep hands uploaded files over to the account: they count in its quota,
// it can delete them, and strangers cannot fetch them.
func (a *Agent) anonSweep(root *os.Root, e passwdEntry, age time.Duration) {
	if checkNoSymlinks(root, anonIncoming) != nil {
		return
	}
	_ = fs.WalkDir(root.FS(), anonIncoming, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		fi, err := d.Info()
		if err != nil || time.Since(fi.ModTime()) < age {
			return nil
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || int(st.Uid) != anonUID(e.uid) {
			return nil
		}
		mode := os.FileMode(0o600)
		if d.IsDir() {
			mode = 0o700
		}
		if err := root.Chmod(p, mode); err == nil {
			_ = root.Lchown(p, e.uid, e.gid)
		}
		return nil
	})
}

// setHomeACL lets one more uid pass through a home (x, no list, no read);
// 0 takes that away. The parent of the home belongs to root, so the path is safe.
func setHomeACL(home string, uid int) error {
	f, err := os.OpenFile(home, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	const name = "system.posix_acl_access"
	if uid == 0 {
		if err := unix.Fremovexattr(int(f.Fd()), name); err != nil && !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) {
			return err
		}
		return f.Chmod(homeMode)
	}
	return unix.Fsetxattr(int(f.Fd()), name, homeACL(uint32(homeMode), uint32(uid)), 0)
}

// homeACL is the kernel's form of "mode plus user:<uid>:--x".
func homeACL(mode, uid uint32) []byte {
	const none = 0xffffffff
	b := binary.LittleEndian.AppendUint32(nil, 2)
	for _, x := range [][3]uint32{{1, mode >> 6 & 7, none}, {2, 1, uid}, {4, mode >> 3 & 7, none}, {16, mode>>3&7 | 1, none}, {32, mode & 7, none}} {
		b = binary.LittleEndian.AppendUint16(b, uint16(x[0]))
		b = binary.LittleEndian.AppendUint16(b, uint16(x[1]))
		b = binary.LittleEndian.AppendUint32(b, x[2])
	}
	return b
}

// anonOwner finds the account a visitor means.
func (a *Agent) anonOwner(login, addr string, srv ftpServerState) string {
	name, dom, at := strings.Cut(strings.ToLower(login), "@")
	if name != "anonymous" && name != "ftp" {
		return ""
	}
	if !at {
		ip, err := netip.ParseAddr(addr)
		if err != nil {
			return ""
		}
		return srv.IPs[ip.Unmap().String()]
	}
	for _, k := range allKinds {
		if o, ok, err := a.readOwner(k, dom); err == nil && ok {
			return o.Owner
		}
	}
	return ""
}

// anonLogin answers one question of Pure-FTPd; "" = not known here.
func (a *Agent) anonLogin(login, addr string) string {
	srv := a.ftpServer()
	if !srv.Anonymous {
		return ""
	}
	owner := a.anonOwner(login, addr, srv)
	if owner == "" {
		return ""
	}
	e, err := a.home(owner)
	if err != nil {
		return ""
	}
	st, on := a.anonState(e.uid)
	if !on || strings.HasPrefix(shadowHash(e.name), "!") { // off, or the account is suspended
		return ""
	}
	defer a.lock("ftpanon")()
	root, err := openHome(e)
	if err != nil {
		return ""
	}
	defer root.Close()
	// the home may have moved, or its rights were set again
	if err := a.anonOpen(root, e, st.Uploads && srv.Uploads); err != nil {
		a.Log.Warn("anonymous ftp", "user", e.name, "err", err)
		return ""
	}
	id := anonUID(e.uid)
	return fmt.Sprintf("auth_ok:1\nuid:%d\ngid:%d\ndir:%s/./\nend\n", id, id, filepath.Join(e.home, anonDir))
}

func (a *Agent) anonConn(c io.ReadWriter) {
	q := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(c, 16<<10))
	for sc.Scan() {
		if sc.Text() == "end" {
			break
		}
		if k, v, ok := strings.Cut(sc.Text(), ":"); ok {
			q[k] = v
		}
	}
	ans := a.anonLogin(q["account"], q["localhost"])
	if ans == "" {
		ans = "auth_ok:0\nend\n"
	}
	_, _ = io.WriteString(c, ans)
}

// serveFTPAnon answers Pure-FTPd and looks after the uploads.
func (a *Agent) serveFTPAnon(ctx context.Context) {
	if a.Cfg.NoSystemd {
		return
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Minute):
				a.anonSweepAll()
				a.keepClosed(ctx)
			}
		}
	}()
	_ = os.Remove(svcconf.FTPAuthSocket)
	old := syscall.Umask(0o177)
	ln, err := net.Listen("unix", svcconf.FTPAuthSocket)
	syscall.Umask(old)
	if err != nil {
		a.Log.Warn("anonymous ftp", "err", err)
		return
	}
	go func() { <-ctx.Done(); _ = ln.Close() }()
	slots := make(chan struct{}, 32)
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(time.Second)
			continue
		}
		slots <- struct{}{}
		go func() {
			defer func() { _ = c.Close(); <-slots }()
			_ = c.SetDeadline(time.Now().Add(15 * time.Second))
			a.anonConn(c)
		}()
	}
}

func (a *Agent) anonSweepAll() {
	files, _ := filepath.Glob(filepath.Join(a.etcDir(), "ftp-anon", "*.json"))
	if len(files) == 0 {
		return
	}
	ents, err := readPasswd()
	if err != nil {
		return
	}
	for _, e := range ents {
		if _, on := a.anonState(e.uid); !on || !a.isManaged(e) {
			continue
		}
		if root, err := openHome(e); err == nil {
			a.anonSweep(root, e, 2*time.Minute)
			root.Close()
		}
	}
}
