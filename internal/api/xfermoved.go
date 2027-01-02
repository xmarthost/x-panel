// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/dnsx"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// What is left to do here when a WHM server has taken an account over ("Live
// Transfer" of its Transfer Tool): the DNS zones point to the new server, mail
// that still arrives goes there too, and nobody signs in to the old account.
// The website keeps running for visitors whose DNS still has the old address.
// That server runs /scripts/xferpoint and /scripts/xfertool over SSH.

func movedKey(uid int64) string { return fmt.Sprintf("logins_off_%d", uid) }

// loginsOff: the account has moved away and its logins are turned off.
func (s *Server) loginsOff(u *store.User) bool { return s.Store.Get(movedKey(u.ID), "") != "" }

func (s *Server) forgetMoved(ctx context.Context, uid int64) error {
	_, err := s.Store.DB.ExecContext(ctx, `DELETE FROM settings WHERE key=?`, movedKey(uid))
	return err
}

// movedAccount is the account such a command names.
func movedAccount(c *compatCall) (store.User, error) {
	if err := compatRoot(c); err != nil {
		return store.User{}, err
	}
	u, err := c.s.userByName(c.r.Context(), c.arg("user"))
	if err != nil || !u.SystemUser || u.Username == rootUser {
		return store.User{}, compatErr("The account does not exist.")
	}
	return u, nil
}

// pointRecords replaces the addresses of this server in the record sets of a
// zone; an IPv6 address of this server goes away, as the new server has others.
// The name servers change only where ns is given. Only changed sets come back.
func pointRecords(zone string, sets []dnsx.RRSet, from []string, to string, ns []string) []dnsx.RRSet {
	out := []dnsx.RRSet{}
	for _, b := range sets {
		recs := slices.Clone(b.Records)
		switch b.Type {
		case "A", "TXT":
			for i := range recs {
				for _, f := range from {
					if strings.Contains(f, ".") {
						recs[i] = replaceIP(recs[i], f, to)
					}
				}
			}
			slices.Sort(recs)
			recs = slices.Compact(recs)
		case "AAAA":
			recs = slices.DeleteFunc(recs, func(v string) bool {
				a, err := netip.ParseAddr(v)
				return err == nil && slices.ContainsFunc(from, func(f string) bool { b, err := netip.ParseAddr(f); return err == nil && a == b })
			})
		case "NS":
			if b.Name == zone && len(ns) > 0 {
				recs = ns
			}
		}
		old := slices.Clone(b.Records)
		if b.Type == "A" || b.Type == "TXT" {
			slices.Sort(old)
		}
		if !slices.Equal(recs, old) {
			out = append(out, dnsx.RRSet{Name: b.Name, Type: b.Type, TTL: b.TTL, Records: recs})
		}
	}
	return out
}

