// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/store"
)

// v0.4 mailx: user mail tools (autoresponders, email filters, spam filters,
// track delivery). Every endpoint works only on the caller's own mailboxes
// and mail domains; the agent re-checks ownership (mustOwn) on its side.

var mailxMu sync.Mutex // serialises Sieve/spam syncs (DB state -> agent)

type AutoresponderReq struct {
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	Start         string `json:"start"`
	End           string `json:"end"`
	IntervalHours *int   `json:"interval_hours"`          // 0 = answer every message
	IntervalDays  int    `json:"interval_days,omitempty"` // older form
	HTML          bool   `json:"html,omitempty"`
	From          string `json:"from"` // an own address or a name
	Enabled       *bool  `json:"enabled"`
}

type SpamReq struct {
	Enabled       bool     `json:"enabled"`
	RequiredScore float64  `json:"required_score"`
	Allow         []string `json:"allow"`
	Deny          []string `json:"deny"`
	NoBox         bool     `json:"no_box,omitempty"`       // keep spam in the inbox
	DeleteScore   int      `json:"delete_score,omitempty"` // delete from this score on, 0 = never
}

func (s *Server) mountMailx(r chi.Router) {
	s.op(r, "GET", "/user/email/spam", "email", "Spam filter settings of the own account (Rspamd)", nil, s.h(s.getSpam))
	s.op(r, "PUT", "/user/email/spam", "email", "Change the spam filter settings of the own account", SpamReq{}, s.h(s.putSpam))
	s.mountMailTools(r)
	s.mountMailFolders(r)
}

// mountMailTools are the tools that also work for a single mailbox (webmail.go).
func (s *Server) mountMailTools(r chi.Router) {
	s.op(r, "GET", "/user/email/autoresponders", "email", "List autoresponders (Sieve vacation) of the own mailboxes", nil, s.h(s.listAutoresponders))
	s.op(r, "PUT", "/user/email/autoresponders/{id}", "email", "Set the autoresponder of one own mailbox (id = mailbox id)", AutoresponderReq{}, s.h(s.putAutoresponder))
	s.op(r, "DELETE", "/user/email/autoresponders/{id}", "email", "Remove the autoresponder of one own mailbox", nil, s.h(s.deleteAutoresponder))
	s.op(r, "GET", "/user/email/filters", "email", "List email filters of the own mailboxes", nil, s.h(s.listMailFilters))
	s.op(r, "POST", "/user/email/filters", "email", "Add an email filter; mailbox_id 0 = for all mailboxes of the account", FilterReq{}, s.h(s.saveMailFilter))
	s.op(r, "PUT", "/user/email/filters/{id}", "email", "Change an email filter", FilterReq{}, s.h(s.saveMailFilter))
	s.op(r, "POST", "/user/email/filters/order", "email", "Set the order in which the filters of a mailbox run", FilterOrderReq{}, s.h(s.orderMailFilters))
	s.op(r, "POST", "/user/email/filters/test", "email", "Show what the filters would do with a message", FilterTestReq{}, s.h(s.testMailFilters))
	s.op(r, "DELETE", "/user/email/filters/{id}", "email", "Delete an email filter", nil, s.h(s.deleteMailFilter))
	s.op(r, "GET", "/user/email/track", "email", "Track delivery: Postfix log entries of the own mail domains (?q=&limit=)", nil, s.h(s.trackDelivery))
}

func mailxBad(err error) error {
	var me *mailx.Error
	if errors.As(err, &me) {
		return badField(me.Code, me.Field)
	}
	return err
}

type mxBox struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

