// SPDX-License-Identifier: Apache-2.0

package agent

// The server-wide mail tools: reports from the log, ownership and modes of
// the mailboxes, and the processes of the spam scanner.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailstat"
)

func init() {
	gateExempt[rpc.MMailStats] = "server (read-only, figures from the mail log)"
	gateExempt[rpc.MMailPerms] = "server (mailboxes of hosting accounts only, inside their homes)"
	gateExempt[rpc.MMailFormats] = "server (read-only)"
	gateExempt[rpc.MSpamdSet] = "server (four numbers, checked and rolled back)"
	gateExempt[rpc.MProcHunt] = "server (ends listed programs of hosting accounts only)"
}

func (a *Agent) mailAdminRoutes() map[string]handler {
	return map[string]handler{rpc.MMailStats: bind(a.mailStats), rpc.MMailPerms: bind(a.mailPerms), rpc.MMailConvert: bind(a.mailConvert), rpc.MMailFormats: bind(a.mailFormats), rpc.MSpamdSet: bind(a.spamdSet), rpc.MProcHunt: bind(a.procHunt)}
}

const mailStatLines = 3000000

func (a *Agent) mailStats(ctx context.Context, p rpc.MailStatsReq) (mailstat.Report, error) {
	from, to := time.Unix(p.From, 0), time.Unix(p.To, 0)
	if p.From < 0 || !to.After(from) || to.Sub(from) > 400*24*time.Hour {
		return mailstat.Report{}, errf("bad_params", "time")
	}
	ps := mailstat.New(from, to, time.Now())
	files := mailLogsSince(from)
	if len(files) > 0 {
		for _, f := range files {
			if ctx.Err() != nil || !readLog(f, func(r io.Reader) bool { return ps.Read(r, mailStatLines) }) {
				break
			}
		}
	} else {
		if !lookPathFn("journalctl") {
			return mailstat.Report{}, errf("not_installed", "no mail log and no journald")
		}
		cctx, cancel := context.WithCancel(ctx)
		defer cancel()
		// the programs of Postfix log under these units on all supported systems
		c := exec.CommandContext(cctx, "journalctl", "-u", "postfix*", "--no-pager", "-q", "-o", "short-iso", "--since", "@"+strconv.FormatInt(p.From, 10), "--until", "@"+strconv.FormatInt(p.To, 10)) // #nosec G204 -- numbers only
		out, err := c.StdoutPipe()
		if err == nil {
			err = c.Start()
		}
		if err != nil {
			return mailstat.Report{}, errf("action_failed", "the journal could not be read")
		}
		ps.Read(out, mailStatLines)
		cancel()
		_ = c.Wait()
	}
	if ctx.Err() != nil {
		return mailstat.Report{}, errf("action_failed", "the log is too long for this report, choose less time")
	}
	r := ps.Report()
	for i, s := range r.Sent {
		if s.User != "" {
			if u, err := user.LookupId(s.User); err == nil {
				r.Sent[i].User = u.Username
			}
		}
	}
	return r, nil
}

// mailLogsSince are the log and its rotated parts that still matter, oldest first.
func mailLogsSince(from time.Time) []string {
	type part struct {
		path string
		at   time.Time
	}
	l := []part{}
	for _, f := range MailLogFiles {
		names, _ := filepath.Glob(f + "*")
		for _, n := range names {
			if fi, err := os.Lstat(n); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 && !fi.ModTime().Before(from) {
				l = append(l, part{n, fi.ModTime()})
			}
		}
		if len(l) > 0 {
			break
		}
	}
	slices.SortFunc(l, func(a, b part) int { return a.at.Compare(b.at) })
	out := []string{}
	for _, x := range l {
		out = append(out, x.path)
	}
	return out
}

func readLog(path string, fn func(io.Reader) bool) bool {
	f, err := os.Open(path) // #nosec G304 -- the system's own mail log
	if err != nil {
		return true
	}
	defer f.Close()
	if !strings.HasSuffix(path, ".gz") {
		return fn(f)
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return true
	}
	defer z.Close()
	return fn(z)
}

// ---- ownership and modes ----------------------------------------------------------

func (a *Agent) mailPerms(ctx context.Context, p rpc.MailPermsReq) (rpc.MailPermsResult, error) {
	res := rpc.MailPermsResult{Accounts: []rpc.MailPermsAccount{}}
	for _, name := range p.Users {
		if ctx.Err() != nil {
			return res, errf("action_failed", "stopped before the end")
		}
		x := rpc.MailPermsAccount{User: name}
		if e, err := lookupUser(name); err != nil || !a.isManaged(e) {
			x.Error = "no such account"
		} else {
			x.Checked, x.Fixed, err = mailPermsFix(ctx, e)
			if err != nil {
				x.Error = err.Error()
			}
		}
		res.Accounts = append(res.Accounts, x)
	}
	return res, nil
}

