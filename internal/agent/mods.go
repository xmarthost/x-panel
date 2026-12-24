// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/shield"
	"github.com/xmarthost/x-panel/internal/validate"
)

// PEAR packages and Perl modules in the account's own home (~/php, ~/perl).
// Everything runs as the account inside its resource slice; nothing here can
// touch the system's own modules.

var (
	rePEAR    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,79}(-(stable|beta|alpha|devel|[0-9][0-9A-Za-z.]{0,30}))?$`)
	rePerlMod = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,60}(::[A-Za-z0-9_]{1,60}){0,12}$`)
	rePEARRow = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*)\s+([0-9][0-9A-Za-z.]*)\s+(stable|beta|alpha|devel|snapshot)\s*$`)

	pearBin  = "/usr/bin/pear"
	cpanmBin = "/usr/bin/cpanm"
	perlBin  = "/usr/bin/perl"
	// modRun is replaced in tests.
	modRun = func(a *Agent, ctx context.Context, e passwdEntry, limit time.Duration, argv ...string) (string, error) {
		return appxRunCmd(ctx, limit, a.cageArgv(e, e.home, argv...)...)
	}
)

func init() {
	for _, m := range []string{rpc.MFTPDir, rpc.MShieldTree, rpc.MModList, rpc.MModInstall, rpc.MModRemove} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"user", false}
	}
}

func (a *Agent) prefRoutes() map[string]handler {
	return map[string]handler{
		rpc.MFTPDir: bind(a.ftpSetDir), rpc.MShieldTree: bind(a.shieldTree),
		rpc.MModList: bind(a.modList), rpc.MModInstall: bind(a.modInstall), rpc.MModRemove: bind(a.modRemove),
	}
}

func modCheck(p rpc.ModReq, name bool) error {
	switch p.Kind {
	case rpc.ModPEAR:
		if name && !rePEAR.MatchString(p.Name) {
			return errf("mod_invalid_name", "%q", p.Name)
		}
	case rpc.ModPerl:
		if name && !rePerlMod.MatchString(p.Name) {
			return errf("mod_invalid_name", "%q", p.Name)
		}
	default:
		return errf("mod_invalid_kind", "%q", p.Kind)
	}
	return nil
}

func modTool(kind string) (string, bool) {
	bin := pearBin
	if kind == rpc.ModPerl {
		bin = cpanmBin
	}
	fi, err := os.Stat(bin)
	return bin, err == nil && !fi.IsDir()
}

func modDir(e passwdEntry, kind string) string {
	if kind == rpc.ModPEAR {
		return filepath.Join(e.home, "php")
	}
	return filepath.Join(e.home, "perl")
}

func (a *Agent) modList(ctx context.Context, p rpc.ModReq) (rpc.ModListResult, error) {
	res := rpc.ModListResult{Items: []rpc.ModItem{}}
	if err := modCheck(p, false); err != nil {
		return res, err
	}
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	res.Path = modDir(e, p.Kind)
	bin, ok := modTool(p.Kind)
	res.Tool = ok
	switch {
	case p.System && p.Kind == rpc.ModPerl:
		out, err := runLong(ctx, a, e, perlBin, "-e", perlScan)
		if err != nil {
			return res, err
		}
		res.Items = parsePairs(out)
	case !ok:
	case p.System:
		out, err := runLong(ctx, a, e, "/usr/bin/env", "HOME=/", bin, "list")
		if err != nil {
			return res, err
		}
		res.Items = parsePEAR(out)
	case p.Kind == rpc.ModPEAR:
		if _, err := os.Lstat(filepath.Join(e.home, ".pearrc")); err != nil {
			return res, nil
		}
		out, err := runLong(ctx, a, e, bin, "-c", filepath.Join(e.home, ".pearrc"), "list")
		if err != nil {
			return res, err
		}
		res.Items = parsePEAR(out)
	default:
		root, err := openHome(e)
		if err != nil {
			return res, err
		}
		defer root.Close()
		res.Items = perlOwn(root)
	}
	return res, nil
}

func runLong(ctx context.Context, a *Agent, e passwdEntry, argv ...string) (string, error) {
	// the listing is longer than the tail the other calls keep
	cmd := userCmd(ctx, e, argv...)
	out, err := cmd.Output()
	if err != nil {
		return "", errf("mod_failed", "%s: %v", filepath.Base(argv[0]), err)
	}
	return string(out), nil
}

// parsePEAR reads the table "Package Version State".
func parsePEAR(out string) []rpc.ModItem {
	l := []rpc.ModItem{}
	for _, line := range strings.Split(out, "\n") {
		if m := rePEARRow.FindStringSubmatch(strings.TrimRight(line, "\r ")); m != nil {
			l = append(l, rpc.ModItem{Name: m[1], Version: m[2]})
		}
	}
	return l
}

func parsePairs(out string) []rpc.ModItem {
	seen := map[string]bool{}
	l := []rpc.ModItem{}
	for _, line := range strings.Split(out, "\n") {
		n, v, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if n != "" && !seen[n] {
			seen[n] = true
			l = append(l, rpc.ModItem{Name: n, Version: v})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	return l
}

// perlScan prints "Module<TAB>version" for every module perl can load. It
// reads the files and never runs them.
const perlScan = `use strict; use File::Find; my %s;
for my $d (grep { !ref && -d } @INC) { next if $d eq ".";
 find({no_chdir=>1, wanted=>sub { my $f=$File::Find::name; return unless $f=~/\.pm$/; (my $m=substr($f,length($d)+1))=~s/\.pm$//;
  $m=~s{/}{::}g; return if $s{$m}++ or $m!~/^[A-Z]/; my $v=""; if(open(my $h,"<",$f)){ my $n=0; while(<$h>){ last if ++$n>400;
  if(/\$(?:\w+::)*VERSION\s*=\s*(?:qv\()?["']?v?([0-9][0-9._]*)/){$v=$1;last} } close $h } print "$m\t$v\n"; }}, $d); }`

// perlOwn reads the records cpanm keeps about what it installed.
func perlOwn(root *os.Root) []rpc.ModItem {
	l := []rpc.ModItem{}
	fsys := root.FS()
	metas, _ := fs.Glob(fsys, "perl/lib/perl5/*/.meta/*/install.json")
	for i, m := range metas {
		if i == 5000 {
			break
		}
		f, err := root.Open(m)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(f, 1<<20))
		f.Close()
		var x struct {
			Target  string `json:"target"`
			Name    string `json:"name"`
			Version any    `json:"version"`
		}
		if json.Unmarshal(b, &x) != nil {
			continue
		}
		n := strings.ReplaceAll(x.Name, "-", "::")
		if !rePerlMod.MatchString(n) {
			if n = x.Target; !rePerlMod.MatchString(n) {
				continue
			}
		}
		// the record stays when a module is removed; its list of files does not
		if _, err := root.Lstat(path.Join(path.Dir(path.Dir(path.Dir(m))), "auto", strings.ReplaceAll(n, "::", "/"), ".packlist")); err != nil {
			continue
		}
		v := ""
		switch t := x.Version.(type) {
		case string:
			v = t
		case float64:
			v = strconv.FormatFloat(t, 'f', -1, 64)
		}
		if len(v) > 40 {
			v = v[:40]
		}
		l = append(l, rpc.ModItem{Name: n, Version: v})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	return slices.CompactFunc(l, func(a, b rpc.ModItem) bool { return a.Name == b.Name })
}

func (a *Agent) modInstall(ctx context.Context, p rpc.ModReq) (rpc.ModOutput, error) {
	return a.modChange(ctx, p, true)
}

func (a *Agent) modRemove(ctx context.Context, p rpc.ModReq) (rpc.ModOutput, error) {
	return a.modChange(ctx, p, false)
}

func (a *Agent) modChange(ctx context.Context, p rpc.ModReq, install bool) (rpc.ModOutput, error) {
	var res rpc.ModOutput
	if err := modCheck(p, true); err != nil {
		return res, err
	}
	bin, ok := modTool(p.Kind)
	if !ok {
		return res, errf("mod_tool_missing", "%s", bin)
	}
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	defer a.lock("mods-" + p.User)()
	dir := modDir(e, p.Kind)
	var steps [][]string
	if p.Kind == rpc.ModPEAR {
		rc := filepath.Join(e.home, ".pearrc")
		if _, err := os.Lstat(rc); errors.Is(err, fs.ErrNotExist) {
			steps = append(steps, []string{bin, "config-create", e.home, rc})
			for _, kv := range [][2]string{{"php_dir", ""}, {"data_dir", "data"}, {"doc_dir", "docs"}, {"test_dir", "tests"}, {"cfg_dir", "cfg"}, {"www_dir", "www"},
				{"bin_dir", "bin"}, {"ext_dir", "ext"}, {"man_dir", "man"}, {"metadata_dir", ""}} {
				v := dir
				if kv[1] != "" {
					v = filepath.Join(dir, kv[1])
				}
				steps = append(steps, []string{bin, "-c", rc, "config-set", kv[0], v})
			}
		}
		if install {
			proxy, stop, err := startPearRelay()
			if err != nil {
				return res, err
			}
			defer stop()
			steps = append(steps, []string{bin, "-c", rc, "-d", "http_proxy=" + proxy, "-d", "cache_ttl=0", "install", "--force", "--alldeps", p.Name})
		} else {
			steps = append(steps, []string{bin, "-c", rc, "uninstall", p.Name})
		}
	} else if install {
		steps = append(steps, []string{bin, "--from", "https://www.cpan.org", "--no-lwp", "--reinstall", "--notest", "--no-man-pages", "--local-lib-contained", dir, p.Name})
	} else {
		steps = append(steps, []string{bin, "--uninstall", "--force", "--local-lib-contained", dir, p.Name})
	}
	var out strings.Builder
	for _, s := range steps {
		o, err := modRun(a, ctx, e, 14*time.Minute, s...)
		if len(steps) == 1 || s[len(s)-1] == p.Name {
			out.WriteString(o)
		}
		if err != nil {
			res.Output = tail(out.String())
			if isCode(err, "appx_timeout") {
				return res, err
			}
			return res, errf("mod_failed", "%s", strings.TrimSpace(lastLines(o, 12)))
		}
	}
	res.Output = tail(out.String())
	a.Log.Info("audit", "action", map[bool]string{true: "mods.install", false: "mods.remove"}[install], "user", p.User, "kind", p.Kind, "name", p.Name)
	return res, nil
}

// ---- FTP folder ---------------------------------------------------------------------

func (a *Agent) ftpSetDir(ctx context.Context, p rpc.FTPAccount) (rpc.Empty, error) {
	if !reFTPLogin.MatchString(p.Login) {
		return rpc.Empty{}, errf("invalid_ftp_login", "%s", p.Login)
	}
	e, err := a.home(p.User)
	if err != nil {
		return rpc.Empty{}, err
	}
	if err := a.ownsAny(ftpDomain(p.Login), p.User, kindWeb); err != nil {
		return rpc.Empty{}, err
	}
	dir, err := validate.FTPDir(p.Dir)
	if err != nil {
		return rpc.Empty{}, errf(err.Error(), "%q", p.Dir)
	}
	abs := filepath.Join(e.home, dir)
	if !validate.ConfigSafe(abs) || strings.Contains(abs, ":") {
		return rpc.Empty{}, errf("invalid_path", "%q", p.Dir)
	}
	if dir != "" {
		root, err := openHome(e)
		if err != nil {
			return rpc.Empty{}, err
		}
		err = mkdirOwned(root, dir, 0o755, e.uid, e.gid, false)
		root.Close()
		if err != nil {
			return rpc.Empty{}, err
		}
	}
	defer a.lock("ftp")()
	_, err = run(ctx, nil, a.pureArgs("usermod", p.Login, "-d", abs)...)
	return rpc.Empty{}, err
}

// ---- virus scan of folders ------------------------------------------------------------

const shieldTreeMaxFile = 256 << 20 // larger files are skipped and counted

// comparePath orders paths the way WalkDir visits them.
func comparePath(x, y string) int {
	return slices.Compare(strings.Split(x, "/"), strings.Split(y, "/"))
}

func (a *Agent) shieldTree(ctx context.Context, p rpc.ShieldTreeReq) (rpc.ShieldTreeResult, error) {
	res := rpc.ShieldTreeResult{Found: []rpc.ShieldTreeFind{}}
	st, err := a.sh()
	if err != nil {
		return res, err
	}
	home, err := a.shieldPath(p.User, ".")
	if err != nil {
		return res, err
	}
	if len(p.Dirs) == 0 || len(p.Dirs) > 2000 || p.Seconds < 1 || p.Seconds > 90 {
		return res, errf("invalid_path", "folders")
	}
	if p.After != "" && p.After != path.Clean(p.After) {
		return res, errf("invalid_path", "after")
	}
	var dirs []string
	for _, d := range p.Dirs {
		if full, err := a.shieldPath(p.User, d); err == nil { // a folder that is not there has no files
			dirs = append(dirs, full)
		} else if !isCode(err, "not_found") {
			return res, err
		}
	}
	slices.SortFunc(dirs, comparePath)
	var last string
	dirs = slices.DeleteFunc(dirs, func(d string) bool { // no folder twice
		if last != "" && (d == last || strings.HasPrefix(d, last+"/")) {
			return true
		}
		last = d
		return false
	})
	end := time.Now().Add(time.Duration(p.Seconds) * time.Second)
	stop := errors.New("stop")
	rel := func(f string) string { return strings.TrimPrefix(strings.TrimPrefix(f, home), "/") }
	for _, d := range dirs {
		err := filepath.WalkDir(d, func(f string, de fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if time.Now().After(end) {
				return stop
			}
			if err != nil {
				if de != nil && de.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if de.IsDir() {
				if p.After != "" && !strings.HasPrefix(p.After+"/", f+"/") && comparePath(f, p.After) < 0 {
					return fs.SkipDir
				}
				return nil
			}
			if p.After != "" && comparePath(f, p.After) <= 0 || !de.Type().IsRegular() {
				return nil
			}
			res.Last, res.Current = f, rel(f)
			if p.Count {
				res.Files++
				return nil
			}
			fi, err := de.Info()
			if err != nil || fi.Size() > shieldTreeMaxFile {
				res.Skipped++
				return nil
			}
			// a folder may have become a link since it was listed
			if real, err := a.shieldPath(p.User, f); err != nil || real != f {
				res.Skipped++
				return nil
			}
			r, err := st.scanner.ScanAccount(ctx, f, p.User)
			if err != nil {
				res.Skipped++
				return nil
			}
			res.Files++
			res.Bytes += fi.Size()
			if r.Decision.Record || r.Outcome != shield.OutClean {
				ev, qid := st.act(p.User, f, "on_demand", r)
				st.journal(ev)
				if r.Outcome == shield.OutInfected || r.Outcome == shield.OutSuspicious {
					x := rpc.ShieldTreeFind{Path: rel(f), Outcome: string(r.Outcome), QuarantineID: qid}
					if len(r.Detections) > 0 {
						x.Signature = r.Detections[0].Signature
					}
					res.Found = append(res.Found, x)
				} else {
					res.Files--
					res.Skipped++ // no engine gave an answer
				}
			}
			return nil
		})
		if errors.Is(err, stop) {
			return res, nil
		}
		if err != nil {
			return res, errf("scan_failed", "%v", err)
		}
	}
	res.Done = true
	if !p.Count {
		a.Log.Info("audit", "action", "shield.tree", "user", p.User)
	}
	return res, nil
}
