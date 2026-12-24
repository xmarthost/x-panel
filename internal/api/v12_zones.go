// SPDX-License-Identifier: Apache-2.0

package api

// v1.2 DNS functions for the whole server: zones without an account, the
// template of new zones, TTL, cleanup, the server's own name, nameservers and
// mail authentication records of every domain.

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

const jobMailAuth = "dns.mail_auth"

type ServerZoneReq struct {
	Domain    string `json:"domain"`
	AccountID int64  `json:"account_id,omitempty"` // this account may edit the zone
	IP        string `json:"ip"`
}

type ZoneTTLReq struct {
	Domains []string `json:"domains"`
	TTL     int      `json:"ttl"`
}

type ZoneTemplateReq struct {
	Type string `json:"type"` // simple | standard | standardvirtualftp (default)
	Text string `json:"text"` // "" = back to the built-in template
}

type ZonesReq struct {
	Zones []string `json:"zones"`
}

func (s *Server) mountV12Zones(r chi.Router) {
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/dns-zones", "dns", "Add a DNS zone without a website, for the server or for an account to edit", ServerZoneReq{}, s.h(s.addServerZone))
	s.opPermReauth(r, rbac.NetworkWrite, "DELETE", "/admin/dns-zones/{domain}", "dns", "Delete a DNS zone (of the server or of an account)", nil, s.h(s.deleteZone))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/dns-ttl", "dns", "Set the TTL of every record of up to 100 zones", ZoneTTLReq{}, s.h(s.setZoneTTL))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/dns-cleanup", "dns", "Zones on the nameserver that belong to no domain of the panel", nil, s.h(s.getDNSCleanup))
	s.opPermReauth(r, rbac.NetworkWrite, "POST", "/admin/dns-cleanup", "dns", "Remove such zones", ZonesReq{}, s.h(s.postDNSCleanup))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/zone-template", "dns", "Records a new zone starts with, for each kind of zone", nil, s.h(s.getZoneTemplate))
	s.opPerm(r, rbac.NetworkWrite, "PUT", "/admin/zone-template", "dns", "Change them", ZoneTemplateReq{}, s.h(s.putZoneTemplate))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/hostname-record", "dns", "Address record of the server's own name", nil, s.h(s.getHostnameRecord))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/hostname-record", "dns", "Create it", HostnameRecordReq{}, s.h(s.postHostnameRecord))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/nameserver-report", "dns", "Nameservers, their addresses and the zones that use them", nil, s.h(s.nameserverReport))
	s.opPerm(r, rbac.AccountsRead, "GET", "/admin/mail-deliverability", "email", "Mail DNS status of the domains of all accounts (?q=, limit, offset)", nil, s.h(s.adminDeliverability))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/mail-dmarc", "dns", "Add a DMARC record to every domain that has none (background job)", MailDMARCReq{}, s.h(s.postMailDMARC))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/mail-auth", "dns", "Add missing DKIM and SPF records of every domain (background job)", nil, s.h(s.postMailAuth))
	s.Jobs().Register(jobMailAuth, s.runMailAuth)
}

// ---- template of new zones ---------------------------------------------------------

// defaultZoneTemplate: one record per line, "name TTL type content". {ns}
// repeats the line for every nameserver, {ttl} and {nsttl} are the times of
// Basic Server Setup; a line with {dkim} is left out for a
// domain without a DKIM key.
const defaultZoneTemplate = `@ {nsttl} NS {ns}
@ {ttl} A {ip}
www {ttl} CNAME {domain}
mail {ttl} A {ip}
ftp {ttl} A {ip}
@ {ttl} MX 10 mail.{domain}
@ {ttl} TXT v=spf1 +a +mx +ip4:{ip} ~all
_dmarc {ttl} TXT v=DMARC1; p=none; rua=mailto:postmaster@{domain}
xpanel._domainkey {ttl} TXT {dkim}
`

// simpleZoneTemplate: a name without website and mailboxes, e.g. the hostname.
const simpleZoneTemplate = `@ {nsttl} NS {ns}
@ {ttl} A {ip}
@ {ttl} TXT v=spf1 +a +ip4:{ip} ~all
`

// The kinds of zone template.
const (
	tplSimple   = "simple"             // only an address
	tplStandard = "standard"           // accounts with an own address; addon and parked domains
	tplShared   = "standardvirtualftp" // accounts on the shared address
)