func (s *Server) ownBoxes(ctx context.Context, uid int64) ([]mxBox, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT id, email FROM mailboxes WHERE user_id=? AND (?='' OR email=?) ORDER BY email`, uid, webBox(ctx), webBox(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []mxBox{}
	for rows.Next() {
		var b mxBox
		if err := rows.Scan(&b.ID, &b.Email); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Server) ownBox(r *http.Request, id int64) (store.Mailbox, error) {
	m, err := store.One[store.Mailbox](r.Context(), s.Store.DB, `SELECT * FROM mailboxes WHERE id=? AND user_id=? AND (?='' OR email=?)`, id, userOf(r).ID, webBox(r.Context()), webBox(r.Context()))
	if err != nil {
		return m, notFound()
	}
	return m, nil
}

func (s *Server) boxVacation(ctx context.Context, boxID int64) (*mailx.Vacation, bool, error) {
	var v mailx.Vacation
	var en int
	err := s.Store.DB.QueryRowContext(ctx, `SELECT subject, body, html, start_date, end_date, interval_hours, from_addr, enabled FROM mail_autoresponders WHERE mailbox_id=?`, boxID).
		Scan(&v.Subject, &v.Body, &v.HTML, &v.Start, &v.End, &v.Hours, &v.From, &en)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	return &v, en == 1, err
}

// applySieve pushes the desired script state of a mailbox to the agent and
// records the result. It is called before the DB change is committed.
func (s *Server) applySieve(r *http.Request, m store.Mailbox, vac *mailx.Vacation, filters []mailx.Filter) (rpc.MailxStatus, error) {
	return s.applySieveBT(r, m, vac, filters, s.boxTrapperOf(r.Context(), m.ID)) // v1.1: BoxTrapper rides along
}

// applySieveBT is applySieve with an explicit BoxTrapper state (nil = none).
func (s *Server) applySieveBT(r *http.Request, m store.Mailbox, vac *mailx.Vacation, filters []mailx.Filter, bt *mailx.BoxTrapper) (rpc.MailxStatus, error) {
	if _, err := (mailx.Script{Mailbox: m.Email, User: userOf(r).Username, Vacation: vac, Filters: filters, BoxTrapper: bt, Plus: m.PlusFolders}).Generate(); err != nil {
		return rpc.MailxStatus{}, mailxBad(err)
	}
	var st rpc.MailxStatus
	if err := s.agentCall(r, rpc.MMailSieveApply, rpc.MailSieveReq{User: userOf(r).Username, Email: m.Email, Vacation: vac, Filters: filters, BoxTrapper: bt, PlusFolders: m.PlusFolders}, &st); err != nil {
		return st, err
	}
	_, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO mail_sieve_status(mailbox_id,status,reason,updated_at) VALUES(?,?,?,?)
		ON CONFLICT(mailbox_id) DO UPDATE SET status=excluded.status, reason=excluded.reason, updated_at=excluded.updated_at`, m.ID, st.Status, st.Reason, s.Now().Unix())
	return st, err
}

