// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

// IP Functions of the administrator: the address pool, reservations, IPv6
// ranges, moving to new addresses and the addresses of remote services.

const (
	jobIPMigrate = "ips.migrate"
	maxNewIPs    = 256
	setMailIPs   = "remote_mail_ips"
	setDNSIPs    = "remote_dns_ips"
)

type IPPoolAddReq struct {
	Addresses string `json:"addresses"` // one address, a.b.c.d/nn or a.b.c.d-e
	Prefix    int    `json:"prefix"`
	Exclude   string `json:"exclude"`
}

type ReservedIP struct {
	IP     string `db:"ip" json:"ip"`
	Reason string `db:"reason" json:"reason"`
}

type IPReservedReq struct {
	Reserved []ReservedIP `json:"reserved"`
}

type RemoteIPsReq struct {
	Mail []string `json:"mail"`
	DNS  []string `json:"dns"`
}

type IP6RangeReq struct {
	Name     string `json:"name"`
	CIDR     string `json:"cidr"`
	Reserved bool   `json:"reserved"`
	Note     string `json:"note"`
}

type AccountIP6Req struct {
	Enabled bool  `json:"enabled"`
	RangeID int64 `json:"range_id"` // 0 = the shared address of the server
}

type IPPair struct {
	Old    string `json:"old"`
	New    string `json:"new"`
	Prefix int    `json:"prefix"`
}

type IPMigrateReq struct {
	Pairs []IPPair `json:"pairs"`
}

type ip6Range struct {
	ID       int64  `db:"id" json:"id"`
	Name     string `db:"name" json:"name"`
	CIDR     string `db:"cidr" json:"cidr"`
	Reserved bool   `db:"reserved" json:"reserved"`
	Note     string `db:"note" json:"note"`
	Used     int64  `db:"used" json:"used"`
}

type poolIP struct {
	IP       string   `json:"ip"`
	Prefix   int      `json:"prefix"`
	Dev      string   `json:"dev"`
	Family   string   `json:"family"`
	Main     bool     `json:"main"`
	Managed  bool     `json:"managed"`
	Reserved bool     `json:"reserved"`
	Reason   string   `json:"reason"`
	Accounts []string `json:"accounts"`
	Sites    []string `json:"sites"`
	FTP      []string `json:"ftp"`
	Mail     []string `json:"mail"`
}

func (s *Server) ipxRoutes(r chi.Router) {
	const tg = "server"
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/ip-pool", tg, "Every address of this server with what uses it", nil, s.h(s.ipPool))
	s.opPermReauth(r, rbac.NetworkWrite, "POST", "/admin/ip-pool", tg, "Add one address, a network or a range", IPPoolAddReq{}, s.h(s.ipPoolAdd))
	s.opPerm(r, rbac.NetworkWrite, "PUT", "/admin/ip-pool/reserved", tg, "Set the reserved addresses", IPReservedReq{}, s.h(s.ipReserve))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/ip-pool/rebuild", tg, "Configure missing addresses again and drop entries of addresses that are gone", nil, s.h(s.ipRebuild))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/remote-ips", tg, "Addresses of remote mail and name servers", nil, s.h(s.remoteIPsGet))
	s.opPerm(r, rbac.NetworkWrite, "PUT", "/admin/remote-ips", tg, "Set them", RemoteIPsReq{}, s.h(s.remoteIPsPut))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/ip6-ranges", tg, "IPv6 ranges", nil, s.h(s.ip6Ranges))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/ip6-ranges", tg, "Add an IPv6 range", IP6RangeReq{}, s.h(s.ip6RangeAdd))
	s.opPerm(r, rbac.NetworkWrite, "DELETE", "/admin/ip6-ranges/{id}", tg, "Delete an unused IPv6 range", nil, s.h(s.ip6RangeDelete))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/ip6-accounts", tg, "IPv6 address of every account", nil, s.h(s.ip6Accounts))
	s.opPerm(r, rbac.NetworkWrite, "PUT", "/admin/accounts/{id}/ip6", tg, "Give an account an IPv6 address or take it away (AAAA records follow)", AccountIP6Req{}, s.h(s.ip6Assign))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/ip-migration/plan", tg, "Pair the present addresses with new ones", IPPoolAddReq{}, s.h(s.ipMigratePlan))
	s.opPermReauth(r, rbac.NetworkWrite, "POST", "/admin/ip-migration", tg, "Move accounts, DNS records and the server to the new addresses (background job)", IPMigrateReq{}, s.h(s.ipMigrate))
	s.Jobs().Register(jobIPMigrate, s.runIPMigrate)
}

