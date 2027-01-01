package agent

// Mailbox Conversion: a mailbox keeps every message in a file of its own
// (maildir) or many messages in a few larger files (mdbox). The mdbox files
// are in the folder "mdbox" of the mailbox; while it exists, it is what the
// mail server uses, and the entry in Dovecot's passwd-file says so. The system
// mailbox (~/mail) is always a maildir, because Postfix itself writes to it.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

const (
	mdboxDir     = "mdbox"
	mdboxNew     = "mdbox.new"
	mdboxOld     = "mdbox.old"
	maildirNew   = "maildir.new"
	cpFormatFile = "mailbox_format.cpanel" // where a cPanel server keeps the format of a mailbox
	mdboxKV      = "userdb_xp_format=mdbox userdb_xp_dir=/" + mdboxDir + " userdb_quota=count:Mailbox userdb_quota_vsizes=yes"
)

func init() {
	gateExempt[rpc.MMailConvert] = "server (one mailbox of a hosting account, inside its home)"
}

func isDirIn(root *os.Root, p string) bool {
	fi, err := root.Lstat(p)
	return err == nil && fi.IsDir()
}

func isMdbox(root *os.Root, box string) bool { return isDirIn(root, box+"/"+mdboxDir+"/storage") }

// setFormatExtra sets or removes the format in a passwd-file extra field.
func setFormatExtra(extra string, mdbox bool) string {
	var keep []string
	for _, kv := range strings.Fields(extra) {
		k, _, _ := strings.Cut(kv, "=")
		if k != "userdb_xp_format" && k != "userdb_xp_dir" && k != "userdb_quota" && k != "userdb_quota_vsizes" {
			keep = append(keep, kv)
		}
	}
	if mdbox {
		keep = append(keep, mdboxKV)
	}
	return strings.Join(keep, " ")
}

// adoptMdbox puts the mdbox files of a mailbox that came from a cPanel server
// into the folder they have here.
func adoptMdbox(root *os.Root, box string, e passwdEntry) error {
	if !isDirIn(root, box+"/storage") || !isDirIn(root, box+"/mailboxes") || isMdbox(root, box) {
		return nil
	}
	if b, err := root.ReadFile(box + "/" + cpFormatFile); err == nil && strings.TrimSpace(string(b)) == "maildir" {
		return nil // files of an earlier format
	}
	if err := mkdirOwned(root, box+"/"+mdboxDir, 0o700, e.uid, e.gid, false); err != nil {
		return err
	}
	for _, n := range []string{"mailboxes", "storage"} {
		if err := root.Rename(box+"/"+n, box+"/"+mdboxDir+"/"+n); err != nil {
			return mapFSErr(err, box)
		}
	}
	if b, err := root.ReadFile(box + "/subscriptions"); err == nil {
		_ = createFileOwned(root, box+"/"+mdboxDir+"/subscriptions", b, 0o600, e.uid, e.gid)
	}
	_ = root.Remove(box + "/" + cpFormatFile)
	return nil
}

// adoptSystemMdbox brings the messages of a system mailbox that was an mdbox
// into the maildir.
func (a *Agent) adoptSystemMdbox(ctx context.Context, e passwdEntry) error {
	root, err := openHome(e)
	if err != nil {
		return err
	}
	defer root.Close()
	if !isDirIn(root, "mail/storage") || !isDirIn(root, "mail/mailboxes") {
		return nil
	}
	if b, err := root.ReadFile("mail/" + cpFormatFile); err == nil && strings.TrimSpace(string(b)) == "maildir" {
		return nil
	}
	const at = "mail/" + mdboxOld
	if err := mkdirOwned(root, at, 0o700, e.uid, e.gid, false); err != nil {
		return err
	}
	for _, n := range []string{"mailboxes", "storage"} {
		if err := root.Rename("mail/"+n, at+"/"+n); err != nil {
			return mapFSErr(err, "mail")
		}
	}
	a.trySystemBox(e.name)
	if err := dsyncBox(ctx, "sync", "-1", "-R", "-u", e.name, "mdbox:"+filepath.Join(e.home, at)); err != nil {
		return err
	}
	return removeAllIn(root, at)
}

