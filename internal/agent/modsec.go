// SPDX-License-Identifier: Apache-2.0

package agent

// Server-wide ModSecurity settings, own rules and vendors (Apache). Everything
// goes into one generated file that is tested before Apache reads it; the
// previous files come back when the test fails.

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/modsec"
)

var (
	modsecDir  = "/etc/xpanel/modsec" // state.json and vendors/<id>/
	modsecLogs = []string{"/var/log/httpd/modsec_audit.log", "/var/log/apache2/modsec_audit.log"}
	// include lines of the distribution that load the built-in rules
	modsecCRSLines = map[string][]string{"/etc/httpd/conf.d/mod_security.conf": {"modsecurity.d/activated_rules/", "modsecurity.d/*.conf"}, ea4.ModSecConf: {ea4.ModSecCRS + "/"}, "/etc/apache2/mods-available/security2.conf": {"/usr/share/modsecurity-crs/"}}
	reProducer     = regexp.MustCompile(`ver:'OWASP_CRS/([0-9.]+)'`)
)

const crsOffMark = "# switched off in xPanel: "

func (a *Agent) modsecVendors() string { return wp(filepath.Join(modsecDir, "vendors")) }

func modsecState() modsec.State {
	s := modsec.Default()
	if b, err := os.ReadFile(wp(filepath.Join(modsecDir, "state.json"))); err == nil {
		var x modsec.State
		if json.Unmarshal(b, &x) == nil && x.Clean() == nil {
			return x
		}
	}
	return s
}

func (a *Agent) modsecFiles(s modsec.State) map[string][]string {
	out := map[string][]string{}
	for _, v := range s.Vendors {
		dir := filepath.Join(a.modsecVendors(), v.ID)
		if v.ID == modsec.CRS {
			if dir = firstDirWithConf(wafCRSRuleDirs); dir == "" {
				continue
			}
			dir = wp(dir)
		}
		names := []string{}
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if r, err := filepath.Rel(dir, p); err == nil {
					names = append(names, filepath.ToSlash(r))
				}
			}
			return nil
		})
		out[v.ID] = append([]string{}, modsec.Files(names)...)
	}
	return out
}

func (a *Agent) modsecGet(ctx context.Context, _ rpc.Empty) (rpc.ModSec, error) {
	r := rpc.ModSec{State: modsecState()}
	r.Files = a.modsecFiles(r.State)
	pr := a.wafProbe()
	switch {
	case pr.Status != "installed":
		r.Reason = pr.Reason
	case pr.Server != "apache":
		r.Reason = "nginx"
	default:
		r.Available = true
	}
	if !r.Available {
		return r, nil
	}
	for _, q := range [][]string{{"rpm", "-q", "--qf", "%{VERSION}", "mod_security"}, {"rpm", "-q", "--qf", "%{VERSION}", "ea-apache24-mod_security2"}, {"dpkg-query", "-W", "-f", "${Version}", "libapache2-mod-security2"}} {
		if v11Have(q[0]) {
			if o, err := run(ctx, nil, q...); err == nil {
				r.Version, _, _ = strings.Cut(strings.TrimSpace(string(o)), "-")
				break
			}
		}
	}
	if dir := firstDirWithConf(wafCRSRuleDirs); dir != "" {
		if b, err := os.ReadFile(filepath.Join(wp(dir), "REQUEST-901-INITIALIZATION.conf")); err == nil {
			if m := reProducer.FindStringSubmatch(string(b)); m != nil {
				r.CRS = m[1]
			}
		}
	}
	return r, nil
}

// crsSwitch comments the distribution's include line of the built-in rules in or out.
func crsSwitch(conf string, marks []string, on bool) string {
	l := strings.Split(conf, "\n")
	for i, x := range l {
		t := strings.TrimSpace(x)
		plain := strings.TrimPrefix(t, crsOffMark)
		if !strings.HasPrefix(plain, "Include") || !slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(plain, m) }) {
			continue
		}
		if on {
			l[i] = "\t" + plain
		} else {
			l[i] = "\t" + crsOffMark + plain
		}
		if on && t == plain {
			l[i] = x
		}
	}
	return strings.Join(l, "\n")
}

// modsecApply writes the generated files for a state. Call it with the web lock held.
func (a *Agent) modsecApply(ctx context.Context, s modsec.State) error {
	if err := s.Clean(); err != nil {
		return errf("modsec_invalid", "%v", err)
	}
	if pr := a.wafProbe(); pr.Status != "installed" || pr.Server != "apache" {
		return errf("not_installed", "%s", pr.Reason)
	}
	conf := wp(filepath.Join(a.apacheConfDir(), "x-xpanel-modsec.conf"))
	state := wp(filepath.Join(modsecDir, "state.json"))
	bk := []fileBackup{backupFile(conf), backupFile(state), backupFile(wp(wafApacheBaseConf))}
	for p := range modsecCRSLines {
		bk = append(bk, backupFile(wp(p)))
	}
	undo := func() {
		for _, b := range bk {
			b.restore()
		}
	}
	err := func() error {
		if err := EnsureApacheModSecBase(); err != nil {
			return err
		}
		for p, marks := range modsecCRSLines {
			b, err := os.ReadFile(wp(p))
			if err != nil {
				continue
			}
			if n := crsSwitch(string(b), marks, s.Vendor(modsec.CRS).On); n != string(b) {
				if err := wafWriteAtomic(wp(p), []byte(n)); err != nil {
					return err
				}
			}
		}
		if err := wafWriteAtomic(conf, []byte(s.Render(a.modsecVendors(), a.modsecFiles(s)))); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(s, "", " ")
		if err := wafWriteAtomic(state, b); err != nil {
			return err
		}
		if err := a.configTest(ctx, a.L.ApacheUnit); err != nil {
			return errf("modsec_test_failed", "%s", lastLines(err.Error(), 4))
		}
		return nil
	}()
	if err != nil {
		undo()
		return err
	}
	return a.systemctl(ctx, "reload", a.L.ApacheUnit)
}

