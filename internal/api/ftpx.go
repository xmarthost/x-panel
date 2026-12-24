// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

type FTPQuotaReq struct {
	QuotaMB Limit `json:"quota_mb"`
}

func (s *Server) ftpxRoutes(r chi.Router) {
	s.op(r, "PUT", "/user/ftp/{id}/quota", "ftp", "Change the quota of an FTP account", FTPQuotaReq{}, s.h(s.ftpQuota))
	s.op(r, "GET", "/user/ftp/sessions", "ftp", "FTP connections of the account that are open now", nil, s.h(s.ftpSessions))
	s.op(r, "GET", "/user/ftp/anonymous", "ftp", "Anonymous FTP of the account: visitors get ~/public_ftp without a password", nil, s.h(s.ftpAnonGet))
	s.op(r, "PUT", "/user/ftp/anonymous", "ftp", "Turn anonymous FTP, uploads and the welcome message on or off", rpc.FTPAnon{}, s.h(s.ftpAnonPut))
	s.op(r, "DELETE", "/user/ftp/sessions/{pid}", "ftp", "End an FTP connection", nil, s.h(s.ftpKill))
}

func (s *Server) ftpAnonGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	var st rpc.FTPAnon
	if err := s.agentCall(r, rpc.MFTPAnonGet, rpc.AccountRef{User: u.Username}, &st); err != nil {
		return nil, err
	}
	var domain string
	if err := s.Store.R.QueryRowContext(r.Context(), `SELECT name FROM domains WHERE user_id=? AND kind='main'`, u.ID).Scan(&domain); err != nil {
		return nil, err
	}
	// on an address of its own the account needs no domain in the login
	own := s.count(`SELECT COUNT(*) FROM account_ips WHERE user_id=? AND shared=0`, u.ID) > 0
	login := "anonymous@" + domain
	if own {
		login = "anonymous"
	}
	return map[string]any{"on": st.On, "uploads": st.Uploads, "message": st.Message, "domain": domain, "own_ip": own, "login": login,
		"allowed": s.tweakOn("ft_anonymous"), "uploads_allowed": s.tweakOn("ft_uploads"), "tls": s.tweakStr("ft_tls")}, nil
}

func (s *Server) ftpAnonPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.FTPAnon
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.Message) > 4000 {
		return nil, tooLong("message", 4000)
	}
	if in.On && !s.tweakOn("ft_anonymous") {
		return nil, conflict("ftp_anonymous_off")
	}
	in.Uploads = in.Uploads && in.On
	err := s.agentCall(r, rpc.MFTPAnonSet, rpc.FTPAnonSet{User: userOf(r).Username, On: in.On, Uploads: in.Uploads, Message: in.Message}, nil)
	s.audit(r, "ftp.anonymous", userOf(r).Username, map[bool]string{true: "on", false: "off"}[in.On]+map[bool]string{true: ", uploads"}[in.Uploads], err == nil)
	if err != nil {
		return nil, err
	}
	return s.ftpAnonGet(w, r)
}

// ftpBytes measures the directories of the FTP accounts; best effort.
func (s *Server) ftpBytes(r *http.Request, u *store.User, accts []store.FTPAccount) map[string]int64 {
	req := rpc.FTPUsageReq{User: u.Username, Dirs: []string{""}} // "" = the whole home
	for _, a := range accts {
		req.Dirs = append(req.Dirs, a.Dir)
	}
	var out rpc.FTPUsage
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.Agent.Call(ctx, rpc.MFTPUsage, req, &out); err != nil {
		s.Log.Info("ftp usage", "err", err)
	}
	return out.Bytes
}

func (s *Server) ftpQuota(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FTPQuotaReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	f, err := s.ownFTP(r)
	if err != nil {
		return nil, err
	}
	q := in.QuotaMB.or(Unlimited)
	if err := checkSize("quota_mb", q, maxSizeMB); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MFTPQuota, rpc.FTPAccount{User: userOf(r).Username, Login: f.Login, QuotaMB: agentLimit(q)}, nil); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE ftp_accounts SET quota_mb=? WHERE id=?`, q, f.ID); err != nil {
		return nil, err
	}
	s.audit(r, "ftp.quota", f.Login, "", true)
	return nil, nil
}

// ftpDirFree reports whether the directory of an FTP account can go with it:
// never the home, a directory the account needs, or one that holds (or is
// part of) a website or belongs to another FTP account.
func (s *Server) ftpDirFree(r *http.Request, f store.FTPAccount, webDisk int64) error {
	dir := strings.Trim(path.Clean("/"+f.Dir), "/")
	if dir == "" || dir == "public_html" {
		return conflict("dir_in_use")
	}
	var used []string
	rows, err := s.Store.DB.QueryContext(r.Context(), `SELECT docroot FROM domains WHERE user_id=?1 UNION ALL SELECT dir FROM ftp_accounts WHERE user_id=?1 AND id<>?2
		UNION ALL SELECT dir FROM webdisk_accounts WHERE user_id=?1 AND id<>?3`, f.UserID, f.ID, webDisk)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return err
		}
		used = append(used, d)
	}
	for _, d := range used {
		if d = strings.Trim(path.Clean("/"+d), "/"); d == dir || strings.HasPrefix(d, dir+"/") {
			return conflict("dir_in_use")
		}
	}
	return rows.Err()
}

func (s *Server) ftpSessions(w http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.FTPSessions
	if err := s.agentCall(r, rpc.MFTPSessions, rpc.AccountRef{User: userOf(r).Username}, &out); err != nil {
		return nil, err
	}
	now := s.Now().Unix()
	l := []map[string]any{}
	for _, x := range out.Sessions {
		l = append(l, map[string]any{"pid": x.PID, "login": x.Login, "peer": x.Peer, "since": now - x.Seconds, "state": x.State, "file": x.File})
	}
	return map[string]any{"sessions": l}, nil
}

func (s *Server) ftpKill(w http.ResponseWriter, r *http.Request) (any, error) {
	pid := idParam(r, "pid")
	if pid <= 1 {
		return nil, notFound()
	}
	err := s.agentCall(r, rpc.MFTPKill, rpc.FTPKill{User: userOf(r).Username, PID: int(pid)}, nil)
	s.audit(r, "ftp.disconnect", userOf(r).Username, "", err == nil)
	return nil, err
}
