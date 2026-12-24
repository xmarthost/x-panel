package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/store"
)

// BoxTrapper holds mail of unknown senders in a folder until the owner lets
// it through or the sender confirms the message.

type BoxQueueReq struct {
	UIDs   []int64 `json:"uids"`
	Delete bool    `json:"delete"`
	List   string  `json:"list"` // also put the senders on: whitelist | blacklist | ignorelist
}

type BoxConfirmReq struct {
	Token string `json:"token"`
	Email string `json:"email"`
}

func (s *Server) mountBoxTrapper(r chi.Router) {
	s.op(r, "GET", "/user/email/boxtrapper", "email", "BoxTrapper (sender whitelist quarantine) of the own mailboxes", nil, s.h(s.boxTrapperList))
	s.op(r, "PUT", "/user/email/boxtrapper/{id}", "email", "Configure BoxTrapper of one own mailbox (id = mailbox id); fields left out keep their value", BoxTrapperReq{}, s.h(s.boxTrapperPut))
	s.op(r, "GET", "/user/email/boxtrapper/{id}/queue", "email", "Messages BoxTrapper holds for one own mailbox", nil, s.h(s.boxQueue))
	s.op(r, "POST", "/user/email/boxtrapper/{id}/queue", "email", "Deliver or delete held messages", BoxQueueReq{}, s.h(s.boxQueueAct))
}

const boxCols = `enabled, whitelist, blacklist, folder, ignorelist, forwards, keep_days, confirm, subject, body, black_body, token`

