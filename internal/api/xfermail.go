// SPDX-License-Identifier: Apache-2.0

package api

// Account transfers, third part: autoresponders, mail filters, mailing lists
// and PostgreSQL.

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/xfer"
)

// asUserAt is asUser for an address with an {id}.
func asUserAt(ctx context.Context, u *store.User, id int64, body any) *http.Request {
	r := asUser(ctx, u, body)
	c := chi.NewRouteContext()
	c.URLParams.Add("id", strconv.FormatInt(id, 10))
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, c))
}

func (s *Server) xferMailMore(ctx context.Context, u *store.User, m *xfer.Model, rep *XferReport) {
	box := func(addr string) (id int64) {
		_ = s.Store.DB.QueryRowContext(ctx, `SELECT id FROM mailboxes WHERE email=? AND user_id=?`, addr, u.ID).Scan(&id)
		return id
	}
	for _, a := range m.Autoresponders {
		id := box(a.Address)
		if id == 0 { // allowed there without a mailbox; here an answer needs one
			local, dom, _ := strings.Cut(a.Address, "@")
			_, err := s.createMailbox(nil, asUser(ctx, u, MailboxReq{Local: local, Domain: dom, Password: xferPassword(), QuotaMB: LimitOf(xferQuota(s.packageOf(ctx, u), 0))}))
			if id = box(a.Address); err != nil || id == 0 {
				rep.add("autoresponder", a.Address, "failed", "needs a mailbox: "+errCode(err))
				continue
			}
			rep.add("mailbox", a.Address, "action_required", "made for the automatic answer; it had no mailbox there and keeps the mail now")
		}
		on := !a.Disabled
		_, err := s.putAutoresponder(nil, asUserAt(ctx, u, id, AutoresponderReq{Subject: a.Subject, Body: a.Body, HTML: a.HTML, Start: a.Start, End: a.End, IntervalHours: &a.Hours, From: a.From, Enabled: &on}))
		s.xferStep(rep, "autoresponder", a.Address, err)
	}
	for _, f := range m.Filters {
		id, item := int64(0), f.Name
		if f.Mailbox != "" {
			item += " (" + f.Mailbox + ")"
			if id = box(f.Mailbox); id == 0 {
				rep.add("filter", item, "failed", "there is no such mailbox")
				continue
			}
		}
		if rep.merge && s.xferHasFilter(ctx, u.ID, id, f.Name) {
			rep.add("filter", item, "skipped", "a filter with this name is here already")
			continue
		}
		_, err := s.saveMailFilter(nil, asUser(ctx, u, FilterReq{MailboxID: id, Name: f.Name, Rules: f.Rules, Actions: f.Actions}))
		if err == nil && f.Note != "" {
			rep.add("filter", item, "action_required", f.Note)
			continue
		}
		s.xferStep(rep, "filter", item, err)
	}
	for _, l := range m.Lists {
		name, dom, _ := strings.Cut(l.Address, "@")
		owner := l.Owner
		if owner == "" {
			owner = u.Email
		}
		if id, _ := s.xferHas(ctx, rep, "mailing_lists", "address", l.Address, u.ID); id != 0 {
			rep.add("mailing_list", l.Address, "skipped", "the list is here already")
			continue
		}
		out, err := s.createMailingList(nil, asUser(ctx, u, MailingListReq{Name: name, Domain: dom, Owner: owner, Private: l.Private}))
		if err != nil {
			rep.add("mailing_list", l.Address, "failed", errCode(err))
			continue
		}
		bad := 0
		for _, a := range l.Members {
			if _, err := s.addSubscriber(nil, asUserAt(ctx, u, out.(mailingList).ID, ListSubReq{Address: a})); err != nil {
				bad++
			}
		}
		if bad > 0 {
			rep.add("mailing_list", l.Address, "action_required", fmt.Sprintf("%d of %d members could not be added", bad, len(l.Members)))
			continue
		}
		rep.add("mailing_list", l.Address, "ok", fmt.Sprintf("%d members", len(l.Members)))
	}
}

