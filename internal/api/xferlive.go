// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/dnsx"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/xfer"
)

// ---- writing over an account ------------------------------------------------------------

// xferOld is the account an import writes over, or nil when it makes a new one.
func (s *Server) xferOld(ctx context.Context, in *XferImportReq, m *xfer.Model) (*store.User, error) {
	if !in.Overwrite || !in.Merge {
		return nil, nil
	}
	u, err := store.One[store.User](ctx, s.Store.DB, `SELECT * FROM users WHERE username=?`, m.Account.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	// another main domain is another account
	if u.Role != "user" && u.Role != "reseller" || !u.SystemUser || u.PrimaryDomain != m.Account.MainDomain {
		return nil, conflict("xfer_conflict")
	}
	return &u, nil
}

// xferRevive makes an account usable again that was suspended, or whose logins
// were turned off because it had moved away.
func (s *Server) xferRevive(ctx context.Context, u *store.User) error {
	if u.Status != "active" {
		return s.SetSuspended(ctx, u, false, "")
	}
	if !s.loginsOff(u) {
		return nil
	}
	if err := s.Agent.Call(ctx, rpc.MAccountSuspend, rpc.AccountSuspend{User: u.Username, LoginsOnly: true}, nil); err != nil {
		return err
	}
	if err := s.xferMailHome(ctx, u); err != nil {
		return err
	}
	return s.forgetMoved(ctx, u.ID)
}

// xferHas finds what the account that is written over has already.
func (s *Server) xferHas(ctx context.Context, rep *XferReport, table, column, name string, uid int64) (int64, string) {
	if !rep.merge {
		return 0, ""
	}
	var id int64
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT id FROM `+table+` WHERE `+column+`=? AND user_id=?`, name, uid).Scan(&id)
	return id, name
}

// xferRestrict leaves out of an archive what a restricted restore does not
// take: further domains with their mail. Commands and rights are skipped by
// the caller.
func xferRestrict(m *xfer.Model, rep *XferReport) {
	gone := map[string]bool{}
	m.Domains = slices.DeleteFunc(m.Domains, func(d xfer.Domain) bool {
		if d.Kind == "main" || d.Kind == "sub" && strings.HasSuffix(d.Name, "."+m.Account.MainDomain) {
			return false
		}
		gone[d.Name] = true
		rep.Warnings = append(rep.Warnings, "Restricted Restore: the domain “"+d.Name+"” was not taken over.")
		return true
	})
	of := func(addr string) bool { _, d, _ := strings.Cut(addr, "@"); return gone[d] }
	m.Mailboxes = slices.DeleteFunc(m.Mailboxes, func(x xfer.Mailbox) bool { return of(x.Address) })
	m.Forwarders = slices.DeleteFunc(m.Forwarders, func(x xfer.Forwarder) bool { return of(x.From) })
	m.Autoresponders = slices.DeleteFunc(m.Autoresponders, func(x xfer.Autoresponder) bool { return of(x.Address) })
	m.Filters = slices.DeleteFunc(m.Filters, func(x xfer.MailFilter) bool { return of(x.Mailbox) })
	m.Lists = slices.DeleteFunc(m.Lists, func(x xfer.MailList) bool { return of(x.Address) })
	m.FTP = slices.DeleteFunc(m.FTP, func(x xfer.FTPAccount) bool { return of(x.Login) })
	m.Certs = slices.DeleteFunc(m.Certs, func(x xfer.Cert) bool { return gone[x.Domain] })
	if len(m.Cron) > 0 {
		rep.Warnings = append(rep.Warnings, "Restricted Restore: "+strconv.Itoa(len(m.Cron))+" cron jobs were not taken over.")
	}
}

// ---- resellers --------------------------------------------------------------------------

// xferReseller gives an account the rights it had as a reseller, and puts an
// account of a reseller that is here already under it.
func (s *Server) xferReseller(ctx context.Context, actor int64, u *store.User, a *xfer.RemoteAccount, rep *XferReport) {
	admin, err := s.userByID(ctx, actor)
	if err != nil {
		return
	}
	if a.Reseller && u.Role == "user" {
		privs, lost := []string{}, []string{}
		for _, p := range a.ACLs {
			if _, ok := privKnown[p]; ok && p != privAll {
				privs = append(privs, p)
			} else {
				lost = append(lost, p)
			}
		}
		if len(privs) == 0 {
			privs = standardPrivs()
		}
		_, err := s.makeReseller(nil, asUserAt(ctx, &admin, u.ID, MakeResellerReq{OwnSelf: a.Owner == a.Username}))
		if err == nil {
			b, _ := json.Marshal(privs)
			_, err = s.Store.DB.ExecContext(ctx, `UPDATE reseller_limits SET privs=?, updated_at=? WHERE user_id=?`, string(b), s.Now().Unix(), u.ID)
		}
		switch {
		case err != nil:
			rep.add("reseller", u.Username, "failed", errCode(err))
			return
		case slices.Contains(lost, privAll):
			rep.add("reseller", u.Username, "action_required", "had all rights of an administrator there; it has the usual rights of a reseller here. More can be given in the Reseller Center")
		default:
			rep.add("reseller", u.Username, "ok", strconv.Itoa(len(privs))+" privileges")
		}
		u.Role = "reseller"
		if err := s.xferGiveOwned(ctx, u, rep); err != nil {
			rep.add("reseller", u.Username, "failed", "the accounts here were not given back: "+errCode(err))
		}
	}
	if a.Owner == "" || a.Owner == "root" || a.Owner == a.Username {
		return
	}
	o, err := s.userByName(ctx, a.Owner)
	if err != nil || o.Role != "reseller" {
		rep.add("reseller", a.Owner, "skipped", "the reseller who has this account there is not a reseller here; it belongs to root")
		return
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET owner_id=?, version=version+1 WHERE id=?`, o.ID, u.ID); err != nil {
		rep.add("reseller", o.Username, "failed", errCode(err))
		return
	}
	rep.add("reseller", o.Username, "ok", "owns this account, as on the other server")
}

