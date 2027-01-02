// SPDX-License-Identifier: Apache-2.0

package api

// Manage Team: people who sign in to one account with a login of their own
// (name@main domain) and may use the functions of their roles. teamGuard
// stands before every route of the user panel and refuses what no rule allows.

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

type teamUser struct {
	ID        int64  `db:"id" json:"id"`
	UserID    int64  `db:"user_id" json:"-"`
	Login     string `db:"login" json:"login"`
	Hash      string `db:"password_hash" json:"-"`
	FullName  string `db:"full_name" json:"full_name"`
	Contact   string `db:"contact" json:"contact"`
	Notes     string `db:"notes" json:"notes"`
	Roles     string `db:"roles" json:"roles"`
	Suspended bool   `db:"suspended" json:"suspended"`
	ExpiresAt int64  `db:"expires_at" json:"expires_at"`
	LastLogin int64  `db:"last_login" json:"last_login"`
	CreatedAt int64  `db:"created_at" json:"created_at"`
}

type TeamUserReq struct {
	Name      string   `json:"name,omitempty"`     // before the @, only for a new user
	Password  string   `json:"password,omitempty"` // empty when editing = as before
	FullName  string   `json:"full_name"`
	Contact   string   `json:"contact"`
	Notes     string   `json:"notes"`
	Roles     []string `json:"roles"`
	Suspended bool     `json:"suspended"`
	ExpiresAt int64    `json:"expires_at"`
}

type teamKey struct{}

// teamOf is the team user of the session, nil for the owner of the account.
func teamOf(r *http.Request) *teamUser { t, _ := r.Context().Value(teamKey{}).(*teamUser); return t }

func (t *teamUser) is(role string) bool { return slices.Contains(strings.Fields(t.Roles), role) }

func (t *teamUser) active(now int64) bool {
	return !t.Suspended && (t.ExpiresAt == 0 || t.ExpiresAt > now)
}

var (
	teamRoles = []string{"admin", "database", "email", "web"}
	teamDB    = []string{"phpmyadmin", "mysql_databases", "remote_mysql", "db_processes", "postgresql", "pg_browser"}
	// only the administrator of a team: they reach everything the account has
	teamAdmin  = []string{"terminal", "ssh_access", "cron_jobs", "backups", "user_manager"}
	reTeamName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
	// what pages of every role read, or a page shows around its own function
	teamOpen = []string{"summary", "domains", "databases", "postgresql", "email/accounts", "php", "server-info", "stats/programs", "web/account", "web/extras", "zones", "team/me"}
)

// may: feature is the ID of a function in panelFeatures.
func (t *teamUser) may(feature string) bool {
	if t.is("admin") {
		return true
	}
	i := slices.IndexFunc(panelFeatures, func(f panelFeature) bool { return f.ID == feature })
	if i < 0 || slices.Contains(teamAdmin, feature) {
		return false
	}
	switch {
	case slices.Contains(teamDB, feature):
		return t.is("database")
	case panelFeatures[i].Mail:
		return t.is("email")
	}
	return t.is("web")
}

// hide switches the tools off that the roles do not include (/auth/me).
func (t *teamUser) hide(f map[string]bool) {
	for _, x := range []string{"contact_info", "manage_team", "change_language"} {
		f["tool:"+x] = x == "contact_info" && t.is("admin")
	}
	f["terminal"] = f["terminal"] && t.is("admin")
	for _, p := range panelFeatures {
		if !t.may(p.ID) {
			for _, x := range append([]string{p.ID}, p.Tools...) {
				f["tool:"+x] = false
			}
		}
	}
}

// segMatch compares an address with a pattern that has {names}; more = the
// address goes on after the pattern.
func segMatch(pattern, path string) bool {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(b) < len(a) {
		return false
	}
	for i, x := range a {
		if x != b[i] && !(strings.HasPrefix(x, "{") && b[i] != "") {
			return false
		}
	}
	return true
}

// teamAllows decides about one request; path is the address below /api/v1.
func (t *teamUser) allows(method, path string) bool {
	read := method == http.MethodGet || method == http.MethodHead
	rest, ok := strings.CutPrefix(path, "/user/")
	if !ok {
		switch {
		case strings.HasPrefix(path, "/auth/"), path == "/auth", path == "/meta", strings.HasPrefix(path, "/locales/"), strings.HasPrefix(path, "/jobs/"):
			return true
		case path == "/account/password", path == "/account/reauth": // their own, see teamPassword
			return true
		}
		return path == "/account/activity" && read && t.is("admin")
	}
	if rest == "team/me" {
		return true
	}
	if rest == "team" || strings.HasPrefix(rest, "team/") {
		return false // the owner's alone
	}
	if t.is("admin") {
		return true
	}
	if read && slices.Contains(teamOpen, rest) {
		return true
	}
	if method == http.MethodPut && segMatch("domains/{id}", rest) {
		return t.is("web")
	}
	id, best := "", 0
	for _, f := range panelFeatures {
		for _, p := range f.Paths {
			if p = strings.TrimPrefix(p, "w:"); len(p) > best && segMatch(p, rest) {
				id, best = f.ID, len(p)
			}
		}
	}
	if id != "" {
		return t.may(id)
	}
	switch strings.Split(rest, "/")[0] {
	case "email":
		return t.is("email")
	case "modules", "web", "shield":
		return t.is("web")
	}
	return false
}