func (s *Server) xferPG(ctx context.Context, u *store.User, m *xfer.Model, sec xfer.Secrets, archive string, rep *XferReport) {
	if len(m.PGDatabases) == 0 && len(m.PGUsers) == 0 {
		return
	}
	r := asUser(ctx, u, nil)
	if err := s.requirePG(r); err != nil {
		for _, d := range m.PGDatabases {
			rep.add("postgresql", d.Name, "failed", errCode(err))
		}
		return
	}
	type db struct {
		id   int64
		name string
	}
	got := map[string]db{}
	for _, d := range m.PGDatabases {
		id, name, err := s.newPG(r, xferShort(m, d.Name))
		if err != nil {
			rep.add("postgresql", d.Name, "failed", errCode(err))
			continue
		}
		got[d.Name] = db{id, name}
		var res rpc.XferRestoreResult
		dctx, dc := context.WithTimeout(ctx, 4*time.Hour+time.Minute)
		err = s.Agent.Call(dctx, rpc.MXferRestoreDB, rpc.XferRestoreDB{Owner: u.Username, Archive: archive, Member: m.Member(d.Dump), DB: name}, &res)
		dc()
		switch {
		case err != nil:
			rep.add("postgresql", name, "failed", errCode(err))
		case res.Note != "":
			rep.add("postgresql", name, "action_required", trunc(res.Note, 400))
		case name != d.Name:
			rep.add("postgresql", name, "action_required", "was "+d.Name+"; change it in the configuration of the site")
		default:
			rep.add("postgresql", name, "ok", fmt.Sprintf("%d bytes", res.Bytes))
		}
	}
	for _, x := range m.PGUsers {
		id, name, err := s.newPGUser(r, xferShort(m, x.Name), xferPassword(), "name")
		if err != nil {
			rep.add("postgresql_user", x.Name, "failed", errCode(err))
			continue
		}
		for _, n := range x.DBs {
			if d, ok := got[n]; ok && err == nil {
				err = s.newPGGrant(r, d.id, id, d.name, name)
			}
		}
		if err != nil {
			rep.add("postgresql_user", name, "failed", errCode(err))
			continue
		}
		if h := sec.PG[x.Name]; h != "" && s.Agent.Call(ctx, rpc.MXferPassword, rpc.XferPassword{User: u.Username, Kind: "pg", Name: name, Hash: h}, nil) == nil {
			rep.add("postgresql_user", name, "ok", "password kept")
			continue
		}
		rep.add("postgresql_user", name, "action_required", "created with a random password; set a new password")
	}
}

// xferExportMail adds the same things to an archive of this panel.
func (s *Server) xferExportMail(ctx context.Context, u *store.User, man *xfer.Manifest) error {
	type resp struct {
		Email   string `db:"email"`
		Subject string `db:"subject"`
		Body    string `db:"body"`
		Start   string `db:"start_date"`
		End     string `db:"end_date"`
		Hours   int    `db:"interval_hours"`
		HTML    bool   `db:"html"`
		From    string `db:"from_addr"`
		Enabled bool   `db:"enabled"`
	}
	rs, err := store.Select[resp](ctx, s.Store.DB, `SELECT m.email, a.subject, a.body, a.start_date, a.end_date, a.interval_hours, a.html, a.from_addr, a.enabled
		FROM mail_autoresponders a JOIN mailboxes m ON m.id=a.mailbox_id WHERE a.user_id=? ORDER BY m.email`, u.ID)
	if err != nil {
		return err
	}
	for _, x := range rs {
		man.Autoresponders = append(man.Autoresponders, xfer.Autoresponder{Address: x.Email, Disabled: !x.Enabled,
			Vacation: mailx.Vacation{Subject: x.Subject, Body: x.Body, HTML: x.HTML, Start: x.Start, End: x.End, Hours: x.Hours, From: x.From}})
	}
	fs, err := s.filterRows(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, f := range fs {
		man.Filters = append(man.Filters, xfer.MailFilter{Mailbox: f.Email, Filter: f.Filter})
	}
	type list struct {
		Name    string `db:"name"`
		Domain  string `db:"domain"`
		Owner   string `db:"owner"`
		Private bool   `db:"private"`
	}
	ls, err := store.Select[list](ctx, s.Store.DB, `SELECT l.name, d.name AS domain, l.owner, l.private FROM mailing_lists l JOIN domains d ON d.id=l.domain_id WHERE l.user_id=? ORDER BY l.address`, u.ID)
	if err != nil {
		return err
	}
	for _, l := range ls {
		var st rpc.ListStatus
		if err := s.Agent.Call(ctx, rpc.MListSubs, rpc.ListSubsReq{User: u.Username, Domain: l.Domain, Name: l.Name, Action: "list"}, &st); err != nil {
			return err
		}
		man.Lists = append(man.Lists, xfer.MailList{Address: l.Name + "@" + l.Domain, Owner: l.Owner, Private: l.Private, Members: st.Subscribers})
	}
	type pg struct {
		DB   string `db:"db"`
		User string `db:"usr"`
	}
	ds, err := store.Select[pg](ctx, s.Store.DB, `SELECT name AS db, '' AS usr FROM pg_databases WHERE user_id=? ORDER BY name`, u.ID)
	if err != nil {
		return err
	}
	for _, d := range ds {
		man.PGDatabases = append(man.PGDatabases, xfer.Database{Name: d.DB, Dump: "psql/" + d.DB + ".dump"})
	}
	us, err := store.Select[pg](ctx, s.Store.DB, `SELECT u.name AS usr, COALESCE(d.name,'') AS db FROM pg_users u LEFT JOIN pg_grants g ON g.pguser_id=u.id LEFT JOIN pg_databases d ON d.id=g.db_id WHERE u.user_id=? ORDER BY u.name, d.name`, u.ID)
	if err != nil {
		return err
	}
	for _, x := range us {
		i := slices.IndexFunc(man.PGUsers, func(p xfer.PGUser) bool { return p.Name == x.User })
		if i < 0 {
			i = len(man.PGUsers)
			man.PGUsers = append(man.PGUsers, xfer.PGUser{Name: x.User, DBs: []string{}})
		}
		if x.DB != "" {
			man.PGUsers[i].DBs = append(man.PGUsers[i].DBs, x.DB)
		}
	}
	return nil
}