// expandIPs turns the text of the form into single addresses. A network
// gives its usable hosts, without the network and broadcast address.
func expandIPs(text string) ([]netip.Addr, error) {
	invalid := badField("invalid_ip", "addresses")
	out := []netip.Addr{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ,;\r\n\t", r) }) {
		if pf, err := netip.ParsePrefix(w); err == nil && !pf.IsSingleIP() {
			if !pf.Addr().Is4() {
				return nil, invalid
			}
			if pf.Bits() < 24 {
				return nil, &apiError{Status: 400, Code: "too_many", Field: "addresses"}
			}
			pf = pf.Masked()
			list := []netip.Addr{}
			for a := pf.Addr(); pf.Contains(a); a = a.Next() {
				list = append(list, a)
			}
			if pf.Bits() < 31 {
				list = list[1 : len(list)-1]
			}
			out = append(out, list...)
		} else if err == nil {
			out = append(out, pf.Addr())
		} else if from, to, ok := strings.Cut(w, "-"); ok {
			a, err := netip.ParseAddr(from)
			if !strings.Contains(to, ".") {
				to = from[:strings.LastIndex(from, ".")+1] + to
			}
			b, err2 := netip.ParseAddr(to)
			if err != nil || err2 != nil || !a.Is4() || !b.Is4() || b.Less(a) {
				return nil, invalid
			}
			for ; !b.Less(a) && len(out) <= maxNewIPs; a = a.Next() {
				out = append(out, a)
			}
		} else {
			a, err := netip.ParseAddr(w)
			if err != nil || a.Zone() != "" {
				return nil, invalid
			}
			out = append(out, a.Unmap())
		}
		if len(out) > maxNewIPs {
			return nil, &apiError{Status: 400, Code: "too_many", Field: "addresses"}
		}
	}
	for _, a := range out {
		if a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() {
			return nil, invalid
		}
	}
	return out, nil
}

// wantedIPs is the list of the form without the exclusions.
func wantedIPs(in IPPoolAddReq) ([]netip.Addr, error) {
	list, err := expandIPs(in.Addresses)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, badField("invalid_ip", "addresses")
	}
	skip, err := expandIPs(in.Exclude)
	if err != nil {
		return nil, badField("invalid_ip", "exclude")
	}
	out := []netip.Addr{}
	for _, a := range list {
		if !slices.Contains(skip, a) && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out, nil
}

// poolOf reads the addresses of the server; dev is the interface of the main one.
func (s *Server) poolOf(ctx context.Context) (list []*poolIP, dev string, err error) {
	var nets rpc.NetIPsResult
	if err := s.Agent.Call(ctx, rpc.MNetIPs, struct{}{}, &nets); err != nil {
		return nil, "", err
	}
	main := s.serverIP()
	for _, ifc := range nets.Interfaces {
		if ifc.Name == "lo" {
			continue
		}
		for _, ad := range ifc.Addrs {
			a, err := netip.ParseAddr(ad.IP)
			if err != nil || a.IsLoopback() || a.IsLinkLocalUnicast() {
				continue
			}
			if dev == "" || ad.IP == main {
				dev = ifc.Name
			}
			list = append(list, &poolIP{IP: ad.IP, Prefix: ad.Prefix, Dev: ifc.Name, Family: ad.Family, Main: ad.IP == main, Managed: ad.Managed,
				Accounts: []string{}, Sites: []string{}, FTP: []string{}, Mail: []string{}})
		}
	}
	if dev == "" {
		for _, ifc := range nets.Interfaces {
			if ifc.Name != "lo" && ifc.Up {
				dev = ifc.Name
				break
			}
		}
	}
	if d := s.Store.Get("net_dev", ""); d != "" && slices.ContainsFunc(nets.Interfaces, func(i rpc.NetIface) bool { return i.Name == d }) {
		dev = d
	}
	return list, dev, nil
}

func (s *Server) reservedIPs(ctx context.Context) ([]ReservedIP, error) {
	return store.Select[ReservedIP](ctx, s.Store.R, `SELECT ip, reason FROM reserved_ips ORDER BY ip`)
}

