// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/store"
)

// FilterReq is one email filter. MailboxID 0 = every mailbox of the account.
// The single-rule form (field ... target) is still taken.
type FilterReq struct {
	MailboxID int64        `json:"mailbox_id"`
	Name      string       `json:"name"`
	Rules     []mailx.Cond `json:"rules,omitempty"`
	Actions   []mailx.Act  `json:"actions,omitempty"`

	Field  string `json:"field,omitempty"`
	Header string `json:"header,omitempty"`
	Op     string `json:"op,omitempty"`
	Value  string `json:"value,omitempty"`
	Action string `json:"action,omitempty"`
	Target string `json:"target,omitempty"`
}

func (in FilterReq) filter() (mailx.Filter, error) {
	f := mailx.Filter{Name: in.Name, Rules: in.Rules, Actions: in.Actions}
	if len(f.Rules) == 0 && in.Field != "" {
		c := mailx.Cond{Part: in.Field, Op: in.Op, Value: in.Value}
		if c.Part == "header" {
			c.Part += ":" + in.Header
		}
		a := mailx.Act{Do: in.Action, Target: in.Target}
		if a.Do == "move" {
			a.Do = "folder"
		}
		f.Rules, f.Actions = []mailx.Cond{c}, []mailx.Act{a, {Do: "stop"}}
	}
	return f.Normalize()
}

type FilterOrderReq struct {
	MailboxID int64   `json:"mailbox_id"`
	IDs       []int64 `json:"ids"`
}

type FilterTestReq struct {
	MailboxID int64  `json:"mailbox_id"`
	Message   string `json:"message"`
}