func (s *Server) boxTrapperOf(ctx context.Context, boxID int64) *mailx.BoxTrapper {
	var wl, bl, il, fw, token string
	bt := &mailx.BoxTrapper{Whitelist: []string{}, Blacklist: []string{}, Ignore: []string{}, Forwards: []string{}}
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT `+boxCols+` FROM mail_boxtrapper WHERE mailbox_id=?`, boxID).
		Scan(&bt.Enabled, &wl, &bl, &bt.Folder, &il, &fw, &bt.KeepDays, &bt.Confirm, &bt.Subject, &bt.Body, &bt.BlackBody, &token); err != nil {
		return nil
	}
	for _, x := range []struct {
		s string
		l *[]string
	}{{wl, &bt.Whitelist}, {bl, &bt.Blacklist}, {il, &bt.Ignore}, {fw, &bt.Forwards}} {
		_ = json.Unmarshal([]byte(x.s), x.l)
	}
	if token != "" {
		bt.Link = s.senderLink(token)
	}
	return bt
}

func (s *Server) senderLink(token string) string { return s.webmailURLFor("/login/sender/" + token) }

func boxView(id int64, email string, bt mailx.BoxTrapper, st rpc.MailxStatus) map[string]any {
	return map[string]any{"mailbox_id": id, "email": email, "enabled": bt.Enabled, "whitelist": bt.Whitelist, "blacklist": bt.Blacklist,
		"ignorelist": bt.Ignore, "forwards": bt.Forwards, "keep_days": bt.KeepDays, "confirm": bt.Confirm, "subject": bt.Subject, "body": bt.Body,
		"black_body": bt.BlackBody, "folder": bt.Folder, "status": st.Status, "reason": st.Reason}
}

func (s *Server) boxTrapperList(w http.ResponseWriter, r *http.Request) (any, error) {
	boxes, err := s.ownBoxes(r.Context(), userOf(r).ID)
	if err != nil {
		return nil, err
	}
	st := s.sieveStatus(r.Context(), userOf(r).ID)
	out := []map[string]any{}
	for _, b := range boxes {
		bt := s.boxTrapperOf(r.Context(), b.ID)
		if bt == nil {
			bt = &mailx.BoxTrapper{}
		}
		n, err := bt.Normalize()
		if err != nil {
			n = *bt
		}
		out = append(out, boxView(b.ID, b.Email, n, st[b.ID]))
	}
	return map[string]any{"mailboxes": out}, nil
}

func (s *Server) boxTrapperPut(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.ownBox(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	old := s.boxTrapperOf(r.Context(), m.ID)
	if old == nil {
		old = &mailx.BoxTrapper{}
	}
	in := BoxTrapperReq{Enabled: old.Enabled, Whitelist: old.Whitelist, Blacklist: old.Blacklist, Folder: old.Folder, Ignore: old.Ignore,
		Forwards: old.Forwards, KeepDays: old.KeepDays, Confirm: old.Confirm, Subject: old.Subject, Body: old.Body, BlackBody: old.BlackBody}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	bt, st, err := s.saveBoxTrapper(r, m, mailx.BoxTrapper{Enabled: in.Enabled, Whitelist: in.Whitelist, Blacklist: in.Blacklist, Folder: in.Folder,
		Ignore: in.Ignore, Forwards: in.Forwards, KeepDays: in.KeepDays, Confirm: in.Confirm, Subject: in.Subject, Body: in.Body, BlackBody: in.BlackBody})
	if err != nil {
		s.audit(r, "email.boxtrapper", m.Email, nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "email.boxtrapper", m.Email, map[bool]string{true: "enabled", false: "disabled"}[bt.Enabled], true)
	return boxView(m.ID, m.Email, bt, st), nil
}

func (s *Server) saveBoxTrapper(r *http.Request, m store.Mailbox, bt mailx.BoxTrapper) (mailx.BoxTrapper, rpc.MailxStatus, error) {
	var none rpc.MailxStatus
	bt, err := bt.Normalize()
	if err != nil {
		return bt, none, mailxBad(err)
	}
	var token string
	_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT token FROM mail_boxtrapper WHERE mailbox_id=?`, m.ID).Scan(&token)
	if token == "" {
		token = auth.RandomToken(24)
	}
	bt.Link = s.senderLink(token)
	vac, en, err := s.boxVacation(r.Context(), m.ID)
	if err != nil {
		return bt, none, err
	}
	if !en {
		vac = nil
	}
	filters, err := s.boxFilters(r.Context(), m)
	if err != nil {
		return bt, none, err
	}
	st, err := s.applySieveBT(r, m, vac, filters, &bt)
	if err != nil {
		return bt, st, err
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `INSERT INTO mail_boxtrapper(mailbox_id,`+boxCols+`,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(mailbox_id) DO UPDATE SET enabled=excluded.enabled, whitelist=excluded.whitelist, blacklist=excluded.blacklist, folder=excluded.folder,
		ignorelist=excluded.ignorelist, forwards=excluded.forwards, keep_days=excluded.keep_days, confirm=excluded.confirm, subject=excluded.subject,
		body=excluded.body, black_body=excluded.black_body, token=excluded.token, updated_at=excluded.updated_at`,
		m.ID, boolInt(bt.Enabled), mustJSON(bt.Whitelist), mustJSON(bt.Blacklist), bt.Folder, mustJSON(bt.Ignore), mustJSON(bt.Forwards), bt.KeepDays,
		boolInt(bt.Confirm), bt.Subject, bt.Body, bt.BlackBody, token, s.Now().Unix())
	return bt, st, err
}

func boxFolder(bt *mailx.BoxTrapper) string {
	if bt == nil || bt.Folder == "" {
		return "BoxTrapper"
	}
	return strings.ReplaceAll(bt.Folder, "/", ".")
}

func (s *Server) held(r *http.Request, m store.Mailbox) (rpc.MailHeld, error) {
	var res rpc.MailHeld
	err := s.agentCall(r, rpc.MMailHeld, rpc.MailHeldReq{User: userOf(r).Username, Email: m.Email, Folder: boxFolder(s.boxTrapperOf(r.Context(), m.ID))}, &res)
	return res, err
}