// zoneTemplateText is the template in use and the built-in one. The setting
// without a kind is older than the kinds: it still counts for "standard" until
// that one is changed.
func (s *Server) zoneTemplateText(kind string) (text, builtin string) {
	switch kind {
	case tplSimple:
		return s.Store.Get("dns_zone_template_simple", simpleZoneTemplate), simpleZoneTemplate
	case tplStandard:
		return s.Store.Get("dns_zone_template_standard", s.Store.Get("dns_zone_template", defaultZoneTemplate)), defaultZoneTemplate
	}
	return s.Store.Get("dns_zone_template", defaultZoneTemplate), defaultZoneTemplate
}

func (s *Server) zoneTemplateIP(kind, domain, ip, dkim string) []rpc.DNSRecord {
	return s.zoneTemplateNS(kind, domain, ip, dkim, s.nameservers())
}

func (s *Server) zoneTemplateNS(kind, domain, ip, dkim string, ns []string) []rpc.DNSRecord {
	text, builtin := s.zoneTemplateText(kind)
	recs, err := renderZoneTemplate(s.withTTL(text), domain, ip, dkim, ns)
	if err != nil { // checked when it was saved; the built-in one always works
		s.Log.Error("zone template", "err", err)
		recs, _ = renderZoneTemplate(s.withTTL(builtin), domain, ip, dkim, ns)
	}
	if main := s.serverIP(); ip != main && !strings.Contains(main, ":") { // mail leaves from the main address
		for i, rc := range recs {
			if rc.Type == "TXT" && strings.Contains(rc.Content, "ip4:"+ip+" ") {
				recs[i].Content = strings.Replace(rc.Content, "ip4:"+ip+" ", "ip4:"+ip+" +ip4:"+main+" ", 1)
			}
		}
	}
	return recs
}

func renderZoneTemplate(text, domain, ip, dkim string, ns []string) ([]rpc.DNSRecord, error) {
	recs := []rpc.DNSRecord{}
	cname, other := map[string]bool{}, map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || (dkim == "" && strings.Contains(line, "{dkim}")) {
			continue
		}
		fail := func() error {
			return &apiError{Status: 400, Code: "invalid_zone_template", Field: "text", Message: strconv.Itoa(i + 1)}
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			return nil, fail()
		}
		ttl, err := strconv.Atoi(f[1])
		typ := strings.ToUpper(f[2])
		if err != nil || ttl < 60 || ttl > 604800 || (!validate.DNSTypes[typ] && typ != "NS") {
			return nil, fail()
		}
		content := strings.TrimSpace(line[strings.Index(line, f[2])+len(f[2]):])
		names := []string{""}
		if strings.Contains(content, "{ns}") {
			names = ns
		}
		name := recordName(domain, strings.ReplaceAll(f[0], "{domain}", domain))
		if validate.RecordName(domain, name) != nil {
			return nil, fail()
		}
		for _, n := range names {
			c := strings.NewReplacer("{domain}", domain, "{ip}", ip, "{dkim}", dkim, "{ns}", n).Replace(content)
			t := typ
			if t == "A" && strings.Contains(ip, ":") && c == ip {
				t = "AAAA"
			}
			if t == "NS" {
				if validate.Domain(strings.TrimSuffix(c, ".")) != nil {
					return nil, fail()
				}
			} else if validate.RecordContent(t, c) != nil {
				return nil, fail()
			}
			recs = append(recs, rpc.DNSRecord{Name: name, Type: t, TTL: ttl, Content: c})
			if t == "CNAME" {
				if cname[name] {
					return nil, fail()
				}
				cname[name] = true
			} else {
				other[name] = true
			}
			if cname[name] && other[name] { // a CNAME stands alone
				return nil, fail()
			}
		}
	}
	return recs, nil
}

func (s *Server) getZoneTemplate(http.ResponseWriter, *http.Request) (any, error) {
	type tpl struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Default string `json:"default"`
	}
	out := []tpl{}
	for _, k := range []string{tplSimple, tplStandard, tplShared} {
		text, builtin := s.zoneTemplateText(k)
		out = append(out, tpl{k, text, builtin})
	}
	return map[string]any{"templates": out}, nil
}