// dsyncBox runs doveadm backup or sync. Code 2 means that the mailbox changed
// meanwhile: once more.
func dsyncBox(ctx context.Context, args ...string) error {
	var err error
	for range 4 {
		var b []byte
		b, err = exec.CommandContext(ctx, "doveadm", append([]string{"-o", "namespace/inbox/separator=."}, args...)...).CombinedOutput()
		out := string(b)
		if err == nil {
			return nil
		}
		if s := strings.TrimSpace(out); s != "" {
			if len(s) > 600 {
				s = s[len(s)-600:]
			}
			err = errf("action_failed", "%s", s)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return err
}

// reMdboxPath matches the mdbox files of a mailbox in a home folder.
var reMdboxPath = regexp.MustCompile(`^(mail/[^/]+/[^/]+)/mdbox(/.*)?$`)

var reSize = regexp.MustCompile(`,S=(\d+)`)

// fixMaildirSizes corrects names whose size is not the one of the file; the
// conversion refuses such a message.
func fixMaildirSizes(ctx context.Context, root *os.Root, box string) error {
	ents, err := fs.ReadDir(root.FS(), box)
	if err != nil {
		return mapFSErr(err, box)
	}
	dirs := []string{box}
	for _, d := range ents {
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") {
			dirs = append(dirs, box+"/"+d.Name())
		}
	}
	for _, d := range dirs {
		for _, s := range []string{"/cur", "/new"} {
			l, _ := fs.ReadDir(root.FS(), d+s)
			for _, f := range l {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				m := reSize.FindStringSubmatchIndex(f.Name())
				if m == nil || !f.Type().IsRegular() {
					continue
				}
				fi, err := f.Info()
				if err != nil {
					continue
				}
				if n := f.Name(); n[m[2]:m[3]] != strconv.FormatInt(fi.Size(), 10) {
					fixed := n[:m[2]] + strconv.FormatInt(fi.Size(), 10) + regexp.MustCompile(`^,W=\d+`).ReplaceAllString(n[m[3]:], "")
					if err := root.Rename(d+s+"/"+n, d+s+"/"+fixed); err != nil && !errors.Is(err, fs.ErrNotExist) {
						return mapFSErr(err, d)
					}
				}
			}
		}
	}
	return nil
}

// maildirParts are the entries of a mailbox folder that belong to the maildir.
func maildirParts(root *os.Root, box string) ([]string, error) {
	ents, err := fs.ReadDir(root.FS(), box)
	if err != nil {
		return nil, mapFSErr(err, box)
	}
	var out []string
	for _, d := range ents {
		n := d.Name()
		switch {
		case d.IsDir() && (n == "cur" || n == "new" || n == "tmp" || n[0] == '.'),
			n == "maildirfolder", n == "maildirsize", n == "subscriptions", strings.HasPrefix(n, "dovecot-"),
			strings.HasPrefix(n, "dovecot.index"), strings.HasPrefix(n, "dovecot.list.index"), strings.HasPrefix(n, "dovecot.mailbox.log"):
			out = append(out, n)
		}
	}
	return out, nil
}

func (a *Agent) mailConvert(ctx context.Context, p rpc.MailConvertReq) (rpc.MailConvertResult, error) {
	res := rpc.MailConvertResult{}
	if p.Format != "maildir" && p.Format != "mdbox" {
		return res, errf("bad_params", "format")
	}
	if a.dovecotV24() {
		return res, errf("unsupported", "the conversion needs Dovecot 2.3")
	}
	local, domain, err := splitEmail(p.Email)
	if err != nil {
		return res, err
	}
	addr, err := a.boxLogin(p.User, p.Email)
	if err != nil {
		return res, err
	}
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	root, err := openHome(e)
	if err != nil {
		return res, err
	}
	defer root.Close()
	box := "mail/" + domain + "/" + local
	if err := checkNoSymlinks(root, box); err != nil {
		return res, err
	}
	defer a.lock("mailconvert:" + addr)()
	abs := filepath.Join(e.home, box)
	now := isMdbox(root, box)
	if now == (p.Format == "mdbox") {
		res.State = "same"
		if p.DeleteOld {
			return res, dropOldFormat(root, box, now)
		}
		return res, nil
	}
	for _, n := range []string{mdboxNew, maildirNew} { // what a stopped conversion left
		if err := removeAllIn(root, box+"/"+n); err != nil {
			return res, err
		}
	}
	to, from := "mdbox:"+filepath.Join(abs, mdboxNew), "maildir:"+abs
	if !now {
		if err := fixMaildirSizes(ctx, root, box); err != nil {
			return res, err
		}
	} else {
		to, from = "maildir:"+filepath.Join(abs, maildirNew), "mdbox:"+filepath.Join(abs, mdboxOld)
	}
	// twice: the second run has only what arrived during the first
	for range 2 {
		if err := dsyncBox(ctx, "backup", "-u", addr, to); err != nil {
			for _, n := range []string{mdboxNew, maildirNew} {
				_ = removeAllIn(root, box+"/"+n)
			}
			return res, err
		}
	}
	if err := a.switchFormat(ctx, root, box, addr, !now); err != nil {
		return res, err
	}
	// what was delivered to the old files until the change
	for i := range 2 {
		if i > 0 {
			time.Sleep(2 * time.Second)
		}
		if err := dsyncBox(ctx, "sync", "-1", "-R", "-u", addr, from); err != nil {
			a.Log.Warn("mailbox conversion: last messages", "mailbox", addr, "err", err)
			return res, errf("action_failed", "the mailbox was converted, but the newest messages are still in the old files: %v", err)
		}
	}
	res.State = "converted"
	if p.DeleteOld {
		return res, dropOldFormat(root, box, !now)
	}
	return res, nil
}

// switchFormat puts the new files in place and tells Dovecot.
func (a *Agent) switchFormat(ctx context.Context, root *os.Root, box, addr string, mdbox bool) error {
	defer a.lock("mail")()
	if mdbox {
		if err := removeAllIn(root, box+"/"+mdboxOld); err != nil {
			return err
		}
		if err := root.Rename(box+"/"+mdboxNew, box+"/"+mdboxDir); err != nil {
			return mapFSErr(err, box)
		}
	} else {
		old, err := maildirParts(root, box) // older than the mdbox, not in use
		if err != nil {
			return err
		}
		for _, n := range old {
			if err := removeAllIn(root, path.Join(box, n)); err != nil {
				return err
			}
		}
		ents, err := fs.ReadDir(root.FS(), box+"/"+maildirNew)
		if err != nil {
			return mapFSErr(err, box)
		}
		for _, d := range ents {
			if err := root.Rename(box+"/"+maildirNew+"/"+d.Name(), box+"/"+d.Name()); err != nil {
				return mapFSErr(err, box)
			}
		}
		_ = root.Remove(box + "/" + maildirNew)
	}
	if err := a.updatePasswd(addr, func(f []string) []string {
		f[6] = setFormatExtra(f[6], mdbox)
		return f
	}); err != nil {
		return err
	}
	a.fixDovecotPerms()
	_, _ = run(ctx, nil, "doveadm", "kick", addr) // open programs come back with the new files; 68 = none was open
	if !mdbox {
		if err := root.Rename(box+"/"+mdboxDir, box+"/"+mdboxOld); err != nil {
			return mapFSErr(err, box)
		}
	}
	return nil
}

func dropOldFormat(root *os.Root, box string, mdbox bool) error {
	old := []string{mdboxOld}
	if mdbox {
		l, err := maildirParts(root, box)
		if err != nil {
			return err
		}
		old = append(old, l...)
	}
	for _, n := range old {
		if err := removeAllIn(root, path.Join(box, n)); err != nil {
			return err
		}
	}
	return nil
}

// mailFormats lists the mailboxes of an account that are not a maildir.
func (a *Agent) mailFormats(_ context.Context, _ rpc.Empty) (rpc.MailFormats, error) {
	out := rpc.MailFormats{Mdbox: []string{}}
	m, err := readMap(a.dovecotPasswd(), ":")
	if err != nil {
		return out, err
	}
	for _, kv := range m {
		if slices.Contains(strings.FieldsFunc(kv[1], func(r rune) bool { return r == ' ' || r == ':' }), "userdb_xp_format=mdbox") {
			out.Mdbox = append(out.Mdbox, kv[0])
		}
	}
	return out, nil
}
