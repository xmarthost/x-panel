// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// User Manager: one login (name@domain) with one password for mail, FTP and
// Web Disk. The services stay ordinary mailboxes, FTP accounts and Web Disk
// accounts; sub_users holds what belongs to the person.

type SubMail struct {
	QuotaMB Limit `json:"quota_mb"`
}

type SubFTP struct {
	QuotaMB Limit  `json:"quota_mb"`
	Dir     string `json:"dir"`
}

type SubDisk struct {
	Dir      string `json:"dir"`
	ReadOnly bool   `json:"readonly"`
}

// SubUserReq is the form for a new and for a changed user. A service that is
// left out (null) is switched off; its files stay.
type SubUserReq struct {
	Local    string   `json:"local,omitempty"` // only for a new user
	Domain   string   `json:"domain,omitempty"`
	FullName string   `json:"full_name"`
	Contact  string   `json:"contact"`
	Password string   `json:"password,omitempty"`
	Invite   bool     `json:"invite,omitempty"` // mail a link to choose the password to Contact
	Mail     *SubMail `json:"mail"`
	FTP      *SubFTP  `json:"ftp"`
	WebDisk  *SubDisk `json:"webdisk"`
}

type subRow struct {
	ID       int64  `db:"id"`
	UserID   int64  `db:"user_id"`
	Login    string `db:"login"`
	FullName string `db:"full_name"`
	Contact  string `db:"contact"`
	Created  int64  `db:"created_at"`
}

type subView struct {
	Login    string            `json:"login"`
	Main     bool              `json:"main"` // the hosting account itself
	Known    bool              `json:"known"`
	FullName string            `json:"full_name"`
	Contact  string            `json:"contact"`
	Mail     *store.Mailbox    `json:"mail"`
	FTP      *store.FTPAccount `json:"ftp"`
	WebDisk  *webDisk          `json:"webdisk"`
	row      *subRow
}

func (s *Server) subUserRoutes(r chi.Router) {
	s.op(r, "GET", "/user/user-manager", "account", "User Manager: every login of the account with its services", nil, s.h(s.userManager))
	s.op(r, "POST", "/user/user-manager", "account", "Add a user with one password for mail, FTP and Web Disk", SubUserReq{}, s.h(s.subCreate))
	s.op(r, "PUT", "/user/user-manager/{login}", "account", "Change a user; services left out are switched off", SubUserReq{}, s.h(s.subUpdate))
	s.op(r, "DELETE", "/user/user-manager/{login}", "account", "Delete a user with all services (the files stay)", nil, s.h(s.subDelete))
}

func (s *Server) subViews(ctx context.Context, u *store.User) (map[string]*subView, error) {
	db := s.Store.DB
	// users of a domain that is gone went with their services
	if _, err := db.ExecContext(ctx, `DELETE FROM sub_users WHERE user_id=? AND substr(login,instr(login,'@')+1) NOT IN (SELECT name FROM domains WHERE user_id=?)`, u.ID, u.ID); err != nil {
		return nil, err
	}
	out := map[string]*subView{}
	at := func(login string) *subView {
		if out[login] == nil {
			out[login] = &subView{Login: login}
		}
		return out[login]
	}
	rows, err := store.Select[subRow](ctx, db, `SELECT * FROM sub_users WHERE user_id=?`, u.ID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		v := at(rows[i].Login)
		v.Known, v.FullName, v.Contact, v.row = true, rows[i].FullName, rows[i].Contact, &rows[i]
	}
	mb, err := store.Select[store.Mailbox](ctx, db, `SELECT * FROM mailboxes WHERE user_id=?`, u.ID)
	if err != nil {
		return nil, err
	}
	for i := range mb {
		at(mb[i].Email).Mail = &mb[i]
	}
	ftp, err := store.Select[store.FTPAccount](ctx, db, `SELECT * FROM ftp_accounts WHERE user_id=?`, u.ID)
	if err != nil {
		return nil, err
	}
	for i := range ftp {
		at(ftp[i].Login).FTP = &ftp[i]
	}
	wd, err := store.Select[webDisk](ctx, db, `SELECT * FROM webdisk_accounts WHERE user_id=?`, u.ID)
	if err != nil {
		return nil, err
	}
	for i := range wd {
		at(wd[i].Login).WebDisk = &wd[i]
	}
	return out, nil
}