// mailPermsFix gives ~/mail back to its account. The walk cannot leave the home
// (os.Root); links and files with a second name are left alone, because such a
// name could belong to a file of somebody else.
func mailPermsFix(ctx context.Context, e passwdEntry) (checked, fixed int, err error) {
	home, err := openHome(e)
	if err != nil {
		return 0, 0, err
	}
	defer home.Close()
	if fi, err := home.Lstat("mail"); err != nil || !fi.IsDir() {
		return 0, 0, nil
	}
	root, err := home.OpenRoot("mail")
	if err != nil {
		return 0, 0, err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, werr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if werr != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		fi, err := root.Lstat(p)
		if err != nil || !fi.IsDir() && !fi.Mode().IsRegular() {
			return nil
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || !fi.IsDir() && st.Nlink != 1 {
			return nil
		}
		checked++
		mode, want := fi.Mode().Perm(), fs.FileMode(0)
		if fi.IsDir() {
			want = mode&0o750 | 0o700
		} else {
			want = mode&0o640 | 0o600
			if fi.Size() == 0 && strings.HasPrefix(d.Name(), "dovecot-uidvalidity.") {
				want = mode // Dovecot keeps these read-only
			}
		}
		did := false
		if int(st.Uid) != e.uid || int(st.Gid) != e.gid {
			if err := root.Lchown(p, e.uid, e.gid); err != nil {
				return nil
			}
			did = true
		}
		if mode != want || fi.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 {
			if err := root.Chmod(p, want); err == nil {
				did = true
			}
		}
		if did {
			fixed++
		}
		return nil
	})
	return checked, fixed, err
}

// ---- processes of the spam scanner ------------------------------------------------

func spamdFiles() []string {
	return []string{filepath.Join(RspamdConfDir, "override.d", "worker-normal.inc"), filepath.Join(RspamdConfDir, "override.d", "options.inc")}
}

// spamdSet writes the numbers of the scanning processes; 0 = the default of Rspamd.
func (a *Agent) spamdSet(ctx context.Context, p rpc.SpamdConf) (rpc.Empty, error) {
	for _, x := range []struct{ v, lo, hi int }{{p.Children, 1, 64}, {p.PerChild, 1, 1000000}, {p.Timeout, 5, 600}, {p.ChildTimeout, 5, 600}} {
		if x.v != 0 && (x.v < x.lo || x.v > x.hi) {
			return rpc.Empty{}, errf("bad_params", "%d", x.v)
		}
	}
	if !lookPathFn("rspamd") {
		return rpc.Empty{}, errf("not_installed", "rspamd is not installed")
	}
	defer a.lock("rspamd")()
	line := func(b *strings.Builder, k string, v int, unit string) {
		if v > 0 {
			fmt.Fprintf(b, "%s = %d%s;\n", k, v, unit)
		}
	}
	var w, o strings.Builder
	line(&w, "count", p.Children, "")
	line(&w, "max_tasks", p.PerChild, "")
	line(&w, "timeout", p.Timeout, "s")
	line(&w, "task_timeout", p.ChildTimeout, "s")
	line(&o, "task_timeout", p.ChildTimeout, "s")
	fl := &svcFiles{}
	for i, body := range []string{w.String(), o.String()} {
		path := spamdFiles()[i]
		if b, err := os.ReadFile(path); err == nil && !bytes.HasPrefix(b, []byte(managedMark)) { // #nosec G304 -- fixed path
			return rpc.Empty{}, errf("own_file_exists", "%s was not written by xPanel", path)
		}
		var err error
		if body == "" {
			err = fl.drop(path)
		} else {
			err = fl.put(path, []byte(managedMark+" (Spamd Startup Configuration)\n"+body), 0o644)
		}
		if err != nil {
			fl.back()
			return rpc.Empty{}, err
		}
	}
	if !fl.changed {
		return rpc.Empty{}, nil
	}
	if lookPathFn("rspamadm") {
		cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		o, err := run(cctx, nil, "rspamadm", "configtest")
		cancel()
		if err != nil {
			fl.back()
			return rpc.Empty{}, errf("rspamd_config_invalid", "%s", strings.TrimSpace(lastLines(o, 3)))
		}
	}
	if err := a.systemctl(ctx, "restart", a.L.RspamdUnit); err != nil {
		fl.back()
		_ = a.systemctl(ctx, "restart", a.L.RspamdUnit)
		return rpc.Empty{}, errf("rspamd_config_invalid", "%s", lastLines(err.Error(), 3))
	}
	return rpc.Empty{}, nil
}

// ---- unwanted programs --------------------------------------------------------------