func (s *Server) putZoneTemplate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ZoneTemplateReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	key := map[string]string{"": "dns_zone_template", tplShared: "dns_zone_template", tplStandard: "dns_zone_template_standard", tplSimple: "dns_zone_template_simple"}[in.Type]
	if key == "" {
		return nil, badField("bad_params", "type")
	}
	in.Text = strings.ReplaceAll(in.Text, "\r\n", "\n")
	if len(in.Text) > 20000 {
		return nil, tooLong("text", 20000)
	}
	if strings.TrimSpace(in.Text) == "" {
		_, in.Text = s.zoneTemplateText(in.Type)
	}
	recs, err := renderZoneTemplate(s.withTTL(in.Text), "example.com", "192.0.2.1", "v=DKIM1; k=rsa; p=AAAA", []string{"ns1.example.net", "ns2.example.net"})
	if err != nil {
		return nil, err
	}
	hasNS := false
	for _, rc := range recs {
		hasNS = hasNS || rc.Type == "NS" && rc.Name == "example.com"
	}
	if !hasNS {
		return nil, badField("zone_template_needs_ns", "text")
	}
	if err := s.Store.Set(key, in.Text); err != nil {
		return nil, err
	}
	s.audit(r, "dns.template", in.Type, "", true)
	return s.getZoneTemplate(w, r)
}

// ---- zones without an account ------------------------------------------------------------

// A zone of the server itself is a row of domains owned by root, so that a
// name can never be used twice. root has no websites: no other code acts on it.
func (s *Server) createServerZone(ctx context.Context, kind, name, ip string) error {
	return s.newServerZone(ctx, name, s.zoneTemplateIP(kind, name, ip, ""))
}

func (s *Server) newServerZone(ctx context.Context, name string, recs []rpc.DNSRecord) error {
	root, err := s.userByName(ctx, rootUser)
	if err != nil {
		return bad("root_account_missing")
	}
	var id int64
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		n, err := txCount(ctx, tx, `SELECT COUNT(*) FROM domains WHERE name=?`, name)
		if err != nil {
			return err
		}
		if n > 0 {
			return conflict("domain_taken")
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO domains(user_id,name,kind,docroot,created_at) VALUES(?,?,'alias','',?)`, root.ID, name, s.Now().Unix())
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	}); err != nil {
		return err
	}
	if err := s.Agent.Call(ctx, rpc.MDNSZoneCreate, rpc.DNSZone{Owner: rootUser, Zone: name, Records: recs}, nil); err != nil {
		s.deleteRow(ctx, "domains", id)
		return err
	}
	return nil
}

func (s *Server) addServerZone(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ServerZoneReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name, err := validate.NormalizeDomain(in.Domain)
	if err != nil {
		return nil, fieldErr(err, "domain", validate.MaxDomain)
	}
	if in.IP = strings.TrimSpace(in.IP); in.IP == "" {
		in.IP = s.serverIP()
	}
	if net.ParseIP(in.IP) == nil {
		return nil, badField("invalid_ip", "ip")
	}
	detail := in.IP
	if in.AccountID != 0 {
		u, err := s.userByID(r.Context(), in.AccountID)
		if err != nil || !u.SystemUser || u.Username == rootUser {
			return nil, badField("not_found", "account_id")
		}
		detail += " " + u.Username
	}
	if err := s.createServerZone(r.Context(), tplStandard, name, in.IP); err != nil {
		return nil, err
	}
	if in.AccountID != 0 {
		if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE domains SET zone_user_id=? WHERE name=?`, in.AccountID, name); err != nil {
			return nil, err
		}
	}
	s.audit(r, "dns.zone_add", name, detail, true)
	return map[string]string{"name": name}, nil
}

func (s *Server) deleteZone(w http.ResponseWriter, r *http.Request) (any, error) {
	d, owner, err := s.zoneOwner(r.Context(), chi.URLParam(r, "domain"))
	if err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MDNSZoneDelete, rpc.ZoneRef{Owner: owner, Zone: d.Name}, nil); err != nil {
		return nil, err
	}
	if owner == rootUser {
		s.deleteRow(r.Context(), "domains", d.ID)
	}
	s.audit(r, "dns.zone_delete", d.Name, owner, true)
	return nil, nil
}

func (s *Server) zoneOwner(ctx context.Context, name string) (store.Domain, string, error) {
	d, err := store.One[store.Domain](ctx, s.Store.DB, `SELECT d.*, '' AS parent_name FROM domains d WHERE d.name=? AND d.kind<>'sub'`, strings.ToLower(name))
	if err != nil {
		return d, "", notFound()
	}
	u, err := s.userByID(ctx, d.UserID)
	if err != nil {
		return d, "", notFound()
	}
	return d, u.Username, nil
}

