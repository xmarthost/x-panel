// SPDX-License-Identifier: Apache-2.0

package api

// Transfer Tool sessions: the other server is scanned once, then accounts,
// packages and service settings of it are queued. Accounts are fetched and
// restored by separate workers; every item keeps the log of both phases.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/xfer"
)

const (
	jobXferSession   = "xfer.session"
	xferSessionKeep  = 24 * time.Hour // a session that is not started loses its password
	xferSessionTurn  = 6 * time.Hour  // then the job is queued again: jobs have a limit, a big migration has none
	xferMaxTransfers = 16
	xferMaxRestores  = 8
)

// XferSessionReq starts a session.
type XferSessionReq struct {
	Server   XferRemoteReq   `json:"server"`
	Escalate string          `json:"escalate"`      // sudo | su, when the login is not root
	RootPass string          `json:"root_password"` // for su; sudo takes the password of the login when this is empty
	Link     bool            `json:"link"`          // keep the server for later
	Options  XferSessionOpts `json:"options"`
}

type XferSessionOpts struct {
	Compressed  bool `json:"compressed"`
	LowPriority bool `json:"low_priority"`
	Transfers   int  `json:"transfers"`
	Restores    int  `json:"restores"`
	Restricted  bool `json:"restricted"`
}

// XferItemReq is an account of a session and how it is restored.
type XferItemReq struct {
	Username string        `json:"username"`
	NewName  string        `json:"new_name,omitempty"`
	Options  XferImportReq `json:"options"`
	// PackedAt is when the other server began to pack the account (kept by the queue).
	PackedAt int64 `json:"packed_at,omitempty"`
}

type XferStartReq struct {
	Accounts []XferItemReq `json:"accounts"`
	Packages []string      `json:"packages"`
	Configs  []string      `json:"configs"`
}

type xferSession struct {
	ID         string `db:"id"`
	Host       string `db:"host"`
	Remote     string `db:"remote"`
	SecretName string `db:"secret_name"`
	Options    string `db:"options"`
	Info       string `db:"info"`
	State      string `db:"state"`
	ActorID    int64  `db:"actor_id"`
	CreatedAt  int64  `db:"created_at"`
	StartedAt  int64  `db:"started_at"`
	FinishedAt int64  `db:"finished_at"`
}

type xferItem struct {
	ID          int64  `db:"id" json:"id"`
	SessionID   string `db:"session_id" json:"-"`
	Kind        string `db:"kind" json:"kind"`
	Name        string `db:"name" json:"name"`
	Payload     string `db:"payload" json:"-"`
	Archive     string `db:"archive" json:"-"`
	Bytes       int64  `db:"bytes" json:"bytes"`
	Transfer    string `db:"transfer" json:"transfer"`
	TransferPct int    `db:"transfer_pct" json:"transfer_pct"`
	Restore     string `db:"restore" json:"restore"`
	RestorePct  int    `db:"restore_pct" json:"restore_pct"`
	// Notes are the warnings and errors, for the summary.
	Notes []xferNote `db:"-" json:"notes,omitempty"`
}

type xferNote struct {
	ItemID int64  `db:"item_id" json:"-"`
	Phase  string `db:"phase" json:"phase"`
	Level  string `db:"level" json:"level"`
	Text   string `db:"text" json:"text"`
}

type xferLine struct {
	ID     int64  `db:"id" json:"id"`
	Level  string `db:"level" json:"level,omitempty"`
	Indent int    `db:"indent" json:"indent,omitempty"`
	Text   string `db:"text" json:"text"`
	At     int64  `db:"at" json:"at"`
}

type xferLogin struct {
	Secret string `json:"secret"`
	Root   string `json:"root,omitempty"`
}

type xferReach struct {
	Remote       xfer.Remote `json:"remote"`
	AllowPrivate bool        `json:"allow_private"`
}

func (s *Server) mountXferSessions(r chi.Router) {
	const base, tag = "/admin/xfer/sessions", "transfer"
	s.opPerm(r, rbac.XferRead, "GET", base, tag, "Transfer Tool: the sessions", nil, s.h(s.xferSessions))
	s.opPermReauth(r, rbac.XferWrite, "POST", base, tag, "Transfer Tool: connect to another server, scan it and open a session", XferSessionReq{}, s.h(s.xferSessionNew))
	s.opPerm(r, rbac.XferRead, "GET", base+"/{sid}", tag, "Transfer Tool: what the other server has, the queue and its progress", nil, s.h(s.xferSessionGet))
	s.opPerm(r, rbac.XferWrite, "POST", base+"/{sid}/scan", tag, "Transfer Tool: scan the other server again", nil, s.h(s.xferSessionScan))
	s.opPermReauth(r, rbac.XferWrite, "POST", base+"/{sid}/start", tag, "Transfer Tool: copy the chosen accounts, packages and service settings", XferStartReq{}, s.h(s.xferSessionStart))
	s.opPerm(r, rbac.XferWrite, "POST", base+"/{sid}/{what:pause|resume|abort}", tag, "Transfer Tool: pause, continue or end a session", nil, s.h(s.xferSessionSteer))
	s.opPerm(r, rbac.XferRead, "GET", base+"/{sid}/log", tag, "Transfer Tool: log of an item (?item=&phase=transfer|restore&after=)", nil, s.h(s.xferSessionLog))
	s.Jobs().Register(jobXferSession, s.runXferSession)
	s.Jobs().Long(jobXferSession)
}

var reNotAlnum = regexp.MustCompile(`[^a-z0-9]`)

