// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

// Protection against guessed passwords. The panel knows the failed logins of
// its own pages; those of SSH, mail and FTP come from the journal. fail2ban
// blocks an address that fails too often at one service at once, the panel
// blocks the ones that spread their attempts, locks user names in its own
// pages and keeps the lists.

const (
	setBrute     = "bruteforce"
	setBruteCur  = "bruteforce_cursor"
	setBruteGeo  = "bruteforce_geo_try"
	bruteRowsMax = 5000
)

var bruteLists = map[string]string{"allow": "bf_allowlist", "deny": "bf_denylist"}

func (s *Server) mountBrute(r chi.Router) {
	const tg = "firewall"
	s.opPerm(r, rbac.FirewallRead, "GET", "/admin/brute-force/config", tg, "Brute-force protection: settings and state", nil, s.h(s.bruteGet))
	s.opPermReauth(r, rbac.FirewallWrite, "PUT", "/admin/brute-force/config", tg, "Change the brute-force protection", svcconf.Brute{}, s.h(s.brutePut))
	s.opPerm(r, rbac.FirewallRead, "GET", "/admin/brute-force/lists/{list}", tg, "Addresses that are always allowed (allow) or always refused (deny)", nil, s.h(s.bruteList))
	s.opPerm(r, rbac.FirewallWrite, "POST", "/admin/brute-force/lists/{list}", tg, "Add addresses, one per line, with a comment after #", BruteAddReq{}, s.h(s.bruteAdd))
	s.opPerm(r, rbac.FirewallWrite, "PUT", "/admin/brute-force/lists/{list}/{id}", tg, "Change an entry", BFAllowReq{}, s.h(s.bruteEdit))
	s.opPerm(r, rbac.FirewallWrite, "POST", "/admin/brute-force/lists/{list}/delete", tg, "Remove entries", BruteIDsReq{}, s.h(s.bruteDelete))
	s.opPerm(r, rbac.FirewallRead, "GET", "/admin/brute-force/countries", tg, "Countries that are allowed or refused", nil, s.h(s.bruteCountries))
	s.opPerm(r, rbac.FirewallWrite, "PUT", "/admin/brute-force/countries", tg, "Allow or refuse countries", BruteCountryReq{}, s.h(s.bruteCountriesPut))
	s.opPerm(r, rbac.FirewallRead, "GET", "/admin/brute-force/reports/{report}", tg, "Failed logins (failed), blocked users (users), blocked addresses (ips), one-day blocks (day)", nil, s.h(s.bruteReport))
	s.opPerm(r, rbac.FirewallWrite, "POST", "/admin/brute-force/unblock", tg, "End the block of an address or a user", BruteUnblockReq{}, s.h(s.bruteUnblock))
	s.opPerm(r, rbac.FirewallWrite, "POST", "/admin/brute-force/clear", tg, "End all blocks and empty the reports", nil, s.h(s.bruteClear))
}

func (s *Server) bruteConf() svcconf.Brute {
	b := svcconf.DefaultBrute()
	if v := s.Store.Get(setBrute, ""); v != "" {
		if json.Unmarshal([]byte(v), &b) != nil || b.Check() != nil {
			return svcconf.DefaultBrute()
		}
	}
	return b
}

// ---- at a login --------------------------------------------------------------------

var errTooMany = &apiError{Status: 429, Code: "too_many_attempts"}

