package api

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

type MailCleanReq struct {
	Email  string `json:"email"` // "" = the account's own mailbox
	Folder string `json:"folder"`
	What   string `json:"what"` // all | seen | older | larger
	Value  int    `json:"value"`
}

type GreylistReq struct {
	Domains []string `json:"domains"`
	Enabled bool     `json:"enabled"`
}

func (s *Server) mountMailFolders(r chi.Router) {
	s.op(r, "GET", "/user/email/folders", "email", "Messages and size of every folder of a mailbox (?email=, empty = system mailbox)", nil, s.h(s.mailFolders))
	s.op(r, "POST", "/user/email/folders/clean", "email", "Delete messages of one folder: all, read, older than days, larger than megabytes", MailCleanReq{}, s.h(s.mailClean))
	s.op(r, "GET", "/user/email/greylisting", "email", "Greylisting state of the own mail domains", nil, s.h(s.greylistGet))
	s.op(r, "PUT", "/user/email/greylisting", "email", "Turn greylisting on or off for own mail domains", GreylistReq{}, s.h(s.greylistPut))
}

// ownBoxName accepts an own mailbox address, or "" for the system mailbox.
func (s *Server) ownBoxName(r *http.Request, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == userOf(r).Username {
		email = ""
	}
	if wb := webBox(r.Context()); wb != "" && wb != email && !(email == "" && wb == userOf(r).Username) {
		return "", notFound()
	}
	if email != "" && s.count(`SELECT COUNT(*) FROM mailboxes WHERE email=? AND user_id=?`, email, userOf(r).ID) == 0 {
		return "", notFound()
	}
	return email, nil
}

func (s *Server) mailFolders(w http.ResponseWriter, r *http.Request) (any, error) {
	box, err := s.ownBoxName(r, r.URL.Query().Get("email"))
	if err != nil {
		return nil, err
	}
	var res rpc.MailFolders
	err = s.agentCall(r, rpc.MMailFolders, rpc.MailBoxRef{User: userOf(r).Username, Email: box}, &res)
	return res, err
}

func (s *Server) mailClean(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MailCleanReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	box, err := s.ownBoxName(r, in.Email)
	if err != nil {
		return nil, err
	}
	var res rpc.MailCleanResult
	err = s.agentCall(r, rpc.MMailClean, rpc.MailCleanReq{User: userOf(r).Username, Email: box, Folder: in.Folder, What: in.What, Value: in.Value}, &res)
	if box == "" {
		box = userOf(r).Username
	}
	s.audit(r, "email.clean", box, in.Folder+" "+in.What, err == nil)
	return res, err
}

func (s *Server) greylistGet(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	p, _, _, err := s.spamPolicy(r.Context(), u.ID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	out := []map[string]any{}
	for _, d := range s.mailDomainNames(r.Context(), u.ID) {
		out = append(out, map[string]any{"domain": d, "enabled": !slices.Contains(p.GreyOff, d)})
	}
	return map[string]any{"domains": out, "spam_enabled": p.Enabled}, nil
}

func (s *Server) greylistPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in GreylistReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	own := s.mailDomainNames(r.Context(), u.ID)
	for i, d := range in.Domains {
		in.Domains[i] = strings.ToLower(strings.TrimSpace(d))
		if !slices.Contains(own, in.Domains[i]) {
			return nil, notFound()
		}
	}
	p, _, _, err := s.spamPolicy(r.Context(), u.ID)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	off := []string{}
	for _, d := range own {
		was := slices.Contains(p.GreyOff, d)
		if slices.Contains(in.Domains, d) {
			was = !in.Enabled
		}
		if was {
			off = append(off, d)
		}
	}
	p.GreyOff = off
	if _, err := s.saveSpam(r, u, p); err != nil {
		s.audit(r, "email.greylist", strings.Join(in.Domains, ","), nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "email.greylist", strings.Join(in.Domains, ","), map[bool]string{true: "on", false: "off"}[in.Enabled], true)
	return s.greylistGet(w, r)
}
