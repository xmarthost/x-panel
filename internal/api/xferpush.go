// SPDX-License-Identifier: Apache-2.0

package api

// Account transfers, third part: archives a WHM server restores, sending
// accounts to another server, and the servers linked with the Transfer Tool.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/xfer"
)

const (
	jobXferPush = "xfer.push"
	xferMaxPush = 5000 // a whole server at once; they wait their turn
)

type XferPushReq struct {
	Server    XferRemoteReq `json:"server"`
	Accounts  []string      `json:"accounts"`
	Overwrite bool          `json:"overwrite"` // replace an account of the same name there
}

type xferServer struct {
	ID           int64  `db:"id" json:"id"`
	Host         string `db:"host" json:"host"`
	Port         int    `db:"port" json:"port"`
	User         string `db:"user" json:"user"`
	Auth         string `db:"auth" json:"auth"`
	AllowPrivate bool   `db:"allow_private" json:"allow_private"`
	SecretName   string `db:"secret_name" json:"-"`
	CreatedAt    int64  `db:"created_at" json:"created_at"`
}

func (s *Server) mountXferPush(r chi.Router) {
	s.opPermReauth(r, rbac.XferWrite, "POST", "/admin/xfer/remote/push", "transfer", "Transfer Tool: send accounts to another server, which restores them (one job each)", XferPushReq{}, s.h(s.xferPush))
	s.opPerm(r, rbac.XferWrite, "POST", "/admin/xfer/remote/push/stop", "transfer", "Transfer Tool: do not send the accounts that still wait; those on their way are finished", nil, s.h(s.xferPushStop))
	s.opPerm(r, rbac.XferRead, "GET", "/admin/xfer/servers", "transfer", "Transfer Tool: the linked servers", nil, s.h(s.xferServers))
	s.opPermReauth(r, rbac.XferWrite, "POST", "/admin/xfer/servers", "transfer", "Transfer Tool: link a server after a test connection (the password or key is kept encrypted)", XferRemoteReq{}, s.h(s.xferServerAdd))
	s.opPerm(r, rbac.XferWrite, "DELETE", "/admin/xfer/servers/{id}", "transfer", "Transfer Tool: forget a linked server and its password", nil, s.h(s.xferServerDelete))
	s.Jobs().Register(jobXferPush, s.runXferPush)
	s.Jobs().Long(jobXferPush)
}

// xferServerOf completes a request that names a linked server.
func (s *Server) xferServerOf(ctx context.Context, q *XferRemoteReq) (xfer.Remote, error) {
	if q.ServerID != 0 {
		l, err := store.Select[xferServer](ctx, s.Store.DB, `SELECT * FROM xfer_servers WHERE id=?`, q.ServerID)
		if err != nil {
			return xfer.Remote{}, err
		}
		if len(l) == 0 {
			return xfer.Remote{}, notFound()
		}
		st, ok := s.secretsUsable()
		if !ok {
			return xfer.Remote{}, conflict("secrets_unavailable")
		}
		sec, err := st.Get(ctx, l[0].SecretName)
		if err != nil {
			return xfer.Remote{}, err
		}
		x := l[0]
		*q = XferRemoteReq{ServerID: x.ID, Host: x.Host, Port: x.Port, User: x.User, Auth: x.Auth, AllowPrivate: x.AllowPrivate, Secret: string(sec)}
	}
	return q.remote()
}

func (s *Server) xferServers(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[xferServer](r.Context(), s.Store.DB, `SELECT * FROM xfer_servers ORDER BY host, port, user`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"servers": append([]xferServer{}, l...)}, nil
}