func (s *Server) ipReserved(ctx context.Context, ip string) bool {
	var n int
	return s.Store.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM reserved_ips WHERE ip=?`, ip).Scan(&n) == nil && n > 0
}

func (s *Server) ipPool(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	list, dev, err := s.poolOf(ctx)
	if err != nil {
		return nil, err
	}
	res, err := s.reservedIPs(ctx)
	if err != nil {
		return nil, err
	}
	by := map[string]*poolIP{}
	for _, p := range list {
		by[p.IP] = p
	}
	for _, x := range res {
		if p := by[x.IP]; p != nil {
			p.Reserved, p.Reason = true, x.Reason
		}
	}
	main := s.serverIP()
	type use struct {
		IP   string `db:"ip"`
		Name string `db:"name"`
	}
	for _, q := range []struct {
		sql string
		add func(p *poolIP, name string)
	}{
		{`SELECT ip, username AS name FROM account_ips a JOIN users u ON u.id=a.user_id UNION SELECT ip, username FROM account_ip6 a JOIN users u ON u.id=a.user_id ORDER BY 2`,
			func(p *poolIP, n string) { p.Accounts = append(p.Accounts, n) }},
		{`SELECT COALESCE(a.ip,'') AS ip, d.name FROM domains d LEFT JOIN account_ips a ON a.user_id=d.user_id WHERE d.docroot<>'' UNION ALL SELECT a.ip, d.name FROM domains d JOIN account_ip6 a ON a.user_id=d.user_id WHERE d.docroot<>'' ORDER BY 2`,
			func(p *poolIP, n string) { p.Sites = append(p.Sites, n) }},
		{`SELECT COALESCE(a.ip,'') AS ip, f.login AS name FROM ftp_accounts f LEFT JOIN account_ips a ON a.user_id=f.user_id ORDER BY 2`,
			func(p *poolIP, n string) { p.FTP = append(p.FTP, n) }},
		{`SELECT COALESCE(a.ip,'') AS ip, d.name FROM domains d LEFT JOIN account_ips a ON a.user_id=d.user_id WHERE d.kind IN ('main','addon') ORDER BY 2`,
			func(p *poolIP, n string) { p.Mail = append(p.Mail, n) }},
	} {
		rows, err := store.Select[use](ctx, s.Store.R, q.sql)
		if err != nil {
			return nil, err
		}
		for _, x := range rows {
			if x.IP == "" {
				x.IP = main
			}
			if p := by[x.IP]; p != nil {
				q.add(p, x.Name)
			}
		}
	}
	return map[string]any{"server_ip": main, "shared_ip6": s.sharedIP6(ctx, list), "dev": dev, "ips": list}, nil
}

func (s *Server) ipPoolAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in IPPoolAddReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	want, err := wantedIPs(in)
	if err != nil {
		return nil, err
	}
	have, dev, err := s.poolOf(r.Context())
	if err != nil {
		return nil, err
	}
	type result struct {
		IP    string `json:"ip"`
		Error string `json:"error"`
	}
	out := []result{}
	for _, a := range want {
		res := result{IP: a.String()}
		if slices.ContainsFunc(have, func(p *poolIP) bool { return p.IP == res.IP }) {
			res.Error = "ip_exists"
		} else if p, err := ipParams(IPReq{IP: res.IP, Prefix: ipPrefix(a, in.Prefix), Dev: dev}); err != nil {
			return nil, err
		} else if err := s.agentCall(r, rpc.MNetIPAdd, p, nil); err != nil {
			res.Error = agentCode(err)
		}
		s.audit(r, "ip.add", res.IP, res.Error, res.Error == "")
		out = append(out, res)
	}
	return map[string]any{"results": out}, nil
}

func ipPrefix(a netip.Addr, n int) int {
	if a.Is6() {
		return 128
	}
	return n
}

func (s *Server) ipReserve(w http.ResponseWriter, r *http.Request) (any, error) {
	var in IPReservedReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	have, _, err := s.poolOf(r.Context())
	if err != nil {
		return nil, err
	}
	names := []string{}
	for i, x := range in.Reserved {
		in.Reserved[i].Reason = strings.TrimSpace(x.Reason)
		if len(x.Reason) > 250 {
			return nil, tooLong("reason", 250)
		}
		if x.IP == s.serverIP() {
			return nil, conflict("ip_is_server_ip")
		}
		if !slices.ContainsFunc(have, func(p *poolIP) bool { return p.IP == x.IP }) || slices.Contains(names, x.IP) {
			return nil, badField("invalid_ip", "reserved")
		}
		names = append(names, x.IP)
	}
	if err := s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM reserved_ips`); err != nil {
			return err
		}
		for _, x := range in.Reserved {
			if _, err := tx.ExecContext(r.Context(), `INSERT INTO reserved_ips(ip,reason) VALUES(?,?)`, x.IP, x.Reason); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	s.audit(r, "ip.reserve", strings.Join(names, " "), "", true)
	return s.ipPool(w, r)
}