func (a *Agent) modsecSet(ctx context.Context, s modsec.State) (rpc.ModSec, error) {
	unlock := a.lock("web")
	old := modsecState()
	for _, v := range old.Vendors {
		if s.Vendor(v.ID) == nil {
			unlock()
			return rpc.ModSec{}, errf("modsec_invalid", "vendor %s is missing", v.ID)
		}
	}
	for _, v := range s.Vendors {
		if old.Vendor(v.ID) == nil {
			unlock()
			return rpc.ModSec{}, errf("modsec_invalid", "vendor %s is not installed", v.ID)
		}
	}
	err := a.modsecApply(ctx, s)
	unlock()
	if err != nil {
		return rpc.ModSec{}, err
	}
	return a.modsecGet(ctx, rpc.Empty{})
}

func (a *Agent) modsecVendor(ctx context.Context, p rpc.ModSecVendorParams) (rpc.ModSec, error) {
	v := p.Vendor
	if !modsec.ValidVendor(v.ID) || v.ID == modsec.CRS {
		return rpc.ModSec{}, errf("modsec_invalid", "vendor")
	}
	err := func() error {
		defer a.lock("web")()
		s := modsecState()
		dir := filepath.Join(a.modsecVendors(), v.ID)
		old := dir + ".old"
		_ = os.RemoveAll(old)
		s.Vendors = slices.DeleteFunc(s.Vendors, func(x modsec.Vendor) bool { return x.ID == v.ID })
		if len(p.Files) > 0 {
			if err := modsec.CheckFiles(p.Files); err != nil {
				return errf("modsec_invalid", "%v", err)
			}
			s.Vendors = append(s.Vendors, v)
			tmp := dir + ".new"
			_ = os.RemoveAll(tmp)
			defer os.RemoveAll(tmp)
			for f, text := range p.Files {
				if err := wafWriteAtomic(filepath.Join(tmp, filepath.FromSlash(f)), []byte(text)); err != nil {
					return err
				}
			}
			if err := os.Rename(dir, old); err != nil && !os.IsNotExist(err) {
				return err
			}
			if err := os.Rename(tmp, dir); err != nil {
				_ = os.Rename(old, dir)
				return err
			}
		} else if err := os.Rename(dir, old); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := a.modsecApply(ctx, s); err != nil {
			_ = os.RemoveAll(dir)
			_ = os.Rename(old, dir)
			return err
		}
		return os.RemoveAll(old)
	}()
	if err != nil {
		return rpc.ModSec{}, err
	}
	return a.modsecGet(ctx, rpc.Empty{})
}

func (a *Agent) modsecRules(context.Context, rpc.Empty) (rpc.ModSecRulesResult, error) {
	r := rpc.ModSecRulesResult{Rules: []modsec.Listed{}}
	s := modsecState()
	files := a.modsecFiles(s)
	for _, v := range s.Vendors {
		dir := filepath.Join(a.modsecVendors(), v.ID)
		if v.ID == modsec.CRS {
			dir = wp(firstDirWithConf(wafCRSRuleDirs))
		}
		for _, f := range files[v.ID] {
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
			if err != nil || len(b) > modsec.MaxTotal {
				continue
			}
			for _, x := range modsec.List(string(b)) {
				x.Vendor, x.File = v.ID, f
				if r.Rules = append(r.Rules, x); len(r.Rules) >= 20000 {
					return r, nil
				}
			}
		}
	}
	return r, nil
}

func (a *Agent) modsecHits(_ context.Context, p rpc.ModSecHitsParams) (rpc.ModSecHitsResult, error) {
	r := rpc.ModSecHitsResult{Hits: []modsec.Hit{}}
	limit := min(max(p.Limit, 1), 2000)
	for _, l := range modsecLogs {
		f, err := os.Open(wp(l))
		if err != nil {
			continue
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return r, err
		}
		const part = 16 << 20
		b, err := io.ReadAll(io.NewSectionReader(f, max(0, st.Size()-part), part))
		if err != nil {
			return r, err
		}
		r.Size = st.Size()
		r.Hits = append(r.Hits, modsec.ParseAudit(string(b), limit)...)
		break
	}
	return r, nil
}