// ---- TTL ------------------------------------------------------------------------------------

func (s *Server) setZoneTTL(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ZoneTTLReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.TTL < 60 || in.TTL > 604800 {
		return nil, badField("invalid_ttl", "ttl")
	}
	if len(in.Domains) == 0 || len(in.Domains) > 100 {
		return nil, badField("invalid_value", "domains")
	}
	type result struct {
		Domain string `json:"domain"`
		Error  string `json:"error,omitempty"`
	}
	out := []result{}
	for _, name := range in.Domains {
		res := result{Domain: name}
		if err := s.zoneTTL(r.Context(), name, in.TTL); err != nil {
			res.Error = agentCode(err)
			if ae, ok := err.(*apiError); ok {
				res.Error = ae.Code
			}
		}
		s.audit(r, "dns.ttl", name, strconv.Itoa(in.TTL)+" "+res.Error, res.Error == "")
		out = append(out, res)
	}
	return map[string]any{"results": out}, nil
}

func (s *Server) zoneTTL(ctx context.Context, name string, ttl int) error {
	d, owner, err := s.zoneOwner(ctx, name)
	if err != nil {
		return err
	}
	var z rpc.DNSZone
	if err := s.Agent.Call(ctx, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: owner, Zone: d.Name}, &z); err != nil {
		return err
	}
	sets := map[[2]string][]string{}
	for _, rc := range z.Records {
		if rc.Type != "SOA" && rc.TTL != ttl {
			sets[[2]string{rc.Name, rc.Type}] = nil
		}
	}
	for _, rc := range z.Records { // a set keeps all its values
		k := [2]string{rc.Name, rc.Type}
		if _, ok := sets[k]; ok {
			sets[k] = append(sets[k], rc.Content)
		}
	}
	for k, recs := range sets {
		if err := s.Agent.Call(ctx, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: owner, Zone: d.Name, Name: k[0], Type: k[1], TTL: ttl, Records: recs}, nil); err != nil {
			return err
		}
	}
	return nil
}

// ---- cleanup -----------------------------------------------------------------------------------

func (s *Server) strayZones(ctx context.Context) ([]rpc.DNSZoneItem, int, error) {
	var l rpc.DNSZoneListResult
	if err := s.Agent.Call(ctx, rpc.MDNSZoneList, rpc.Empty{}, &l); err != nil {
		return nil, 0, err
	}
	doms, err := store.Select[adminDomain](ctx, s.Store.DB, `SELECT id, name, kind, '' AS parent, docroot, redirect, php_version, ssl_status, ssl_expires, user_id, '' AS username, '' AS status FROM domains`)
	if err != nil {
		return nil, 0, err
	}
	known := map[string]bool{}
	for _, d := range doms {
		known[d.Name] = true
	}
	out := []rpc.DNSZoneItem{}
	for _, z := range l.Zones {
		if !known[z.Zone] {
			out = append(out, z)
		}
	}
	return out, len(l.Zones), nil
}

func (s *Server) getDNSCleanup(w http.ResponseWriter, r *http.Request) (any, error) {
	z, n, err := s.strayZones(r.Context())
	if err != nil {
		return nil, err
	}
	return map[string]any{"zones": z, "total": n}, nil
}

func (s *Server) postDNSCleanup(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ZonesReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	stray, _, err := s.strayZones(r.Context()) // looked up again: a zone may have got its domain meanwhile
	if err != nil {
		return nil, err
	}
	owners := map[string]string{}
	for _, z := range stray {
		owners[z.Zone] = z.Owner
	}
	removed := []string{}
	for _, name := range in.Zones {
		owner, ok := owners[strings.ToLower(name)]
		if !ok {
			return nil, &apiError{Status: 409, Code: "zone_in_use", Message: name}
		}
		m := rpc.MDNSZonePurge
		if owner != "" {
			m = rpc.MDNSZoneDelete
		}
		if err := s.agentCall(r, m, rpc.ZoneRef{Owner: owner, Zone: name}, nil); err != nil {
			return nil, err
		}
		s.audit(r, "dns.cleanup", name, owner, true)
		removed = append(removed, name)
	}
	return map[string]any{"removed": removed}, nil
}

// ---- the server's own name ----------------------------------------------------------------------

func lookupAddrs(ctx context.Context, name string) []string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	a, err := net.DefaultResolver.LookupHost(ctx, name)
	if err != nil || a == nil {
		return []string{}
	}
	sort.Strings(a)
	return a
}

