package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/store"
)

// Mailbox Conversion: how the messages of a mailbox are stored (agent
// mailconvert.go). The state is the one of the mail server, nothing of it is
// kept in the database.

const jobMailConvert = "mail.convert"

type MailConvertReq struct {
	Users     []int64  `json:"users"`            // none = every account
	Emails    []string `json:"emails,omitempty"` // only these mailboxes of the accounts
	Format    string   `json:"format"`           // maildir | mdbox
	DeleteOld bool     `json:"delete_old"`
}

type mailConvertBox struct {
	Account string `json:"account"`
	Email   string `json:"email"`
	State   string `json:"state,omitempty"` // converted | same
	Error   string `json:"error,omitempty"`
}

type convertBox struct {
	Email    string `db:"email"`
	UserID   int64  `db:"user_id"`
	Username string `db:"username"`
}

func (s *Server) convertBoxes(ctx context.Context) ([]convertBox, error) {
	return store.Select[convertBox](ctx, s.Store.R, `SELECT m.email, m.user_id, u.username FROM mailboxes m JOIN users u ON u.id=m.user_id ORDER BY u.username, m.email`)
}

func (s *Server) mailConvertGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var f rpc.MailFormats
	if err := s.agentCall(r, rpc.MMailFormats, rpc.Empty{}, &f); err != nil {
		return nil, err
	}
	l, err := s.convertBoxes(r.Context())
	if err != nil {
		return nil, err
	}
	type acct struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Domain   string `json:"domain"`
		Maildir  int    `json:"maildir"`
		Mdbox    int    `json:"mdbox"`
	}
	us, err := store.Select[store.User](r.Context(), s.Store.R, userSelect+` WHERE u.system_user=1 ORDER BY u.username`)
	if err != nil {
		return nil, err
	}
	out, at := []*acct{}, map[int64]*acct{}
	for _, u := range us {
		a := &acct{ID: u.ID, Username: u.Username, Domain: u.PrimaryDomain}
		out, at[u.ID] = append(out, a), a
	}
	for _, b := range l {
		if a := at[b.UserID]; a == nil {
			continue
		} else if slices.Contains(f.Mdbox, b.Email) {
			a.Mdbox++
		} else {
			a.Maildir++
		}
	}
	return map[string]any{"accounts": out}, nil
}

func (s *Server) mailConvertStart(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in MailConvertReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Format != "maildir" && in.Format != "mdbox" {
		return nil, badField("invalid_value", "format")
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobMailConvert, ActorID: userOf(r).ID, Payload: in})
	if err != nil {
		return nil, err
	}
	s.audit(r, "mail.convert", in.Format, strings.Join(in.Emails, ","), true)
	return map[string]any{"job_id": id}, nil
}

func (s *Server) runMailConvert(ctx context.Context, j *jobs.Job) (any, error) {
	var in MailConvertReq
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return nil, err
	}
	l, err := s.convertBoxes(ctx)
	if err != nil {
		return nil, err
	}
	out := []mailConvertBox{}
	for _, b := range l {
		if len(in.Users) > 0 && !slices.Contains(in.Users, b.UserID) ||
			len(in.Emails) > 0 && !slices.ContainsFunc(in.Emails, func(e string) bool { return strings.EqualFold(e, b.Email) }) {
			continue
		}
		x := mailConvertBox{Account: b.Username, Email: b.Email}
		var res rpc.MailConvertResult
		if err := s.Agent.Call(ctx, rpc.MMailConvert, rpc.MailConvertReq{User: b.Username, Email: b.Email, Format: in.Format, DeleteOld: in.DeleteOld}, &res); err != nil {
			if ctx.Err() != nil {
				return map[string]any{"boxes": out}, err
			}
			x.Error = err.Error()
		}
		x.State = res.State
		out = append(out, x)
	}
	return map[string]any{"boxes": out}, nil
}