// loginGate says whether ip may try the password of user now. slow is the
// number of recent failures of the name, from anywhere.
func (s *Server) loginGate(ctx context.Context, ip, user string) (slow int, err error) {
	b := s.bruteConf()
	now := s.Now().Unix()
	if err = s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM login_failures WHERE username=? AND cleared=0 AND at>?`, user, now-900).Scan(&slow); err != nil {
		return
	}
	if !b.On {
		return
	}
	a, perr := netip.ParseAddr(ip)
	a = a.Unmap()
	cc := ""
	if perr == nil {
		if s.bruteListed(ctx, "allow", a) {
			return 0, nil
		}
		if s.count(`SELECT COUNT(*) FROM bf_countries`) > 0 {
			cc = s.geo.country(a)
		}
		st := ""
		if cc != "" {
			_ = s.Store.DB.QueryRowContext(ctx, `SELECT status FROM bf_countries WHERE code=?`, cc).Scan(&st)
		}
		if s.bruteListed(ctx, "deny", a) || st == "deny" {
			return slow, errTooMany
		}
		if st == "allow" {
			return 0, nil
		}
	}
	if s.count(`SELECT COUNT(*) FROM bf_blocks WHERE until>? AND value=? AND kind IN ('ip','day')`, now, ip) > 0 {
		return slow, errTooMany
	}
	fails := func(q string, min int, args ...any) int64 {
		return s.count(`SELECT COUNT(*) FROM login_failures WHERE cleared=0 AND at>? AND `+q, append([]any{now - int64(min)*60}, args...)...)
	}
	if b.IPOn && fails(`ip=?`, b.IPMinutes, ip) >= int64(b.IPMax) {
		return slow, errTooMany
	}
	// one address may not go on with one name for long; nobody else is kept out by that
	if (b.IPOn || b.UserOn) && fails(`ip=? AND username=?`, 15, ip, user) >= maxFailuresPerUserIP {
		return slow, errTooMany
	}
	if s.bruteLocks(b, user, a) && s.count(`SELECT COUNT(*) FROM bf_blocks WHERE until>? AND value=? AND kind='user'`, now, user) > 0 {
		return slow, errTooMany
	}
	return
}

// bruteLocks: does a lock of the name hold for logins from a?
func (s *Server) bruteLocks(b svcconf.Brute, user string, a netip.Addr) bool {
	return b.UserOn && (user != rootUser || b.UserRoot) && (b.UserRemote || s.ownAddr(a))
}

// ownAddr: a is an address of this server.
func (s *Server) ownAddr(a netip.Addr) bool {
	if !a.IsValid() || a.IsLoopback() {
		return true
	}
	l, _ := net.InterfaceAddrs()
	return a.String() == s.Cfg.ServerIP || slices.ContainsFunc(l, func(x net.Addr) bool {
		n, ok := x.(*net.IPNet)
		return ok && n.IP.Equal(net.IP(a.AsSlice()))
	})
}

func (s *Server) bruteListed(ctx context.Context, list string, a netip.Addr) bool {
	rows, err := store.Select[struct {
		IP string `db:"ip"`
	}](ctx, s.Store.DB, `SELECT ip FROM `+bruteLists[list])
	if err != nil {
		return false
	}
	return slices.ContainsFunc(rows, func(r struct {
		IP string `db:"ip"`
	}) bool {
		x, ok := svcconf.ToRange(r.IP)
		return ok && x.From.Is6() == a.Is6() && !a.Less(x.From) && !x.To.Less(a)
	})
}

// recordFailure writes a wrong password down and blocks who had too many.
func (s *Server) recordFailure(r *http.Request, ip, user string) {
	at := s.Now().Unix()
	service := map[string]string{RealmAdmin: "whm", RealmWebmail: "webmail"}[realmOf(r)]
	if _, err := s.Store.DB.Exec(`INSERT INTO login_failures(ip,username,at,service,auth) VALUES(?,?,?,?,'password')`, ip, user, at, cmp.Or(service, "panel")); err != nil {
		s.Log.Warn("record login failure", "err", err)
		return
	}
	s.bruteJudge(context.WithoutCancel(r.Context()), s.bruteConf(), []string{ip}, []string{user})
}

// loginOK forgets the wrong passwords before a right one.
func (s *Server) loginOK(ip, user string) {
	if _, err := s.Store.DB.Exec(`UPDATE login_failures SET cleared=1 WHERE username=? AND ip=? AND cleared=0`, user, ip); err != nil {
		s.Log.Warn("clear login failures", "err", err)
	}
}

// bruteJudge blocks the addresses and names that failed too often.
func (s *Server) bruteJudge(ctx context.Context, b svcconf.Brute, ips, users []string) {
	if !b.On {
		return
	}
	now := s.Now().Unix()
	block := func(kind, value, service string, until int64) bool {
		if s.count(`SELECT COUNT(*) FROM bf_blocks WHERE kind=? AND value=? AND until>?`, kind, value, now) > 0 {
			return false
		}
		_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO bf_blocks(kind,value,service,started,until) VALUES(?,?,?,?,?)
			ON CONFLICT(kind,value) DO UPDATE SET service=excluded.service, started=excluded.started, until=excluded.until`, kind, value, service, now, until)
		if err != nil {
			s.Log.Warn("brute-force block", "err", err)
		}
		return err == nil
	}
	last := func(col, v string) (service string) {
		_ = s.Store.DB.QueryRowContext(ctx, `SELECT service FROM login_failures WHERE `+col+`=? ORDER BY at DESC LIMIT 1`, v).Scan(&service)
		return
	}
	for _, ip := range ips {
		a, err := netip.ParseAddr(ip)
		if err != nil || a.IsLoopback() || !b.IPOn || s.ownAddr(a.Unmap()) || s.bruteListed(ctx, "allow", a.Unmap()) {
			continue
		}
		day := s.count(`SELECT COUNT(*) FROM login_failures WHERE ip=? AND at>?`, ip, now-int64(b.HistoryMinutes)*60) >= int64(b.DayMax)
		few := s.count(`SELECT COUNT(*) FROM login_failures WHERE ip=? AND cleared=0 AND at>?`, ip, now-int64(b.IPMinutes)*60) >= int64(b.IPMax)
		if day && block("day", ip, last("ip", ip), now+86400) || !day && few && block("ip", ip, last("ip", ip), now+int64(b.IPMinutes)*60) {
			s.auditSystem("bruteforce.block", ip, map[bool]string{true: "one day", false: fmt.Sprintf("%d minutes", b.IPMinutes)}[day], true)
			go func() {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second) // the caller may be done before
				defer cancel()
				var out rpc.F2BActionResult
				err := s.Agent.Call(ctx, rpc.MBruteBan, rpc.BruteBan{IP: a.Unmap().String(), Day: day}, &out)
				if err != nil || out.Status != "done" {
					s.Log.Warn("brute-force block", "ip", ip, "status", out.Status, "err", err)
				}
			}()
		}
	}
	if !b.UserOn {
		return
	}
	for _, u := range users {
		if u == "" || u == rootUser && !b.UserRoot {
			continue
		}
		n := s.count(`SELECT COUNT(*) FROM login_failures WHERE username=? AND cleared=0 AND at>?`, u, now-int64(b.UserMinutes)*60)
		if n >= int64(b.UserMax) && block("user", u, last("username", u), now+int64(b.UserMinutes)*60) {
			s.auditSystem("bruteforce.block_user", u, fmt.Sprintf("%d minutes", b.UserMinutes), true)
			if b.NoticeUser {
				go s.noticeServer(context.WithoutCancel(ctx), "brute_user", "Many wrong passwords for "+u, fmt.Sprintf("%d logins as %s failed within %d minutes.\n\nSee: Security Center, Brute-Force Protection, History Reports.", n, u, b.UserMinutes))
			}
		}
	}
}