func (s *Server) userManager(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	m, err := s.subViews(r.Context(), u)
	if err != nil {
		return nil, err
	}
	l := []*subView{{Login: u.Username, Main: true, Known: true}}
	for _, v := range m {
		l = append(l, v)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Login < l[j].Login })
	pkg := s.packageOf(r.Context(), u)
	return map[string]any{"users": l, "mail_quota_mb": newMailQuota(pkg),
		"mail": s.featureOn("mail"), "ftp": s.featureOn("ftp"), "webdisk": s.Cfg.WebDiskPort != 0}, nil
}

// inner runs another handler with body and {id}.
func (s *Server) inner(r *http.Request, f func(http.ResponseWriter, *http.Request) (any, error), id int64, body any) (map[string]any, error) {
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", fmt.Sprint(id))
	r2, err := rebody(r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc)), body)
	if err != nil {
		return nil, err
	}
	r2.URL.RawQuery = ""
	v, err := f(nil, r2)
	m, _ := v.(map[string]any)
	return m, err
}

func (s *Server) subCheck(in *SubUserReq, login string) error {
	in.FullName, in.Contact = strings.Join(strings.Fields(in.FullName), " "), strings.TrimSpace(in.Contact)
	if err := maxLen("full_name", in.FullName, 100); err != nil {
		return err
	}
	if in.Contact != "" && (validate.Email(in.Contact) != nil || strings.EqualFold(in.Contact, login)) {
		return badField("invalid_email", "contact")
	}
	if in.Mail != nil && !s.featureOn("mail") || in.FTP != nil && !s.featureOn("ftp") {
		return conflict("feature_disabled")
	}
	if in.Invite && in.Contact == "" {
		return badField("sub_contact_needed", "contact")
	}
	return nil
}

func (s *Server) subCreate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SubUserReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx, u := r.Context(), userOf(r)
	local := strings.ToLower(strings.TrimSpace(in.Local))
	if err := maxLen("local", local, 32); err != nil {
		return nil, err
	}
	if validate.EmailLocal(local) != nil || validate.FTPLocal(local) != nil {
		return nil, badField("invalid_email_local", "local")
	}
	d, err := s.ownDomainByName(r, in.Domain)
	if err != nil {
		return nil, badField("invalid_domain", "domain")
	}
	login := local + "@" + d.Name
	if err := s.subCheck(&in, login); err != nil {
		return nil, err
	}
	if in.Invite {
		in.Password = "Aa1" + auth.RandomToken(24) // nobody knows it: the link sets the real one
	}
	if err := s.passwordErr("virtual", in.Password, "password"); err != nil {
		return nil, err
	}
	m, err := s.subViews(ctx, u)
	if err != nil {
		return nil, err
	}
	if m[login] != nil {
		return nil, conflict("already_exists")
	}
	id, err := s.insertLimited(ctx, 500, "sub_users", `SELECT COUNT(*) FROM sub_users WHERE user_id=?`, []any{u.ID}, `SELECT COUNT(*) FROM sub_users WHERE login=?`, []any{login},
		`INSERT INTO sub_users(user_id,login,full_name,contact,created_at) VALUES(?,?,?,?,?)`, u.ID, login, in.FullName, in.Contact, s.Now().Unix())
	if err != nil {
		return nil, err
	}
	v := &subView{Login: login}
	if err := s.subServices(r, v, in, d.Name); err != nil {
		s.deleteRow(ctx, "sub_users", id)
		return nil, err
	}
	warnings := []any{}
	if in.Invite {
		if err := s.inviteSub(ctx, u.ID, id, login, in.Contact); err != nil {
			s.Log.Warn("user invitation", "err", err)
			warnings = append(warnings, warn(WarnMailNotSent, "invite", ""))
		}
	}
	s.audit(r, "sub_user.create", login, "", true)
	return map[string]any{"login": login, "warnings": warnings}, nil
}