func (s *Server) xferServerAdd(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferRemoteReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.ServerID, in.Host = 0, strings.ToLower(strings.TrimSpace(in.Host))
	rem, err := in.remote()
	if err != nil {
		return nil, err
	}
	st, ok := s.secretsUsable()
	if !ok {
		return nil, conflict("secrets_unavailable")
	}
	var res xfer.RemoteInfo
	if err := s.agentCall(r, rpc.MXferRemote, rpc.XferRemote{Remote: rem, Secret: in.Secret, AllowPrivate: in.AllowPrivate}, &res); err != nil {
		s.audit(r, "xfer.server_link", rem.User+"@"+rem.Host, "", false)
		return nil, err
	}
	name := "xfer.server." + xferToken(8)
	if err := st.Put(r.Context(), name, []byte(in.Secret)); err != nil {
		return nil, err
	}
	old, _ := store.Select[xferServer](r.Context(), s.Store.DB, `SELECT * FROM xfer_servers WHERE host=? AND port=? AND user=?`, in.Host, in.Port, in.User)
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO xfer_servers(host,port,user,auth,allow_private,secret_name,created_at) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(host,port,user) DO UPDATE SET auth=excluded.auth, allow_private=excluded.allow_private, secret_name=excluded.secret_name`,
		in.Host, in.Port, in.User, in.Auth, boolInt(in.AllowPrivate), name, s.Now().Unix()); err != nil {
		_ = st.Delete(context.WithoutCancel(r.Context()), name)
		return nil, err
	}
	for _, o := range old {
		_ = st.Delete(r.Context(), o.SecretName)
	}
	s.audit(r, "xfer.server_link", rem.User+"@"+rem.Host, "", true)
	return map[string]any{"accounts": len(res.Accounts)}, nil
}

func (s *Server) xferServerDelete(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[xferServer](r.Context(), s.Store.DB, `SELECT * FROM xfer_servers WHERE id=?`, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, notFound()
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM xfer_servers WHERE id=?`, l[0].ID); err != nil {
		return nil, err
	}
	if st, ok := s.secretsUsable(); ok {
		_ = st.Delete(r.Context(), l[0].SecretName)
	}
	s.audit(r, "xfer.server_unlink", l[0].User+"@"+l[0].Host, "", true)
	return nil, nil
}

// The commands /scripts/pkgacct and /scripts/restorepkg of this server; other
// servers run them over SSH to fetch or bring an account. Only root on this
// machine gets here.
func compatRoot(c *compatCall) error {
	if uid, ok := c.r.Context().Value(compatPeer{}).(int64); !ok || uid != 0 {
		return forbidden()
	}
	return nil
}

func whmPkgacct(c *compatCall) (any, error) {
	if err := compatRoot(c); err != nil {
		return nil, err
	}
	l, err := store.Select[store.User](c.r.Context(), c.s.Store.DB, `SELECT * FROM users WHERE username=? AND role IN ('user','reseller') AND system_user=1`, c.arg("user"))
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, badField("not_found", "user")
	}
	u := l[0]
	archive := "pkg-" + xferToken(8) + "-" + u.Username + ".tar.gz"
	id, err := c.s.Jobs().Enqueue(c.r.Context(), jobs.Spec{Kind: jobXferExport, ActorID: userOf(c.r).ID, Payload: xferExportPayload{UserID: u.ID, Archive: archive, Root: "cpmove-" + u.Username, SkipHome: c.arg("skiphomedir") == "1", Log: c.arg("log") == "1"}})
	if err != nil {
		return nil, err
	}
	c.s.xferRecord(c.r.Context(), "export", "cpmove-"+u.Username+".tar.gz", xfer.FormatCPanel, u.Username, id, userOf(c.r).ID)
	c.s.audit(c.r, "xfer.export", u.Username, "job "+id, true)
	return map[string]any{"job": id, "archive": archive}, nil
}

func whmRestorepkg(c *compatCall) (any, error) {
	if err := compatRoot(c); err != nil {
		return nil, err
	}
	out, err := c.s.xferImport(nil, asUser(c.r.Context(), userOf(c.r), XferImportReq{Archive: c.arg("archive"), Overwrite: c.arg("force") == "1", MakePackage: true, ARecords: "all"}))
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return map[string]any{"job": m["job_id"]}, nil
}