// xferOwned is what a reseller who is deleted and made again had here.
type xferOwned struct{ accounts, packages []rowID }

type rowID struct {
	ID int64 `db:"id"`
}

// xferKeepOwned puts the accounts and packages of a reseller under root.
func (s *Server) xferKeepOwned(ctx context.Context, actor, old *store.User, rep *XferReport) error {
	to := actor.ID
	if root, err := s.userByName(ctx, rootUser); err == nil {
		to = root.ID
	}
	var err error
	if rep.owned.accounts, err = store.Select[rowID](ctx, s.Store.DB, `SELECT id FROM users WHERE owner_id=?1 AND id<>?1`, old.ID); err != nil {
		return err
	}
	if rep.owned.packages, err = store.Select[rowID](ctx, s.Store.DB, `SELECT id FROM packages WHERE owner_id=?`, old.ID); err != nil {
		return err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET owner_id=?2, version=version+1 WHERE owner_id=?1 AND id<>?1`, old.ID, to); err != nil {
		return err
	}
	_, err = s.Store.DB.ExecContext(ctx, `UPDATE packages SET owner_id=NULL WHERE owner_id=?`, old.ID)
	return err
}

func (s *Server) xferGiveOwned(ctx context.Context, u *store.User, rep *XferReport) error {
	for _, id := range rep.owned.accounts {
		if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET owner_id=?, version=version+1 WHERE id=?`, u.ID, id.ID); err != nil {
			return err
		}
	}
	for _, id := range rep.owned.packages {
		if _, err := s.Store.DB.ExecContext(ctx, `UPDATE packages SET owner_id=? WHERE id=?`, u.ID, id.ID); err != nil {
			return err
		}
	}
	rep.owned = xferOwned{}
	return nil
}

// ---- Live Transfer ----------------------------------------------------------------------

var liveNames = map[string][2]string{ // done, not done
	"dns":    {"The DNS zones there point to this server.", "The DNS zones there could not be changed. Point the domains to this server yourself."},
	"mail":   {"Mail that still arrives there is sent on to this server.", "Mail that still arrives there stays there."},
	"proxy":  {"Visitors who still come there get the site of this server.", "Visitors who still come there get the old site."},
	"logins": {"The logins of the account there are off.", "The logins of the account there are still on."},
}

// xferLive lets the other server send everything here, and fetches the mail
// that arrived there in the meantime.
func (s *Server) xferLive(ctx context.Context, x *xferSession, i *xferItem, in *XferItemReq, a *xfer.RemoteAccount, at xferReach, lg xferLogin, rep *XferReport) {
	log := rep.log
	log.part("live")
	for _, st := range rep.Steps { // a site that does not work here must not get the visitors
		if st.Status == "failed" && slices.Contains([]string{"home", "database", "database_user", "domain", "dns"}, st.Part) {
			rep.add("live", "", "action_required", "not done, because parts of the account failed. The account on the other server is unchanged")
			return
		}
	}
	u, err := s.userByID(ctx, rep.AccountID)
	if err != nil {
		rep.add("live", "", "action_required", errCode(err))
		return
	}
	reach := rpc.XferRemote{Remote: at.Remote, Secret: lg.Secret, RootSecret: lg.Root, AllowPrivate: at.AllowPrivate}
	req := rpc.XferLive{XferRemote: reach, Live: xfer.Live{User: a.Username, Domain: a.Domain, From: a.IP, To: s.accountIP(ctx, u.ID), DNS: !in.Options.SkipDNS, Suspended: a.Suspended}}
	for _, n := range s.nameserversFor(ctx, &u) {
		req.Live.NS = append(req.Live.NS, strings.TrimSuffix(n, "."))
	}
	log.line("", 1, "The other server sends the account to “"+req.Live.To+"” ...")
	var out rpc.XferLiveResult
	if err := s.Agent.Call(ctx, rpc.MXferLive, req, &out); err != nil {
		rep.add("live", "", "action_required", "the other server refused it: "+trunc(err.Error(), 400))
		return
	}
	off, proxy := false, false
	for _, st := range out.Steps {
		if st.Log != "" {
			log.line("remote", 1, st.Log)
		}
		n, ok := liveNames[st.Name]
		if !ok {
			continue
		}
		if st.OK {
			rep.add("live", "", "ok", n[0])
			off, proxy = off || st.Name == "logins", proxy || st.Name == "proxy"
		} else {
			rep.add("live", "", "action_required", n[1])
		}
	}
	if !in.Options.SkipMail && !in.Options.SkipHome && in.PackedAt > 0 {
		s.xferLateMail(ctx, x, i, in, &u, reach, rep)
	}
	if off {
		more := ""
		if proxy {
			more = " and whmapi1 unset_all_service_proxy_backends username=" + a.Username
		}
		log.line("", 1, "To use the account there again: /scripts/xfertool --allowlogins "+a.Username+more)
	}
}