func (s *Server) sieveStatus(ctx context.Context, uid int64) map[int64]rpc.MailxStatus {
	out := map[int64]rpc.MailxStatus{}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT st.mailbox_id, st.status, st.reason FROM mail_sieve_status st JOIN mailboxes m ON m.id=st.mailbox_id WHERE m.user_id=?`, uid)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var st rpc.MailxStatus
		if rows.Scan(&id, &st.Status, &st.Reason) == nil {
			out[id] = st
		}
	}
	return out
}

// ---- autoresponders --------------------------------------------------------------

type autoresponderRow struct {
	MailboxID     int64  `json:"mailbox_id"`
	Email         string `json:"email"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	Start         string `json:"start"`
	End           string `json:"end"`
	IntervalHours int    `json:"interval_hours"`
	HTML          bool   `json:"html"`
	From          string `json:"from"`
	Enabled       bool   `json:"enabled"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
}

func (s *Server) listAutoresponders(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	st := s.sieveStatus(r.Context(), u.ID) // before the next query: the DB has one connection
	rows, err := s.Store.DB.QueryContext(r.Context(), `SELECT a.mailbox_id, m.email, a.subject, a.body, a.start_date, a.end_date, a.interval_hours, a.html, a.from_addr, a.enabled
		FROM mail_autoresponders a JOIN mailboxes m ON m.id=a.mailbox_id WHERE m.user_id=? AND (?='' OR m.email=?) ORDER BY m.email`, u.ID, webBox(r.Context()), webBox(r.Context()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []autoresponderRow{}
	for rows.Next() {
		var a autoresponderRow
		var en int
		if err := rows.Scan(&a.MailboxID, &a.Email, &a.Subject, &a.Body, &a.Start, &a.End, &a.IntervalHours, &a.HTML, &a.From, &en); err != nil {
			return nil, err
		}
		a.Enabled = en == 1
		a.Status, a.Reason = st[a.MailboxID].Status, st[a.MailboxID].Reason
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	boxes, err := s.ownBoxes(r.Context(), u.ID)
	return map[string]any{"autoresponders": list, "mailboxes": boxes}, err
}

func (s *Server) putAutoresponder(w http.ResponseWriter, r *http.Request) (any, error) {
	var in AutoresponderReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := s.ownBox(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	enabled := in.Enabled == nil || *in.Enabled
	hours := in.IntervalDays * 24
	if in.IntervalHours != nil {
		hours = *in.IntervalHours
	} else if hours == 0 {
		return nil, badField("invalid_autoresponder_interval", "interval_hours")
	}
	v, err := mailx.Vacation{Subject: in.Subject, Body: in.Body, HTML: in.HTML, Start: in.Start, End: in.End, Hours: hours, From: in.From}.Normalize()
	if err != nil {
		return nil, mailxBad(err)
	}
	if strings.Contains(v.From, "@") && v.From != m.Email {
		// the reply sender must be one of the account's own addresses
		if webBox(r.Context()) != "" || s.count(`SELECT COUNT(*) FROM mailboxes WHERE email=? AND user_id=?`, v.From, userOf(r).ID) == 0 {
			return nil, badField("autoresponder_from_not_owned", "from")
		}
	}
	mailxMu.Lock()
	defer mailxMu.Unlock()
	filters, err := s.boxFilters(r.Context(), m)
	if err != nil {
		return nil, err
	}
	var vac *mailx.Vacation
	if enabled {
		vac = &v
	}
	st, err := s.applySieve(r, m, vac, filters)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO mail_autoresponders(mailbox_id,user_id,subject,body,start_date,end_date,interval_hours,html,from_addr,enabled,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(mailbox_id) DO UPDATE SET subject=excluded.subject, body=excluded.body, start_date=excluded.start_date,
		end_date=excluded.end_date, interval_hours=excluded.interval_hours, html=excluded.html, from_addr=excluded.from_addr, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		m.ID, userOf(r).ID, v.Subject, v.Body, v.Start, v.End, v.Hours, boolInt(v.HTML), v.From, boolInt(enabled), s.Now().Unix()); err != nil {
		return nil, err
	}
	s.audit(r, "email.autoresponder", m.Email, map[bool]string{true: "on", false: "off"}[enabled], true)
	return st, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Server) deleteAutoresponder(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.ownBox(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	mailxMu.Lock()
	defer mailxMu.Unlock()
	filters, err := s.boxFilters(r.Context(), m)
	if err != nil {
		return nil, err
	}
	st, err := s.applySieve(r, m, nil, filters)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM mail_autoresponders WHERE mailbox_id=?`, m.ID); err != nil {
		return nil, err
	}
	s.audit(r, "email.autoresponder", m.Email, "delete", true)
	return st, nil
}

// ---- spam ------------------------------------------------------------------------

func (s *Server) mailDomainNames(ctx context.Context, uid int64) []string {
	doms, _ := s.domainsOf(ctx, uid)
	names := []string{}
	for _, d := range doms {
		if d.Kind != "sub" {
			names = append(names, d.Name)
		}
	}
	return names
}