func (s *Server) xferSessionOf(ctx context.Context, id string) (*xferSession, error) {
	l, err := store.Select[xferSession](ctx, s.Store.DB, `SELECT * FROM xfer_sessions WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, notFound()
	}
	return &l[0], nil
}

// xferTidy forgets passwords of sessions nobody started and old sessions.
func (s *Server) xferTidy(ctx context.Context) {
	now := s.Now()
	l, err := store.Select[xferSession](ctx, s.Store.DB, `SELECT * FROM xfer_sessions WHERE state='pending' AND created_at<?`, now.Add(-xferSessionKeep).Unix())
	if err != nil {
		return
	}
	for _, x := range l {
		s.xferForget(ctx, x.SecretName)
		_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_sessions SET state='expired', secret_name='', info='{}', finished_at=? WHERE id=?`, now.Unix(), x.ID)
	}
	_, _ = s.Store.DB.ExecContext(ctx, `DELETE FROM xfer_sessions WHERE state='expired' AND created_at<? OR finished_at>0 AND finished_at<?`, now.AddDate(0, 0, -7).Unix(), now.AddDate(-1, 0, 0).Unix())
}

func (s *Server) xferForget(ctx context.Context, secret string) {
	if st, ok := s.secretsUsable(); ok && secret != "" {
		_ = st.Delete(context.WithoutCancel(ctx), secret)
	}
}

func (s *Server) xferLoginOf(ctx context.Context, x *xferSession) (xferReach, xferLogin, error) {
	var at xferReach
	var lg xferLogin
	st, ok := s.secretsUsable()
	if !ok {
		return at, lg, conflict("secrets_unavailable")
	}
	if x.SecretName == "" {
		return at, lg, conflict("xfer_session_over")
	}
	b, err := st.Get(ctx, x.SecretName)
	if err != nil {
		return at, lg, err
	}
	if err := json.Unmarshal(b, &lg); err != nil {
		return at, lg, err
	}
	return at, lg, json.Unmarshal([]byte(x.Remote), &at)
}

func (s *Server) xferSessionNew(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferSessionReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	s.xferTidy(ctx)
	rem, err := s.xferServerOf(ctx, &in.Server)
	if err != nil {
		return nil, err
	}
	if rem.User != "root" {
		rem.Escalate = in.Escalate
		if rem.Escalate != "sudo" && rem.Escalate != "su" {
			return nil, badField("bad_params", "escalate")
		}
		if strings.ContainsAny(in.RootPass+in.Server.Secret, "\r\n") && rem.Auth == "password" || rem.Escalate == "su" && in.RootPass == "" {
			return nil, badField("bad_params", "root_password")
		}
	}
	in.Options.Transfers = min(max(in.Options.Transfers, 1), xferMaxTransfers)
	in.Options.Restores = min(max(in.Options.Restores, 1), xferMaxRestores)
	st, ok := s.secretsUsable()
	if !ok {
		return nil, conflict("secrets_unavailable")
	}
	var info xfer.RemoteInfo
	err = s.agentCall(r, rpc.MXferRemote, rpc.XferRemote{Remote: rem, Secret: in.Server.Secret, RootSecret: in.RootPass, AllowPrivate: in.Server.AllowPrivate}, &info)
	s.audit(r, "xfer.remote_list", rem.User+"@"+rem.Host, "", err == nil)
	if err != nil {
		return nil, err
	}
	if in.Link && in.Server.ServerID == 0 && rem.Escalate == "" {
		if _, err := s.xferServerAdd(nil, asUser(ctx, userOf(r), in.Server)); err != nil {
			s.Log.Warn("transfer: server not linked", "host", rem.Host, "err", err)
		}
	}
	host := reNotAlnum.ReplaceAllString(strings.ToLower(rem.Host), "")
	id := trunc(host, 15) + s.Now().UTC().Format("20060102150405") + reNotAlnum.ReplaceAllString(xferToken(12), "")[:3]
	sec, _ := json.Marshal(xferLogin{Secret: in.Server.Secret, Root: in.RootPass})
	name := "xfer.session." + xferToken(8)
	if err := st.Put(ctx, name, sec); err != nil {
		return nil, err
	}
	rb, _ := json.Marshal(xferReach{Remote: rem, AllowPrivate: in.Server.AllowPrivate})
	ob, _ := json.Marshal(in.Options)
	ib, _ := json.Marshal(info)
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO xfer_sessions(id,host,remote,secret_name,options,info,actor_id,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		id, rem.Host, string(rb), name, string(ob), string(ib), userOf(r).ID, s.Now().Unix()); err != nil {
		s.xferForget(ctx, name)
		return nil, err
	}
	return map[string]any{"id": id}, nil
}

func (s *Server) xferSessionScan(_ http.ResponseWriter, r *http.Request) (any, error) {
	x, err := s.xferSessionOf(r.Context(), chi.URLParam(r, "sid"))
	if err != nil {
		return nil, err
	}
	if x.State != "pending" {
		return nil, conflict("xfer_session_over")
	}
	at, lg, err := s.xferLoginOf(r.Context(), x)
	if err != nil {
		return nil, err
	}
	var info xfer.RemoteInfo
	if err := s.agentCall(r, rpc.MXferRemote, rpc.XferRemote{Remote: at.Remote, Secret: lg.Secret, RootSecret: lg.Root, AllowPrivate: at.AllowPrivate}, &info); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(info)
	_, err = s.Store.DB.ExecContext(r.Context(), `UPDATE xfer_sessions SET info=? WHERE id=?`, string(b), x.ID)
	return nil, err
}

