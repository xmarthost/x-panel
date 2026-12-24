// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

// Modify an Account → DNS Settings: whether the zone of the account's primary
// domain has the DKIM, SPF and DMARC records, and adding or removing them.

type MailRecords struct {
	Zone  bool   `json:"zone"` // this server has a zone for the domain
	DKIM  bool   `json:"dkim"`
	SPF   bool   `json:"spf"`
	DMARC bool   `json:"dmarc"`
	Value string `json:"spf_value"` // the SPF record that is there, or the one that would be added
}

type MailRecordsReq struct {
	DKIM  *bool `json:"dkim,omitempty"`
	SPF   *bool `json:"spf,omitempty"`
	DMARC *bool `json:"dmarc,omitempty"`
}

func isSPF(v string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimLeft(v, `"`)), "v=spf1")
}

// mailRecords also returns the other TXT values of the domain, which a change of SPF keeps.
func (s *Server) mailRecords(ctx context.Context, u *store.User) (MailRecords, []string, error) {
	out := MailRecords{Value: "v=spf1 +a +mx +ip4:" + s.accountIP(ctx, u.ID) + " ~all"}
	var z rpc.DNSZone
	if err := s.Agent.Call(ctx, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: u.Username, Zone: u.PrimaryDomain}, &z); err != nil {
		return out, nil, err
	}
	out.Zone = true
	other := []string{}
	for _, rc := range z.Records {
		if rc.Type != "TXT" {
			continue
		}
		switch strings.ToLower(strings.TrimSuffix(rc.Name, ".")) {
		case "xpanel._domainkey." + u.PrimaryDomain:
			out.DKIM = true
		case "_dmarc." + u.PrimaryDomain:
			out.DMARC = true
		case u.PrimaryDomain:
			if isSPF(rc.Content) {
				out.SPF, out.Value = true, strings.Trim(rc.Content, `"`)
			} else {
				other = append(other, rc.Content)
			}
		}
	}
	return out, other, nil
}

func (s *Server) getMailRecords(_ http.ResponseWriter, r *http.Request) (any, error) {
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	out, _, err := s.mailRecords(r.Context(), &u)
	if err != nil { // no zone here, or DNS is off
		s.Log.Info("mail records", "domain", u.PrimaryDomain, "err", err)
	}
	return out, nil
}

func (s *Server) putMailRecords(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in MailRecordsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	ctx, d := r.Context(), u.PrimaryDomain
	now, other, err := s.mailRecords(ctx, &u)
	if err != nil {
		return nil, err
	}
	set := func(name string, recs []string) error {
		if len(recs) == 0 {
			return s.agentCall(r, rpc.MDNSRRSetDelete, rpc.RRSetRef{Owner: u.Username, Zone: d, Name: name, Type: "TXT"}, nil)
		}
		return s.agentCall(r, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: u.Username, Zone: d, Name: name, Type: "TXT", TTL: s.newTTL(), Records: recs}, nil)
	}
	done := []string{}
	change := func(what string, want *bool, have bool, fn func(on bool) error) error {
		if want == nil || *want == have {
			return nil
		}
		if err := fn(*want); err != nil {
			return err
		}
		done = append(done, map[bool]string{true: "+", false: "-"}[*want]+what)
		return nil
	}
	err = change("dkim", in.DKIM, now.DKIM, func(on bool) error {
		if !on {
			return set("xpanel._domainkey."+d, nil)
		}
		var md rpc.MailDomainResult
		if err := s.agentCall(r, rpc.MMailDomainOn, rpc.MailDomain{User: u.Username, Domain: d}, &md); err != nil {
			return err
		}
		return set("xpanel._domainkey."+d, []string{md.DKIMRecord})
	})
	if err == nil {
		err = change("spf", in.SPF, now.SPF, func(on bool) error {
			recs := slices.Clone(other)
			if on {
				recs = append(recs, now.Value)
			}
			return set(d, recs)
		})
	}
	if err == nil {
		err = change("dmarc", in.DMARC, now.DMARC, func(on bool) error {
			if !on {
				return set("_dmarc."+d, nil)
			}
			return set("_dmarc."+d, []string{"v=DMARC1; p=none; rua=mailto:postmaster@" + d})
		})
	}
	if len(done) > 0 || err != nil {
		s.audit(r, "account.mail_records", u.Username, strings.Join(done, " "), err == nil)
	}
	return nil, err
}

// allMailQuotas gives every mailbox of the account the largest size its limits allow now.
func (s *Server) allMailQuotas(r *http.Request, u *store.User, mb int64) []Warning {
	out := []Warning{}
	boxes, err := store.Select[store.Mailbox](r.Context(), s.Store.DB, `SELECT * FROM mailboxes WHERE user_id=?`, u.ID)
	if err != nil {
		return append(out, warn(WarnQuotaUpdateFailed, "mail", ""))
	}
	for _, m := range boxes {
		if m.QuotaMB == mb {
			continue
		}
		err := s.agentCall(r, rpc.MMailboxQuota, rpc.Mailbox{User: u.Username, Email: m.Email, QuotaMB: agentLimit(mb)}, nil)
		if err == nil {
			_, err = s.Store.DB.ExecContext(r.Context(), `UPDATE mailboxes SET quota_mb=? WHERE id=?`, mb, m.ID)
		}
		if err != nil {
			out = append(out, warn(WarnQuotaUpdateFailed, "mail", m.Email))
		}
	}
	return out
}