// hostZone is the zone on this server that holds name, "" when there is none.
func (s *Server) hostZone(ctx context.Context, name string) string {
	labels := strings.Split(name, ".")
	for i := 0; i < len(labels)-1; i++ {
		z := strings.Join(labels[i:], ".")
		if _, _, err := s.zoneOwner(ctx, z); err == nil {
			return z
		}
	}
	return ""
}

func (s *Server) getHostnameRecord(w http.ResponseWriter, r *http.Request) (any, error) {
	h := strings.ToLower(s.Cfg.Hostname)
	return map[string]any{"hostname": h, "ip": s.serverIP(), "zone": s.hostZone(r.Context(), h), "resolves": lookupAddrs(r.Context(), h)}, nil
}

// HostnameRecordReq: "" = the main address of this server.
type HostnameRecordReq struct {
	IP string `json:"ip"`
}

func (s *Server) postHostnameRecord(w http.ResponseWriter, r *http.Request) (any, error) {
	h := strings.ToLower(s.Cfg.Hostname)
	if validate.Domain(h) != nil {
		return nil, bad("hostname_not_configured")
	}
	in := HostnameRecordReq{}
	if r.ContentLength != 0 {
		if err := decode(r, &in); err != nil {
			return nil, err
		}
	}
	if in.IP = strings.TrimSpace(in.IP); in.IP == "" {
		in.IP = s.serverIP()
	}
	if net.ParseIP(in.IP) == nil {
		return nil, badField("invalid_ip", "ip")
	}
	if z := s.hostZone(r.Context(), h); z != "" {
		_, owner, err := s.zoneOwner(r.Context(), z)
		if err != nil {
			return nil, err
		}
		typ := "A"
		if strings.Contains(in.IP, ":") {
			typ = "AAAA"
		}
		if err := s.agentCall(r, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: owner, Zone: z, Name: h, Type: typ, TTL: s.newTTL(), Records: []string{in.IP}}, nil); err != nil {
			return nil, err
		}
	} else if err := s.createServerZone(r.Context(), tplSimple, h, in.IP); err != nil {
		return nil, err
	}
	s.audit(r, "dns.hostname_record", h, in.IP, true)
	return s.getHostnameRecord(w, r)
}

// ---- nameservers ------------------------------------------------------------------------------------