func mxSplitList(s string) []string {
	out := []string{}
	for _, x := range strings.Split(s, "\n") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// spamPolicy reads the saved spam settings of an account (sql.ErrNoRows: it
// never changed them, the server's defaults apply).
func (s *Server) spamPolicy(ctx context.Context, uid int64) (mailx.Spam, string, string, error) {
	p := mailx.Spam{Enabled: true, RequiredScore: 6, Allow: []string{}, Deny: []string{}, GreyOff: []string{}}
	en, box := 1, 1
	var allow, deny, status, reason, grey string
	err := s.Store.DB.QueryRowContext(ctx, `SELECT enabled, required_score, allow_list, deny_list, status, reason, box, delete_score, grey_off FROM mail_spam WHERE user_id=?`, uid).
		Scan(&en, &p.RequiredScore, &allow, &deny, &status, &reason, &box, &p.DeleteScore, &grey)
	if err == nil {
		p.Enabled, p.NoBox = en == 1, box == 0
		p.Allow, p.Deny, p.GreyOff = mxSplitList(allow), mxSplitList(deny), mxSplitList(grey)
	}
	return p, status, reason, err
}

// inForce is the policy with what the server demands.
func (s *Server) inForce(p mailx.Spam) mailx.Spam {
	p.Enabled = p.Enabled || s.tweakOn("mc_spam_forced")
	return p
}

// resyncSpam applies the saved spam settings to the domains the account has
// now (a domain was added or removed).
func (s *Server) resyncSpam(ctx context.Context, u *store.User) {
	s.mailSoon(ctx)
	mailxMu.Lock()
	defer mailxMu.Unlock()
	p, _, _, err := s.spamPolicy(ctx, u.ID)
	if err != nil {
		return // never changed: nothing is stored per domain
	}
	if err := s.Agent.Call(ctx, rpc.MMailSpamApply, rpc.MailSpamReq{User: u.Username, Domains: s.mailDomainNames(ctx, u.ID), Policy: s.inForce(p)}, nil); err != nil {
		s.Log.Warn("spam settings after a domain change", "user", u.Username, "err", err)
	}
}

func (s *Server) getSpam(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	p, status, reason, err := s.spamPolicy(r.Context(), u.ID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	return map[string]any{"policy": p, "status": status, "reason": reason, "domains": s.mailDomainNames(r.Context(), u.ID), "configured": err == nil}, nil
}

func (s *Server) putSpam(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SpamReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	p, err := mailx.Spam{Enabled: in.Enabled, RequiredScore: in.RequiredScore, Allow: in.Allow, Deny: in.Deny, NoBox: in.NoBox, DeleteScore: in.DeleteScore}.Normalize()
	if err != nil {
		return nil, mailxBad(err)
	}
	old, _, _, err := s.spamPolicy(r.Context(), u.ID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	p.GreyOff = old.GreyOff
	st, err := s.saveSpam(r, u, p)
	if err != nil {
		return nil, err
	}
	s.audit(r, "email.spam", u.Username, strconv.FormatBool(p.Enabled), true)
	return map[string]any{"policy": p, "status": st.Status, "reason": st.Reason}, nil
}

// saveSpam applies the settings on the server and keeps them.
func (s *Server) saveSpam(r *http.Request, u *store.User, p mailx.Spam) (rpc.MailxStatus, error) {
	mailxMu.Lock()
	defer mailxMu.Unlock()
	var st rpc.MailxStatus
	if err := s.agentCall(r, rpc.MMailSpamApply, rpc.MailSpamReq{User: u.Username, Domains: s.mailDomainNames(r.Context(), u.ID), Policy: s.inForce(p)}, &st); err != nil {
		return st, err
	}
	_, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO mail_spam(user_id,enabled,required_score,allow_list,deny_list,status,reason,updated_at,box,delete_score,grey_off) VALUES(?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET enabled=excluded.enabled, required_score=excluded.required_score, allow_list=excluded.allow_list,
		deny_list=excluded.deny_list, status=excluded.status, reason=excluded.reason, updated_at=excluded.updated_at, box=excluded.box, delete_score=excluded.delete_score, grey_off=excluded.grey_off`,
		u.ID, boolInt(p.Enabled), p.RequiredScore, strings.Join(p.Allow, "\n"), strings.Join(p.Deny, "\n"), st.Status, st.Reason, s.Now().Unix(), boolInt(!p.NoBox), p.DeleteScore, strings.Join(p.GreyOff, "\n"))
	return st, err
}

// ---- track delivery --------------------------------------------------------------

func (s *Server) trackDelivery(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 100 || strings.ContainsAny(q, "\x00\r\n") {
		return nil, badField("bad_params", "q")
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	doms := s.mailDomainNames(r.Context(), u.ID)
	if len(doms) == 0 {
		return rpc.MailLogResult{Status: "ok", Entries: []mailx.Delivery{}}, nil
	}
	var res rpc.MailLogResult
	if err := s.agentCall(r, rpc.MMailLogSearch, rpc.MailLogReq{User: u.Username, Domains: doms, Query: q, Limit: limit}, &res); err != nil {
		return nil, err
	}
	// defence in depth: drop anything that is not to/from an own domain
	own := map[string]bool{}
	for _, d := range doms {
		own[d] = true
	}
	kept := []mailx.Delivery{}
	box := webBox(r.Context())
	for _, d := range res.Entries {
		if box != "" && !strings.EqualFold(d.To, box) && !strings.EqualFold(d.From, box) {
			continue
		}
		if own[mxDomain(d.To)] || own[mxDomain(d.From)] {
			kept = append(kept, d)
		}
	}
	res.Entries = kept
	return res, nil
}

func mxDomain(a string) string {
	if i := strings.LastIndexByte(a, '@'); i >= 0 {
		return strings.ToLower(a[i+1:])
	}
	return ""
}
