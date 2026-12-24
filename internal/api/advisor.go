// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/shield"
)

// Security Advisor: reads the settings of the server and says what is a risk.
// Texts are in the translations: adv.<id>_<good|bad> and adv.<id>_help.

const (
	advImportant = "important"
	advAdvice    = "advice"
	advInfo      = "info"
	advOK        = "ok"
)

type advItem struct {
	ID    string            `json:"id"`
	Level string            `json:"level"`
	Good  bool              `json:"good"`
	Vars  map[string]string `json:"vars,omitempty"`
	To    string            `json:"to,omitempty"` // page that changes it
}

// End of the updates by their makers; a version that is not listed is not judged.
var phpEnds = map[string]string{"7.4": "2022-11-28", "8.0": "2023-11-26", "8.1": "2025-12-31", "8.2": "2026-12-31", "8.3": "2027-12-31", "8.4": "2028-12-31", "8.5": "2029-12-31"}

var dbEnds = map[string]string{"mariadb 10.5": "2025-06-24", "mariadb 10.6": "2026-07-06", "mariadb 10.11": "2028-02-16", "mariadb 11.4": "2029-05-29", "mariadb 11.8": "2028-06-04",
	"mysql 5.7": "2023-10-31", "mysql 8.0": "2026-04-30", "mysql 8.4": "2032-04-30"}

var twoNumbers = regexp.MustCompile(`\d+\.\d+`)

func phpEnded(v string, today string) bool {
	if end, ok := phpEnds[v]; ok {
		return end < today
	}
	return strings.HasPrefix(v, "5.") || strings.HasPrefix(v, "7.")
}

// dbEnded tells when the updates of a database server ended; "" = they did not,
// or the version is not known here.
func dbEnded(text, today string) (name, end string) {
	kind := "mysql"
	if strings.Contains(strings.ToLower(text), "mariadb") {
		kind = "mariadb"
	}
	for _, v := range twoNumbers.FindAllString(text, -1) {
		if e, ok := dbEnds[kind+" "+v]; ok {
			if e < today {
				return map[string]string{"mysql": "MySQL ", "mariadb": "MariaDB "}[kind] + v, e
			}
			return "", ""
		}
	}
	return "", ""
}

func (s *Server) securityAdvisor(_ http.ResponseWriter, r *http.Request) (any, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	var mu sync.Mutex
	out := []advItem{}
	add := func(id string, good bool, level, to string, vars map[string]string) {
		if good {
			level = advOK
		}
		mu.Lock()
		out = append(out, advItem{ID: id, Level: level, Good: good, To: to, Vars: vars})
		mu.Unlock()
	}
	unknown := func(id string) {
		mu.Lock()
		out = append(out, advItem{ID: id, Level: advInfo, Vars: map[string]string{"unknown": "1"}})
		mu.Unlock()
	}
	today := time.Now().Format("2006-01-02")
	var wg sync.WaitGroup
	for _, f := range []func(){
		func() {
			var t rpc.HostTweaksResult
			if s.Agent.Call(ctx, rpc.MHostTweaksGet, rpc.Empty{}, &t) != nil {
				unknown("ssh")
				return
			}
			for _, x := range t.Tweaks {
				if !x.Available {
					continue
				}
				switch x.Key {
				case rpc.TweakSSHPassword:
					add("ssh", !x.On, advImportant, "/host/ssh_password", nil)
				case rpc.TweakSMTP:
					add("smtp", x.On, advAdvice, "/host/smtp_restrict", nil)
				case rpc.TweakCompilers:
					add("compilers", !x.On, advAdvice, "/host/compilers", nil)
				case rpc.TweakForkBomb:
					n := s.count(`SELECT COUNT(*) FROM users WHERE system_user=1 AND shell<>'none'`)
					add("forkbomb", x.On || n == 0, advImportant, "/host/forkbomb", nil)
				}
			}
		},
		func() {
			var u rpc.UpdatesStatus
			if s.Agent.Call(ctx, rpc.MUpdatesStatus, rpc.UpdatesStatusReq{SecurityOnly: true}, &u) != nil || u.Status != "ok" {
				unknown("updates")
				return
			}
			add("updates", u.Security == 0, advImportant, "/update-prefs", map[string]string{"n": strconv.Itoa(u.Security)})
			if u.RebootKnown {
				add("reboot", !u.RebootRequired, advImportant, "/reboot?type=graceful", nil)
			}
		},
		func() {
			st := s.f2bStatus(ctx)
			add("bruteforce", st.Status == "ok", advImportant, "/brute-force", nil)
		},
		func() {
			var w rpc.NetsecWafStatusResult
			if s.Agent.Call(ctx, rpc.MNetsecWafStatus, rpc.NetsecWafStatusParams{}, &w) == nil {
				add("waf", w.Status == "installed", advAdvice, "/firewall", nil)
			}
		},
		func() {
			var v rpc.ShieldStatusResult
			if s.Agent.Call(ctx, rpc.MShieldStatus, rpc.Empty{}, &v) == nil {
				ok := slices.ContainsFunc(v.Engines, func(e shield.ProviderStatus) bool { return e.Name == "clamav" && e.Status == "installed" })
				add("virus", ok, advAdvice, "/shield", nil)
			}
		},
		func() {
			var v rpc.PHPVersionsResult
			if s.Agent.Call(ctx, rpc.MPHPVersions, rpc.Empty{}, &v) != nil {
				return
			}
			old := []string{}
			for _, x := range v.Versions {
				if x.Installed && phpEnded(x.Version, today) {
					old = append(old, x.Version)
				}
			}
			add("php", len(old) == 0, advAdvice, "/php", map[string]string{"versions": strings.Join(old, ", ")})
		},
		func() {
			var si rpc.SysInfo
			if s.Agent.Call(ctx, rpc.MSysInfo, rpc.Empty{}, &si) != nil || si.Versions["database"] == "" {
				return
			}
			name, end := dbEnded(si.Versions["database"], today)
			add("database", name == "", advImportant, "/database/upgrade", map[string]string{"name": name, "date": end})
		},
		func() {
			c, err := s.svcCertList(nil, r)
			if err != nil {
				return
			}
			self := []string{}
			for _, x := range c.(map[string]any)["services"].([]svcCertRow) {
				if x.Self {
					self = append(self, x.Service)
				}
			}
			add("certs", len(self) == 0, advAdvice, "/service-certs", map[string]string{"services": strings.Join(self, ", ")})
		},
	} {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	p := s.secPolicy()
	n := s.count(`SELECT COUNT(*) FROM users WHERE role='admin' AND status='active' AND totp_enabled=0`)
	add("twofactor", n == 0 || p.TwoFactor, advImportant, "/security", nil)
	add("strength", s.minStrength("passwd") >= defaultStrength, advAdvice, "/password-strength", map[string]string{"n": strconv.Itoa(s.minStrength("passwd"))})
	add("autoupdate", s.updatePrefs().Policy != "manual", advImportant, "/update-prefs", nil)
	add("backup", s.backupPolicy().Auto, advImportant, "/backups", nil)
	add("knownip", p.KnownIP, advInfo, "/security-policies", nil)
	wg.Wait()
	rank := map[string]int{advImportant: 0, advAdvice: 1, advInfo: 2, advOK: 3}
	slices.SortFunc(out, func(a, b advItem) int {
		if d := rank[a.Level] - rank[b.Level]; d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	})
	return map[string]any{"items": out, "checked_at": time.Now().Unix()}, nil
}
