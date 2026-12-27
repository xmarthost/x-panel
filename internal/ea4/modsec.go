// SPDX-License-Identifier: Apache-2.0

package ea4

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/modsec"
)

// ModSecurity: the module, our base settings, the OWASP rules and the files
// other software adds its rules to.
const (
	ModSecModule = "/usr/lib64/apache2/modules/mod_security2.so"
	ModSecCRS    = "/etc/apache2/conf.d/modsec_vendor_configs/OWASP3"
	ModSecConf   = "/etc/apache2/xpanel-modsec.conf"
	ModSecChain  = "/etc/apache2/conf.d/modsec2.conf"
	ModSecUser   = "/etc/apache2/conf.d/modsec/modsec2.user.conf"
	ModSecState  = "/etc/xpanel/modsec/state.json"

	oldModSecConf = "/etc/apache2/conf.d/modsec2.xpanel.conf" // until 1.7.1
	siteWAF       = "/etc/xpanel/waf"
)

// modSecChain is read before the settings of the panel (x-xpanel-modsec.conf),
// so a choice of the administrator there comes last and counts.
const modSecChain = `# Managed by xPanel. Own rules, and those of security software, go to
# conf.d/modsec/modsec2.user.conf, which xPanel does not change.
<IfModule security2_module>
    Include "` + ModSecConf + `"
    IncludeOptional "` + ModSecUser + `"
    IncludeOptional "/etc/apache2/conf.d/modsec/modsec2.cpanel.conf"
</IfModule>
`

const modSecBase = `# Managed by xPanel: base settings of ModSecurity. The engine is Off here and
# switched on per domain by /etc/xpanel/waf/<domain>.conf.
<IfModule security2_module>
    SecRuleEngine Off
    SecRequestBodyAccess On
    SecRequestBodyLimit 13107200
    SecRequestBodyNoFilesLimit 131072
    SecRequestBodyLimitAction ProcessPartial
    SecResponseBodyAccess Off
    SecPcreMatchLimit 100000
    SecPcreMatchLimitRecursion 100000
    SecTmpDir /var/lib/xpanel-modsec
    SecDataDir /var/lib/xpanel-modsec
    SecAuditEngine RelevantOnly
    SecAuditLogRelevantStatus "^(?:5|4(?!04))"
    SecAuditLogParts ABIJDEFHZ
    SecAuditLogType Serial
    SecAuditLog logs/modsec_audit.log
    SecDebugLog logs/modsec_debug.log
    SecDebugLogLevel 0
    SecArgumentSeparator &
    SecCookieFormat 0
	IncludeOptional ` + ModSecCRS + `/crs-setup.conf
	IncludeOptional ` + ModSecCRS + `/rules/*.conf
</IfModule>
`