func (s *Server) teamGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := teamOf(r)
		if t == nil {
			next.ServeHTTP(w, r)
			return
		}
		p := r.URL.Path
		api, isAPI := strings.CutPrefix(p, "/api/v1")
		switch {
		case isAPI && t.allows(r.Method, api):
		case isAPI, (pluginPath(p) || compatPath(p) || p == "/metrics") && !t.is("admin"): // plugins work with the rights of the whole account
			writeJSON(w, 403, apiError{Code: "team_role"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) teamByID(ctx context.Context, id, user int64) (teamUser, error) {
	return store.One[teamUser](ctx, s.Store.R, `SELECT * FROM team_users WHERE id=? AND user_id=?`, id, user)
}

// teamLogin: name@domain in the user panel is a member of the team of an account.
func (s *Server) teamLogin(w http.ResponseWriter, r *http.Request, in LoginReq, ip string) (any, error) {
	t, err := store.One[teamUser](r.Context(), s.Store.DB, `SELECT * FROM team_users WHERE login=?`, in.Username)
	found, hash := err == nil, dummyHash
	if found {
		hash = t.Hash
	}
	ok, err := s.checkPassword(r.Context(), hash, in.Password)
	if err != nil {
		w.Header().Set("Retry-After", "2")
		return nil, err
	}
	if !ok || !found {
		s.recordFailure(r, ip, in.Username)
		s.authFailure(r, in.Username, ip, "bad credentials")
		s.audit(r, "auth.login", in.Username, "bad credentials", false)
		return nil, &apiError{Status: 401, Code: "invalid_credentials"}
	}
	u, err := s.userByID(r.Context(), t.UserID)
	if err != nil {
		return nil, err
	}
	if u.Status != "active" || !t.active(s.Now().Unix()) || !s.realmAllows(realmOf(r), u.Role) {
		s.audit(r, "auth.login", in.Username, "suspended or expired", false)
		return nil, &apiError{Status: 403, Code: "account_suspended"}
	}
	if s.loginsOff(&u) {
		return nil, movedError()
	}
	s.loginOK(ip, in.Username)
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE team_users SET last_login=? WHERE id=?`, s.Now().Unix(), t.ID); err != nil {
		return nil, err
	}
	return s.startSession(w, r.WithContext(context.WithValue(r.Context(), teamKey{}, &t)), &u, 0)
}

// teamPassword checks, and with a new one changes, the password of a team user.
func (s *Server) teamPassword(r *http.Request, t *teamUser, current, next, field string) error {
	if len(current) > 1024 {
		return &apiError{Status: 400, Code: "wrong_current_password", Field: field}
	}
	ip := s.clientIP(r)
	if _, err := s.loginGate(r.Context(), ip, t.Login); err != nil {
		return err
	}
	ok, err := s.checkPassword(r.Context(), t.Hash, current)
	if err != nil {
		return err
	}
	if !ok {
		s.recordFailure(r, ip, t.Login)
		s.audit(r, "account.password", t.Login, "wrong current password", false)
		return &apiError{Status: 400, Code: "wrong_current_password", Field: field}
	}
	if next == "" {
		return nil
	}
	if err := s.passwordErr("passwd", next, "new"); err != nil {
		return err
	}
	h, err := s.hashPassword(r.Context(), next)
	if err != nil {
		return err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE team_users SET password_hash=? WHERE id=?`, h, t.ID); err != nil {
		return err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE team_id=? AND id_hash<>?`, t.ID, sessionOf(r).IDHash); err != nil {
		return err
	}
	s.audit(r, "team.password", t.Login, "", true)
	return nil
}

// ---- administration by the owner --------------------------------------------

func (s *Server) teamRoutes(r chi.Router) {
	const tg = "account"
	s.op(r, "GET", "/user/team", tg, "Manage Team: the team users of the account", nil, s.h(s.teamList))
	s.op(r, "POST", "/user/team", tg, "Manage Team: add a team user", TeamUserReq{}, s.h(s.teamAdd))
	s.op(r, "PUT", "/user/team/{id}", tg, "Manage Team: change a team user", TeamUserReq{}, s.h(s.teamSet))
	s.op(r, "DELETE", "/user/team/{id}", tg, "Manage Team: remove a team user", nil, s.h(s.teamDel))
}

func (s *Server) teamList(_ http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	l, err := store.Select[teamUser](r.Context(), s.Store.DB, `SELECT * FROM team_users WHERE user_id=? ORDER BY login`, u.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"users": l, "domain": u.PrimaryDomain, "max": s.packageOf(r.Context(), u).MaxTeam, "roles": teamRoles}, nil
}

func (in *TeamUserReq) check(login string, was, now int64) error {
	in.FullName, in.Contact, in.Notes = strings.Join(strings.Fields(in.FullName), " "), strings.TrimSpace(in.Contact), strings.TrimSpace(in.Notes)
	if err := maxLen("full_name", in.FullName, 100); err != nil {
		return err
	}
	if err := maxLen("notes", in.Notes, 500); err != nil {
		return err
	}
	if in.Contact != "" && (validate.Email(in.Contact) != nil || strings.EqualFold(in.Contact, login)) {
		return badField("invalid_email", "contact")
	}
	if in.ExpiresAt != was && in.ExpiresAt != 0 && in.ExpiresAt <= now { // an expired user can be edited
		return badField("invalid_value", "expires_at")
	}
	for _, x := range in.Roles {
		if !slices.Contains(teamRoles, x) {
			return badField("invalid_value", "roles")
		}
	}
	return nil
}

func (s *Server) teamAdd(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in TeamUserReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, ctx := userOf(r), r.Context()
	name := strings.ToLower(strings.TrimSpace(in.Name))
	if !reTeamName.MatchString(name) {
		return nil, badField("invalid_username", "name")
	}
	login := name + "@" + u.PrimaryDomain
	if err := in.check(login, 0, s.Now().Unix()); err != nil {
		return nil, err
	}
	if err := s.passwordErr("passwd", in.Password, "password"); err != nil {
		return nil, err
	}
	h, err := s.hashPassword(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	max := s.packageOf(ctx, u).MaxTeam
	res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO team_users(user_id,login,password_hash,full_name,contact,notes,roles,suspended,expires_at,created_at)
		SELECT ?1,?2,?3,?4,?5,?6,?7,?8,?9,?10 WHERE (?11<0 OR (SELECT COUNT(*) FROM team_users WHERE user_id=?1)<?11) AND NOT EXISTS(SELECT 1 FROM team_users WHERE login=?2)`,
		u.ID, login, h, in.FullName, in.Contact, in.Notes, strings.Join(in.Roles, " "), in.Suspended, in.ExpiresAt, s.Now().Unix(), max)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if s.count(`SELECT COUNT(*) FROM team_users WHERE login=?`, login) > 0 {
			return nil, &apiError{Status: 409, Code: "already_exists", Field: "name"}
		}
		return nil, &apiError{Status: 409, Code: "limit_reached", Message: "max_team"}
	}
	s.audit(r, "team.create", login, strings.Join(in.Roles, " "), true)
	return map[string]any{"login": login}, nil
}

