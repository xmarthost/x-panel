package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/isolation"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Moving a hosting account to another partition and renaming it.
//
// Both change where the home is, so both use the same steps:
//
//  1. live copy to the target partition, running as the account itself, so a
//     swapped symlink can never make root read somebody else's file;
//  2. freeze: the PHP pools leave, the applications stop, the home is renamed
//     into a root-only directory of its own partition and every process of
//     the account is killed. Nothing of the account can reach the files now;
//  3. final copy as root (only what changed since step 1);
//  4. switch: usermod. Before this point every failure restores the old state;
//     after it the work only goes forward (finishRelocation is idempotent and
//     the agent resumes it from the journal after a crash);
//  5. the old path becomes a root-owned symlink to the new one, so absolute
//     paths inside the customer's own scripts keep working.
//
// Database names are not changed by a rename: the marker file records the
// former name, which stays a valid prefix and is never given to anyone else.

const stageDirName = ".xpanel-moving"

func init() {
	for _, m := range []string{rpc.MAccountMove, rpc.MAccountRename} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"user", false}
	}
	gateExempt[rpc.MHomePartitions] = "server (read-only list of home partitions)"
	formerNames = func(owner string) []string { return nil }
}

func (a *Agent) relocateRoutes() map[string]handler {
	formerNames = a.readFormer
	return map[string]handler{
		rpc.MHomePartitions: bind(a.homePartitions),
		rpc.MAccountMove:    bind(a.accountMove),
		rpc.MAccountRename:  bind(a.accountRename),
	}
}

// ---- partitions ---------------------------------------------------------------

var mountsFile = "/proc/self/mounts" // swapped in tests

type mountEntry struct{ dir, fstype, opts string }

func readMounts() []mountEntry {
	b, err := os.ReadFile(mountsFile)
	if err != nil {
		return nil
	}
	var out []mountEntry
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) >= 4 {
			out = append(out, mountEntry{dir: f[1], fstype: f[2], opts: f[3]})
		}
	}
	return out
}

func mountFor(ms []mountEntry, dir string) (best mountEntry) {
	for _, m := range ms {
		if (dir == m.dir || m.dir == "/" || strings.HasPrefix(dir, m.dir+"/")) && len(m.dir) >= len(best.dir) {
			best = m // the last mount on a directory is the visible one
		}
	}
	return best
}

func quotaOpt(opts string) bool {
	for _, o := range strings.Split(opts, ",") {
		switch {
		case o == "usrquota", o == "uquota", o == "quota", strings.HasPrefix(o, "usrjquota="):
			return true
		}
	}
	return false
}

// isHomeBase: HomeBase itself, or HomeBase followed by a number (/home2).
func (a *Agent) isHomeBase(dir string) bool {
	rest, ok := strings.CutPrefix(dir, strings.TrimSuffix(a.Cfg.HomeBase, "/"))
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	n, err := strconv.Atoi(rest)
	return err == nil && n >= 1 && n <= 99 && strconv.Itoa(n) == rest
}

// inHomeBase: the path is <home base>/<name>, clean and exactly one level deep.
func (a *Agent) inHomeBase(home string) bool {
	return filepath.Clean(home) == home && a.isHomeBase(filepath.Dir(home))
}

// homeBases lists the usable home partitions: HomeBase, and every /homeN that
// is a real mount point owned by root. A plain directory /home2 on the same
// disk is not a partition and is not offered.
func (a *Agent) homeBases() []string {
	base := strings.TrimSuffix(a.Cfg.HomeBase, "/")
	out := []string{base}
	seen := map[string]bool{base: true}
	for _, m := range readMounts() {
		if seen[m.dir] || !a.isHomeBase(m.dir) || strings.Contains(","+m.opts+",", ",ro,") {
			continue
		}
		st, err := os.Lstat(m.dir)
		if err != nil || !st.IsDir() {
			continue
		}
		if sys, ok := st.Sys().(*syscall.Stat_t); !ok || (sys.Uid != 0 && os.Geteuid() == 0) || st.Mode().Perm()&0o022 != 0 {
			continue
		}
		seen[m.dir] = true
		out = append(out, m.dir)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) < len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

func (a *Agent) homePartitions(_ context.Context, _ rpc.Empty) (rpc.HomePartitionsResult, error) {
	res := rpc.HomePartitionsResult{Partitions: []rpc.HomePartition{}}
	ms := readMounts()
	for _, d := range a.homeBases() {
		var st syscall.Statfs_t
		if err := syscall.Statfs(d, &st); err != nil {
			continue
		}
		m := mountFor(ms, d)
		res.Partitions = append(res.Partitions, rpc.HomePartition{Path: d, FSType: m.fstype,
			TotalBytes: int64(st.Blocks) * int64(st.Bsize), FreeBytes: int64(st.Bavail) * int64(st.Bsize), Quota: quotaOpt(m.opts)})
	}
	return res, nil
}

// ---- former names -------------------------------------------------------------

// formerNames returns the names an account had before (checkOwned accepts
// their database prefix). Set to the marker reader when the agent starts.
var formerNames func(owner string) []string

func (a *Agent) readFormer(owner string) []string {
	if owner == "" || strings.ContainsAny(owner, "/.") {
		return nil
	}
	b, err := os.ReadFile(a.markerPath(owner))
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if n, ok := strings.CutPrefix(l, "former="); ok && n != "" {
			out = append(out, n)
		}
	}
	return out
}

