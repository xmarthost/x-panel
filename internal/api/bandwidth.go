// SPDX-License-Identifier: Apache-2.0

package api

// The monthly traffic limit of accounts, the pages shown instead of a
// website, the FTP log of an account and how long its access logs are kept.

import (
	"context"
	"encoding/base64"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/templates"
)

type LogRetention struct {
	Accounts []int64 `json:"accounts"`
	Days     *int    `json:"days"` // nil = the default of the server, 0 = keep
}

type WebTemplate struct {
	Content *string `json:"content"` // nil = as delivered
}

func (s *Server) mountBandwidth(r chi.Router) {
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/bandwidth/exceeded", "accounts", "Accounts whose sites are blocked because their monthly traffic is used up", nil, s.h(s.bwExceededList))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/bandwidth/lift", "accounts", "Unblock these accounts until the end of the month", nil, s.h(s.bwLift))
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/web-templates", "server", "Pages shown instead of a website", nil, s.h(s.webTemplates))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/web-templates/{name}", "server", "Change such a page, or restore the delivered one", WebTemplate{}, s.h(s.webTemplateSet))
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/accounts/{id}/ftp-log", "accounts", "Download the FTP log of an account (gzip)", nil, s.ftpLogDownload)
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/log-retention", "stats", "How long archived access logs are kept, per account", nil, s.h(s.logRetention))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/log-retention", "stats", "Set how long archived access logs are kept", LogRetention{}, s.h(s.logRetentionSet))
}

var bwMu sync.Mutex

// ftpMonth adds up the FTP traffic of account ?1 in month ?2.
const ftpMonth = `SELECT COALESCE(SUM(h.bytes),0) FROM bw_hourly h JOIN domains hd ON hd.name=h.domain WHERE hd.user_id=?1 AND h.service='ftp' AND strftime('%Y-%m',h.hour,'unixepoch')=?2`