// whmPoint: user, ip (of the new server), from (the old address) and ns.
func whmPoint(c *compatCall) (any, error) {
	u, err := movedAccount(c)
	if err != nil {
		return nil, err
	}
	s, ctx := c.s, c.r.Context()
	if a, err := netip.ParseAddr(c.arg("ip")); err != nil || !a.Is4() {
		return nil, badField("invalid_ip", "ip")
	}
	from := []string{s.accountIP(ctx, u.ID)}
	if v := c.arg("from"); v != "" {
		if a, err := netip.ParseAddr(v); err != nil || !a.Is4() {
			return nil, badField("invalid_ip", "from")
		}
		from[0] = v
	}
	if v, _ := s.accountIP6(ctx, u.ID); v != "" {
		from = append(from, v)
	}
	ns := []string{}
	for _, n := range strings.Fields(strings.ToLower(c.arg("ns"))) {
		n = strings.TrimSuffix(n, ".")
		if validate.Domain(n) != nil {
			return nil, badField("invalid_domain", "ns")
		}
		ns = append(ns, n+".")
	}
	r := asUser(ctx, &u, nil)
	zones, err := store.Select[struct {
		Name string `db:"name"`
	}](ctx, s.Store.DB, `SELECT name FROM domains WHERE (user_id=?1 AND kind<>'sub') OR zone_user_id=?1 ORDER BY name`, u.ID)
	if err != nil {
		return nil, err
	}
	done := []map[string]any{}
	for _, z := range zones {
		sets, _, err := s.zoneSets(r, z.Name)
		if c := agentCode(err); err != nil && (c == "zone_not_found" || c == "not_found") {
			continue // the DNS of this domain is not here
		} else if err != nil {
			return nil, err
		}
		use, signed := ns, false
		if len(ns) > 0 {
			// the parent zone has the key of this server: other name servers would break the domain
			var st rpc.DNSSECStatus
			if err := s.agentCall(r, rpc.MDNSSEC, rpc.DNSSECReq{Owner: s.zoneAgentOwner(r, z.Name), Zone: z.Name, Action: "status"}, &st); err != nil {
				return nil, err
			}
			if signed = len(st.Keys) > 0; signed {
				use = nil
			}
		}
		n := 0
		for _, a := range pointRecords(z.Name, sets, from, c.arg("ip"), use) {
			if err := s.applySet(r, z.Name, a.Name, a.Type, &a); err != nil {
				s.audit(c.r, "xfer.point", u.Username, z.Name, false)
				return nil, err
			}
			s.dnsxRecord(r, z.Name, a.Name, a.Type, "replace", dnsx.Find(sets, a.Name, a.Type), normSet(a.Name, a.Type, a.TTL, a.Records), 0)
			n++
		}
		done = append(done, map[string]any{"zone": z.Name, "changed": n, "signed": signed})
	}
	s.audit(c.r, "xfer.point", u.Username, c.arg("ip"), true)
	return map[string]any{"zones": done}, nil
}

// whmMailDest: what this server does with mail for the domains of an account.
func whmMailDest(c *compatCall) (any, error) {
	u, err := movedAccount(c)
	if err != nil {
		return nil, err
	}
	mode := map[string]string{"secondary": "backup", "backup": "backup", "local": "local", "remote": "remote", "auto": "auto"}[c.arg("mode")]
	if mode == "" {
		return nil, badField("invalid_mode", "mode")
	}
	names := c.s.mailDomainNames(c.r.Context(), u.ID)
	if err := c.s.mailRouting(c.r.Context(), &u, names, mode); err != nil {
		return nil, err
	}
	return map[string]any{"domains": names, "mode": mode}, nil
}

func (s *Server) mailRouting(ctx context.Context, u *store.User, names []string, mode string) error {
	for _, d := range names {
		r := asUser(ctx, u, EmailRoutingReq{Mode: mode})
		rc := chi.NewRouteContext()
		rc.URLParams.Add("domain", d)
		if _, err := s.emailRoutingSet(nil, r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))); err != nil {
			return err
		}
	}
	return nil
}

// xferMailHome keeps mail here again for an account that had moved away.
func (s *Server) xferMailHome(ctx context.Context, u *store.User) error {
	return s.mailRouting(ctx, u, s.mailDomainNames(ctx, u.ID), "auto")
}

// whmLogins turns the logins of an account off (off=1) or on again: panel,
// shell password, mailboxes and FTP. Website and mail delivery go on.
func whmLogins(c *compatCall) (any, error) {
	u, err := movedAccount(c)
	if err != nil {
		return nil, err
	}
	if u.Status != "active" { // a suspended account has no logins, and unsuspending it gives them back
		return nil, compatErr("The account is suspended.")
	}
	s, ctx, off := c.s, c.r.Context(), c.arg("off") == "1"
	if off { // first, so that an interrupted call can be taken back
		if err := s.Store.Set(movedKey(u.ID), "1"); err != nil {
			return nil, err
		}
	}
	if err := s.Agent.Call(ctx, rpc.MAccountSuspend, rpc.AccountSuspend{User: u.Username, Suspend: off, LoginsOnly: true}, nil); err != nil {
		s.audit(c.r, "account.logins", u.Username, agentCode(err), false)
		return nil, err
	}
	if off {
		_, err = s.Store.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, u.ID)
	} else {
		err = s.forgetMoved(ctx, u.ID)
	}
	if err != nil {
		return nil, err
	}
	s.audit(c.r, "account.logins", u.Username, map[bool]string{true: "off", false: "on"}[off], true)
	return nil, nil
}

// movedError is the answer to a login of an account that has moved.
func movedError() error { return &apiError{Status: http.StatusForbidden, Code: "account_moved"} }