// ModSecBase writes the base settings once, later changes are kept, and the
// file that loads them together with the rules of other software.
func ModSecBase() error {
	if _, err := os.Stat(root + ModSecModule); err != nil {
		return nil
	}
	const dir = "/var/lib/xpanel-modsec"
	if err := os.MkdirAll(root+dir, 0o700); err != nil {
		return err
	}
	if u, err := user.Lookup("nobody"); err == nil && root == "" {
		uid, _ := strconv.Atoi(u.Uid) //nolint:errcheck
		gid, _ := strconv.Atoi(u.Gid) //nolint:errcheck
		if err := os.Chown(dir, uid, gid); err != nil {
			return err
		}
	}
	if _, err := os.Stat(root + ModSecConf); errors.Is(err, fs.ErrNotExist) {
		if b, err := os.ReadFile(root + oldModSecConf); err == nil {
			if _, err := write(root+ModSecConf, string(b)); err != nil {
				return err
			}
		} else if _, err := write(root+ModSecConf, modSecBase); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if _, err := os.Stat(root + ModSecUser); errors.Is(err, fs.ErrNotExist) {
		if _, err := write(root+ModSecUser, ""); err != nil {
			return err
		}
	}
	if _, err := write(root+ModSecChain, modSecChain); err != nil {
		return err
	}
	if err := os.Remove(root + oldModSecConf); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return ModSecSync()
}

// Hook is what other software has added to ModSecUser.
type Hook struct {
	Rules  bool   // there are rules
	CRS    bool   // with a copy of the OWASP rules
	Engine string // On | DetectionOnly | Off, "" = not set
}

var (
	reInclude = regexp.MustCompile(`(?i)^Include(?:Optional)?\s+"?([^"]+?)"?$`)
	reEngine  = regexp.MustCompile(`(?i)^SecRuleEngine\s+"?(On|DetectionOnly|Off)"?$`)
)

// ReadHook follows the files ModSecUser includes.
func ReadHook() Hook {
	h, seen := Hook{}, map[string]bool{}
	var read func(name string, depth int)
	read = func(name string, depth int) {
		if depth > 6 || len(seen) > 400 || seen[name] {
			return
		}
		seen[name] = true
		b, err := os.ReadFile(name)
		if err != nil {
			return
		}
		if strings.HasPrefix(filepath.Base(name), "REQUEST-901-") {
			h.CRS = true
		}
		for _, l := range modsec.Logical(string(b)) {
			if m := reInclude.FindStringSubmatch(l); m != nil {
				f := m[1]
				if !strings.HasPrefix(f, "/") {
					f = "/etc/apache2/" + f
				}
				files, _ := filepath.Glob(root + f)
				for _, x := range files {
					if fi, err := os.Stat(x); err == nil && fi.IsDir() {
						sub, _ := filepath.Glob(x + "/*")
						for _, y := range sub {
							read(y, depth+1)
						}
						continue
					}
					read(x, depth+1)
				}
			} else if m := reEngine.FindStringSubmatch(l); m != nil {
				h.Engine = map[string]string{"on": "On", "off": "Off", "detectiononly": "DetectionOnly"}[strings.ToLower(m[1])]
			} else if w := strings.ToLower(l); strings.HasPrefix(w, "secrule ") || strings.HasPrefix(w, "secrule\t") || strings.HasPrefix(w, "secaction") {
				h.Rules = true
			}
		}
	}
	read(root+ModSecUser, 0)
	return h
}

// crsWanted: the OWASP rules of the server are loaded unless other software
// brings its own copy (the same rule twice stops Apache). chosen is the switch
// of the administrator, nil while nothing was chosen: rules of other software
// then work alone, except when a site uses the ones of the server.
func crsWanted(h Hook, chosen *bool) bool {
	switch {
	case h.CRS:
		return false
	case chosen != nil:
		return *chosen
	case !h.Rules:
		return true
	}
	l, _ := filepath.Glob(root + siteWAF + "/*.conf")
	return slices.ContainsFunc(l, func(f string) bool {
		b, err := os.ReadFile(f)
		return err == nil && (strings.Contains(string(b), "SecRuleEngine On") || strings.Contains(string(b), "SecRuleEngine DetectionOnly"))
	})
}

// CRSOffMark is put before an include line that is switched off.
const CRSOffMark = "# switched off in xPanel: "

// CRSSwitch comments the include lines with one of the marks in or out.
func CRSSwitch(conf string, marks []string, on bool) string {
	l := strings.Split(conf, "\n")
	for i, x := range l {
		t := strings.TrimSpace(x)
		plain := strings.TrimPrefix(t, CRSOffMark)
		if !strings.HasPrefix(plain, "Include") || !slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(plain, m) }) {
			continue
		}
		if on {
			l[i] = "\t" + plain
		} else {
			l[i] = "\t" + CRSOffMark + plain
		}
		if on && t == plain {
			l[i] = x
		}
	}
	return strings.Join(l, "\n")
}

// StoredModSec is what the administrator has chosen, nil when nothing was.
func StoredModSec() *modsec.State {
	b, err := os.ReadFile(root + ModSecState)
	if err != nil {
		return nil
	}
	var s modsec.State
	if json.Unmarshal(b, &s) != nil || s.Clean() != nil {
		return nil
	}
	return &s
}

// CRSOn says whether the OWASP rules of the server are to be loaded. s is the
// choice of the administrator, nil when there is none.
func CRSOn(s *modsec.State) bool {
	var chosen *bool
	if s != nil {
		if v := s.Vendor(modsec.CRS); v != nil {
			chosen = &v.On
		}
	}
	return crsWanted(ReadHook(), chosen)
}

// ModSecSync loads or leaves out the OWASP rules of the server, after other
// software has changed its own.
func ModSecSync() error {
	b, err := os.ReadFile(root + ModSecConf)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = write(root+ModSecConf, CRSSwitch(string(b), []string{ModSecCRS + "/"}, CRSOn(StoredModSec())))
	return err
}