func (s *Server) xferLateMail(ctx context.Context, x *xferSession, i *xferItem, in *XferItemReq, u *store.User, at rpc.XferRemote, rep *XferReport) {
	rep.log.line("", 1, "Looking for mail that arrived there during the transfer ...")
	arch := "copy-" + x.ID + "-" + strconv.FormatInt(i.ID, 10) + "-mail.tar.gz"
	s.xferDrop(ctx, arch)
	defer s.xferDrop(ctx, arch)
	fctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	var got rpc.XferFetchResult
	err := s.Agent.Call(fctx, rpc.MXferFetch, rpc.XferFetch{Remote: at.Remote, Secret: at.Secret, RootSecret: at.RootSecret, AllowPrivate: at.AllowPrivate, Archive: arch,
		MaxBytes: xferMaxFetchBytes, Pack: i.Name, PackOptions: xfer.PackOptions{MailSince: in.PackedAt}}, &got)
	if err == nil && got.Bytes == 0 {
		rep.add("live", "", "ok", "no new mail")
		return
	}
	var res rpc.XferRestoreResult
	if err == nil {
		err = s.Agent.Call(fctx, rpc.MXferRestoreHome, rpc.XferRestoreHome{User: u.Username, Archive: arch, Prefix: "cpmove-" + i.Name + "/homedir"}, &res)
	}
	if err != nil {
		rep.add("live", "", "action_required", "mail that arrived there during the transfer was not fetched: "+errCode(err))
		return
	}
	rep.add("live", "", "ok", strconv.Itoa(int(res.Files))+" new messages were fetched")
}

func (s *Server) xferHasFilter(ctx context.Context, uid, box int64, name string) bool {
	return s.count(`SELECT COUNT(*) FROM mail_filter_sets WHERE user_id=? AND COALESCE(mailbox_id,0)=? AND name=?`, uid, box, name) > 0
}

// xferDKIM lets the mail of the domains be signed with the key they had, under
// the name it is published with, so that DNS elsewhere stays right.
func (s *Server) xferDKIM(ctx context.Context, u *store.User, m *xfer.Model, sec xfer.Secrets, rep *XferReport) {
	own := map[string]bool{} // a server with this panel publishes its own name
	for _, z := range m.Zones {
		own[z.Domain] = strings.Contains(z.Text, "xpanel._domainkey")
	}
	for _, d := range m.Domains {
		key := sec.DKIM[d.Name]
		if key == "" || s.count(`SELECT COUNT(*) FROM domains WHERE name=? AND user_id=?`, d.Name, u.ID) == 0 {
			continue
		}
		sel := "default"
		if own[d.Name] {
			sel = "xpanel"
		}
		r := asUser(ctx, u, nil)
		var k rpc.DKIMKey
		if err := s.agentCall(r, rpc.MMailDKIMImport, rpc.DKIMImport{User: u.Username, Domain: d.Name, Selector: sel, Key: key}, &k); err != nil {
			rep.add("dkim", d.Name, "skipped", "the key was not taken over ("+errCode(err)+"); the domain has a new one")
			continue
		}
		name := sel + "._domainkey." + d.Name
		if sets, _, err := s.zoneSets(r, d.Name); err == nil { // the zone may be elsewhere
			set := dnsx.RRSet{Name: name, Type: "TXT", TTL: 3600, Records: []string{k.Record}}
			if old := dnsx.Find(sets, name, "TXT"); old != nil {
				set.TTL = old.TTL
			}
			if err := s.applySet(r, d.Name, name, "TXT", &set); err != nil {
				rep.add("dkim", d.Name, "action_required", "publish the record "+name+": "+k.Record)
				continue
			}
		}
		rep.add("dkim", d.Name, "ok", "key kept, selector "+sel)
	}
}