func (s *Server) boxQueue(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.ownBox(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	return s.held(r, m)
}

func (s *Server) boxQueueAct(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BoxQueueReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := s.ownBox(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	bt := s.boxTrapperOf(r.Context(), m.ID)
	if in.List != "" {
		if bt == nil {
			bt = &mailx.BoxTrapper{}
		}
		l := map[string]*[]string{"whitelist": &bt.Whitelist, "blacklist": &bt.Blacklist, "ignorelist": &bt.Ignore}[in.List]
		if l == nil {
			return nil, badField("bad_params", "list")
		}
		q, err := s.held(r, m)
		if err != nil {
			return nil, err
		}
		for _, h := range q.Messages {
			if slices.Contains(in.UIDs, h.UID) && mailx.IsEmail(h.From) {
				*l = append(*l, h.From)
			}
		}
		if _, _, err := s.saveBoxTrapper(r, m, *bt); err != nil {
			return nil, err
		}
	}
	err = s.agentCall(r, rpc.MMailRelease, rpc.MailReleaseReq{User: userOf(r).Username, Email: m.Email, Folder: boxFolder(bt), UIDs: in.UIDs, Delete: in.Delete}, nil)
	s.audit(r, "email.boxqueue", m.Email, map[bool]string{true: "delete", false: "deliver"}[in.Delete], err == nil)
	if err != nil {
		return nil, err
	}
	return s.held(r, m)
}

// boxConfirm is the page an unknown sender opens from the confirmation
// message: the address goes on the whitelist and its held mail is delivered.
// It answers the same whether or not there was any mail.
func (s *Server) boxConfirm(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BoxConfirmReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !s.loginIP.Allow(s.clientIP(r)) {
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	from := strings.ToLower(strings.TrimSpace(in.Email))
	if !mailx.IsEmail(from) {
		return nil, badField("invalid_email", "email")
	}
	var box int64
	if len(in.Token) < 16 || s.Store.DB.QueryRowContext(r.Context(), `SELECT mailbox_id FROM mail_boxtrapper WHERE token=? AND enabled=1 AND confirm=1`, in.Token).Scan(&box) != nil {
		return nil, &apiError{Status: 400, Code: "sender_link_invalid"}
	}
	m, err := store.One[store.Mailbox](r.Context(), s.Store.DB, `SELECT * FROM mailboxes WHERE id=?`, box)
	if err != nil {
		return nil, err
	}
	u, err := s.userByID(r.Context(), m.UserID)
	if err != nil || u.Status != "active" {
		return nil, &apiError{Status: 400, Code: "sender_link_invalid"}
	}
	ar := asUser(r.Context(), &u, nil)
	q, err := s.held(ar, m)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, h := range q.Messages {
		if h.From == from {
			ids = append(ids, h.UID)
		}
	}
	bt := s.boxTrapperOf(r.Context(), m.ID)
	if len(ids) == 0 || slices.Contains(bt.Blacklist, from) || slices.Contains(bt.Ignore, from) {
		return nil, nil // only a sender whose mail is waiting is let through
	}
	bt.Whitelist = append(bt.Whitelist, from)
	if _, _, err := s.saveBoxTrapper(ar, m, *bt); err != nil {
		return nil, err
	}
	return nil, s.agentCall(ar, rpc.MMailRelease, rpc.MailReleaseReq{User: u.Username, Email: m.Email, Folder: boxFolder(bt), UIDs: ids}, nil)
}

// boxSweepLoop deletes held mail nobody released in time.
func (s *Server) boxSweepLoop(ctx context.Context) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.boxSweep(ctx)
		}
	}
}

func (s *Server) boxSweep(ctx context.Context) {
	type row struct {
		user, email, folder string
		days                int
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT u.username, m.email, b.folder, b.keep_days FROM mail_boxtrapper b JOIN mailboxes m ON m.id=b.mailbox_id JOIN users u ON u.id=m.user_id`)
	if err != nil {
		s.Log.Warn("boxtrapper sweep", "err", err)
		return
	}
	var l []row
	for rows.Next() {
		var x row
		if rows.Scan(&x.user, &x.email, &x.folder, &x.days) == nil {
			l = append(l, x)
		}
	}
	rows.Close()
	for _, x := range l {
		err := s.Agent.Call(ctx, rpc.MMailClean, rpc.MailCleanReq{User: x.user, Email: x.email, Folder: strings.ReplaceAll(x.folder, "/", "."), What: "older", Value: x.days}, nil)
		if err != nil && agentCode(err) != "not_found" { // not_found: nothing was held yet
			s.Log.Warn("boxtrapper sweep", "mailbox", x.email, "err", err)
		}
	}
}