// whmJob says how far a job of the two is; the report comes with the end.
func whmJob(c *compatCall) (any, error) {
	if err := compatRoot(c); err != nil {
		return nil, err
	}
	l, err := store.Select[struct {
		Status string `db:"status"`
		Report string `db:"report"`
	}](c.r.Context(), c.s.Store.DB, `SELECT status, COALESCE(report,'') AS report FROM xfer_runs WHERE job_id=?`, c.arg("job"))
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, notFound()
	}
	rep := map[string]any{}
	_ = json.Unmarshal([]byte(l[0].Report), &rep)
	return map[string]any{"status": l[0].Status, "report": rep}, nil
}

type xferPushPayload struct {
	Remote       xfer.Remote `json:"remote"`
	SecretName   string      `json:"secret_name"`
	AllowPrivate bool        `json:"allow_private"`
	UserID       int64       `json:"user_id"`
	Username     string      `json:"username"`
	Archive      string      `json:"archive"`
	Overwrite    bool        `json:"overwrite"`
}

// xferWHMName is the name WHM gives a full backup of an account; the time
// keeps it apart from an earlier one.
func xferWHMName(user string, now time.Time) string {
	return "backup-" + now.UTC().Format("01.02.2006_15-04-05") + "_" + user + ".tar.gz"
}

func (s *Server) xferPush(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferPushReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	rem, err := s.xferServerOf(r.Context(), &in.Server)
	if err != nil {
		return nil, err
	}
	slices.Sort(in.Accounts)
	in.Accounts = slices.Compact(in.Accounts)
	if len(in.Accounts) == 0 || len(in.Accounts) > xferMaxPush {
		return nil, badField("bad_params", "accounts")
	}
	users := make([]store.User, 0, len(in.Accounts))
	for _, n := range in.Accounts {
		l, err := store.Select[store.User](r.Context(), s.Store.DB, `SELECT * FROM users WHERE username=? AND role IN ('user','reseller') AND system_user=1`, n)
		if err != nil {
			return nil, err
		}
		if _, e := xfer.PackCommand(n, xfer.PackOptions{}); len(l) == 0 || e != nil {
			return nil, badField("not_found", "accounts")
		}
		users = append(users, l[0])
	}
	st, ok := s.secretsUsable()
	if !ok {
		return nil, conflict("secrets_unavailable")
	}
	ids := map[string]string{}
	for _, u := range users {
		name := "xfer.fetch." + xferToken(8)
		if err := st.Put(r.Context(), name, []byte(in.Server.Secret)); err != nil {
			return nil, err
		}
		pl := xferPushPayload{Remote: rem, SecretName: name, AllowPrivate: in.Server.AllowPrivate, UserID: u.ID, Username: u.Username, Overwrite: in.Overwrite, Archive: xferWHMName(u.Username, time.Now())}
		id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobXferPush, ActorID: userOf(r).ID, Payload: pl})
		if err != nil {
			_ = st.Delete(context.WithoutCancel(r.Context()), name)
			return nil, err
		}
		s.xferRecord(r.Context(), "push", pl.Archive, xfer.FormatCPanel, u.Username, id, userOf(r).ID)
		ids[u.Username] = id
	}
	s.audit(r, "xfer.push", rem.User+"@"+rem.Host, trunc(strings.Join(in.Accounts, ","), 4000), true)
	return map[string]any{"jobs": ids}, nil
}

// xferPushStop takes the accounts that still wait out of the queue.
func (s *Server) xferPushStop(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[struct {
		ID      string `db:"id"`
		Payload string `db:"payload"`
	}](r.Context(), s.Store.DB, `SELECT id, payload FROM jobs WHERE kind=? AND status=?`, jobXferPush, jobs.Queued)
	if err != nil {
		return nil, err
	}
	st, ok := s.secretsUsable()
	ctx, n := context.WithoutCancel(r.Context()), 0
	for _, j := range l {
		res, err := s.Store.DB.ExecContext(ctx, `UPDATE jobs SET status=?, error='stopped' WHERE id=? AND status=?`, jobs.Failed, j.ID, jobs.Queued)
		if err != nil {
			return nil, err
		}
		if c, _ := res.RowsAffected(); c == 0 { // it has just begun
			continue
		}
		n++
		var pl xferPushPayload
		if json.Unmarshal([]byte(j.Payload), &pl) == nil && ok {
			_ = st.Delete(ctx, pl.SecretName)
		}
		s.xferFinish(ctx, j.ID, "failed", map[string]any{"error": "xfer_push_stopped"})
	}
	s.audit(r, "xfer.push_stop", fmt.Sprint(n), "", true)
	return map[string]any{"stopped": n}, nil
}

