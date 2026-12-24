// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/dnsx"
	"github.com/xmarthost/x-panel/internal/mailauth"
	"github.com/xmarthost/x-panel/internal/store"
)

// Email Deliverability: what other mail servers find when they ask the public
// DNS about a domain, and what it should say. Repair writes into the zone on
// this server; it only helps when the domain uses this server's name servers.

// mailResolver is replaced in tests. The Go resolver reads /etc/resolv.conf
// and does not go through nsswitch or /etc/hosts for TXT, MX and NS.
var mailResolver mailauth.Resolver = devxNetResolver

const mailAuthParallel = 8

type mailDomainReport struct {
	mailauth.Report
	Main     bool   `json:"main"`
	Zone     bool   `json:"zone"` // this server holds a zone for the domain
	UserID   int64  `json:"user_id,omitempty"`
	Username string `json:"username,omitempty"`
}

type mailDom struct {
	Name, Kind, Username string
	UserID               int64
}

func (s *Server) mailReports(ctx context.Context, doms []mailDom) []mailDomainReport {
	out := make([]mailDomainReport, len(doms))
	helo := strings.ToLower(s.Cfg.Hostname)
	var wg sync.WaitGroup
	slot := make(chan struct{}, mailAuthParallel)
	for i, d := range doms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slot <- struct{}{}
			defer func() { <-slot }()
			// the answers come from other people's DNS servers: one odd
			// record must not take the whole API down
			defer func() {
				if e := recover(); e != nil {
					s.Log.Error("deliverability", "domain", d.Name, "panic", e)
					f := mailauth.Check{State: mailauth.Failed, Current: []string{}}
					out[i] = mailDomainReport{Main: d.Kind == "main", Report: mailauth.Report{Domain: d.Name, Nameservers: []string{}, DKIM: f, SPF: f, DMARC: f, PTR: f}}
				}
			}()
			var key rpc.DKIMKey
			if err := s.Agent.Call(ctx, rpc.MMailDKIMKey, rpc.DKIMKeyReq{User: d.Username, Domain: d.Name}, &key); err != nil {
				s.Log.Info("deliverability: DKIM key", "domain", d.Name, "err", err)
				key.Selector = "xpanel"
			}
			var z rpc.DNSZone
			zone := s.Agent.Call(ctx, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: d.Username, Zone: d.Name}, &z) == nil
			lctx, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			out[i] = mailDomainReport{Main: d.Kind == "main", Zone: zone, Report: mailauth.Run(lctx, mailResolver, mailauth.Input{
				Domain: d.Name, Helo: helo, IP: s.serverIP(), Selector: key.Selector, DKIMRecord: key.Record, OwnNS: s.nameservers()})}
		}()
	}
	wg.Wait()
	return out
}