// bandwidthEnforce blocks accounts that used up their monthly traffic and
// opens them again in the next month or with a higher limit. id 0 = all.
func (s *Server) bandwidthEnforce(ctx context.Context, id int64) {
	bwMu.Lock()
	defer bwMu.Unlock()
	users, err := store.Select[store.User](ctx, s.Store.DB, userSelect+` WHERE u.system_user=1 AND u.status IN ('active','suspended') AND (?1=0 OR u.id=?1)`, id)
	if err != nil {
		s.Log.Warn("bandwidth limits", "err", err)
		return
	}
	month, on := s.Now().UTC().Format("2006-01"), s.tweakOn("bandwidth_enforce")
	for i := range users {
		u := &users[i]
		limit, over := s.packageOf(ctx, u).BandwidthMB, false
		if on && limit > 0 && u.BWLifted != month {
			used, err := s.monthTraffic(ctx, u.ID, month)
			if err != nil {
				s.Log.Warn("bandwidth limits", "account", u.Username, "err", err)
				continue
			}
			over = used >= limit<<20
		}
		if over == u.BWExceeded {
			continue
		}
		if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET bw_exceeded=? WHERE id=?`, over, u.ID); err != nil {
			s.Log.Warn("bandwidth limits", "account", u.Username, "err", err)
			continue
		}
		u.BWExceeded = over
		err := s.applyWeb(ctx, u)
		if err != nil { // tried again with the next run
			s.Log.Warn("bandwidth limits", "account", u.Username, "err", err)
			uctx, cancel := undoCtx(ctx)
			_, _ = s.Store.DB.ExecContext(uctx, `UPDATE users SET bw_exceeded=? WHERE id=?`, !over, u.ID)
			cancel()
		}
		action := "bandwidth.unblock"
		if over {
			action = "bandwidth.block"
		}
		s.auditSystem(action, u.Username, month, err == nil)
	}
}

// monthTraffic is what the websites and the FTP logins of an account transferred.
func (s *Server) monthTraffic(ctx context.Context, uid int64, month string) (n int64, err error) {
	err = s.Store.DB.QueryRowContext(ctx, `SELECT (SELECT COALESCE(SUM(b.bytes),0) FROM bw_daily b JOIN domains d ON d.name=b.domain WHERE d.user_id=?1 AND substr(b.day,1,7)=?2`+
		`) + (`+ftpMonth+`)`, uid, month).Scan(&n)
	return n, err
}

func (s *Server) bwExceededList(_ http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID       int64  `db:"id" json:"id"`
		Username string `db:"username" json:"username"`
		Domain   string `db:"domain" json:"domain"`
	}
	rows, err := store.Select[row](r.Context(), s.Store.DB, `SELECT id, username, primary_domain AS domain FROM users WHERE bw_exceeded=1 ORDER BY username`)
	return map[string]any{"accounts": rows, "enforced": s.tweakOn("bandwidth_enforce")}, err
}

func (s *Server) bwLift(_ http.ResponseWriter, r *http.Request) (any, error) {
	res, err := s.Store.DB.ExecContext(r.Context(), `UPDATE users SET bw_lifted=? WHERE bw_exceeded=1`, s.Now().UTC().Format("2006-01"))
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	s.bandwidthEnforce(r.Context(), 0)
	left := s.count(`SELECT COUNT(*) FROM users WHERE bw_exceeded=1`)
	s.audit(r, "bandwidth.lift", "", strconv.FormatInt(n, 10), left == 0)
	return map[string]any{"unblocked": max(n-left, 0), "failed": left}, nil
}

// ---- pages shown instead of a website -----------------------------------------

func (s *Server) pageReq(name string, content *string) rpc.WebPageReq {
	return rpc.WebPageReq{Name: name, Content: content, Company: s.Store.Get("brand_company", ""), Contact: s.Store.Get("brand_help_url", "")}
}

// fillPages puts the name of the provider into pages that an upgrade replaced.
func (s *Server) fillPages(ctx context.Context) {
	for range 10 {
		err := s.Agent.Call(ctx, rpc.MWebPages, s.pageReq("", nil), nil)
		if err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

func (s *Server) webTemplates(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.WebPages
	err := s.agentCall(r, rpc.MWebPages, s.pageReq("", nil), &out)
	return out, err
}

func (s *Server) webTemplateSet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in WebTemplate
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name := chi.URLParam(r, "name")
	if !slices.Contains(templates.Pages, name) {
		return nil, notFound()
	}
	var out rpc.WebPages
	err := s.agentCall(r, rpc.MWebPages, s.pageReq(name, in.Content), &out)
	s.audit(r, "web.template", name, "", err == nil)
	return out, err
}

// ---- FTP log --------------------------------------------------------------------

func (s *Server) ftpLogDownload(w http.ResponseWriter, r *http.Request) {
	u, err := s.visibleAccount(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	all, err := s.ftpLogins(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := rpc.FTPLogReq{User: u.Username}
	for l, o := range all {
		if o.ID == u.ID {
			p.Logins = append(p.Logins, l)
		}
	}
	doms, err := s.domainsOf(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, d := range doms {
		p.Logins = append(p.Logins, "anonymous@"+d.Name)
	}
	if len(p.Logins) == 0 { // nothing of this account can log in
		s.fail(w, r, notFound())
		return
	}
	slices.Sort(p.Logins)
	var out rpc.FTPLogData
	if err := s.agentCall(r, rpc.MFTPLogRead, p, &out); err != nil {
		s.fail(w, r, err)
		return
	}
	if out.Lines == 0 {
		s.fail(w, r, &apiError{Status: http.StatusNotFound, Code: "log_empty"})
		return
	}
	b, err := base64.StdEncoding.DecodeString(out.Content)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "account.ftp_log", u.Username, "", true)
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": u.Username + "-ftp.log.gz"}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}

// ---- how long access logs are kept -------------------------------------------------

func (s *Server) logRetention(_ http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID       int64  `db:"id" json:"id"`
		Username string `db:"username" json:"username"`
		Domain   string `db:"domain" json:"domain"`
		Days     *int   `db:"days" json:"days"` // nil = default
	}
	rows, err := store.Select[row](r.Context(), s.Store.DB, `SELECT u.id, u.username, u.primary_domain AS domain, CASE WHEN p.retention_set=1 THEN p.retention_days END AS days
		FROM users u LEFT JOIN log_prefs p ON p.user_id=u.id WHERE u.system_user=1 AND u.status<>'deleted' ORDER BY u.username`)
	return map[string]any{"accounts": rows, "default": s.tweakInt("stats_retention_days", 0)}, err
}

func (s *Server) logRetentionSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in LogRetention
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Days != nil && (*in.Days < 0 || *in.Days > 3650) {
		return nil, badField("bad_params", "days")
	}
	if len(in.Accounts) == 0 || len(in.Accounts) > 10000 {
		return nil, badField("bad_params", "accounts")
	}
	for _, id := range in.Accounts {
		name, err := s.accountName(r.Context(), id)
		if err != nil {
			return nil, err
		}
		p := s.logPrefs(r.Context(), id)
		days, detail := 0, "default"
		if in.Days != nil {
			days, detail = *in.Days, strconv.Itoa(*in.Days)
		}
		if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO log_prefs(user_id,archive,drop_previous,retention_days,retention_set) VALUES(?,?,?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET retention_days=excluded.retention_days, retention_set=excluded.retention_set`,
			id, p.Archive, p.DropPrevious, days, in.Days != nil); err != nil {
			return nil, err
		}
		s.audit(r, "stats.log_retention", name, detail, true)
	}
	return s.logRetention(w, r)
}