func (s *Server) runXferPush(ctx context.Context, j *jobs.Job) (any, error) {
	var pl xferPushPayload
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	rep := &XferReport{Format: xfer.FormatCPanel, Username: pl.Username, Steps: []XferStep{}}
	fail := func(part string, err error) (any, error) {
		rep.add(part, pl.Remote.Host, "failed", trunc(err.Error(), 600))
		s.xferFinish(ctx, j.ID, "failed", rep)
		return rep, err
	}
	st, ok := s.secretsUsable()
	if !ok {
		return fail("push", conflict("secrets_unavailable"))
	}
	again := false
	defer func() {
		if !again {
			_ = st.Delete(context.WithoutCancel(ctx), pl.SecretName)
		}
	}()
	sec, err := st.Get(ctx, pl.SecretName)
	if err != nil {
		if ctx.Err() != nil {
			again = true
			return nil, jobs.ErrStopped
		}
		return fail("push", err)
	}
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_runs SET status='running' WHERE job_id=?`, j.ID)
	res, lists, err := s.xferDoExport(ctx, xferExportPayload{UserID: pl.UserID, Archive: pl.Archive, Root: strings.TrimSuffix(pl.Archive, ".tar.gz")})
	if ctx.Err() != nil { // the panel stops; nothing was sent yet, so it begins again after the start
		again = true
		return nil, jobs.ErrStopped
	}
	if err != nil {
		return fail("pack", err)
	}
	defer func() {
		_ = s.Agent.Call(context.WithoutCancel(ctx), rpc.MXferDelete, rpc.XferArchiveRef{Archive: pl.Archive}, &rpc.Empty{})
	}()
	rep.add("pack", pl.Archive, "ok", fmt.Sprintf("%d files, %d bytes", res.Files, res.Bytes))
	var out rpc.XferPushResult
	pctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	err = s.Agent.Call(pctx, rpc.MXferPush, rpc.XferPush{Remote: pl.Remote, Secret: string(sec), AllowPrivate: pl.AllowPrivate, Archive: pl.Archive, User: pl.Username, Overwrite: pl.Overwrite, Lists: lists}, &out)
	cancel()
	clear(sec)
	if err != nil {
		return fail("push", err)
	}
	rep.add("push", pl.Remote.Host, "ok", out.Log)
	for _, l := range lists {
		if slices.Contains(out.Notes, l.Address) {
			rep.add("mailing_list", l.Address, "action_required", "not made there; its members: "+trunc(strings.Join(l.Members, ", "), 400))
		} else {
			rep.add("mailing_list", l.Address, "ok", "")
		}
	}
	s.xferFinish(ctx, j.ID, "done", rep)
	return rep, nil
}

// xferLimits are the limits of the account's package, for an archive.
func (s *Server) xferLimits(ctx context.Context, u *store.User, man *xfer.Manifest) {
	p := s.packageOf(ctx, u)
	if p.ID == 0 {
		return
	}
	man.Account.Plan = p.Name
	man.Limits = xfer.Limitset{"disk_mb": p.DiskMB, "bandwidth_mb": p.BandwidthMB, "addon": p.MaxDomains, "sub": p.MaxSubdomains, "parked": p.MaxAliases,
		"email": p.MaxEmail, "db": p.MaxDB, "ftp": p.MaxFTP, "lists": p.MaxLists, "mail_quota_mb": p.MailQuotaMB, "hourly_mail": p.HourlyMail}
}