func (s *Server) nameserverReport(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	doms, err := store.Select[adminDomain](ctx, s.Store.R, `SELECT d.id, d.name, d.kind, '' AS parent, d.docroot, d.redirect, d.php_version, d.ssl_status, d.ssl_expires, d.user_id, u.username, u.status
		FROM domains d JOIN users u ON u.id=d.user_id WHERE d.kind<>'sub' ORDER BY d.name LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	type nsRow struct {
		Name       string   `json:"name"`
		Configured bool     `json:"configured"`
		Remote     bool     `json:"remote"` // listed under Configure Remote Service IPs
		Addresses  []string `json:"addresses"`
		Zones      []string `json:"zones"`
	}
	rows := map[string]*nsRow{}
	get := func(n string) *nsRow {
		n = strings.TrimSuffix(strings.ToLower(n), ".")
		if rows[n] == nil {
			rows[n] = &nsRow{Name: n, Zones: []string{}}
		}
		return rows[n]
	}
	for _, n := range s.nameservers() {
		get(n).Configured = true
	}
	unread := []string{}
	for _, d := range doms {
		var z rpc.DNSZone
		if err := s.agentCall(r, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: d.Username, Zone: d.Name}, &z); err != nil {
			unread = append(unread, d.Name)
			continue
		}
		for _, rc := range z.Records {
			if rc.Type == "NS" && strings.TrimSuffix(rc.Name, ".") == d.Name {
				n := get(rc.Content)
				n.Zones = append(n.Zones, d.Name)
			}
		}
	}
	out := []*nsRow{}
	for _, n := range rows {
		n.Addresses = lookupAddrs(ctx, n.Name)
		n.Remote = slices.ContainsFunc(n.Addresses, func(a string) bool { return slices.Contains(s.ipSetting(setDNSIPs), a) })
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return map[string]any{"nameservers": out, "unread": unread}, nil
}

// ---- DKIM and SPF of every domain ----------------------------------------------------------------------

func (s *Server) postMailAuth(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobMailAuth, ActorID: userOf(r).ID, Payload: struct{}{}})
	if err != nil {
		return nil, err
	}
	s.audit(r, "dns.mail_auth", "", "", true)
	return map[string]string{"job": id}, nil
}

// MailDMARCReq is the policy new DMARC records get.
type MailDMARCReq struct {
	Policy string `json:"policy"` // none | quarantine | reject
}

func (s *Server) postMailDMARC(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in MailDMARCReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Policy != "none" && in.Policy != "quarantine" && in.Policy != "reject" {
		return nil, badField("bad_params", "policy")
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobMailAuth, ActorID: userOf(r).ID, Payload: in})
	if err != nil {
		return nil, err
	}
	s.audit(r, "dns.mail_dmarc", "", in.Policy, true)
	return map[string]string{"job": id}, nil
}

type mailAuthRow struct {
	Domain string `json:"domain"`
	DMARC  string `json:"dmarc,omitempty"`
	DKIM   string `json:"dkim"` // present | added | error code
	SPF    string `json:"spf"`
}

func (s *Server) runMailAuth(ctx context.Context, j *jobs.Job) (any, error) {
	var in MailDMARCReq
	_ = json.Unmarshal(j.Payload, &in)
	kinds := "'main','addon'"
	if in.Policy != "" {
		kinds += ",'alias'"
	}
	doms, err := store.Select[adminDomain](ctx, s.Store.DB, `SELECT d.id, d.name, d.kind, '' AS parent, d.docroot, d.redirect, d.php_version, d.ssl_status, d.ssl_expires, d.user_id, u.username, u.status
		FROM domains d JOIN users u ON u.id=d.user_id WHERE d.kind IN (`+kinds+`) AND u.status='active' ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	out := []mailAuthRow{}
	for _, d := range doms {
		row := mailAuthRow{Domain: d.Name, DKIM: "present", SPF: "present"}
		var z rpc.DNSZone
		if err := s.Agent.Call(ctx, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: d.Username, Zone: d.Name}, &z); err != nil {
			row.DKIM, row.SPF = agentCode(err), agentCode(err)
			if in.Policy != "" {
				row = mailAuthRow{Domain: d.Name, DMARC: row.DKIM}
			}
			out = append(out, row)
			continue
		}
		if in.Policy != "" {
			row = mailAuthRow{Domain: d.Name, DMARC: "present"}
			name := "_dmarc." + d.Name
			if !slices.ContainsFunc(z.Records, func(rc rpc.DNSRecord) bool { return strings.EqualFold(strings.TrimSuffix(rc.Name, "."), name) }) {
				row.DMARC = "added"
				rec := "v=DMARC1; p=" + in.Policy + "; rua=mailto:postmaster@" + d.Name
				if err := s.Agent.Call(ctx, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: d.Username, Zone: d.Name, Name: name, Type: "TXT", TTL: s.newTTL(), Records: []string{rec}}, nil); err != nil {
					row.DMARC = agentCode(err)
				}
			}
			out = append(out, row)
			continue
		}
		key, dkim, spf, apexTXT := "xpanel._domainkey."+d.Name, false, false, []string{}
		for _, rc := range z.Records {
			n := strings.TrimSuffix(rc.Name, ".")
			if rc.Type != "TXT" {
				continue
			}
			dkim = dkim || n == key
			if n == d.Name {
				apexTXT = append(apexTXT, rc.Content)
				spf = spf || strings.HasPrefix(strings.ToLower(strings.TrimLeft(rc.Content, `"`)), "v=spf1")
			}
		}
		set := func(name string, recs []string) string {
			if err := s.Agent.Call(ctx, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: d.Username, Zone: d.Name, Name: name, Type: "TXT", TTL: s.newTTL(), Records: recs}, nil); err != nil {
				return agentCode(err)
			}
			return "added"
		}
		if !dkim {
			var md rpc.MailDomainResult
			if err := s.Agent.Call(ctx, rpc.MMailDomainOn, rpc.MailDomain{User: d.Username, Domain: d.Name}, &md); err != nil {
				row.DKIM = agentCode(err)
			} else {
				row.DKIM = set(key, []string{md.DKIMRecord})
			}
		}
		if !spf { // the other TXT values of the domain stay
			row.SPF = set(d.Name, append(apexTXT, "v=spf1 +a +mx +ip4:"+s.accountIP(ctx, d.UserID)+" ~all"))
		}
		out = append(out, row)
	}
	return map[string]any{"domains": out}, nil
}
