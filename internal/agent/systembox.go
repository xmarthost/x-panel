// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/xmarthost/x-panel/internal/mailx"
)

// The system mailbox of an account is ~/mail itself: what cron and other
// programs send to the user name, and forwarders to ":system:". Its login is
// the user name without a domain, with the account's own password.
//
// Postfix's local(8) delivers it with the rights of the account. Its
// forward_path points at root-owned files in ForwardDir (installer):
//
//	<user>            "/home/<user>/mail/"          the Maildir
//	<user>+p<hash>    "|/home/<user>/program args"  one file per program (+f: used by filters)
//
// so forwarders reach them as <user>@localhost and <user>+p<hash>@localhost.
func (a *Agent) forwardDir() string { return filepath.Join(a.postfixDir(), "forward") }

// shadowFile is a variable for tests.
var shadowFile = "/etc/shadow"

func shadowHash(user string) string {
	b, err := os.ReadFile(shadowFile)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.SplitN(l, ":", 3); len(f) == 3 && f[0] == user {
			return f[1]
		}
	}
	return ""
}

// syncSystemBox makes the mailbox and copies the account's password hash.
// The caller holds the "mail" lock.
func (a *Agent) syncSystemBox(e passwdEntry) error {
	root, err := openHome(e)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, d := range []string{"", "/cur", "/new", "/tmp", "/" + DovecotHomeDir} {
		if err := mkdirOwned(root, "mail"+d, 0o700, e.uid, e.gid, false); err != nil {
			return err
		}
	}
	if err := addMailFolders(root, "mail", e); err != nil {
		return err
	}
	hash := strings.TrimLeft(shadowHash(e.name), "!")
	if hash == "" || hash == "*" || strings.ContainsAny(hash, ": ") {
		hash = "*" // never matches
	}
	hash = withLocks(a.mailLocked(e.uid), false, "{CRYPT}"+hash)
	line := passwdLine(hash, e, filepath.Join(e.home, "mail"), 0, a.dovecotV24())
	m, err := readMap(a.dovecotPasswd(), ":")
	if err != nil {
		return err
	}
	same := false
	for _, kv := range m {
		same = same || kv[0] == e.name && kv[1] == line
	}
	if !same {
		if err := writeMap(a.dovecotPasswd(), ":", upsert(e.name, line)(m), 0o640); err != nil {
			return err
		}
		a.fixDovecotPerms()
	}
	return a.writeForward(e.name, filepath.Join(e.home, "mail")+"/\n")
}

func (a *Agent) writeForward(name, content string) error {
	if err := os.MkdirAll(a.forwardDir(), 0o755); err != nil {
		return err
	}
	f := filepath.Join(a.forwardDir(), name)
	if b, err := os.ReadFile(f); err == nil && string(b) == content {
		return nil
	}
	return writeAtomic(f, []byte(content), 0o644, -1, -1)
}

func (a *Agent) trySystemBox(user string) {
	e, err := a.home(user)
	if err == nil {
		defer a.lock("mail")()
		err = a.syncSystemBox(e)
	}
	if err != nil {
		a.Log.Warn("system mailbox", "user", user, "err", err)
	}
}

// dropSystemBox forgets the login and the forward files of a user name.
func (a *Agent) dropSystemBox(user string) {
	defer a.lock("mail")()
	m, err := readMap(a.dovecotPasswd(), ":")
	if err == nil {
		n := len(m)
		if m = remove(func(k string) bool { return k == user })(m); len(m) != n {
			err = writeMap(a.dovecotPasswd(), ":", m, 0o640)
			a.fixDovecotPerms()
		}
	}
	if err != nil {
		a.Log.Warn("system mailbox", "user", user, "err", err)
	}
	for _, f := range a.forwardFiles(user) {
		_ = os.Remove(f)
	}
}

// forwardFiles lists the user's own file and the ones of its programs.
func (a *Agent) forwardFiles(user string) []string {
	l, _ := filepath.Glob(filepath.Join(a.forwardDir(), user+"+[pf]*"))
	return append(l, filepath.Join(a.forwardDir(), user))
}

var interpreters = map[string]string{".php": "/usr/bin/php", ".pl": "/usr/bin/perl", ".py": "/usr/bin/python3", ".sh": "/bin/bash", ".rb": "/usr/bin/ruby"}

// pipeTarget is the address of a program a forwarder uses.
func (a *Agent) pipeTarget(e passwdEntry, cmd string) (string, error) {
	sum := sha256.Sum256([]byte(cmd))
	name := e.name + "+p" + hex.EncodeToString(sum[:5])
	return name + "@localhost", a.pipeFile(e, cmd, name)
}

// pipeFile writes the forward file of a program.
func (a *Agent) pipeFile(e passwdEntry, cmd, name string) error {
	prog, args, _ := strings.Cut(cmd, " ")
	root, err := openHome(e)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.Open(prog)
	if err != nil {
		return errf("pipe_program_missing", "%s", prog)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return errf("pipe_program_missing", "%s", prog)
	}
	line := filepath.Join(e.home, prog)
	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil || string(head) != "#!" || st.Mode()&0o100 == 0 {
		if in := interpreters[strings.ToLower(filepath.Ext(prog))]; in != "" {
			line = in + " " + line
		} else if st.Mode()&0o100 == 0 {
			return errf("pipe_program_not_executable", "%s", prog)
		}
	}
	if args != "" {
		line += " " + args
	}
	return a.writeForward(name, "\"|"+line+"\"\n")
}