type filterRow struct {
	ID        int64  `json:"id"`
	MailboxID int64  `json:"mailbox_id"` // 0 = global
	Email     string `json:"email"`
	mailx.Filter
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func (s *Server) filterRows(ctx context.Context, uid int64) ([]filterRow, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT f.id, COALESCE(f.mailbox_id,0), COALESCE(m.email,''), f.name, f.rules, f.actions
		FROM mail_filter_sets f LEFT JOIN mailboxes m ON m.id=f.mailbox_id WHERE f.user_id=? ORDER BY f.mailbox_id IS NOT NULL, m.email, f.position, f.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []filterRow{}
	for rows.Next() {
		var f filterRow
		var ru, ac string
		if err := rows.Scan(&f.ID, &f.MailboxID, &f.Email, &f.Name, &ru, &ac); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(ru), &f.Rules); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(ac), &f.Actions); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// forBox picks what runs for one mailbox: the global filters, then its own.
func forBox(all []filterRow, box int64) []mailx.Filter {
	out := []mailx.Filter{}
	for _, f := range all {
		if f.MailboxID == 0 || f.MailboxID == box {
			out = append(out, f.Filter)
		}
	}
	return out
}

func (s *Server) boxFilters(ctx context.Context, m store.Mailbox) ([]mailx.Filter, error) {
	all, err := s.filterRows(ctx, m.UserID)
	return forBox(all, m.ID), err
}

// reapplySieve writes a mailbox's script with everything it holds now.
func (s *Server) reapplySieve(r *http.Request, m store.Mailbox, filters []mailx.Filter) (rpc.MailxStatus, error) {
	vac, enabled, err := s.boxVacation(r.Context(), m.ID)
	if err != nil {
		return rpc.MailxStatus{}, err
	}
	if !enabled {
		vac = nil
	}
	return s.applySieve(r, m, vac, filters)
}

// resyncSieve does so for all mailboxes of an account (after a rename: the
// scripts name the account where mail is piped to a program).
func (s *Server) resyncSieve(ctx context.Context, u *store.User) {
	mailxMu.Lock()
	defer mailxMu.Unlock()
	all, err := s.filterRows(ctx, u.ID)
	if err != nil || len(all) == 0 {
		return
	}
	boxes, _ := store.Select[store.Mailbox](ctx, s.Store.DB, `SELECT * FROM mailboxes WHERE user_id=?`, u.ID)
	for _, m := range boxes {
		if l := forBox(all, m.ID); len(l) > 0 {
			if _, err := s.reapplySieve(asUser(ctx, u, nil), m, l); err != nil {
				s.Log.Warn("filters not applied", "mailbox", m.Email, "err", err)
			}
		}
	}
}

// changeFilters puts the wanted filters of box (0 = global) into effect and
// then stores them with save. When a mailbox refuses, the ones already
// changed go back to what they had.
func (s *Server) changeFilters(r *http.Request, box int64, want func([]filterRow) []filterRow, save func(*sql.Tx) error) (rpc.MailxStatus, error) {
	ctx, uid := r.Context(), userOf(r).ID
	var st rpc.MailxStatus
	old, err := s.filterRows(ctx, uid)
	if err != nil {
		return st, err
	}
	now := want(slices.Clone(old))
	q, args := `SELECT * FROM mailboxes WHERE user_id=?`, []any{uid}
	if box != 0 {
		q, args = q+` AND id=?`, append(args, box)
	}
	boxes, err := store.Select[store.Mailbox](ctx, s.Store.DB, q+` ORDER BY email`, args...)
	if err != nil {
		return st, err
	}
	for i, m := range boxes {
		l := forBox(now, m.ID)
		if len(l) > mailx.MaxFilters {
			err = limitReached("mail_filters")
		} else {
			st, err = s.reapplySieve(r, m, l)
		}
		if err != nil {
			for _, m := range boxes[:i] {
				if _, err := s.reapplySieve(r, m, forBox(old, m.ID)); err != nil {
					s.Log.Warn("filters not put back", "mailbox", m.Email, "err", err)
				}
			}
			return st, err
		}
	}
	return st, s.Store.Tx(ctx, save)
}

// filterBox checks that box is an own mailbox or 0 (all of them).
func (s *Server) filterBox(r *http.Request, box int64) (name string, err error) {
	if box == 0 && webBox(r.Context()) == "" {
		return "*", nil
	}
	m, err := s.ownBox(r, box)
	return m.Email, err
}

func (s *Server) listMailFilters(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	st := s.sieveStatus(r.Context(), u.ID)
	list, err := s.filterRows(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	boxes, err := s.ownBoxes(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	if webBox(r.Context()) != "" {
		list = slices.DeleteFunc(list, func(f filterRow) bool {
			return !slices.ContainsFunc(boxes, func(b mxBox) bool { return b.ID == f.MailboxID })
		})
	}
	for i := range list {
		list[i].Status, list[i].Reason = st[list[i].MailboxID].Status, st[list[i].MailboxID].Reason
	}
	return map[string]any{"filters": list, "mailboxes": boxes, "max_per_mailbox": mailx.MaxFilters}, err
}

func (s *Server) saveMailFilter(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FilterReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, id := userOf(r), idParam(r, "id")
	f, err := in.filter()
	if err != nil {
		return nil, mailxBad(err)
	}
	mailxMu.Lock()
	defer mailxMu.Unlock()
	if id > 0 {
		if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(mailbox_id,0) FROM mail_filter_sets WHERE id=? AND user_id=?`, id, u.ID).Scan(&in.MailboxID); err != nil {
			return nil, notFound()
		}
	}
	name, err := s.filterBox(r, in.MailboxID)
	if err != nil {
		return nil, err
	}
	for _, x := range f.Actions {
		if err := boxOnly(r, x.Do); err != nil {
			return nil, err
		}
		if x.Do == "redirect" && (x.Target == name || in.MailboxID == 0 && s.count(`SELECT COUNT(*) FROM mailboxes WHERE email=? AND user_id=?`, x.Target, u.ID) > 0) {
			return nil, badField("forwarder_loop", "target")
		}
	}
	row := filterRow{ID: id, MailboxID: in.MailboxID, Filter: f}
	st, err := s.changeFilters(r, in.MailboxID, func(l []filterRow) []filterRow {
		if i := slices.IndexFunc(l, func(x filterRow) bool { return x.ID == id }); id > 0 && i >= 0 {
			l[i] = row
			return l
		}
		return append(l, row)
	}, func(tx *sql.Tx) error {
		if id > 0 {
			_, err := tx.ExecContext(r.Context(), `UPDATE mail_filter_sets SET name=?, rules=?, actions=? WHERE id=?`, f.Name, mustJSON(f.Rules), mustJSON(f.Actions), id)
			return err
		}
		res, err := tx.ExecContext(r.Context(), `INSERT INTO mail_filter_sets(user_id,mailbox_id,position,name,rules,actions,created_at)
			VALUES(?,?,(SELECT COALESCE(MAX(position),0)+1 FROM mail_filter_sets WHERE user_id=?),?,?,?,?)`, u.ID, nullID(in.MailboxID), u.ID, f.Name, mustJSON(f.Rules), mustJSON(f.Actions), s.Now().Unix())
		if err == nil {
			id, err = res.LastInsertId()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	s.audit(r, "email.filter", name, f.Name, true)
	return map[string]any{"id": id, "status": st.Status, "reason": st.Reason}, nil
}

func (s *Server) deleteMailFilter(w http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	var box int64
	var title string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(mailbox_id,0), name FROM mail_filter_sets WHERE id=? AND user_id=?`, id, userOf(r).ID).Scan(&box, &title); err != nil {
		return nil, notFound()
	}
	name, err := s.filterBox(r, box)
	if err != nil {
		return nil, err
	}
	mailxMu.Lock()
	defer mailxMu.Unlock()
	st, err := s.changeFilters(r, box, func(l []filterRow) []filterRow {
		return slices.DeleteFunc(l, func(x filterRow) bool { return x.ID == id })
	}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), `DELETE FROM mail_filter_sets WHERE id=?`, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.audit(r, "email.filter", name, "delete "+title, true)
	return st, nil
}

func (s *Server) orderMailFilters(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FilterOrderReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name, err := s.filterBox(r, in.MailboxID)
	if err != nil {
		return nil, err
	}
	mailxMu.Lock()
	defer mailxMu.Unlock()
	st, err := s.changeFilters(r, in.MailboxID, func(l []filterRow) []filterRow {
		pos := func(x filterRow) int {
			if x.MailboxID != in.MailboxID {
				return -1
			}
			return slices.Index(in.IDs, x.ID)
		}
		slices.SortStableFunc(l, func(a, b filterRow) int { return pos(a) - pos(b) })
		return l
	}, func(tx *sql.Tx) error {
		for i, id := range in.IDs {
			if _, err := tx.ExecContext(r.Context(), `UPDATE mail_filter_sets SET position=? WHERE id=? AND user_id=? AND COALESCE(mailbox_id,0)=?`, i+1, id, userOf(r).ID, in.MailboxID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit(r, "email.filter", name, "order", true)
	return st, nil
}

func (s *Server) testMailFilters(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FilterTestReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := maxLen("message", in.Message, 256<<10); err != nil {
		return nil, err
	}
	u := userOf(r)
	name, err := s.filterBox(r, in.MailboxID)
	if err != nil {
		return nil, err
	}
	all, err := s.filterRows(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	if in.MailboxID == 0 {
		doms := s.mailDomainNames(r.Context(), u.ID)
		if len(doms) == 0 {
			return nil, badField("invalid_domain", "mailbox_id")
		}
		name = "test@" + doms[0]
	} else { // only the mailbox's own ones, as the page lists them
		all = slices.DeleteFunc(all, func(x filterRow) bool { return x.MailboxID == 0 })
	}
	var res rpc.MailSieveTestResult
	err = s.agentCall(r, rpc.MMailSieveTest, rpc.MailSieveTest{User: u.Username, Email: name, Filters: forBox(all, in.MailboxID), Message: in.Message}, &res)
	return res, err
}