// unwanted is how a program is known: by its name, or by text inside it, so
// that a renamed copy is found as well.
var unwanted = map[string]struct{ names, marks []string }{
	"BitchX":           {[]string{"bitchx"}, []string{"BitchX-", "BitchX by"}},
	"bnc":              {[]string{"bnc", "znc", "sbnc", "ezbounce", "muh"}, []string{"https://znc.in", "shroudBNC", "ezbounce"}},
	"eggdrop":          {[]string{"eggdrop"}, []string{"Eggdrop v", "eggdrop v"}},
	"generic-sniffers": {[]string{"linsniffer", "linsniff", "sniffit", "dsniff", "ettercap", "tcpdump", "tshark", "ngrep"}, []string{"linsniffer", "dsniff", "Ettercap"}},
	"guardservices":    {[]string{"guardservices"}, []string{"guardservices"}},
	"ircd":             {[]string{"ircd", "unrealircd", "inspircd", "ngircd", "ircd-hybrid", "ircd-ratbox", "charybdis", "solanum"}, []string{"UnrealIRCd", "InspIRCd", "ngIRCd", "ircd-hybrid", "ircd-ratbox"}},
	"psyBNC":           {[]string{"psybnc"}, []string{"psyBNC"}},
	"ptlink":           {[]string{"ptlink", "ptlink-ircd"}, []string{"PTlink"}},
	"services":         {nil, []string{"Anope IRC Services", "Atheme IRC Services", "IRC Services version"}},
}

const huntRead = 32 << 20

// kindOf says which unwanted program a process is; "" = none of them.
// The agent may not look into the programs of others (CAP_SYS_PTRACE), so run
// does it as the account itself.
func kindOf(dir string, kinds []string, seen map[string]string, run func(argv ...string) (string, error)) string {
	comm, _ := os.ReadFile(filepath.Join(dir, "comm")) // #nosec G304 -- below /proc
	args, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
	first, _, _ := bytes.Cut(args, []byte{0})
	exe, _ := os.Readlink(filepath.Join(dir, "exe"))
	names := []string{}
	for _, n := range []string{strings.TrimSpace(string(comm)), filepath.Base(string(first)), filepath.Base(strings.TrimSuffix(exe, " (deleted)"))} {
		names = append(names, strings.ToLower(n))
	}
	for _, k := range kinds {
		for _, n := range unwanted[k].names {
			if slices.Contains(names, n) {
				return k
			}
		}
	}
	st, err := run("stat", "-L", "-c", "%d %i %Y %u", filepath.Join(dir, "exe")) // the program itself, also when deleted
	id := strings.TrimSpace(st)
	if err != nil || strings.HasSuffix(id, " 0") { // programs of the system are what their name says
		return ""
	}
	if k, ok := seen[id]; ok {
		return k
	}
	kind := ""
	if b, err := run("head", "-c", strconv.Itoa(huntRead), filepath.Join(dir, "exe")); err == nil {
		for _, k := range kinds {
			for _, m := range unwanted[k].marks {
				if kind == "" && strings.Contains(b, m) {
					kind = k
				}
			}
		}
	}
	seen[id] = kind
	return kind
}

// procHunt ends the chosen programs when they run as a hosting account.
func (a *Agent) procHunt(ctx context.Context, p rpc.ProcHuntReq) (rpc.ProcHuntResult, error) {
	res := rpc.ProcHuntResult{Killed: []rpc.ProcHit{}}
	for _, k := range p.Kinds {
		if _, ok := unwanted[k]; !ok {
			return res, errf("bad_params", "kind")
		}
	}
	ents, err := os.ReadDir(procDir)
	if err != nil {
		return res, errf("action_failed", "cannot read the process list")
	}
	owners, seen := map[int]*passwdEntry{}, map[string]string{}
	for _, d := range ents {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid < 2 || ctx.Err() != nil {
			continue
		}
		uid, err := procUID(pid)
		if err != nil || uid < 1000 {
			continue
		}
		e, ok := owners[uid]
		if !ok {
			if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
				if x, err := lookupUser(u.Username); err == nil && a.isManaged(x) && !slices.Contains(p.Trusted, x.name) {
					e = &x
				}
			}
			owners[uid] = e
		}
		if e == nil {
			continue
		}
		dir := filepath.Join(procDir, d.Name())
		kind := kindOf(dir, p.Kinds, seen, func(argv ...string) (string, error) {
			c, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			out, err := userCmd(c, *e, argv...).Output()
			return string(out), err
		})
		if kind == "" {
			continue
		}
		args, _ := os.ReadFile(filepath.Join(dir, "cmdline")) // #nosec G304 -- below /proc
		cmd := strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(string(args[:min(len(args), 300)]), "\x00", " "), ""))
		if now, err := procUID(pid); err != nil || now != uid { // the number belongs to somebody else by now
			continue
		}
		if err := killPID(pid, syscall.SIGKILL); err != nil {
			continue
		}
		res.Killed = append(res.Killed, rpc.ProcHit{PID: pid, User: e.name, Kind: kind, Command: cmd})
	}
	if len(res.Killed) > 0 {
		b, _ := json.Marshal(res.Killed)
		a.Log.Warn("unwanted programs ended", "list", string(b))
	}
	return res, nil
}

var procDir = "/proc" // tests