func (s *Server) teamSet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in TeamUserReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	t, err := s.teamByID(ctx, idParam(r, "id"), userOf(r).ID)
	if err != nil {
		return nil, notFound()
	}
	if err := in.check(t.Login, t.ExpiresAt, s.Now().Unix()); err != nil {
		return nil, err
	}
	h := t.Hash
	if in.Password != "" {
		if err := s.passwordErr("passwd", in.Password, "password"); err != nil {
			return nil, err
		}
		if h, err = s.hashPassword(ctx, in.Password); err != nil {
			return nil, err
		}
	}
	roles := strings.Join(in.Roles, " ")
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE team_users SET password_hash=?,full_name=?,contact=?,notes=?,roles=?,suspended=?,expires_at=? WHERE id=?`,
		h, in.FullName, in.Contact, in.Notes, roles, in.Suspended, in.ExpiresAt, t.ID); err != nil {
		return nil, err
	}
	if in.Password != "" || in.Suspended {
		if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM sessions WHERE team_id=?`, t.ID); err != nil {
			return nil, err
		}
	}
	s.audit(r, "team.update", t.Login, roles, true)
	return map[string]any{"ok": true}, nil
}

func (s *Server) teamDel(_ http.ResponseWriter, r *http.Request) (any, error) {
	t, err := s.teamByID(r.Context(), idParam(r, "id"), userOf(r).ID)
	if err != nil {
		return nil, notFound()
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE team_id=?`, t.ID); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM team_users WHERE id=?`, t.ID); err != nil {
		return nil, err
	}
	s.audit(r, "team.delete", t.Login, "", true)
	return nil, nil
}

// teamSession finds the team user a session belongs to; false = it must end.
func (s *Server) teamSession(ctx context.Context, ss *store.Session) (context.Context, bool) {
	if ss.TeamID == 0 {
		return ctx, true
	}
	t, err := s.teamByID(ctx, ss.TeamID, ss.UserID)
	if err != nil || !t.active(time.Now().Unix()) {
		return ctx, false
	}
	return context.WithValue(ctx, teamKey{}, &t), true
}