func (s *Server) ipRebuild(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	var back rpc.NetIPRestoreResult
	if err := s.agentCall(r, rpc.MNetIPRestore, rpc.Empty{}, &back); err != nil {
		return nil, err
	}
	have, _, err := s.poolOf(ctx)
	if err != nil {
		return nil, err
	}
	is := func(ip string) bool { return slices.ContainsFunc(have, func(p *poolIP) bool { return p.IP == ip }) }
	res, err := s.reservedIPs(ctx)
	if err != nil {
		return nil, err
	}
	forgotten := []string{}
	for _, x := range res {
		if !is(x.IP) {
			if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM reserved_ips WHERE ip=?`, x.IP); err != nil {
				return nil, err
			}
			forgotten = append(forgotten, x.IP)
		}
	}
	type own struct {
		IP   string `db:"ip" json:"ip"`
		Name string `db:"name" json:"account"`
	}
	owns, err := store.Select[own](ctx, s.Store.R, `SELECT a.ip, u.username AS name FROM account_ips a JOIN users u ON u.id=a.user_id UNION SELECT a.ip, u.username FROM account_ip6 a JOIN users u ON u.id=a.user_id ORDER BY 2`)
	if err != nil {
		return nil, err
	}
	missing, used := []own{}, map[string]bool{s.serverIP(): true}
	for _, o := range owns {
		used[o.IP] = true
		if !is(o.IP) {
			missing = append(missing, o)
		}
	}
	free := []string{}
	for _, p := range have {
		if p.Family == "ipv4" && !used[p.IP] && !s.ipReserved(ctx, p.IP) {
			free = append(free, p.IP)
		}
	}
	s.audit(r, "ip.rebuild", "", strconv.Itoa(len(back.Restored))+" restored", true)
	return map[string]any{"restored": back.Restored, "failed": back.Failed, "forgotten": forgotten, "missing": missing, "free": free}, nil
}

// ---- remote services -------------------------------------------------------------------------

func (s *Server) ipSetting(key string) []string { return strings.Fields(s.Store.Get(key, "")) }

func (s *Server) remoteIPsGet(http.ResponseWriter, *http.Request) (any, error) {
	return RemoteIPsReq{Mail: append([]string{}, s.ipSetting(setMailIPs)...), DNS: append([]string{}, s.ipSetting(setDNSIPs)...)}, nil
}

func (s *Server) remoteIPsPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in RemoteIPsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	clean := func(field string, l []string) (string, error) {
		out := []string{}
		for _, x := range l {
			a, err := netip.ParseAddr(strings.TrimSpace(x))
			if err != nil || a.Zone() != "" || a.IsUnspecified() || a.IsLoopback() {
				return "", &apiError{Status: 400, Code: "invalid_ip", Field: field, Message: x}
			}
			if v := a.Unmap().String(); !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		if len(out) > maxNewIPs {
			return "", &apiError{Status: 400, Code: "too_many", Field: field}
		}
		return strings.Join(out, "\n"), nil
	}
	mail, err := clean("mail", in.Mail)
	if err != nil {
		return nil, err
	}
	dns, err := clean("dns", in.DNS)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(s.Store.Set(setMailIPs, mail), s.Store.Set(setDNSIPs, dns)); err != nil {
		return nil, err
	}
	s.audit(r, "ip.remote_services", "", "", true)
	return s.remoteIPsGet(w, r)
}

// ---- IPv6 ---------------------------------------------------------------------------------------

func (s *Server) listIP6Ranges(ctx context.Context) ([]ip6Range, error) {
	return store.Select[ip6Range](ctx, s.Store.R, `SELECT id,name,cidr,reserved,note,(SELECT COUNT(*) FROM account_ip6 a WHERE a.range_id=r.id) AS used FROM ip6_ranges r ORDER BY name`)
}

func (s *Server) ip6Ranges(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.listIP6Ranges(r.Context())
	return map[string]any{"ranges": l}, err
}

func (s *Server) ip6RangeAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in IP6RangeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Name, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Note)
	switch {
	case in.Name == "":
		return nil, badField("required", "name")
	case len(in.Name) > 64:
		return nil, tooLong("name", 64)
	case len(in.Note) > 250:
		return nil, tooLong("note", 250)
	}
	pf, err := netip.ParsePrefix(strings.TrimSpace(in.CIDR))
	if err != nil || !pf.Addr().Is6() || pf.Addr().Is4In6() || !pf.Addr().IsGlobalUnicast() || pf.Bits() < 16 {
		return nil, badField("invalid_ip_range", "cidr")
	}
	pf = pf.Masked()
	ls, err := s.listIP6Ranges(r.Context())
	if err != nil {
		return nil, err
	}
	for _, x := range ls {
		if strings.EqualFold(x.Name, in.Name) {
			return nil, conflict("name_taken")
		}
		if o, err := netip.ParsePrefix(x.CIDR); err == nil && o.Overlaps(pf) {
			return nil, conflict("ip_range_overlaps")
		}
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO ip6_ranges(name,cidr,reserved,note,created_at) VALUES(?,?,?,?,?)`, in.Name, pf.String(), in.Reserved, in.Note, s.Now().Unix()); err != nil {
		return nil, err
	}
	s.audit(r, "ip.range_add", pf.String(), in.Name, true)
	return s.ip6Ranges(w, r)
}

func (s *Server) ip6RangeDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	x, err := store.One[ip6Range](r.Context(), s.Store.DB, `SELECT id,name,cidr,reserved,note,(SELECT COUNT(*) FROM account_ip6 a WHERE a.range_id=r.id) AS used FROM ip6_ranges r WHERE id=?`, id)
	if err != nil {
		return nil, notFound()
	}
	if x.Used > 0 {
		return nil, conflict("ip_in_use")
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM ip6_ranges WHERE id=?`, id); err != nil {
		return nil, err
	}
	s.audit(r, "ip.range_delete", x.CIDR, x.Name, true)
	return s.ip6Ranges(w, r)
}

// sharedIP6 is the first public IPv6 address no account has for itself.
func (s *Server) sharedIP6(ctx context.Context, list []*poolIP) string {
	if v := s.Store.Get("shared_ip6", ""); v != "" && slices.ContainsFunc(list, func(p *poolIP) bool { return p.IP == v }) {
		return v
	}
	for _, p := range list {
		a, err := netip.ParseAddr(p.IP)
		if err != nil || !a.Is6() || !a.IsGlobalUnicast() || a.IsPrivate() {
			continue
		}
		var n int
		if s.Store.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_ip6 WHERE ip=? AND range_id IS NOT NULL`, p.IP).Scan(&n) == nil && n == 0 {
			return p.IP
		}
	}
	return ""
}