// subServices makes the services of v what the form says. When one step
// fails, the services added before it are taken away again.
func (s *Server) subServices(r *http.Request, v *subView, in SubUserReq, domain string) (err error) {
	local, _, _ := strings.Cut(v.Login, "@")
	if in.Password == "" && (in.Mail != nil && v.Mail == nil || in.FTP != nil && v.FTP == nil || in.WebDisk != nil && v.WebDisk == nil) {
		return badField("sub_password_needed", "password")
	}
	type undo struct {
		f  func(http.ResponseWriter, *http.Request) (any, error)
		id int64
	}
	var added []undo
	defer func() {
		if err == nil {
			return
		}
		ctx, cancel := undoCtx(r.Context())
		defer cancel()
		for _, x := range added {
			if _, uerr := s.inner(r.WithContext(ctx), x.f, x.id, nil); uerr != nil {
				s.Log.Warn("user manager: undo", "login", v.Login, "err", uerr)
			}
		}
	}()
	idOf := func(m map[string]any) int64 { n, _ := m["id"].(int64); return n }
	// first what is new: it can be refused (limits, folders)
	if in.Mail != nil && v.Mail == nil {
		m, err := s.inner(r, s.createMailbox, 0, map[string]any{"local": local, "domain": domain, "password": in.Password, "quota_mb": limitJSON(in.Mail.QuotaMB)})
		if err != nil {
			return err
		}
		added = append(added, undo{s.deleteMailbox, idOf(m)})
	}
	if in.FTP != nil && v.FTP == nil {
		m, err := s.inner(r, s.createFTP, 0, map[string]any{"login": local, "domain": domain, "password": in.Password, "dir": in.FTP.Dir, "quota_mb": limitJSON(in.FTP.QuotaMB)})
		if err != nil {
			return err
		}
		added = append(added, undo{s.deleteFTP, idOf(m)})
	}
	if in.WebDisk != nil && v.WebDisk == nil {
		m, err := s.inner(r, s.webDiskCreate, 0, map[string]any{"login": local, "domain": domain, "password": in.Password, "dir": in.WebDisk.Dir, "readonly": in.WebDisk.ReadOnly})
		if err != nil {
			return err
		}
		added = append(added, undo{s.webDiskDelete, idOf(m)})
	}
	if in.Mail != nil && v.Mail != nil && in.Mail.QuotaMB.Set && in.Mail.QuotaMB.or(Unlimited) != v.Mail.QuotaMB {
		if _, err := s.inner(r, s.mailboxQuota, v.Mail.ID, map[string]any{"quota_mb": limitJSON(in.Mail.QuotaMB)}); err != nil {
			return err
		}
	}
	if in.FTP != nil && v.FTP != nil {
		if in.FTP.QuotaMB.Set && in.FTP.QuotaMB.or(Unlimited) != v.FTP.QuotaMB {
			if _, err := s.inner(r, s.ftpQuota, v.FTP.ID, map[string]any{"quota_mb": limitJSON(in.FTP.QuotaMB)}); err != nil {
				return err
			}
		}
		dir, err := validate.FTPDir(strings.TrimSpace(in.FTP.Dir))
		if err != nil {
			return fieldErr(err, "dir", 255)
		}
		if dir != v.FTP.Dir {
			if err := s.agentCall(r, rpc.MFTPDir, rpc.FTPAccount{User: userOf(r).Username, Login: v.Login, Dir: dir}, nil); err != nil {
				return err
			}
			if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE ftp_accounts SET dir=? WHERE id=?`, dir, v.FTP.ID); err != nil {
				return err
			}
		}
	}
	if in.WebDisk != nil && v.WebDisk != nil && (strings.TrimSpace(in.WebDisk.Dir) != v.WebDisk.Dir || in.WebDisk.ReadOnly != v.WebDisk.ReadOnly) {
		if _, err := s.inner(r, s.webDiskUpdate, v.WebDisk.ID, map[string]any{"dir": in.WebDisk.Dir, "readonly": in.WebDisk.ReadOnly}); err != nil {
			return err
		}
	}
	// what is switched off goes last
	if in.Mail == nil && v.Mail != nil {
		if _, err := s.inner(r, s.deleteMailbox, v.Mail.ID, nil); err != nil {
			return err
		}
	}
	if in.FTP == nil && v.FTP != nil {
		if _, err := s.inner(r, s.deleteFTP, v.FTP.ID, nil); err != nil {
			return err
		}
	}
	if in.WebDisk == nil && v.WebDisk != nil {
		if _, err := s.inner(r, s.webDiskDelete, v.WebDisk.ID, nil); err != nil {
			return err
		}
	}
	return nil
}

func limitJSON(l Limit) any {
	if !l.Set {
		return nil
	}
	return l.Value
}

// pathParam returns a piece of the path decoded: chi hands out the raw one
// when the client wrote "@" or ":" as %40 or %3A.
func pathParam(r *http.Request, key string) string {
	v := chi.URLParam(r, key)
	if d, err := url.PathUnescape(v); err == nil && r.URL.RawPath != "" {
		return d
	}
	return v
}

func (s *Server) ownSub(r *http.Request) (*subView, error) {
	login := strings.ToLower(pathParam(r, "login"))
	m, err := s.subViews(r.Context(), userOf(r))
	if err != nil {
		return nil, err
	}
	if m[login] == nil {
		return nil, notFound()
	}
	return m[login], nil
}

func (s *Server) subUpdate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SubUserReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	v, err := s.ownSub(r)
	if err != nil {
		return nil, err
	}
	if in.Invite {
		return nil, badField("invalid_value", "invite")
	}
	if err := s.subCheck(&in, v.Login); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := s.passwordErr("virtual", in.Password, "password"); err != nil {
			return nil, err
		}
	}
	ctx, u := r.Context(), userOf(r)
	_, domain, _ := strings.Cut(v.Login, "@")
	if err := s.subServices(r, v, in, domain); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO sub_users(user_id,login,full_name,contact,created_at) VALUES(?,?,?,?,?)
		ON CONFLICT(login) DO UPDATE SET full_name=excluded.full_name, contact=excluded.contact WHERE user_id=excluded.user_id`, u.ID, v.Login, in.FullName, in.Contact, s.Now().Unix()); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := s.subPassword(ctx, u, v.Login, in.Password); err != nil {
			return nil, err
		}
	}
	s.audit(r, "sub_user.update", v.Login, "", true)
	return map[string]any{"login": v.Login}, nil
}