// bruteRootLogin tells about a login of root from an address nobody listed.
func (s *Server) bruteRootLogin(ip string) {
	b := s.bruteConf()
	a, err := netip.ParseAddr(ip)
	if err != nil || !b.On || !b.NoticeRoot && !b.NoticeKnown {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	a = a.Unmap()
	if s.bruteListed(ctx, "allow", a) {
		return
	}
	bits := 24
	if a.Is6() {
		bits = 64
	}
	p, _ := a.Prefix(bits)
	u, err := s.userByName(ctx, rootUser)
	if err != nil {
		return
	}
	known := s.count(`SELECT COUNT(*) FROM login_networks WHERE user_id=? AND net=?`, u.ID, p.String()) > 0
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO login_networks(user_id,net,at) VALUES(?,?,?) ON CONFLICT(user_id,net) DO UPDATE SET at=excluded.at`, u.ID, p.String(), s.Now().Unix()); err != nil {
		s.Log.Warn("login networks", "err", err)
	}
	if known && !b.NoticeKnown || !known && !b.NoticeRoot {
		return
	}
	s.noticeServer(ctx, "root_new_address", "root logged in from "+ip, fmt.Sprintf("root logged in to the panel from %s (%s) at %s. The address is not on the whitelist.\nNetwork seen before: %t", ip, cmp.Or(s.geo.country(a), "country unknown"), s.Now().UTC().Format("2006-01-02 15:04 UTC"), known))
}

// ---- settings ------------------------------------------------------------------------

func (s *Server) bruteApply(ctx context.Context) (out rpc.BruteApplied, err error) {
	p := rpc.BruteApply{Conf: s.bruteConf(), Allow: []string{}, Deny: []string{}, AllowCC: []string{}, DenyCC: []string{}}
	get := func(q string, to *[]string) {
		if err != nil {
			return
		}
		var rows *sql.Rows
		if rows, err = s.Store.DB.QueryContext(ctx, q); err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err = rows.Scan(&v); err != nil {
				return
			}
			*to = append(*to, v)
		}
		err = rows.Err()
	}
	get(`SELECT ip FROM bf_allowlist ORDER BY id`, &p.Allow)
	get(`SELECT ip FROM bf_denylist ORDER BY id`, &p.Deny)
	if s.geo.ready() {
		get(`SELECT code FROM bf_countries WHERE status='allow' ORDER BY code`, &p.AllowCC)
		get(`SELECT code FROM bf_countries WHERE status='deny' ORDER BY code`, &p.DenyCC)
	}
	if err == nil {
		err = s.Agent.Call(ctx, rpc.MBruteApply, p, &out)
	}
	return
}

func (s *Server) bruteState(r *http.Request) map[string]any {
	ip := s.clientIP(r)
	a, _ := netip.ParseAddr(ip)
	return map[string]any{"conf": s.bruteConf(), "defaults": svcconf.DefaultBrute(), "ip": ip, "listed": s.bruteListed(r.Context(), "allow", a.Unmap()),
		"fail2ban": s.f2bStatus(r.Context()).Status, "countries": s.geo.ready()}
}

func (s *Server) bruteGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.bruteState(r), nil
}

func (s *Server) brutePut(_ http.ResponseWriter, r *http.Request) (any, error) {
	in := s.bruteConf()
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := in.Check(); err != nil {
		var f *svcconf.FieldError
		if errors.As(err, &f) {
			return nil, badField("bf_range", f.Field)
		}
		return nil, bad("bad_request")
	}
	old := s.Store.Get(setBrute, "")
	if err := s.Store.Set(setBrute, mustJSON(in)); err != nil {
		return nil, err
	}
	if _, err := s.bruteApply(r.Context()); err != nil {
		_ = s.Store.Set(setBrute, old)
		return nil, err
	}
	s.audit(r, "bruteforce.settings", "", mustJSON(in), true)
	return s.bruteState(r), nil
}

// ---- whitelist and blacklist -----------------------------------------------------------

type BruteAddReq struct {
	Lines string `json:"lines"`
}

type BruteIDsReq struct {
	IDs []int64 `json:"ids"`
}

type bruteEntry struct {
	ID   int64  `db:"id" json:"id"`
	IP   string `db:"ip" json:"ip"`
	Note string `db:"note" json:"note"`
	At   int64  `db:"created_at" json:"created_at"`
}

func bruteTable(r *http.Request) (list, table string, err error) {
	list = chi.URLParam(r, "list")
	if table = bruteLists[list]; table == "" {
		return "", "", notFound()
	}
	return
}

func (s *Server) bruteEntries(ctx context.Context, list string) (any, error) {
	l, err := store.Select[bruteEntry](ctx, s.Store.DB, `SELECT id, ip, note, created_at FROM `+bruteLists[list]+` ORDER BY id`)
	if l == nil {
		l = []bruteEntry{}
	}
	return map[string]any{"entries": l}, err
}

func (s *Server) bruteList(_ http.ResponseWriter, r *http.Request) (any, error) {
	list, _, err := bruteTable(r)
	if err != nil {
		return nil, err
	}
	return s.bruteEntries(r.Context(), list)
}

// bruteOwn refuses what would lock the administrator out who asks for it.
func (s *Server) bruteOwn(r *http.Request, hits func(netip.Addr) bool) error {
	a, err := netip.ParseAddr(s.clientIP(r))
	if err == nil && hits(a.Unmap()) && !s.bruteListed(r.Context(), "allow", a.Unmap()) {
		return conflict("own_address")
	}
	return nil
}

func inRange(v string) func(netip.Addr) bool {
	x, ok := svcconf.ToRange(v)
	return func(a netip.Addr) bool { return ok && x.From.Is6() == a.Is6() && !a.Less(x.From) && !x.To.Less(a) }
}

func (s *Server) bruteAdd(_ http.ResponseWriter, r *http.Request) (any, error) {
	list, table, err := bruteTable(r)
	if err != nil {
		return nil, err
	}
	var in BruteAddReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	type entry struct{ ip, note string }
	add, refused := []entry{}, []string{}
	for _, l := range strings.Split(in.Lines, "\n") {
		v, note, _ := strings.Cut(l, "#")
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		ip, ok := normIPOrCIDR(v)
		note = strings.TrimSpace(note)
		if !ok || len(note) > 200 || strings.HasSuffix(ip, "/0") {
			refused = append(refused, trunc(v, 80))
			continue
		}
		if list == "deny" {
			if err := s.bruteOwn(r, inRange(ip)); err != nil {
				return nil, err
			}
		}
		add = append(add, entry{ip, note})
	}
	if len(add) == 0 {
		return nil, badField("invalid_ip", "lines")
	}
	if s.count(`SELECT COUNT(*) FROM `+table)+int64(len(add)) > 10000 {
		return nil, limitReached("bf_entries")
	}
	err = s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		for _, e := range add {
			if _, err := tx.ExecContext(r.Context(), `INSERT INTO `+table+`(ip,note,created_at) VALUES(?,?,?) ON CONFLICT(ip) DO UPDATE SET note=excluded.note`, e.ip, e.note, s.Now().Unix()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, e := range add {
		if list == "allow" { // blocks from before end
			s.bruteFree(r.Context(), e.ip)
		}
	}
	s.audit(r, "bruteforce.list", add[0].ip, fmt.Sprintf("%s: %d entries", list, len(add)), true)
	if _, err := s.bruteApply(r.Context()); err != nil {
		return nil, err
	}
	out, err := s.bruteEntries(r.Context(), list)
	if m, ok := out.(map[string]any); ok {
		m["added"], m["refused"] = len(add), refused
	}
	return out, err
}

func (s *Server) bruteEdit(_ http.ResponseWriter, r *http.Request) (any, error) {
	list, table, err := bruteTable(r)
	if err != nil {
		return nil, err
	}
	var in BFAllowReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ip, ok := normIPOrCIDR(in.IP)
	if !ok || strings.HasSuffix(ip, "/0") {
		return nil, badField("invalid_ip", "ip")
	}
	if in.Note = strings.TrimSpace(in.Note); len(in.Note) > 200 || strings.ContainsAny(in.Note, "\r\n") {
		return nil, badField("invalid_note", "note")
	}
	if list == "deny" {
		if err := s.bruteOwn(r, inRange(ip)); err != nil {
			return nil, err
		}
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `UPDATE `+table+` SET ip=?, note=? WHERE id=?`, ip, in.Note, idParam(r, "id"))
	if err != nil {
		return nil, conflict("already_exists")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, notFound()
	}
	s.audit(r, "bruteforce.list", ip, list+": changed", true)
	if _, err := s.bruteApply(r.Context()); err != nil {
		return nil, err
	}
	return s.bruteEntries(r.Context(), list)
}

func (s *Server) bruteDelete(_ http.ResponseWriter, r *http.Request) (any, error) {
	list, table, err := bruteTable(r)
	if err != nil {
		return nil, err
	}
	var in BruteIDsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.IDs) == 0 {
		return nil, bad("bad_request")
	}
	err = s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		for _, id := range in.IDs {
			if _, err := tx.ExecContext(r.Context(), `DELETE FROM `+table+` WHERE id=?`, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(r, "bruteforce.unlist", list, fmt.Sprintf("%d entries", len(in.IDs)), true)
	if _, err := s.bruteApply(r.Context()); err != nil {
		return nil, err
	}
	return s.bruteEntries(r.Context(), list)
}

// ---- countries ---------------------------------------------------------------------------

type BruteCountryReq struct {
	Codes  []string `json:"codes"`
	Status string   `json:"status"` // allow | deny | "" (neither)
}

func (s *Server) bruteCountries(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[struct {
		Code   string `db:"code"`
		Status string `db:"status"`
	}](r.Context(), s.Store.DB, `SELECT code, status FROM bf_countries`)
	m := map[string]string{}
	for _, c := range l {
		m[c.Code] = c.Status
	}
	a, _ := netip.ParseAddr(s.clientIP(r))
	return map[string]any{"countries": m, "ready": s.geo.ready(), "own": s.geo.country(a.Unmap())}, err
}

func (s *Server) bruteCountriesPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BruteCountryReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.Codes) == 0 || len(in.Codes) > 300 || slices.ContainsFunc(in.Codes, func(c string) bool { return !reCountry.MatchString(c) }) || in.Status != "" && in.Status != "allow" && in.Status != "deny" {
		return nil, bad("bad_request")
	}
	if in.Status != "" && !s.geo.ready() {
		if err := s.geoFetch(r.Context()); err != nil {
			s.Log.Warn("country list", "err", err)
			return nil, &apiError{Status: 502, Code: "no_countries"}
		}
	}
	if in.Status == "deny" {
		if err := s.bruteOwn(r, func(a netip.Addr) bool { return slices.Contains(in.Codes, s.geo.country(a)) }); err != nil {
			return nil, err
		}
	}
	err := s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		for _, c := range in.Codes {
			var err error
			if in.Status == "" {
				_, err = tx.ExecContext(r.Context(), `DELETE FROM bf_countries WHERE code=?`, c)
			} else {
				_, err = tx.ExecContext(r.Context(), `INSERT INTO bf_countries(code,status) VALUES(?,?) ON CONFLICT(code) DO UPDATE SET status=excluded.status`, c, in.Status)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(r, "bruteforce.countries", trunc(strings.Join(in.Codes, " "), 200), cmp.Or(in.Status, "none"), true)
	if _, err := s.bruteApply(r.Context()); err != nil {
		return nil, err
	}
	return s.bruteCountries(w, r)
}

// geoDB knows the country of an address (list of DB-IP, CC BY 4.0). The rows
// of the file are sorted.
type geoDB struct {
	mu   sync.RWMutex
	file string
	at   time.Time
	rows []geoRow
}

type geoRow struct {
	from, to netip.Addr
	cc       [2]byte
}

func (g *geoDB) load() []geoRow {
	fi, err := os.Stat(g.file)
	if err != nil {
		return nil
	}
	g.mu.RLock()
	rows, at := g.rows, g.at
	g.mu.RUnlock()
	if at.Equal(fi.ModTime()) {
		return rows
	}
	f, err := os.Open(g.file)
	if err != nil {
		return rows
	}
	defer f.Close()
	if rows, err = geoRead(f); err != nil {
		return nil
	}
	g.mu.Lock()
	g.rows, g.at = rows, fi.ModTime()
	g.mu.Unlock()
	return rows
}

func geoRead(f io.Reader) ([]geoRow, error) {
	out := []geoRow{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ",")
		if len(p) != 3 || !reCountry.MatchString(p[2]) {
			return nil, errors.New("this is not a list of countries")
		}
		a, e1 := netip.ParseAddr(p[0])
		b, e2 := netip.ParseAddr(p[1])
		if e1 != nil || e2 != nil || b.Less(a) || len(out) > 0 && !out[len(out)-1].to.Less(a) {
			return nil, errors.New("this is not a sorted list of addresses")
		}
		out = append(out, geoRow{a, b, [2]byte{p[2][0], p[2][1]}})
	}
	return out, sc.Err()
}

func (g *geoDB) ready() bool { return len(g.load()) > 0 }

func (g *geoDB) country(a netip.Addr) string {
	rows := g.load()
	i := sort.Search(len(rows), func(i int) bool { return a.Less(rows[i].from) }) - 1
	if i < 0 || rows[i].to.Less(a) || rows[i].cc == [2]byte{'Z', 'Z'} {
		return ""
	}
	return string(rows[i].cc[:])
}

// geoURL is a variable for tests; %s is the month.
var (
	geoURL    = "https://download.db-ip.com/free/dbip-country-lite-%s.csv.gz"
	geoClient = &http.Client{Timeout: 90 * time.Second}
)

func (s *Server) geoFetch(ctx context.Context) error {
	var last error
	first := time.Date(s.Now().UTC().Year(), s.Now().UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, m := range []time.Time{first, first.AddDate(0, -1, 0)} { // the new list comes some hours into the month
		if last = s.geoGet(ctx, fmt.Sprintf(geoURL, m.Format("2006-01"))); last == nil {
			return nil
		}
	}
	return last
}

func (s *Server) geoGet(ctx context.Context, u string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	res, err := geoClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the list of countries answered %d", res.StatusCode)
	}
	z, err := gzip.NewReader(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.geo.file), "country-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	rows, err := geoRead(io.TeeReader(io.LimitReader(z, 256<<20), f))
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errors.New("the list of countries is empty")
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.geo.file)
}

// ---- reports -------------------------------------------------------------------------------

type bruteRow struct {
	Kind    string `db:"kind" json:"kind,omitempty"`
	User    string `db:"user" json:"user"`
	IP      string `db:"ip" json:"ip"`
	Country string `json:"country"`
	Service string `db:"service" json:"service"`
	Auth    string `db:"auth" json:"auth,omitempty"`
	Start   int64  `db:"start" json:"start"`
	End     int64  `db:"until" json:"end"`
	Jail    string `json:"jail,omitempty"`
}

func (s *Server) bruteReport(_ http.ResponseWriter, r *http.Request) (any, error) {
	b, now, what := s.bruteConf(), s.Now().Unix(), chi.URLParam(r, "report")
	var rows []bruteRow
	var err error
	sel := func(q string, args ...any) {
		rows, err = store.Select[bruteRow](r.Context(), s.Store.DB, q+fmt.Sprintf(` LIMIT %d`, bruteRowsMax), args...)
	}
	const blocks = `SELECT kind, CASE WHEN kind='user' THEN value ELSE '' END AS user, CASE WHEN kind='user' THEN COALESCE((SELECT f.ip FROM login_failures f WHERE f.username=value ORDER BY f.at DESC LIMIT 1),'') ELSE value END AS ip, service, '' AS auth, started AS start, until FROM bf_blocks WHERE until>? AND kind=? ORDER BY started DESC`
	switch what {
	case "failed":
		sel(`SELECT '' AS kind, username AS user, ip, service, auth, at AS start, at+? AS until FROM login_failures WHERE at>? ORDER BY at DESC`, b.HistoryMinutes*60, now-int64(b.HistoryMinutes)*60)
	case "users":
		sel(blocks, now, "user")
	case "ips", "day":
		sel(blocks, now, map[string]string{"ips": "ip", "day": "day"}[what])
		if err != nil {
			break
		}
		var bans rpc.BruteBans
		if e := s.Agent.Call(r.Context(), rpc.MBruteBans, rpc.Empty{}, &bans); e != nil {
			s.Log.Warn("brute-force bans", "err", e)
		}
		for _, x := range bans.Bans {
			if (x.Jail == svcconf.JailDay) != (what == "day") {
				continue
			}
			if i := slices.IndexFunc(rows, func(o bruteRow) bool { return o.IP == x.IP }); i >= 0 {
				rows[i].Jail = x.Jail
				rows[i].End = max(rows[i].End, x.Until)
			} else {
				rows = append(rows, bruteRow{IP: x.IP, Service: x.Jail, Jail: x.Jail, Start: x.Since, End: x.Until})
			}
		}
	default:
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []bruteRow{}
	}
	for i := range rows {
		if a, err := netip.ParseAddr(rows[i].IP); err == nil {
			rows[i].Country = s.geo.country(a.Unmap())
		}
	}
	return map[string]any{"rows": rows, "minutes": b.HistoryMinutes, "now": now}, nil
}

type BruteUnblockReq struct {
	User string `json:"user"`
	IP   string `json:"ip"`
}

// bruteFree ends the blocks of an address or of a network.
func (s *Server) bruteFree(ctx context.Context, ip string) {
	in := inRange(ip)
	rows, _ := store.Select[bruteRow](ctx, s.Store.DB, `SELECT '' AS kind, '' AS user, value AS ip, '' AS service, '' AS auth, started AS start, until FROM bf_blocks WHERE kind<>'user'`)
	for _, x := range rows {
		if a, err := netip.ParseAddr(x.IP); err == nil && in(a.Unmap()) {
			_, _ = s.Store.DB.ExecContext(ctx, `DELETE FROM bf_blocks WHERE kind<>'user' AND value=?`, x.IP)
			_, _ = s.Store.DB.ExecContext(ctx, `DELETE FROM login_failures WHERE ip=?`, x.IP)
		}
	}
	var bans rpc.BruteBans
	if s.Agent.Call(ctx, rpc.MBruteBans, rpc.Empty{}, &bans) != nil {
		return
	}
	for _, x := range bans.Bans {
		if a, err := netip.ParseAddr(x.IP); err == nil && in(a.Unmap()) {
			var out rpc.F2BActionResult
			if err := s.Agent.Call(ctx, rpc.MF2BUnban, rpc.F2BUnbanParams{Jail: x.Jail, IP: x.IP}, &out); err != nil {
				s.Log.Warn("brute-force unban", "ip", x.IP, "err", err)
			}
			_, _ = s.Store.DB.ExecContext(ctx, `DELETE FROM login_failures WHERE ip=?`, x.IP)
		}
	}
}

func (s *Server) bruteUnblock(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in BruteUnblockReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	switch {
	case in.User != "" && in.IP == "":
		if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM bf_blocks WHERE kind='user' AND value=?`, in.User); err != nil {
			return nil, err
		}
		if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE login_failures SET cleared=1 WHERE username=?`, in.User); err != nil {
			return nil, err
		}
	case in.IP != "" && in.User == "":
		a, err := netip.ParseAddr(in.IP)
		if err != nil {
			return nil, badField("invalid_ip", "ip")
		}
		s.bruteFree(r.Context(), a.Unmap().String())
	default:
		return nil, bad("bad_request")
	}
	s.audit(r, "bruteforce.unblock", in.User+in.IP, "", true)
	return map[string]bool{"ok": true}, nil
}

func (s *Server) bruteClear(_ http.ResponseWriter, r *http.Request) (any, error) {
	for _, q := range []string{`DELETE FROM bf_blocks`, `DELETE FROM login_failures`} {
		if _, err := s.Store.DB.ExecContext(r.Context(), q); err != nil {
			return nil, err
		}
	}
	var out rpc.F2BActionResult
	if err := s.agentCall(r, rpc.MBruteClear, rpc.Empty{}, &out); err != nil {
		return nil, err
	}
	s.audit(r, "bruteforce.clear", "", out.Status, true)
	return map[string]bool{"ok": true}, nil
}

// ---- in the background -----------------------------------------------------------------------

// bruteTick takes over the failed logins of the other services.
func (s *Server) bruteTick(ctx context.Context) {
	b := s.bruteConf()
	if !b.On {
		return
	}
	for range 5 {
		var out rpc.BruteFailures
		cur := s.Store.Get(setBruteCur, "")
		if err := s.Agent.Call(ctx, rpc.MBruteScan, rpc.BruteScan{Cursor: cur}, &out); err != nil {
			s.Log.Warn("failed logins", "err", err)
			return
		}
		ips, users := []string{}, []string{}
		err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
			for _, f := range out.Failures {
				if _, err := tx.ExecContext(ctx, `INSERT INTO login_failures(ip,username,at,service,auth) VALUES(?,?,?,?,?)`, f.IP, f.User, f.At, f.Service, f.Auth); err != nil {
					return err
				}
				if !slices.Contains(ips, f.IP) {
					ips = append(ips, f.IP)
				}
				if !slices.Contains(users, f.User) {
					users = append(users, f.User)
				}
			}
			return nil
		})
		if err != nil {
			s.Log.Warn("failed logins", "err", err)
			return
		}
		if out.Cursor != cur {
			_ = s.Store.Set(setBruteCur, out.Cursor)
		}
		s.bruteJudge(ctx, b, ips, users)
		if !out.More {
			return
		}
	}
}

// geoTick keeps the list of countries: a new one comes every month.
func (s *Server) geoTick(ctx context.Context) {
	if !s.bruteConf().On || s.Cfg.Dev {
		return
	}
	if fi, err := os.Stat(s.geo.file); err == nil && s.Now().Sub(fi.ModTime()) < 32*24*time.Hour {
		return
	}
	now := s.Now().Unix()
	if now-int64(s.settingInt(setBruteGeo, 0)) < 6*3600 {
		return
	}
	_ = s.Store.Set(setBruteGeo, fmt.Sprint(now))
	if err := s.geoFetch(ctx); err != nil {
		s.Log.Warn("country list", "err", err)
	}
}

func (s *Server) bruteLoop(ctx context.Context) {
	apply, wait := time.Time{}, 20*time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = 30 * time.Second
		c, cancel := context.WithTimeout(ctx, 3*time.Minute)
		if time.Since(apply) > 10*time.Minute { // also after a restart of the server, which loses the nftables table
			apply = time.Now()
			s.geoTick(c)
			if _, err := s.bruteApply(c); err != nil {
				s.Log.Warn("brute-force protection", "err", err)
			}
		}
		s.bruteTick(c)
		cancel()
	}
}