func (s *Server) xferSessions(_ http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID       string `db:"id" json:"id"`
		Host     string `db:"host" json:"host"`
		State    string `db:"state" json:"state"`
		Created  int64  `db:"created_at" json:"created_at"`
		Started  int64  `db:"started_at" json:"started_at"`
		Finished int64  `db:"finished_at" json:"finished_at"`
		Items    int    `db:"items" json:"items"`
		Failed   int    `db:"failed" json:"failed"`
		Warnings int    `db:"warnings" json:"warnings"`
		Names    string `db:"names" json:"names"`
	}
	l, err := store.Select[row](r.Context(), s.Store.R, `SELECT s.id, s.host, s.state, s.created_at, s.started_at, s.finished_at, COUNT(i.id) AS items,
		COALESCE(SUM(i.restore='failed' OR i.transfer='failed'),0) AS failed, COALESCE(SUM(i.restore='warnings'),0) AS warnings, COALESCE(GROUP_CONCAT(i.name, ', '),'') AS names
		FROM xfer_sessions s LEFT JOIN xfer_items i ON i.session_id=s.id WHERE s.started_at>0 GROUP BY s.id ORDER BY s.created_at DESC, s.id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"sessions": append([]row{}, l...)}, nil
}

// xferConfigs are the service settings that can be taken over, with what both
// servers have.
type xferConfig struct {
	ID     string `json:"id"`
	Local  string `json:"local"`
	Remote string `json:"remote"`
	New    int    `json:"new"` // what is missing here
}

func (s *Server) xferEAMissing(ctx context.Context, info *xfer.RemoteInfo) (missing []string, httpd string) {
	var have rpc.EA4ListResult
	if len(info.EA) == 0 || s.Agent.Call(ctx, rpc.MEA4List, rpc.Empty{}, &have) != nil {
		return nil, ""
	}
	for _, p := range have.Packages {
		if p.Name == "ea-apache24" {
			httpd = p.Installed
		}
		if info.EA[p.Name] != "" && p.Installed == "" && (p.Kind == "module" || p.Kind == "php" || p.Kind == "ext") {
			missing = append(missing, p.Name)
		}
	}
	return missing, httpd
}

func (s *Server) xferConfigs(ctx context.Context, info *xfer.RemoteInfo) []xferConfig {
	out := []xferConfig{}
	if s.Store.Get("feature_easyapache", "") != "0" && len(info.EA) > 0 {
		miss, httpd := s.xferEAMissing(ctx, info)
		out = append(out, xferConfig{ID: "easyapache", Local: httpd, Remote: info.EA["ea-apache24"], New: len(miss)})
	}
	if n := len(info.Hulk["white"]) + len(info.Hulk["black"]); n > 0 || len(info.Hulk) > 0 {
		here := s.count(`SELECT (SELECT COUNT(*) FROM ` + bruteLists["allow"] + `)+(SELECT COUNT(*) FROM ` + bruteLists["deny"] + `)`)
		out = append(out, xferConfig{ID: "hulk", Local: strconv.FormatInt(here, 10), Remote: strconv.Itoa(n), New: n})
	}
	return out
}

func (s *Server) xferSessionGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	x, err := s.xferSessionOf(ctx, chi.URLParam(r, "sid"))
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": x.ID, "host": x.Host, "state": x.State, "created_at": x.CreatedAt, "started_at": x.StartedAt, "finished_at": x.FinishedAt}
	items, err := store.Select[xferItem](ctx, s.Store.DB, `SELECT * FROM xfer_items WHERE session_id=? ORDER BY id`, x.ID)
	if err != nil {
		return nil, err
	}
	if x.FinishedAt > 0 {
		notes, err := store.Select[xferNote](ctx, s.Store.DB, `SELECT l.item_id, l.phase, l.level, l.text FROM xfer_lines l JOIN xfer_items i ON i.id=l.item_id WHERE i.session_id=? AND l.level IN ('warn','error') ORDER BY l.id LIMIT 2000`, x.ID)
		if err != nil {
			return nil, err
		}
		for _, n := range notes {
			k := slices.IndexFunc(items, func(i xferItem) bool { return i.ID == n.ItemID })
			items[k].Notes = append(items[k].Notes, n)
		}
	}
	out["items"] = append([]xferItem{}, items...)
	if x.State != "pending" {
		return out, nil
	}
	var info xfer.RemoteInfo
	_ = json.Unmarshal([]byte(x.Info), &info)
	type acct struct {
		xfer.RemoteAccount
		Exists string `json:"exists,omitempty"` // account | domain: taken here
	}
	accts := make([]acct, 0, len(info.Accounts))
	for _, a := range info.Accounts {
		e := ""
		if s.count(`SELECT COUNT(*) FROM users WHERE username=?`, a.Username) > 0 {
			e = "account"
		} else if s.count(`SELECT COUNT(*) FROM domains WHERE name=?`, a.Domain) > 0 {
			e = "domain"
		}
		accts = append(accts, acct{a, e})
	}
	type pkg struct {
		Name     string `json:"name"`
		Features string `json:"features"`
		Exists   bool   `json:"exists"`
	}
	pkgs := make([]pkg, 0, len(info.Packages))
	for _, p := range info.Packages {
		pkgs = append(pkgs, pkg{p["name"], cmpOr(p["FEATURELIST"], "default"), s.count(`SELECT COUNT(*) FROM packages WHERE name=?`, p["name"]) > 0})
	}
	out["accounts"], out["packages"], out["configs"] = accts, pkgs, s.xferConfigs(ctx, &info)
	out["source"] = map[string]any{"host": cmpOr(info.Host, x.Host), "version": info.Version}
	out["target"] = map[string]any{"host": s.Cfg.Hostname, "version": s.Version}
	_, err = s.freeIP(ctx, userOf(r))
	out["free_ip"] = err == nil
	return out, nil
}

func (s *Server) xferSessionStart(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferStartReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	x, err := s.xferSessionOf(ctx, chi.URLParam(r, "sid"))
	if err != nil {
		return nil, err
	}
	if x.State != "pending" {
		return nil, conflict("xfer_session_over")
	}
	if n := len(in.Accounts) + len(in.Packages) + len(in.Configs); n == 0 || n > 2000 {
		return nil, badField("bad_params", "accounts")
	}
	var info xfer.RemoteInfo
	_ = json.Unmarshal([]byte(x.Info), &info)
	type item struct {
		kind, name, payload, transfer string
	}
	var items []item
	for _, n := range in.Packages {
		i := slices.IndexFunc(info.Packages, func(p map[string]string) bool { return p["name"] == n })
		if i < 0 {
			return nil, badField("not_found", "packages")
		}
		b, _ := json.Marshal(info.Packages[i])
		items = append(items, item{"package", n, string(b), "none"})
	}
	for _, n := range in.Configs {
		if n != "easyapache" && n != "hulk" {
			return nil, badField("bad_params", "configs")
		}
		items = append(items, item{"config", n, "{}", "none"})
	}
	var opt XferSessionOpts
	_ = json.Unmarshal([]byte(x.Options), &opt)
	names := map[string]bool{}
	for _, a := range in.Accounts {
		if !slices.ContainsFunc(info.Accounts, func(x xfer.RemoteAccount) bool { return x.Username == a.Username }) {
			return nil, badField("not_found", "accounts")
		}
		if a.NewName == a.Username {
			a.NewName = ""
		}
		to := cmpOr(a.NewName, a.Username)
		if _, err := xfer.PackCommand(to, xfer.PackOptions{}); err != nil || names[to] {
			return nil, badField("invalid_username", "accounts")
		}
		names[to] = true
		a.Options.Archive, a.PackedAt = "", 0
		if opt.Restricted {
			a.Options.Restricted = true
		}
		if err := s.xferOptions(ctx, &a.Options); err != nil {
			return nil, err
		}
		b, _ := json.Marshal(a)
		items = append(items, item{"account", a.Username, string(b), "pending"})
	}
	err = s.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE xfer_sessions SET state='running', started_at=? WHERE id=? AND state='pending'`, s.Now().Unix(), x.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict("xfer_session_over")
		}
		for _, i := range items {
			if _, err := tx.ExecContext(ctx, `INSERT INTO xfer_items(session_id,kind,name,payload,transfer) VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`, x.ID, i.kind, i.name, i.payload, i.transfer); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if _, err := s.Jobs().Enqueue(ctx, jobs.Spec{Kind: jobXferSession, ActorID: userOf(r).ID, Payload: map[string]string{"id": x.ID}}); err != nil {
		_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_sessions SET state='aborted', finished_at=? WHERE id=?`, s.Now().Unix(), x.ID)
		return nil, err
	}
	s.audit(r, "xfer.copy", x.Host, x.ID+": "+strconv.Itoa(len(items))+" items", true)
	return map[string]any{"id": x.ID}, nil
}

func (s *Server) xferSessionSteer(_ http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	x, err := s.xferSessionOf(ctx, chi.URLParam(r, "sid"))
	if err != nil {
		return nil, err
	}
	what := chi.URLParam(r, "what")
	from, to := "running", "paused"
	switch what {
	case "resume":
		from, to = "paused", "running"
	case "abort":
		to = "aborting"
		if x.State == "paused" {
			from = "paused"
		}
	}
	if x.State == "pending" && what == "abort" { // nothing was begun
		s.xferForget(ctx, x.SecretName)
		_, err := s.Store.DB.ExecContext(ctx, `DELETE FROM xfer_sessions WHERE id=? AND state='pending'`, x.ID)
		return nil, err
	}
	res, err := s.Store.DB.ExecContext(ctx, `UPDATE xfer_sessions SET state=? WHERE id=? AND state=?`, to, x.ID, from)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, conflict("xfer_session_over")
	}
	act := "xfer.session_pause"
	switch what {
	case "resume":
		act = "xfer.session_resume"
	case "abort":
		act = "xfer.session_abort"
	}
	s.audit(r, act, x.Host, x.ID, true)
	return nil, nil
}

func (s *Server) xferSessionLog(_ http.ResponseWriter, r *http.Request) (any, error) {
	q := r.URL.Query()
	l, err := store.Select[xferItem](r.Context(), s.Store.DB, `SELECT * FROM xfer_items WHERE id=? AND session_id=?`, q.Get("item"), chi.URLParam(r, "sid"))
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, notFound()
	}
	phase := q.Get("phase")
	if phase != "transfer" {
		phase = "restore"
	}
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	order, limit := "", 5000
	if q.Get("tail") == "1" {
		order, limit = " DESC", 40
	}
	lines, err := store.Select[xferLine](r.Context(), s.Store.DB, `SELECT id, level, indent, text, at FROM xfer_lines WHERE item_id=? AND phase=? AND id>? ORDER BY id`+order+` LIMIT ?`, l[0].ID, phase, after, limit)
	if err != nil {
		return nil, err
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].ID < lines[j].ID })
	return map[string]any{"item": l[0], "lines": append([]xferLine{}, lines...)}, nil
}

// ---- the log of an item -----------------------------------------------------------------

type xferSay struct{}

// xferLogger writes lines of one phase of an item.
type xferLogger struct {
	s     *Server
	item  int64
	phase string
	head  string
	pct   int
}

func (l *xferLogger) line(level string, indent int, text string) {
	if l == nil {
		return
	}
	for _, t := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		_, _ = l.s.Store.DB.Exec(`INSERT INTO xfer_lines(item_id,phase,level,indent,text,at) VALUES(?,?,?,?,?,?)`, l.item, l.phase, level, indent, trunc(t, 2000), time.Now().Unix())
	}
}

func (l *xferLogger) progress(pct int) {
	if l == nil || pct <= l.pct {
		return
	}
	l.pct = pct
	_, _ = l.s.Store.DB.Exec(`UPDATE xfer_items SET `+l.phase+`_pct=? WHERE id=?`, min(pct, 100), l.item)
}

// xferSections are the headings of a restore, in its order, and how much of
// it is done when they begin.
var xferSections = map[string]struct {
	name string
	pct  int
}{
	"package": {"Package", 5}, "account": {"Account", 10}, "php": {"Domains", 20}, "domain": {"Domains", 20}, "dns": {"DNS zones", 30}, "dkim": {"DKIM keys", 33}, "home": {"Home directory", 35},
	"database": {"Databases", 60}, "database_user": {"Database users", 72}, "postgresql": {"PostgreSQL", 75}, "postgresql_user": {"PostgreSQL", 75}, "ftp": {"FTP accounts", 78},
	"mailbox": {"Email accounts", 80}, "forwarder": {"Forwarders", 86}, "autoresponder": {"Autoresponders", 88}, "filter": {"Email filters", 89}, "mailing_list": {"Mailing lists", 90},
	"ssl": {"SSL certificates", 92}, "cron": {"Cron jobs", 96}, "reseller": {"Reseller privileges", 97}, "suspend": {"Suspension", 97}, "live": {"Live Transfer", 98},
}

// part begins a section of a restore.
func (l *xferLogger) part(p string) {
	if l == nil {
		return
	}
	x := xferSections[p]
	if x.name == "" {
		x.name = p
	}
	if x.name != l.head {
		l.head = x.name
		l.line("head", 0, x.name)
	}
	l.progress(x.pct)
}

func (l *xferLogger) step(st XferStep) {
	if l == nil {
		return
	}
	l.part(st.Part)
	text := st.Item
	if st.Detail != "" {
		text = strings.TrimPrefix(text+": "+st.Detail, ": ")
	}
	switch st.Status {
	case "ok":
		l.line("ok", 1, cmpOr(text, "Done"))
	case "failed":
		l.line("error", 1, "Failed: "+text)
	case "skipped":
		l.line("", 1, "Skipped: "+text)
	default:
		l.line("warn", 1, text)
	}
}

func xferLoggerOf(ctx context.Context) *xferLogger {
	l, _ := ctx.Value(xferSay{}).(*xferLogger)
	return l
}

// ---- the job ----------------------------------------------------------------------------

func (s *Server) xferState(id string) (st string) {
	_ = s.Store.DB.QueryRow(`SELECT state FROM xfer_sessions WHERE id=?`, id).Scan(&st)
	return st
}

func (s *Server) runXferSession(ctx context.Context, j *jobs.Job) (any, error) {
	var pl struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	x, err := s.xferSessionOf(ctx, pl.ID)
	if err != nil {
		return nil, err
	}
	db := s.Store.DB
	// after a restart of the panel fetches and restores begin again
	if list, err := store.Select[xferItem](ctx, db, `SELECT * FROM xfer_items WHERE session_id=? AND restore='running'`, x.ID); err == nil {
		for _, i := range list {
			s.xferRestoreAgain(ctx, &i)
		}
	}
	_, _ = db.ExecContext(ctx, `UPDATE xfer_items SET transfer='pending', transfer_pct=0 WHERE session_id=? AND transfer='running'`, x.ID)
	var opt XferSessionOpts
	_ = json.Unmarshal([]byte(x.Options), &opt)
	var info xfer.RemoteInfo
	_ = json.Unmarshal([]byte(x.Info), &info)
	at, lg, lerr := s.xferLoginOf(ctx, x)

	began := time.Now()
	fctx, stopFetch := context.WithCancel(ctx)
	defer stopFetch()
	go func() { // an abort ends what is being fetched
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-fctx.Done():
				return
			case <-t.C:
				if s.xferState(x.ID) == "aborting" {
					stopFetch()
					return
				}
			}
		}
	}()
	// proceed waits while the session is paused; false = nothing more is begun
	proceed := func() bool {
		for {
			if time.Since(began) > xferSessionTurn {
				return false
			}
			switch s.xferState(x.ID) {
			case "running":
				return ctx.Err() == nil
			case "paused":
				select {
				case <-ctx.Done():
					return false
				case <-time.After(time.Second):
				}
			default:
				return false
			}
		}
	}
	var mu sync.Mutex
	take := func(where, set string) *xferItem {
		mu.Lock()
		defer mu.Unlock()
		l, err := store.Select[xferItem](ctx, db, `SELECT * FROM xfer_items WHERE session_id=? AND `+where+` ORDER BY id LIMIT 1`, x.ID)
		if err != nil || len(l) == 0 {
			return nil
		}
		if _, err := db.ExecContext(ctx, `UPDATE xfer_items SET `+set+` WHERE id=?`, l[0].ID); err != nil {
			return nil
		}
		return &l[0]
	}
	var fetchers, restorers sync.WaitGroup
	fetched := make(chan struct{})
	for range max(opt.Transfers, 1) {
		fetchers.Add(1)
		go func() {
			defer fetchers.Done()
			for proceed() {
				i := take(`transfer='pending'`, `transfer='running'`)
				if i == nil {
					return
				}
				s.xferFetchItem(fctx, x, i, at, lg, lerr, opt)
			}
		}()
	}
	go func() { fetchers.Wait(); close(fetched) }()
	for range max(opt.Restores, 1) {
		restorers.Add(1)
		go func() {
			defer restorers.Done()
			for over := false; ; {
				if !proceed() {
					return
				}
				// packages and settings first, the accounts need them
				if i := take(`restore='pending' AND transfer IN ('ok','none') AND NOT (kind='account' AND EXISTS (SELECT 1 FROM xfer_items o WHERE o.session_id=xfer_items.session_id AND o.kind<>'account' AND o.restore IN ('pending','running')))`, `restore='running'`); i != nil {
					s.xferRestoreItem(ctx, x, i, j.OwnerID, &info, at, lg)
					over = false
					continue
				}
				if over && s.count(`SELECT COUNT(*) FROM xfer_items WHERE session_id=? AND restore IN ('pending','running') AND transfer IN ('ok','none')`, x.ID) == 0 {
					return
				}
				select {
				case <-fetched:
					over = true
				case <-time.After(500 * time.Millisecond):
				}
				if over {
					time.Sleep(200 * time.Millisecond)
				}
			}
		}()
	}
	restorers.Wait()
	<-fetched
	if ctx.Err() != nil { // the panel stops; the job goes on after its start
		return nil, jobs.ErrStopped
	}
	end := "completed"
	switch s.xferState(x.ID) {
	case "running", "paused":
		if s.count(`SELECT COUNT(*) FROM xfer_items WHERE session_id=? AND restore='pending'`, x.ID) > 0 {
			return nil, jobs.ErrStopped // the turn is over
		}
	default:
		end = "aborted"
	}
	left, _ := store.Select[xferItem](ctx, db, `SELECT * FROM xfer_items WHERE session_id=? AND restore='pending'`, x.ID)
	for _, i := range left {
		if s.xferMade(i.ID) { // begun before the panel was restarted
			(&xferLogger{s: s, item: i.ID, phase: "restore"}).line("error", 0, "Aborted. The account is not complete; the archive “"+i.Archive+"” stays on this server.")
			_, _ = db.ExecContext(ctx, `UPDATE xfer_items SET restore='failed', restore_pct=100 WHERE id=?`, i.ID)
			continue
		}
		s.xferDrop(ctx, i.Archive)
	}
	_, _ = db.ExecContext(ctx, `UPDATE xfer_items SET transfer='aborted' WHERE session_id=? AND transfer='pending'`, x.ID)
	_, _ = db.ExecContext(ctx, `UPDATE xfer_items SET restore='aborted' WHERE session_id=? AND restore='pending'`, x.ID)
	s.xferForget(ctx, x.SecretName)
	_, err = db.ExecContext(ctx, `UPDATE xfer_sessions SET state=?, secret_name='', info='{}', finished_at=? WHERE id=?`, end, s.Now().Unix(), x.ID)
	return map[string]any{"id": x.ID, "state": end}, err
}

const xferAgainText = "The panel was restarted during this restore; it begins again."

// xferMade reports whether this restore has got as far as making the account.
// Nothing of that name was here then, or it was to be overwritten.
func (s *Server) xferMade(item int64) bool {
	return s.count(`SELECT COUNT(*) FROM xfer_lines WHERE item_id=? AND phase='restore' AND text LIKE 'Making the account %'`, item) > 0
}

// xferRestoreAgain queues a restore that the end of the panel interrupted. The
// archive is still here, so what was made by half is made anew.
func (s *Server) xferRestoreAgain(ctx context.Context, i *xferItem) {
	log := &xferLogger{s: s, item: i.ID, phase: "restore"}
	if s.count(`SELECT COUNT(*) FROM xfer_lines WHERE item_id=? AND text=?`, i.ID, xferAgainText) >= 2 {
		log.line("error", 0, "The panel stopped three times during this restore. The archive “"+i.Archive+"” stays on this server.")
		_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_items SET restore='failed', restore_pct=100 WHERE id=?`, i.ID)
		return
	}
	if i.Kind == "account" && s.xferMade(i.ID) {
		var in XferItemReq
		if json.Unmarshal([]byte(i.Payload), &in) == nil {
			in.Options.Overwrite = true
			b, _ := json.Marshal(in)
			_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_items SET payload=? WHERE id=?`, string(b), i.ID)
		}
	}
	// what failed only because the panel stopped is no result
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_lines SET level='' WHERE item_id=? AND phase='restore' AND level IN ('warn','error')`, i.ID)
	log.line("head", 0, xferAgainText)
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_items SET restore='pending', restore_pct=0 WHERE id=?`, i.ID)
}

func (s *Server) xferDrop(ctx context.Context, archive string) {
	if archive != "" {
		_ = s.Agent.Call(context.WithoutCancel(ctx), rpc.MXferDelete, rpc.XferArchiveRef{Archive: archive}, &rpc.Empty{})
	}
}

var reXferPct = regexp.MustCompile(`^\.\.\.(\d{1,3}) % @`)

func (s *Server) xferFetchItem(ctx context.Context, x *xferSession, i *xferItem, at xferReach, lg xferLogin, lerr error, opt XferSessionOpts) {
	log := &xferLogger{s: s, item: i.ID, phase: "transfer"}
	done := func(state string, bytes int64) {
		_, _ = s.Store.DB.Exec(`UPDATE xfer_items SET transfer=?, transfer_pct=100, bytes=? WHERE id=?`, state, bytes, i.ID)
		if state != "ok" {
			_, _ = s.Store.DB.Exec(`UPDATE xfer_items SET restore='aborted' WHERE id=?`, i.ID)
		}
	}
	var in XferItemReq
	_ = json.Unmarshal([]byte(i.Payload), &in)
	log.line("", 0, "Transfer of the account “"+i.Name+"” from “"+x.Host+"”.")
	if lerr != nil {
		log.line("error", 0, "The login of the other server cannot be read: "+errCode(lerr))
		done("failed", 0)
		return
	}
	archive := "copy-" + x.ID + "-" + strconv.FormatInt(i.ID, 10) + "-" + i.Name + ".tar.gz"
	s.xferDrop(ctx, archive) // of an earlier try
	_, _ = s.Store.DB.Exec(`UPDATE xfer_items SET archive=? WHERE id=?`, archive, i.ID)
	log.line("", 0, "The other server packs the account ...")
	log.progress(2)
	var off int64
	follow := func(ctx context.Context) {
		var out rpc.XferLogResult
		for s.Agent.Call(ctx, rpc.MXferLog, rpc.XferLog{Archive: archive, Offset: off}, &out) == nil && out.Next > off {
			off = out.Next
			pct := 0
			for _, l := range strings.Split(strings.TrimRight(out.Text, "\n"), "\n") {
				if l = strings.TrimRight(l, "\r "); l == "" || strings.HasPrefix(l, "XPDIR ") || l == "XPNONE" || strings.HasPrefix(l, "XPAT ") || strings.HasPrefix(l, "XPSUM ") {
					continue
				}
				if m := reXferPct.FindStringSubmatch(l); m != nil {
					pct, _ = strconv.Atoi(m[1])
				}
				log.line("remote", 0, l)
			}
			if pct > 0 {
				log.progress(50 + pct/2)
			} else {
				log.progress(min(log.pct+1, 49))
			}
		}
	}
	over, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-over:
				return
			case <-t.C:
				follow(ctx)
			}
		}
	}()
	var res rpc.XferFetchResult
	err := s.Agent.Call(ctx, rpc.MXferFetch, rpc.XferFetch{Remote: at.Remote, Secret: lg.Secret, RootSecret: lg.Root, Archive: archive, AllowPrivate: at.AllowPrivate, MaxBytes: xferMaxFetchBytes, Pack: i.Name,
		Compressed: opt.Compressed, PackOptions: xfer.PackOptions{SkipHome: in.Options.SkipHome, LowPriority: opt.LowPriority}}, &res)
	close(over)
	<-ended
	follow(context.WithoutCancel(ctx))
	switch {
	case ctx.Err() != nil:
		s.xferDrop(ctx, archive)
		if s.xferState(x.ID) != "aborting" { // the panel stops: fetched again later
			_, _ = s.Store.DB.Exec(`UPDATE xfer_items SET transfer='pending', transfer_pct=0 WHERE id=?`, i.ID)
			return
		}
		log.line("error", 0, "The transfer was aborted.")
		done("aborted", 0)
	case err != nil:
		s.xferDrop(ctx, archive)
		log.line("error", 0, "The transfer failed: "+trunc(err.Error(), 600))
		done("failed", 0)
	default:
		if res.At > 0 {
			in.PackedAt = res.At
			b, _ := json.Marshal(in)
			_, _ = s.Store.DB.Exec(`UPDATE xfer_items SET payload=? WHERE id=?`, string(b), i.ID)
		}
		log.line("ok", 0, "Success.")
		done("ok", res.Bytes)
	}
}

func (s *Server) xferRestoreItem(ctx context.Context, x *xferSession, i *xferItem, actor int64, info *xfer.RemoteInfo, at xferReach, lg xferLogin) {
	log := &xferLogger{s: s, item: i.ID, phase: "restore"}
	ctx = context.WithValue(ctx, xferSay{}, log)
	var err error
	switch i.Kind {
	case "package":
		log.line("", 0, "Copy of the package “"+i.Name+"”.")
		err = s.xferTakePackage(ctx, actor, i, log)
	case "config":
		err = s.xferTakeConfig(ctx, actor, i.Name, info, log)
	default:
		err = s.xferTakeAccount(ctx, actor, x, i, info, at, lg, log)
	}
	if ctx.Err() != nil { // the panel stops: see xferRestoreAgain
		return
	}
	state := "ok"
	if err != nil {
		state = "failed"
		log.line("error", 0, "Failed: "+errCode(err))
	} else if s.count(`SELECT COUNT(*) FROM xfer_lines WHERE item_id=? AND phase='restore' AND level IN ('warn','error')`, i.ID) > 0 {
		state = "warnings"
	}
	if err == nil {
		log.line("ok", 0, "Success.")
	}
	_, _ = s.Store.DB.Exec(`UPDATE xfer_items SET restore=?, restore_pct=100 WHERE id=?`, state, i.ID)
}

func (s *Server) xferTakeAccount(ctx context.Context, actor int64, x *xferSession, i *xferItem, info *xfer.RemoteInfo, at xferReach, lg xferLogin, log *xferLogger) error {
	var in XferItemReq
	if err := json.Unmarshal([]byte(i.Payload), &in); err != nil {
		return err
	}
	in.Options.Archive, in.Options.Rename = i.Archive, in.NewName
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	log.line("", 0, "Restore of the account “"+i.Name+"”.")
	if in.NewName != "" {
		log.line("", 0, "New user name: "+in.NewName)
	}
	over := yes(in.Options.Overwrite)
	if in.Options.Overwrite && !in.Options.Merge {
		over = "yes, with delete"
	}
	log.line("", 0, "Overwrite an account of the same name: "+over)
	log.line("", 0, "Live Transfer: "+yes(in.Options.Live))
	log.line("", 0, "Update the DNS zones: "+yes(!in.Options.SkipDNS))
	log.line("", 0, "Restricted Restore: "+yes(in.Options.Restricted))
	log.line("", 0, "Dedicated IP address: "+yes(in.Options.DedicatedIP != nil && *in.Options.DedicatedIP))
	job := x.ID + ":" + strconv.FormatInt(i.ID, 10)
	_, _ = s.Store.DB.Exec(`DELETE FROM xfer_runs WHERE job_id=?`, job) // of a restore that begins again
	s.xferRecord(ctx, "copy", i.Archive, xfer.FormatCPanel, cmpOr(in.NewName, i.Name), job, actor)
	_, _ = s.Store.DB.Exec(`UPDATE xfer_runs SET status='running', item_id=? WHERE job_id=?`, i.ID, job)
	rep, err := s.xferDoImport(ctx, actor, in.Options)
	if ctx.Err() != nil { // the panel stops
		return ctx.Err()
	}
	if rep == nil {
		rep = &XferReport{Steps: []XferStep{}}
	}
	for _, c := range rep.Conflicts {
		log.line("error", 1, "Already on this server: "+c.Kind+" "+c.Value)
	}
	if err != nil {
		rep.Steps = append(rep.Steps, XferStep{Part: "import", Item: i.Name, Status: "failed", Detail: errCode(err)})
		if re := (*rpc.Error)(nil); errors.As(err, &re) && re.Message != "" {
			log.line("error", 1, trunc(re.Message, 300))
		}
		s.xferFinish(ctx, job, "failed", rep)
		if s.xferMade(i.ID) {
			log.line("", 0, "The archive “"+i.Archive+"” stays on this server. Remove the unfinished account and restore it from there.")
		} else {
			s.xferDrop(ctx, i.Archive)
		}
		return err
	}
	k := slices.IndexFunc(info.Accounts, func(a xfer.RemoteAccount) bool { return a.Username == i.Name })
	if k >= 0 && !in.Options.SkipReseller && !in.Options.Restricted {
		if u, err := s.userByID(ctx, rep.AccountID); err == nil {
			s.xferReseller(ctx, actor, &u, &info.Accounts[k], rep)
		}
	}
	if n := len(rep.owned.accounts) + len(rep.owned.packages); n > 0 {
		rep.add("reseller", i.Name, "action_required", strconv.Itoa(len(rep.owned.accounts))+" accounts and "+strconv.Itoa(len(rep.owned.packages))+" packages this reseller had here belong to root now, because it is no reseller any more")
	}
	if k >= 0 && info.Accounts[k].Suspended {
		u, err := s.userByID(ctx, rep.AccountID)
		if err == nil {
			err = s.SetSuspended(ctx, &u, true, "Suspended on the other server")
		}
		if err != nil {
			rep.add("suspend", u.Username, "failed", errCode(err))
		} else {
			rep.add("suspend", u.Username, "ok", "suspended, as on the other server")
		}
	}
	if k >= 0 && in.Options.Live {
		s.xferLive(ctx, x, i, &in, &info.Accounts[k], at, lg, rep)
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	for _, w := range rep.Warnings {
		log.line("warn", 0, w)
	}
	for _, n := range rep.Unsupported {
		log.line("", 0, "Not taken over: "+n.Part+" ("+n.Reason+")")
	}
	s.xferFinish(ctx, job, "done", rep)
	s.compatRestored(rep.Username)
	if in.Options.KeepArchive {
		log.line("", 0, "The archive “"+i.Archive+"” stays on this server.")
	} else {
		log.line("", 0, "Removing the copied archive “"+i.Archive+"” ...")
		s.xferDrop(ctx, i.Archive)
	}
	return nil
}

// xferTakePackage makes a package of the other server here.
func (s *Server) xferTakePackage(ctx context.Context, actor int64, i *xferItem, log *xferLogger) error {
	p := map[string]string{}
	if err := json.Unmarshal([]byte(i.Payload), &p); err != nil {
		return err
	}
	if s.count(`SELECT COUNT(*) FROM packages WHERE name=?`, i.Name) > 0 {
		log.line("warn", 1, "A package with this name is on this server; it was not changed.")
		return nil
	}
	lim := func(k string) Limit {
		n, err := strconv.ParseInt(strings.TrimSpace(p[k]), 10, 64)
		if err != nil || n < 0 || n == 0 && (k == "QUOTA" || k == "BWLIMIT" || k == "MAX_EMAILACCT_QUOTA" || k == "MAX_EMAIL_PER_HOUR") {
			return LimitOf(Unlimited)
		}
		return LimitOf(n)
	}
	list := p["FEATURELIST"]
	if list != "" && list != "default" && s.count(`SELECT COUNT(*) FROM feature_lists WHERE name=?`, list) == 0 {
		log.line("warn", 1, "The feature list “"+list+"” is not on this server; the package uses “default”.")
		list = ""
	}
	u, err := s.userByID(ctx, actor)
	if err != nil {
		return err
	}
	shell := "none"
	if p["HASSHELL"] == "y" {
		shell = "jailed"
	}
	req := PackageReq{Name: i.Name, DiskMB: lim("QUOTA"), BandwidthMB: lim("BWLIMIT"), MaxDomains: lim("MAXADDON"), MaxSubdomains: lim("MAXSUB"), MaxAliases: lim("MAXPARK"), MaxEmail: lim("MAXPOP"),
		MaxDB: lim("MAXSQL"), MaxFTP: lim("MAXFTP"), MaxLists: lim("MAXLST"), MailQuotaMB: lim("MAX_EMAILACCT_QUOTA"), HourlyMail: lim("MAX_EMAIL_PER_HOUR"),
		CPUPercent: LimitOf(Unlimited), MemoryMB: LimitOf(Unlimited), MaxTasks: LimitOf(Unlimited), Shell: shell, DedicatedIP: p["IP"] == "y", FeatureList: list}
	if _, err := s.createPackage(nil, asUser(ctx, &u, req)); err != nil {
		return err
	}
	log.line("ok", 1, "The package was made with its limits.")
	return nil
}

func (s *Server) xferTakeConfig(ctx context.Context, actor int64, name string, info *xfer.RemoteInfo, log *xferLogger) error {
	u, err := s.userByID(ctx, actor)
	if err != nil {
		return err
	}
	if name == "hulk" {
		log.line("", 0, "Copy of the address lists of the brute-force protection.")
		for _, l := range [][2]string{{"white", "allow"}, {"black", "deny"}} {
			var b strings.Builder
			for ip, note := range info.Hulk[l[0]] {
				b.WriteString(ip + " # " + strings.ReplaceAll(note, "\n", " ") + "\n")
			}
			if b.Len() == 0 {
				log.line("", 1, "The list “"+l[1]+"” is empty there.")
				continue
			}
			r := asUser(ctx, &u, BruteAddReq{Lines: b.String()})
			rc := chi.NewRouteContext()
			rc.URLParams.Add("list", l[1])
			out, err := s.bruteAdd(nil, r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc)))
			if err != nil {
				log.line("error", 1, "The list “"+l[1]+"” was not taken over: "+errCode(err))
				continue
			}
			m, _ := out.(map[string]any)
			log.line("ok", 1, fmt.Sprintf("%v addresses are on the list “%s” now.", m["added"], l[1]))
			if bad, _ := m["refused"].([]string); len(bad) > 0 {
				log.line("warn", 1, "Not valid: "+strings.Join(bad, ", "))
			}
		}
		return nil
	}
	log.line("", 0, "Installation of the EasyApache packages the other server has.")
	miss, _ := s.xferEAMissing(ctx, info)
	if len(miss) == 0 {
		log.line("ok", 1, "Every package is installed already.")
		return nil
	}
	log.line("", 1, strings.Join(miss, " "))
	if err := s.Agent.Call(ctx, rpc.MEA4Apply, rpc.EA4Change{Install: miss, Remove: []string{}, Fit: true}, nil); err != nil {
		return err
	}
	for begin := time.Now(); ; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
		var st rpc.EA4State
		if err := s.Agent.Call(ctx, rpc.MEA4State, rpc.Empty{}, &st); err != nil || st.Running {
			if time.Since(begin) > 2*time.Hour {
				return conflict("ea4_running")
			}
			log.progress(min(log.pct+1, 95))
			continue
		}
		l := strings.Split(strings.TrimSpace(st.Log), "\n")
		log.line("remote", 1, strings.Join(l[max(0, len(l)-200):], "\n"))
		if st.Result != "ok" {
			return conflict("action_failed")
		}
		log.line("ok", 1, strconv.Itoa(len(miss))+" packages are installed.")
		return nil
	}
}