func (s *Server) ip6Accounts(w http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID     int64  `db:"id" json:"id"`
		User   string `db:"username" json:"username"`
		Domain string `db:"domain" json:"domain"`
		IP4    string `db:"ip4" json:"ip4"`
		IP6    string `db:"ip6" json:"ip6"`
		Range  string `db:"rname" json:"range"`
	}
	ctx := r.Context()
	rows, err := store.Select[row](ctx, s.Store.R, `SELECT u.id, u.username, COALESCE((SELECT name FROM domains d WHERE d.user_id=u.id AND d.kind='main' LIMIT 1),'') AS domain,
		COALESCE(a.ip,'') AS ip4, COALESCE(b.ip,'') AS ip6, COALESCE(g.name,'') AS rname
		FROM users u LEFT JOIN account_ips a ON a.user_id=u.id LEFT JOIN account_ip6 b ON b.user_id=u.id LEFT JOIN ip6_ranges g ON g.id=b.range_id
		WHERE u.system_user=1 AND u.status<>'terminating' ORDER BY u.username`)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].IP4 == "" {
			rows[i].IP4 = s.serverIP()
		}
	}
	ranges, err := s.listIP6Ranges(ctx)
	if err != nil {
		return nil, err
	}
	list, _, err := s.poolOf(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"accounts": rows, "ranges": ranges, "shared_ip6": s.sharedIP6(ctx, list)}, nil
}

// accountIP6 is the IPv6 address of an account, "" without one.
func (s *Server) accountIP6(ctx context.Context, uid int64) (ip string, own bool) {
	var rid sql.NullInt64
	if s.Store.DB.QueryRowContext(ctx, `SELECT ip, range_id FROM account_ip6 WHERE user_id=?`, uid).Scan(&ip, &rid) != nil {
		return "", false
	}
	return ip, rid.Valid
}

// nextIP6 is the first free address of a range; the first one is the
// anycast address of the network and is not given out.
func nextIP6(pf netip.Prefix, used map[string]bool) string {
	a := pf.Masked().Addr()
	if !pf.IsSingleIP() {
		a = a.Next()
	}
	for ; pf.Contains(a); a = a.Next() {
		if !used[a.String()] {
			return a.String()
		}
	}
	return ""
}