// formerOwner returns the account that used to be called name, or "".
func (a *Agent) formerOwner(name string) string {
	ents, _ := os.ReadDir(a.Cfg.AccountsDir)
	for _, de := range ents {
		for _, f := range a.readFormer(de.Name()) {
			if f == name {
				return de.Name()
			}
		}
	}
	return ""
}

func (a *Agent) writeMarker(user string, former []string) error {
	var b strings.Builder
	b.WriteString("created-by=xpanel\n")
	seen := map[string]bool{user: true}
	for _, f := range former {
		if !seen[f] {
			seen[f] = true
			b.WriteString("former=" + f + "\n")
		}
	}
	return writeAtomic(a.markerPath(user), []byte(b.String()), 0o600, -1, -1)
}

// ownsPrefix: name starts with "<owner>_", or with a former name of owner.
func ownsPrefix(owner, name string) bool {
	if strings.HasPrefix(name, owner+"_") {
		return true
	}
	for _, f := range formerNames(owner) {
		if strings.HasPrefix(name, f+"_") {
			return true
		}
	}
	return false
}

// ---- journal ------------------------------------------------------------------

type relocation struct {
	User    string   `json:"user"`
	NewUser string   `json:"new_user"`
	UID     int      `json:"uid"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Units   []string `json:"units"` // application units to start again
}

func (r relocation) cross() bool      { return filepath.Dir(r.From) != filepath.Dir(r.To) }
func (r relocation) renamed() bool    { return r.User != r.NewUser }
func (r relocation) srcStage() string { return stagePath(filepath.Dir(r.From), r.UID, "src") }
func (r relocation) dstStage() string { return stagePath(filepath.Dir(r.To), r.UID, "dst") }

func stagePath(base string, uid int, kind string) string {
	return filepath.Join(base, stageDirName, strconv.Itoa(uid)+"-"+kind)
}

func (a *Agent) relocateDir() string {
	return filepath.Join(filepath.Dir(strings.TrimSuffix(a.Cfg.AccountsDir, "/")), "relocate")
}

func (a *Agent) journalPath(r relocation) string {
	return filepath.Join(a.relocateDir(), strconv.Itoa(r.UID)+".json")
}

func (a *Agent) saveJournal(r relocation) error {
	if err := os.MkdirAll(a.relocateDir(), 0o700); err != nil {
		return err
	}
	return writeAtomic(a.journalPath(r), mustJSONBytes(r), 0o600, -1, -1)
}

// RecoverRelocations finishes or undoes moves interrupted by a crash or a
// reboot. The passwd entry decides: it is changed in one step (the switch).
func (a *Agent) RecoverRelocations(ctx context.Context) {
	ents, _ := os.ReadDir(a.relocateDir())
	for _, de := range ents {
		b, err := os.ReadFile(filepath.Join(a.relocateDir(), de.Name()))
		var r relocation
		if err != nil || json.Unmarshal(b, &r) != nil || r.UID < 1000 || !a.inHomeBase(r.From) || !a.inHomeBase(r.To) {
			a.Log.Warn("relocate: unreadable journal", "file", de.Name())
			continue
		}
		if e, err := lookupUser(r.NewUser); err == nil && e.uid == r.UID && e.home == r.To {
			w := a.finishRelocation(ctx, r)
			a.Log.Warn("finished an interrupted account move", "user", r.NewUser, "home", r.To, "warnings", w)
			continue
		}
		if e, err := lookupUser(r.User); err != nil || e.uid != r.UID {
			_ = os.Remove(a.journalPath(r)) // the account is gone
			continue
		}
		a.undoRelocation(ctx, r)
		a.Log.Warn("undid an interrupted account move", "user", r.User, "home", r.From)
	}
}

// ---- the two actions ----------------------------------------------------------

func (a *Agent) accountMove(ctx context.Context, p rpc.AccountMove) (rpc.AccountRelocateResult, error) {
	defer a.lock("relocate")() // one at a time; a repeated request waits and then finds the work done
	e, err := a.managedHome(p.User)
	if err != nil {
		return rpc.AccountRelocateResult{}, err
	}
	to := ""
	for _, b := range a.homeBases() {
		if b == p.To {
			to = b
		}
	}
	if to == "" {
		return rpc.AccountRelocateResult{}, errf("partition_not_found", "%s is not a home partition of this server", p.To)
	}
	if filepath.Dir(e.home) == to {
		return rpc.AccountRelocateResult{}, errf("already_on_partition", "%s", e.home)
	}
	return a.relocate(ctx, e, relocation{User: e.name, NewUser: e.name, UID: e.uid, From: e.home, To: filepath.Join(to, e.name)})
}

func (a *Agent) accountRename(ctx context.Context, p rpc.AccountRename) (rpc.AccountRelocateResult, error) {
	var res rpc.AccountRelocateResult
	defer a.lock("relocate")()
	e, err := a.managedHome(p.User)
	if err != nil {
		return res, err
	}
	if err := validate.Username(p.NewUser); err != nil {
		return res, errf(err.Error(), "%s", p.NewUser)
	}
	if p.NewUser == e.name {
		return res, errf("user_exists", "%s", p.NewUser)
	}
	if _, err := lookupUser(p.NewUser); err == nil {
		return res, errf("user_exists", "a system user named %s already exists on this server", p.NewUser)
	}
	if _, err := groupID(p.NewUser); err == nil {
		return res, errf("user_exists", "a group named %s already exists on this server", p.NewUser)
	}
	if o := a.formerOwner(p.NewUser); o != "" && o != e.name {
		return res, errf("user_exists", "%s is the former name of %s", p.NewUser, o)
	}
	return a.relocate(ctx, e, relocation{User: e.name, NewUser: p.NewUser, UID: e.uid, From: e.home,
		To: filepath.Join(filepath.Dir(e.home), p.NewUser)})
}

// ---- steps ----------------------------------------------------------------------

func (a *Agent) relocate(ctx context.Context, e passwdEntry, r relocation) (res rpc.AccountRelocateResult, err error) {
	res.Warnings = []string{}
	defer a.lock("backup-" + r.User)() // no backup or restore meanwhile
	if e2, err := a.managedHome(r.User); err != nil || e2.home != r.From {
		return res, errf("home_unavailable", "%s changed meanwhile", r.User)
	}
	if st, err := os.Lstat(r.From); err != nil || !st.IsDir() {
		return res, errf("home_unavailable", "%s", r.From)
	}
	if err := a.targetFree(r.To); err != nil {
		return res, err
	}
	use, err := walkUsage(ctx, r.From, ".")
	if err != nil {
		return res, err
	}
	res.Bytes = use.TotalBytes
	if r.cross() {
		if _, err := os.Stat("/usr/bin/rsync"); err != nil {
			return res, errf("rsync_missing", "rsync is not installed")
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(filepath.Dir(r.To), &st); err != nil {
			return res, err
		}
		if free := int64(st.Bavail) * int64(st.Bsize); free < use.TotalBytes+use.TotalBytes/20+(64<<20) {
			return res, errf("not_enough_space", "%d MB needed, %d MB free on %s", use.TotalBytes>>20, free>>20, filepath.Dir(r.To))
		}
		if err := a.homeEquivalence(ctx, filepath.Dir(r.To)); err != nil {
			return res, err
		}
	}
	for _, d := range []string{filepath.Dir(r.srcStage()), filepath.Dir(r.dstStage())} {
		if err := rootDir(d); err != nil {
			return res, err
		}
	}
	r.Units = a.appUnitsOf(r.User)
	if err := a.saveJournal(r); err != nil {
		return res, err
	}
	// a caller that goes away must not leave the account half moved
	ctx = context.WithoutCancel(ctx)
	switched := false
	defer func() {
		if err != nil && !switched {
			a.undoRelocation(ctx, r)
		}
	}()
	if r.cross() {
		if err := a.liveCopy(ctx, e, r); err != nil {
			a.Log.Info("relocate: live copy incomplete, the final copy does the rest", "user", r.User, "err", err)
		}
	}
	defer a.lock("accounts")()
	if err := a.freeze(ctx, r); err != nil {
		return res, err
	}
	if r.cross() {
		// not run(): that one stops after 20 minutes
		cmd := exec.CommandContext(ctx, "/usr/bin/rsync", "-aHAXS", "--numeric-ids", "--one-file-system", "--delete", "--", r.srcStage()+"/", r.dstStage()+"/")
		cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8", "HOME=/root"}
		if out, err := cmd.CombinedOutput(); err != nil {
			return res, errf("copy_failed", "%v: %s", err, lastLines(string(out), 4))
		}
	}
	if err := a.switchUser(ctx, r); err != nil {
		return res, err
	}
	switched = true
	res.Warnings = append(res.Warnings, a.finishRelocation(ctx, r)...)
	res.Home = r.To
	res.Quota = quotaOpt(mountFor(readMounts(), r.To).opts)
	return res, nil
}

// targetFree: nothing is at the new path except a link this file made.
func (a *Agent) targetFree(to string) error {
	st, err := os.Lstat(to)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		if t, err := os.Readlink(to); err == nil && a.inHomeBase(t) {
			return nil
		}
	}
	return errf("home_exists", "%s already exists", to)
}

// rootDir makes (or checks) a root-only directory.
func rootDir(d string) error {
	if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	st, err := os.Lstat(d)
	if err != nil || !st.IsDir() {
		return errf("home_unavailable", "%s", d)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Geteuid() {
		return errf("home_unavailable", "%s is not owned by root", d)
	}
	return os.Chmod(d, 0o700)
}

// liveCopy copies as the account while it keeps running. The stage directory
// is opened for traversal only during this step.
func (a *Agent) liveCopy(ctx context.Context, e passwdEntry, r relocation) error {
	dst := r.dstStage()
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.Mkdir(dst, 0o700); err != nil {
		return err
	}
	if err := os.Chown(dst, e.uid, e.gid); err != nil {
		return err
	}
	parent := filepath.Dir(dst)
	if err := os.Chmod(parent, 0o711); err != nil {
		return err
	}
	defer os.Chmod(parent, 0o700)
	_, err := runAs(ctx, e, "rsync", "-aHAXS", "--one-file-system", "--", r.From+"/", dst+"/")
	return err
}

func (a *Agent) poolFiles(user string) map[string]distro.PHP {
	out := map[string]distro.PHP{}
	for _, v := range distro.KnownPHP {
		ph := a.L.PHPFor(v)
		out[filepath.Join(ph.PoolDir, "xpanel-"+user+".conf")] = ph
	}
	return out
}

const parkedSuffix = ".moving" // php-fpm includes *.conf only

func (a *Agent) reloadPHP(ctx context.Context, phs []distro.PHP) error {
	var first error
	seen := map[string]bool{}
	for _, ph := range phs {
		if seen[ph.Unit] {
			continue
		}
		seen[ph.Unit] = true
		if _, err := os.Stat(ph.Binary); err != nil {
			continue
		}
		if err := a.systemctl(ctx, "reload", ph.Unit); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// freeze takes the home out of the account's reach. See the file comment.
func (a *Agent) freeze(ctx context.Context, r relocation) error {
	for _, u := range r.Units {
		if err := a.systemctl(ctx, "stop", u); err != nil {
			a.Log.Warn("relocate: stop", "unit", u, "err", err)
		}
	}
	var phs []distro.PHP
	for f, ph := range a.poolFiles(r.User) {
		if err := os.Rename(f, f+parkedSuffix); err == nil {
			phs = append(phs, ph)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := a.reloadPHP(ctx, phs); err != nil {
		return errf("php_reload_failed", "%v", err)
	}
	if err := os.Rename(r.From, r.srcStage()); err != nil {
		return errf("home_unavailable", "%v", err)
	}
	return a.killAll(ctx, r.UID)
}

// uidProcs lists the running processes with this real or effective uid.
func uidProcs(uid int) []int {
	ents, _ := os.ReadDir("/proc")
	var out []int
	for _, de := range ents {
		pid, err := strconv.Atoi(de.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", de.Name(), "status"))
		if err != nil {
			continue
		}
		zombie, mine := false, false
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "State:"); ok {
				zombie = strings.HasPrefix(strings.TrimSpace(v), "Z")
			}
			if v, ok := strings.CutPrefix(l, "Uid:"); ok {
				for _, f := range strings.Fields(v) {
					mine = mine || f == strconv.Itoa(uid)
				}
			}
		}
		if mine && !zombie {
			out = append(out, pid)
		}
	}
	return out
}

func (a *Agent) killAll(ctx context.Context, uid int) error {
	for i := 0; i < 100; i++ {
		ps := uidProcs(uid)
		if len(ps) == 0 {
			return nil
		}
		for _, p := range ps {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errf("account_busy", "processes of the account keep running")
}

// switchUser changes the passwd entry. usermod refuses while a process of the
// account runs (cron may start one at any time), so it is retried.
func (a *Agent) switchUser(ctx context.Context, r relocation) error {
	argv := []string{"usermod", "-d", r.To}
	if r.renamed() {
		argv = append(argv, "-l", r.NewUser)
	}
	argv = append(argv, r.User)
	var err error
	for i := 0; i < 20; i++ {
		if err = a.killAll(ctx, r.UID); err != nil {
			return err
		}
		if _, err = run(ctx, nil, argv...); err == nil {
			return nil
		}
		// usermod may have done its work and failed later (mail spool)
		if e, lerr := lookupUID(r.UID); lerr == nil && e.home == r.To && e.name == r.NewUser {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errf("switch_failed", "%v", err)
}

// undoRelocation restores the state before the switch. Idempotent.
func (a *Agent) undoRelocation(ctx context.Context, r relocation) {
	if _, err := os.Lstat(r.srcStage()); err == nil {
		if _, err := os.Lstat(r.From); errors.Is(err, fs.ErrNotExist) {
			if err := os.Rename(r.srcStage(), r.From); err != nil {
				a.Log.Error("relocate: could not put the home back; it is kept", "at", r.srcStage(), "err", err)
				return // keep the journal: the next start tries again
			}
		}
	}
	if r.cross() {
		if err := os.RemoveAll(r.dstStage()); err != nil {
			a.Log.Warn("relocate: remove copy", "err", err)
		}
	}
	var phs []distro.PHP
	for f, ph := range a.poolFiles(r.User) {
		if os.Rename(f+parkedSuffix, f) == nil {
			phs = append(phs, ph)
		}
	}
	if err := a.reloadPHP(ctx, phs); err != nil {
		a.Log.Error("relocate: php reload", "err", err)
	}
	a.startUnits(ctx, r.Units)
	a.dropStages(r)
	_ = os.Remove(a.journalPath(r))
}

func (a *Agent) startUnits(ctx context.Context, units []string) (failed []string) {
	for _, u := range units {
		if err := a.systemctl(ctx, "start", u); err != nil {
			a.Log.Warn("relocate: start", "unit", u, "err", err)
			failed = append(failed, u)
		}
	}
	return failed
}

func (a *Agent) dropStages(r relocation) {
	_ = os.Remove(filepath.Dir(r.srcStage())) // only when empty
	_ = os.Remove(filepath.Dir(r.dstStage()))
}

// finishRelocation does everything after the switch and returns warnings.
// Every step may run again after a crash.
func (a *Agent) finishRelocation(ctx context.Context, r relocation) []string {
	warnings := []string{}
	warn := func(code string, err error) {
		a.Log.Warn("relocate: "+code, "user", r.NewUser, "err", err)
		warnings = append(warnings, code)
	}
	// 1. the home at its new path
	if st, err := os.Lstat(r.To); err != nil || st.Mode()&os.ModeSymlink != 0 {
		if err == nil {
			_ = os.Remove(r.To) // link left by an earlier move
		}
		from := r.srcStage()
		if r.cross() {
			from = r.dstStage()
		}
		if err := os.Rename(from, r.To); err != nil {
			a.Log.Error("relocate: could not place the home; it is kept", "at", from, "err", err)
			return append(warnings, "home_not_placed") // the journal stays
		}
	}
	// 2. links: the old path, and older ones that pointed to it
	a.retarget(r.From, r.To)
	if err := os.Symlink(r.To, r.From); err != nil && !errors.Is(err, fs.ErrExist) {
		warn("old_path_link", err)
	}
	// 3. everything recorded under the name
	if r.renamed() {
		for _, s := range a.renameRecords(ctx, r) {
			warnings = append(warnings, s)
		}
	}
	// 4. absolute paths in the files the panel wrote
	if err := a.rewriteConfigs(r); err != nil {
		warn("config_paths", err)
	}
	if err := a.rewriteCrontab(r); err != nil {
		warn("crontab", err)
	}
	// 5. PHP pools: moved ones return, renamed ones are written by the API
	var phs []distro.PHP
	for f, ph := range a.poolFiles(r.User) {
		parked := f + parkedSuffix
		b, err := os.ReadFile(parked)
		if err != nil {
			continue
		}
		phs = append(phs, ph)
		if !r.renamed() {
			if err := writeAtomic(f, replacePath(b, r.From, r.To), 0o644, -1, -1); err != nil {
				warn("php_pool", err)
				continue
			}
		}
		_ = os.Remove(parked)
	}
	if err := a.reloadPHP(ctx, phs); err != nil {
		warn("php_reload", err)
	}
	a.fixDovecotPerms()
	if _, err := os.Stat(a.L.FTPPasswd); err == nil {
		if _, err := run(ctx, nil, "pure-pw", "mkdb", a.L.FTPPDB, "-f", a.L.FTPPasswd); err != nil {
			warn("ftp_database", err)
		}
	}
	if !a.Cfg.NoSystemd {
		if _, err := run(ctx, nil, "systemctl", "daemon-reload"); err != nil {
			warn("daemon_reload", err)
		}
	}
	for _, unit := range []string{a.L.ApacheUnit, a.L.NginxUnit} {
		if unit == a.L.NginxUnit && !a.nginxFront() {
			continue
		}
		if err := a.configTest(ctx, unit); err != nil {
			warn("web_config_test", err)
		} else if err := a.systemctl(ctx, "reload", unit); err != nil {
			warn("web_reload", err)
		}
	}
	for _, u := range a.startUnits(ctx, r.Units) {
		warnings = append(warnings, "app_not_started:"+u)
	}
	// 6. the old copy and its quota
	if r.cross() {
		if have("setquota") {
			if m := mountFor(readMounts(), r.From); quotaOpt(m.opts) {
				if _, err := run(ctx, nil, "setquota", "-u", r.NewUser, "0", "0", "0", "0", m.dir); err != nil {
					a.Log.Info("relocate: clear old quota", "err", err)
				}
			}
		}
		if err := os.RemoveAll(r.srcStage()); err != nil {
			warn("old_copy_left", err)
		}
	}
	a.dropStages(r)
	_ = os.Remove(a.journalPath(r))
	return warnings
}

// retarget points links in the home bases from one home to another.
func (a *Agent) retarget(from, to string) {
	a.eachHomeLink(from, func(link string) {
		if link == to {
			return
		}
		_ = os.Remove(link)
		if err := os.Symlink(to, link); err != nil {
			a.Log.Warn("relocate: link", "path", link, "err", err)
		}
	})
}

// dropHomeLinks removes the links to a home that is being deleted.
func (a *Agent) dropHomeLinks(home string) {
	a.eachHomeLink(home, func(link string) { _ = os.Remove(link) })
}

func (a *Agent) eachHomeLink(home string, f func(link string)) {
	for _, base := range a.homeBases() {
		ents, _ := os.ReadDir(base)
		for _, de := range ents {
			if de.Type()&os.ModeSymlink == 0 {
				continue
			}
			p := filepath.Join(base, de.Name())
			if t, err := os.Readlink(p); err == nil && t == home {
				f(p)
			}
		}
	}
}

// ---- records under the old name ---------------------------------------------------

var (
	crontabDirs = []string{"/var/spool/cron/crontabs", "/var/spool/cron"}
	subIDFiles  = []string{"/etc/subuid", "/etc/subgid"}
)

func (a *Agent) renameRecords(ctx context.Context, r relocation) (warnings []string) {
	warn := func(code string, err error) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			a.Log.Warn("rename: "+code, "user", r.NewUser, "err", err)
			warnings = append(warnings, code)
		}
	}
	if _, err := groupID(r.User); err == nil {
		_, err := run(ctx, nil, "groupmod", "-n", r.NewUser, r.User)
		warn("group", err)
	}
	// the new marker first: without one the account would be unmanaged
	if _, err := os.Lstat(a.markerPath(r.User)); err == nil {
		former := append(a.readFormer(r.User), r.User)
		if err := a.writeMarker(r.NewUser, former); err != nil {
			warn("marker", err)
		} else {
			warn("marker", os.Remove(a.markerPath(r.User)))
		}
	} else if len(a.readFormer(r.NewUser)) == 0 {
		warn("marker", a.writeMarker(r.NewUser, []string{r.User}))
	}
	unlock := a.lock("owners")
	for _, k := range allKinds {
		ents, _ := os.ReadDir(filepath.Join(a.ownersDir(), k))
		for _, de := range ents {
			if e, ok, err := a.readOwner(k, de.Name()); err == nil && ok && e.Owner == r.User {
				e.Owner = r.NewUser
				warn("owners", a.writeOwner(k, de.Name(), e))
			}
		}
	}
	unlock()
	mv := func(dir, suffix string) {
		from, to := filepath.Join(dir, r.User+suffix), filepath.Join(dir, r.NewUser+suffix)
		if _, err := os.Lstat(from); err == nil {
			warn("rename_"+filepath.Base(dir), os.Rename(from, to))
		}
	}
	for _, d := range crontabDirs {
		if st, err := os.Lstat(filepath.Join(d, r.User)); err == nil && st.Mode().IsRegular() {
			mv(d, "")
		}
	}
	mv(a.Cfg.BackupRepo, "")
	mv(filepath.Join(a.Cfg.BackupRepo, ".manifests"), "")
	mv(a.Cfg.ResticPassDir, ".pass")
	mv(RspamdXpanelDir, ".conf")
	mv(DavDir, ".json")
	mv(filepath.Join(DavStorage, "collection-root"), "")
	for _, f := range subIDFiles {
		if b, err := os.ReadFile(f); err == nil {
			nb := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(r.User)+`:`).ReplaceAll(b, []byte(r.NewUser+":"))
			if !bytes.Equal(b, nb) {
				warn("subid", writeAtomic(f, nb, 0o644, 0, 0))
			}
		}
	}
	warn("system_mailbox", a.renameSystemBox(ctx, r))
	oldSlice := filepath.Join(isolationUnitDir, isolation.SliceName(r.User))
	if b, err := os.ReadFile(oldSlice); err == nil {
		nb := bytes.ReplaceAll(b, []byte(isolation.SliceName(r.User)), []byte(isolation.SliceName(r.NewUser)))
		if err := writeAtomic(filepath.Join(isolationUnitDir, isolation.SliceName(r.NewUser)), nb, 0o644, -1, -1); err != nil {
			warn("slice", err)
		} else {
			warn("slice", os.Remove(oldSlice))
		}
	}
	return warnings
}

// ---- paths in configuration files ---------------------------------------------------

// replacePath replaces old as a whole path or a parent of one, never inside
// a longer name (/home/bob does not match /home/bobby or /home/bob-2).
func replacePath(b []byte, old, new string) []byte {
	re := regexp.MustCompile(regexp.QuoteMeta(old) + `([^A-Za-z0-9_.-]|$)`)
	return re.ReplaceAll(b, []byte(strings.ReplaceAll(new, "$", "$$")+"${1}"))
}

func (a *Agent) configRoots() []string {
	return []string{a.L.NginxVhosts, a.L.ApacheVhosts, a.L.DirectVhosts(), a.apacheWebxDir(), appxNginxDir, webxNginxDir, a.dovecotPasswd(), a.L.FTPPasswd,
		appxStateDir, appxEnvDir, webxStateDir}
}

// rewriteConfigs updates the absolute home path in the files the panel wrote.
func (a *Agent) rewriteConfigs(r relocation) error {
	defer a.lock("mail")()
	defer a.lock("ftp")()
	var files []string
	for _, root := range a.configRoots() {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				files = append(files, p)
			}
			return nil
		})
	}
	for _, u := range a.appDropIns() {
		files = append(files, u)
	}
	var errs []string
	for _, f := range files {
		st, err := os.Lstat(f)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		nb := replacePath(b, r.From, r.To)
		if r.renamed() && strings.HasPrefix(f, appxUnitDir+"/") && dropInUser(b) == r.User {
			nb = bytes.ReplaceAll(nb, []byte("User="+r.User+"\n"), []byte("User="+r.NewUser+"\n"))
			nb = bytes.ReplaceAll(nb, []byte("Group="+r.User+"\n"), []byte("Group="+r.NewUser+"\n"))
			nb = bytes.ReplaceAll(nb, []byte(isolation.SliceName(r.User)), []byte(isolation.SliceName(r.NewUser)))
		}
		if bytes.Equal(b, nb) {
			continue
		}
		uid, gid := -1, -1
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(sys.Uid), int(sys.Gid)
		}
		if err := writeAtomic(f, nb, st.Mode().Perm(), uid, gid); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// rewriteCrontab changes only the TMPDIR line the panel wrote; the customer's
// own commands keep their text (the old path still works through the link).
func (a *Agent) rewriteCrontab(r relocation) error {
	for _, d := range crontabDirs {
		f := filepath.Join(d, r.NewUser)
		st, err := os.Lstat(f)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		nb := bytes.Replace(b, []byte("TMPDIR="+r.From+"/tmp\n"), []byte("TMPDIR="+r.To+"/tmp\n"), 1)
		if bytes.Equal(b, nb) {
			continue
		}
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("stat %s", f)
		}
		if err := writeAtomic(f, nb, st.Mode().Perm(), int(sys.Uid), int(sys.Gid)); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) appDropIns() []string {
	m, _ := filepath.Glob(filepath.Join(appxUnitDir, "xpanel-app@*.service.d", "*.conf"))
	return m
}

func dropInUser(b []byte) string {
	for _, l := range strings.Split(string(b), "\n") {
		if u, ok := strings.CutPrefix(l, "User="); ok {
			return strings.TrimSpace(u)
		}
	}
	return ""
}

// appUnitsOf lists the running application units of an account.
func (a *Agent) appUnitsOf(user string) []string {
	out := []string{}
	if a.Cfg.NoSystemd {
		return out
	}
	for _, f := range a.appDropIns() {
		b, err := os.ReadFile(f)
		if err != nil || dropInUser(b) != user {
			continue
		}
		unit := strings.TrimSuffix(filepath.Base(filepath.Dir(f)), ".d")
		if _, err := run(context.Background(), nil, "systemctl", "is-active", "--quiet", unit); err == nil {
			out = append(out, unit)
		}
	}
	return out
}

// homeEquivalence tells SELinux to label /homeN like /home. Files copied by
// rsync keep their labels; this is for new files and a later restorecon.
func (a *Agent) homeEquivalence(ctx context.Context, base string) error {
	home := strings.TrimSuffix(a.Cfg.HomeBase, "/")
	if base == home || !selinuxOn() || !have("semanage") {
		return nil
	}
	b, _ := os.ReadFile("/etc/selinux/targeted/contexts/files/file_contexts.subs")
	known := slices.ContainsFunc(strings.Split(string(b), "\n"), func(l string) bool {
		f := strings.Fields(l)
		return len(f) == 2 && f[0] == base
	})
	if !known {
		if out, err := run(ctx, nil, "semanage", "fcontext", "-a", "-e", home, base); err != nil && !strings.Contains(out, "already") {
			return errf("selinux_failed", "%s", lastLines(out, 3))
		}
	}
	// always: another disk may be mounted there since, and the mail server
	// cannot enter a folder without a label
	if _, err := run(ctx, nil, "restorecon", base); err != nil {
		a.Log.Warn("relocate: restorecon", "path", base, "err", err)
	}
	return nil
}

// snapshotHome returns the home path stored in a snapshot of this account's
// own repository, or home when it cannot be read.
func (a *Agent) snapshotHome(ctx context.Context, env []string, id, home string) string {
	out, err := a.restic(ctx, env, "snapshots", "--json", id)
	if err != nil {
		return home
	}
	var snaps []struct {
		Paths []string `json:"paths"`
	}
	if json.Unmarshal([]byte(out), &snaps) != nil || len(snaps) != 1 || len(snaps[0].Paths) != 1 || !a.inHomeBase(snaps[0].Paths[0]) {
		return home
	}
	return snaps[0].Paths[0]
}

// ownerNames is the account name and its former names (database prefixes).
func ownerNames(owner string) []string { return append([]string{owner}, formerNames(owner)...) }