func (s *Server) deliverability(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	if err := s.devxAllow(devxLim.lookup, u.Username); err != nil {
		return nil, err
	}
	doms, err := s.domainsOf(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	list := []mailDom{}
	for _, d := range doms {
		if d.Kind != "sub" {
			list = append(list, mailDom{Name: d.Name, Kind: d.Kind, Username: u.Username})
		}
	}
	return s.mailReports(r.Context(), list), nil
}

func (s *Server) deliverabilityOne(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.zoneDomain(r)
	if err != nil {
		return nil, err
	}
	u := userOf(r)
	if err := s.devxAllow(devxLim.lookup, u.Username); err != nil {
		return nil, err
	}
	return s.mailReports(r.Context(), []mailDom{{Name: d.Name, Kind: d.Kind, Username: u.Username}})[0], nil
}

// MailRepairReq: SPF is an own record in place of the suggested one.
type MailRepairReq struct {
	Records []string `json:"records"` // dkim, spf, dmarc
	SPF     string   `json:"spf"`
}

func (s *Server) deliverabilityRepair(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MailRepairReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	d, err := s.zoneDomain(r)
	if err != nil {
		return nil, err
	}
	if len(in.Records) == 0 {
		return nil, badField("invalid_value", "records")
	}
	for _, x := range in.Records {
		if x != "dkim" && x != "spf" && x != "dmarc" {
			return nil, badField("invalid_value", "records")
		}
	}
	in.SPF = strings.Join(strings.Fields(in.SPF), " ")
	if in.SPF != "" && !mailauth.ValidSPF(in.SPF) {
		return nil, badField("invalid_spf", "spf")
	}
	u := userOf(r)
	sets, _, err := s.zoneSets(r, d.Name)
	if err != nil {
		return nil, err
	}
	rep := s.mailReports(r.Context(), []mailDom{{Name: d.Name, Kind: d.Kind, Username: u.Username}})[0]
	for _, x := range []string{"dkim", "spf", "dmarc"} {
		if !slices.Contains(in.Records, x) {
			continue
		}
		c := map[string]mailauth.Check{"dkim": rep.DKIM, "spf": rep.SPF, "dmarc": rep.DMARC}[x]
		if x == "spf" && in.SPF != "" {
			c.Value = in.SPF
		}
		if c.Value == "" {
			return nil, conflict("dkim_key_unavailable")
		}
		before := dnsx.Find(sets, c.Name, "TXT")
		recs := []string{c.Value}
		if x == "spf" && before != nil { // the other TXT records of the domain stay
			for _, v := range before.Records {
				if !strings.HasPrefix(strings.ToLower(strings.TrimLeft(v, `"`)), "v=spf1") {
					recs = append(recs, v)
				}
			}
		}
		if err := s.agentCall(r, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: u.Username, Zone: d.Name, Name: c.Name, Type: "TXT", TTL: s.newTTL(), Records: recs}, nil); err != nil {
			return nil, err
		}
		s.dnsxRecord(r, d.Name, c.Name, "TXT", "replace", before, normSet(c.Name, "TXT", 3600, recs), 0)
	}
	s.audit(r, "email.deliverability_repair", d.Name, strings.Join(in.Records, ","), true)
	return map[string]any{"effective": rep.Local}, nil
}

func (s *Server) deliverabilityKey(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.ownDomainByName(r, chi.URLParam(r, "domain"))
	if err != nil {
		return nil, err
	}
	var key rpc.DKIMKey
	if err := s.agentCall(r, rpc.MMailDKIMKey, rpc.DKIMKeyReq{User: userOf(r).Username, Domain: d.Name, Private: true}, &key); err != nil {
		return nil, err
	}
	s.audit(r, "email.dkim_key_view", d.Name, "", true)
	w.Header().Set("Cache-Control", "no-store")
	return map[string]string{"private_key": key.PrivateKey}, nil
}

// adminDeliverability pages the domains: every row costs live DNS queries.
func (s *Server) adminDeliverability(w http.ResponseWriter, r *http.Request) (any, error) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit < 1 || limit > 50 {
		limit = 20
	}
	me := userOf(r)
	where, args := `d.kind IN ('main','addon','alias') AND u.status='active' AND d.name LIKE ? ESCAPE '\'`, []any{"%" + likeEscape(strings.ToLower(strings.TrimSpace(q.Get("q")))) + "%"}
	if me.Role != "admin" {
		where, args = where+` AND (u.id=? OR u.owner_id=?)`, append(args, me.ID, me.ID)
	}
	type row struct {
		Name     string `db:"name"`
		Kind     string `db:"kind"`
		Username string `db:"username"`
		UserID   int64  `db:"user_id"`
	}
	var total int
	if err := s.Store.R.QueryRowContext(r.Context(), `SELECT count(*) FROM domains d JOIN users u ON u.id=d.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	rows, err := store.Select[row](r.Context(), s.Store.R, `SELECT d.name, d.kind, u.username, d.user_id FROM domains d JOIN users u ON u.id=d.user_id WHERE `+where+` ORDER BY d.name LIMIT ? OFFSET ?`, append(args, limit, max(offset, 0))...)
	if err != nil {
		return nil, err
	}
	list := make([]mailDom, len(rows))
	for i, x := range rows {
		list[i] = mailDom(x)
	}
	out := s.mailReports(r.Context(), list)
	for i := range out {
		out[i].UserID, out[i].Username = rows[i].UserID, rows[i].Username
	}
	return map[string]any{"domains": out, "total": total}, nil
}