func (s *Server) ip6Assign(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	u, err := s.visibleAccount(r)
	if err != nil {
		return nil, err
	}
	var in AccountIP6Req
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	defer s.lockIPs()()
	old, _ := s.accountIP6(ctx, u.ID)
	if !in.Enabled {
		if old == "" {
			return map[string]any{"ip": "", "warnings": []Warning{}}, nil
		}
		warnings := s.zonesIP6(ctx, &u, old, "")
		if err := s.dropIP6(ctx, &u); err != nil {
			return nil, err
		}
		s.audit(r, "account.ip6", u.Username, "", true)
		return map[string]any{"ip": "", "warnings": warnings}, nil
	}
	if old != "" {
		return nil, conflict("ip6_already_set")
	}
	list, dev, err := s.poolOf(ctx)
	if err != nil {
		return nil, err
	}
	ip, rid := s.sharedIP6(ctx, list), sql.NullInt64{}
	if in.RangeID != 0 {
		x, err := store.One[ip6Range](ctx, s.Store.DB, `SELECT id,name,cidr,reserved,note,0 AS used FROM ip6_ranges WHERE id=?`, in.RangeID)
		if err != nil {
			return nil, badField("not_found", "range_id")
		}
		if x.Reserved {
			return nil, conflict("ip_reserved")
		}
		pf, err := netip.ParsePrefix(x.CIDR)
		if err != nil {
			return nil, err
		}
		used := map[string]bool{}
		for _, p := range list {
			used[p.IP] = true
		}
		got, err := store.Select[ReservedIP](ctx, s.Store.DB, `SELECT ip, '' AS reason FROM account_ip6`)
		if err != nil {
			return nil, err
		}
		for _, g := range got {
			used[g.IP] = true
		}
		ip, rid = nextIP6(pf, used), sql.NullInt64{Int64: x.ID, Valid: true}
	}
	if ip == "" {
		return nil, conflict("no_free_ip6")
	}
	if rid.Valid {
		if err := s.agentCall(r, rpc.MNetIPAdd, rpc.NetIPParams{IP: ip, Prefix: 128, Dev: dev}, nil); err != nil {
			return nil, err
		}
	}
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO account_ip6(user_id,range_id,ip) VALUES(?,?,?)`, u.ID, rid, ip); err != nil {
		if rid.Valid {
			uctx, cancel := undoCtx(ctx)
			defer cancel()
			_ = s.Agent.Call(uctx, rpc.MNetIPRemove, rpc.NetIPParams{IP: ip, Prefix: 128, Dev: dev}, nil)
		}
		return nil, err
	}
	warnings := s.zonesIP6(ctx, &u, "", ip)
	s.audit(r, "account.ip6", u.Username, ip, true)
	return map[string]any{"ip": ip, "warnings": warnings}, nil
}

// dropIP6 takes the IPv6 address from an account; one of its own leaves the server.
func (s *Server) dropIP6(ctx context.Context, u *store.User) error {
	ip, own := s.accountIP6(ctx, u.ID)
	if ip == "" {
		return nil
	}
	if own {
		list, _, err := s.poolOf(ctx)
		if err != nil {
			return err
		}
		for _, p := range list {
			if p.IP == ip && p.Managed {
				if err := s.Agent.Call(ctx, rpc.MNetIPRemove, rpc.NetIPParams{IP: ip, Prefix: p.Prefix, Dev: p.Dev}, nil); err != nil {
					return err
				}
			}
		}
	}
	_, err := s.Store.DB.ExecContext(ctx, `DELETE FROM account_ip6 WHERE user_id=?`, u.ID)
	return err
}

func (s *Server) lockIPs() func() {
	s.ipMu.Lock()
	return s.ipMu.Unlock
}

// ---- DNS records that follow an address ---------------------------------------------------------

var reSPFip4 = regexp.MustCompile(`ip4:[0-9.]+`)

// changeZone reads a zone and writes the record sets fn changed; nil keeps
// a set, an empty one deletes it.
func (s *Server) changeZone(ctx context.Context, owner, zone string, fn func(sets map[[2]string][]string) map[[2]string][]string) error {
	var z rpc.DNSZone
	if err := s.Agent.Call(ctx, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: owner, Zone: zone}, &z); err != nil {
		return err
	}
	sets, ttl := map[[2]string][]string{}, map[[2]string]int{}
	for _, rc := range z.Records {
		if rc.Disabled {
			continue
		}
		k := [2]string{rc.Name, rc.Type}
		sets[k] = append(sets[k], rc.Content)
		ttl[k] = rc.TTL
	}
	for k, recs := range fn(sets) {
		var err error
		if len(recs) == 0 {
			err = s.Agent.Call(ctx, rpc.MDNSRRSetDelete, rpc.RRSetRef{Owner: owner, Zone: zone, Name: k[0], Type: k[1]}, nil)
		} else {
			t := ttl[k]
			if t == 0 {
				t = ttl[[2]string{k[0], "A"}]
			}
			if t == 0 {
				t = 3600
			}
			err = s.Agent.Call(ctx, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: owner, Zone: zone, Name: k[0], Type: k[1], TTL: t, Records: recs}, nil)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// swapIPs replaces addresses in A and AAAA records and, with spf, in SPF.
func swapIPs(swap map[string]string, spf bool) func(map[[2]string][]string) map[[2]string][]string {
	return func(sets map[[2]string][]string) map[[2]string][]string {
		out := map[[2]string][]string{}
		for k, recs := range sets {
			next := []string{}
			for _, c := range recs {
				n := c
				switch {
				case k[1] == "A" || k[1] == "AAAA":
					if v, ok := swap[c]; ok {
						n = v
					}
				case k[1] == "TXT" && spf && strings.Contains(c, "v=spf1"):
					n = reSPFip4.ReplaceAllStringFunc(c, func(m string) string {
						if v, ok := swap[m[4:]]; ok {
							return "ip4:" + v
						}
						return m
					})
				}
				if !slices.Contains(next, n) {
					next = append(next, n)
				}
			}
			if !slices.Equal(next, recs) {
				out[k] = next
			}
		}
		return out
	}
}

// followIP6 adds the address next to every A record of the account's IPv4
// address and takes the old one away.
func followIP6(ip4, old, ip string) func(map[[2]string][]string) map[[2]string][]string {
	return func(sets map[[2]string][]string) map[[2]string][]string {
		out := map[[2]string][]string{}
		if old != "" {
			for k, recs := range sets {
				if k[1] == "AAAA" && slices.Contains(recs, old) {
					out[k] = slices.DeleteFunc(slices.Clone(recs), func(c string) bool { return c == old })
				}
			}
		}
		if ip != "" {
			for k, recs := range sets {
				if k[1] != "A" || !slices.Contains(recs, ip4) {
					continue
				}
				a := [2]string{k[0], "AAAA"}
				cur, ok := out[a]
				if !ok {
					cur = sets[a]
				}
				if !slices.Contains(cur, ip) {
					out[a] = append(slices.Clone(cur), ip)
				}
			}
		}
		return out
	}
}

// eachZone changes every zone of an account; what fails becomes a warning.
func (s *Server) eachZone(ctx context.Context, u *store.User, fn func(map[[2]string][]string) map[[2]string][]string) []Warning {
	warnings := []Warning{}
	if !s.featureOn("dns") {
		return warnings
	}
	doms, err := s.domainsOf(ctx, u.ID)
	if err != nil {
		return append(warnings, warn(WarnDNSSetupFailed, "dns", err.Error()))
	}
	for _, d := range doms {
		if d.Kind == "sub" {
			continue
		}
		if err := s.changeZone(ctx, u.Username, d.Name, fn); err != nil {
			warnings = append(warnings, warn(WarnDNSSetupFailed, "dns", d.Name+": "+agentCode(err)))
		}
	}
	return warnings
}

func (s *Server) zonesIP6(ctx context.Context, u *store.User, old, ip string) []Warning {
	return s.eachZone(ctx, u, followIP6(s.accountIP(ctx, u.ID), old, ip))
}

// newDomainIP6 gives the records of a new domain the account's IPv6 address.
func (s *Server) newDomainIP6(ctx context.Context, u *store.User, zone string) {
	if ip, _ := s.accountIP6(ctx, u.ID); ip != "" {
		if err := s.changeZone(ctx, u.Username, zone, followIP6(s.accountIP(ctx, u.ID), "", ip)); err != nil {
			s.Log.Warn("ipv6 records", "zone", zone, "err", err)
		}
	}
}

// ---- moving to new addresses --------------------------------------------------------------------

func (s *Server) ipMigratePlan(w http.ResponseWriter, r *http.Request) (any, error) {
	var in IPPoolAddReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	want, err := wantedIPs(in)
	if err != nil {
		return nil, err
	}
	have, _, err := s.poolOf(r.Context())
	if err != nil {
		return nil, err
	}
	old := []string{s.serverIP()}
	for _, p := range have {
		if p.Family == "ipv4" && !slices.Contains(old, p.IP) {
			old = append(old, p.IP)
		}
	}
	fresh := []string{}
	for _, a := range want {
		if !a.Is4() {
			return nil, badField("invalid_ip", "addresses")
		}
		if !slices.Contains(old, a.String()) {
			fresh = append(fresh, a.String())
		}
	}
	if len(fresh) == 0 {
		return nil, conflict("ip_exists")
	}
	type pair struct {
		IPPair
		Main     bool  `json:"main"`
		Accounts int64 `json:"accounts"`
	}
	out := []pair{}
	for i, ip := range old {
		p := pair{IPPair: IPPair{Old: ip, Prefix: in.Prefix}, Main: i == 0}
		if i < len(fresh) {
			p.New = fresh[i]
		}
		if err := s.Store.R.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM account_ips WHERE ip=?`, ip).Scan(&p.Accounts); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return map[string]any{"pairs": out, "new": fresh}, nil
}