func (s *Server) subDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	v, err := s.ownSub(r)
	if err != nil {
		return nil, err
	}
	if err := s.subServices(r, v, SubUserReq{}, ""); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM sub_users WHERE login=? AND user_id=?`, v.Login, userOf(r).ID); err != nil {
		return nil, err
	}
	s.audit(r, "sub_user.delete", v.Login, "", true)
	return nil, nil
}

// subPassword gives every service of one login the same password.
func (s *Server) subPassword(ctx context.Context, u *store.User, login, pw string) error {
	m, err := s.subViews(ctx, u)
	if err != nil {
		return err
	}
	v := m[login]
	if v == nil {
		return notFound()
	}
	var errs []error
	if v.Mail != nil {
		if err := s.Agent.Call(ctx, rpc.MMailboxPassword, rpc.Mailbox{User: u.Username, Email: login, Password: pw}, nil); err != nil {
			errs = append(errs, err)
		} else {
			s.endBoxSessions(login, "")
		}
	}
	if v.FTP != nil {
		if err := s.Agent.Call(ctx, rpc.MFTPPassword, rpc.FTPAccount{User: u.Username, Login: login, Password: pw}, nil); err != nil {
			errs = append(errs, err)
		}
	}
	if v.WebDisk != nil {
		h, err := auth.HashPassword(pw)
		if err == nil {
			_, err = s.Store.DB.ExecContext(ctx, `UPDATE webdisk_accounts SET hash=? WHERE id=?`, h, v.WebDisk.ID)
		}
		if err == nil {
			s.digestFollow(ctx, login, h, pw)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// subFollows: a new password for one service of a managed user counts for all.
func (s *Server) subFollows(r *http.Request, login, pw string) error {
	u := userOf(r)
	if s.count(`SELECT COUNT(*) FROM sub_users WHERE login=? AND user_id=?`, login, u.ID) == 0 {
		return nil
	}
	return s.subPassword(r.Context(), u, login, pw)
}

func (s *Server) inviteSub(ctx context.Context, userID, id int64, login, to string) error {
	link, err := s.newPasswordLink(ctx, userID, nil, id, inviteLinkTTL)
	if err != nil {
		return err
	}
	return s.panelMail(to, "Choose the password of "+login, fmt.Sprintf(`The user %s was made for you on %s.

Open this link to choose the password. It works once, for %d days:

%s
`, login, s.Cfg.Hostname, inviteTTLDays, link))
}