// sweepPipes removes the files of programs no forwarder uses any more.
func (a *Agent) sweepPipes(user string) {
	b, err := os.ReadFile(filepath.Join(a.postfixDir(), "valias"))
	if err != nil {
		return
	}
	for _, f := range a.forwardFiles(user) {
		if n := filepath.Base(f); strings.HasPrefix(n, user+"+p") && !strings.Contains(string(b), n+"@localhost") {
			_ = os.Remove(f)
		}
	}
}

// renameSystemBox moves the login, the forward files and the forwarders that
// point at them to the new user name.
func (a *Agent) renameSystemBox(ctx context.Context, r relocation) error {
	e, err := a.home(r.NewUser)
	if err != nil {
		return err
	}
	unlock := a.lock("mail")
	defer unlock()
	for _, f := range a.forwardFiles(r.User) {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		name := r.NewUser + strings.TrimPrefix(filepath.Base(f), r.User)
		if err := a.writeForward(name, string(replacePath(b, r.From, r.To))); err != nil {
			return err
		}
		_ = os.Remove(f)
	}
	p := filepath.Join(a.postfixDir(), "valias")
	b, err := os.ReadFile(p)
	if err == nil {
		re := regexp.MustCompile(`([ ,])` + regexp.QuoteMeta(r.User) + `(\+p[0-9a-f]{10})?@localhost`)
		if nb := re.ReplaceAll(b, []byte("${1}"+r.NewUser+"${2}@localhost")); string(nb) != string(b) {
			if err := writeAtomic(p, nb, 0o644, -1, -1); err != nil {
				return err
			}
			if err := a.postmap(ctx, "valias"); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := editMap(a.dovecotPasswd(), ":", 0o640, remove(func(k string) bool { return k == r.User })); err != nil {
		return err
	}
	return a.syncSystemBox(e)
}

// renderDefaults writes vdefault: the message a sender gets for an unknown
// address of a domain whose default address is ":fail: text". Postfix looks
// up the address first, then the domain, so every known address is listed.
// Built from valias and vreject whenever one of them changes.
func (a *Agent) renderDefaults(ctx context.Context) error {
	rej, err := readMap(filepath.Join(a.postfixDir(), "vreject"), " ")
	if err != nil {
		return err
	}
	text := map[string]string{}
	for _, kv := range rej {
		if d, ok := strings.CutPrefix(kv[0], "@"); ok {
			text[d] = kv[1]
		}
	}
	out := [][2]string{}
	if len(text) > 0 {
		known, err := readMap(filepath.Join(a.postfixDir(), "valias"), " ")
		if err != nil {
			return err
		}
		for _, kv := range known {
			if i := strings.LastIndex(kv[0], "@"); i > 0 && text[kv[0][i+1:]] != "" {
				out = append(out, [2]string{kv[0], "DUNNO"})
			}
		}
		for d, t := range text {
			out = append(out, [2]string{d, t})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	path := filepath.Join(a.postfixDir(), "vdefault")
	old, err := readMap(path, " ")
	if err != nil {
		return err
	}
	if len(old) == len(out) {
		same := true
		for i := range old {
			same = same && old[i] == out[i]
		}
		if same {
			return nil
		}
	}
	if err := writeMap(path, " ", out, 0o644); err != nil {
		return err
	}
	return a.postmap(ctx, "vdefault")
}

// forwardTargets turns destinations into alias targets, or a refusal text.
func (a *Agent) forwardTargets(owner string, list []string) (dests []string, reject string, err error) {
	seen := map[string]bool{}
	for _, s := range list {
		if strings.TrimSpace(s) == "" {
			continue
		}
		d, err := mailx.ParseDestination(s)
		if err != nil {
			return nil, "", mailxErr(err)
		}
		to := d.Value
		switch d.Kind {
		case "fail":
			reject = d.Value
			continue
		case "blackhole":
			to = "devnull@localhost"
		case "domain":
			to = "@" + d.Value
		case "system", "pipe":
			e, err := a.home(owner)
			if err != nil {
				return nil, "", err
			}
			if err := a.syncSystemBox(e); err != nil {
				return nil, "", err
			}
			if to = e.name + "@localhost"; d.Kind == "pipe" {
				if to, err = a.pipeTarget(e, d.Value); err != nil {
					return nil, "", err
				}
			}
		}
		if !seen[to] {
			seen[to] = true
			dests = append(dests, to)
		}
	}
	return dests, reject, nil
}

// systemUsage adds up the system mailbox: ~/mail without the domains' folders.
func systemUsage(ctx context.Context, root *os.Root) (int64, error) {
	if err := checkNoSymlinks(root, "mail"); err != nil {
		return 0, err
	}
	ents, err := fs.ReadDir(root.FS(), "mail")
	if err != nil {
		return 0, err
	}
	var total int64
	for _, de := range ents {
		n := de.Name()
		if !de.IsDir() || !(n == "cur" || n == "new" || strings.HasPrefix(n, ".")) {
			continue
		}
		err := fs.WalkDir(root.FS(), "mail/"+n, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
			return nil
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