func (s *Server) ipMigrate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in IPMigrateReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	have, _, err := s.poolOf(r.Context())
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, p := range in.Pairs {
		a, err := netip.ParseAddr(p.New)
		if err != nil || !a.Is4() || a.IsLoopback() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || p.Prefix < 8 || p.Prefix > 32 {
			return nil, badField("invalid_ip", "pairs")
		}
		in.Pairs[i].New = a.String()
		known := p.Old == s.serverIP() || slices.ContainsFunc(have, func(x *poolIP) bool { return x.IP == p.Old && x.Family == "ipv4" })
		if !known || p.Old == a.String() || seen[p.Old] || seen[a.String()] {
			return nil, badField("invalid_ip", "pairs")
		}
		seen[p.Old], seen[a.String()] = true, true
	}
	if len(in.Pairs) == 0 {
		return nil, badField("required", "pairs")
	}
	j, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobIPMigrate, ActorID: userOf(r).ID, Payload: in})
	if err != nil {
		return nil, err
	}
	s.audit(r, "ip.migrate", in.Pairs[0].Old, in.Pairs[0].New, true)
	return map[string]any{"job": j}, nil
}

func (s *Server) runIPMigrate(ctx context.Context, j *jobs.Job) (any, error) {
	var in IPMigrateReq
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return nil, err
	}
	defer s.lockIPs()()
	have, dev, err := s.poolOf(ctx)
	if err != nil {
		return nil, err
	}
	// every new address answers before anything points to it
	swap, added := map[string]string{}, []string{}
	for _, p := range in.Pairs {
		swap[p.Old] = p.New
		if slices.ContainsFunc(have, func(x *poolIP) bool { return x.IP == p.New }) {
			continue
		}
		if err := s.Agent.Call(ctx, rpc.MNetIPAdd, rpc.NetIPParams{IP: p.New, Prefix: p.Prefix, Dev: dev}, nil); err != nil {
			return map[string]any{"added": added}, err
		}
		added = append(added, p.New)
	}
	main := s.serverIP()
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		type own struct {
			id int64
			ip string
		}
		rows, err := tx.QueryContext(ctx, `SELECT user_id, ip FROM account_ips`)
		if err != nil {
			return err
		}
		defer rows.Close()
		todo := []own{}
		for rows.Next() {
			var o own
			if err := rows.Scan(&o.id, &o.ip); err != nil {
				return err
			}
			if n, ok := swap[o.ip]; ok {
				todo = append(todo, own{o.id, n})
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, o := range todo {
			if _, err := tx.ExecContext(ctx, `UPDATE account_ips SET ip=?, updated_at=? WHERE user_id=?`, o.ip, s.Now().Unix(), o.id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if n, ok := swap[main]; ok {
		if err := s.Store.Set("server_ip", n); err != nil {
			return nil, err
		}
	}
	type zone struct {
		Name  string `db:"name"`
		Owner string `db:"owner"`
	}
	zones := []zone{}
	if s.featureOn("dns") {
		if zones, err = store.Select[zone](ctx, s.Store.DB, `SELECT d.name, u.username AS owner FROM domains d JOIN users u ON u.id=d.user_id WHERE d.kind<>'sub' ORDER BY d.name`); err != nil {
			return nil, err
		}
	}
	failed := []string{}
	for _, z := range zones {
		if err := s.changeZone(ctx, z.Owner, z.Name, swapIPs(swap, true)); err != nil {
			failed = append(failed, z.Name+": "+agentCode(err))
		}
	}
	return map[string]any{"added": added, "zones": len(zones) - len(failed), "failed": failed}, nil
}
