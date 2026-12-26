// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

// Virus Scanner of the user panel: the agent scans the folders in slices of
// some seconds, so a scan can be watched and stopped.

const (
	virusSlice    = 15 // seconds of one agent call
	virusMaxTime  = 24 * time.Hour
	virusMaxFound = 500
)

type VirusScanReq struct {
	Scope string `json:"scope"` // home | mail | ftp | web
}

type virusScan struct {
	UserID   int64  `db:"user_id" json:"-"`
	Scope    string `db:"scope" json:"scope"`
	Status   string `db:"status" json:"status"` // running | done | stopped | failed
	Started  int64  `db:"started" json:"started"`
	Finished int64  `db:"finished" json:"finished"`
	Total    int64  `db:"total" json:"total"`
	Files    int64  `db:"files" json:"files"`
	Bytes    int64  `db:"bytes" json:"bytes"`
	Skipped  int64  `db:"skipped" json:"skipped"`
	Current  string `db:"current" json:"current"`
	Found    string `db:"found" json:"-"`
	Error    string `db:"error" json:"error"`
}

var virus = struct {
	sync.Mutex
	stop map[*Server]map[int64]context.CancelFunc
	slot chan struct{} // two scans at a time on one server
}{stop: map[*Server]map[int64]context.CancelFunc{}, slot: make(chan struct{}, 2)}

func (s *Server) virusRoutes(r chi.Router) {
	s.op(r, "GET", "/user/virus-scan", "shield", "The running or last virus scan of the account", nil, s.h(s.virusGet))
	s.op(r, "POST", "/user/virus-scan", "shield", "Scan the home, the mail, the public FTP folder or the websites", VirusScanReq{}, s.h(s.virusStart))
	s.op(r, "DELETE", "/user/virus-scan", "shield", "Stop the running scan", nil, s.h(s.virusStop))
}

// virusRecover closes scans that ended with the last process.
func (s *Server) virusRecover(ctx context.Context) {
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE virus_scans SET status='failed', error='scan_interrupted', finished=? WHERE status='running'`, s.Now().Unix()); err != nil {
		s.Log.Warn("virus scan", "err", err)
	}
}

func (s *Server) virusGet(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[virusScan](r.Context(), s.Store.DB, `SELECT * FROM virus_scans WHERE user_id=?`, userOf(r).ID)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return map[string]any{"scan": nil, "found": []any{}, "scopes": s.virusScopes(userOf(r).Username)}, nil
	}
	found := []rpc.ShieldTreeFind{}
	_ = json.Unmarshal([]byte(l[0].Found), &found)
	return map[string]any{"scan": l[0], "found": found, "scopes": s.virusScopes(userOf(r).Username)}, nil
}

func (s *Server) virusDirs(ctx context.Context, u *store.User, scope string) ([]string, error) {
	switch scope {
	case "home":
		return []string{"."}, nil
	case "mail":
		return []string{"mail"}, nil
	case "ftp":
		return []string{"public_ftp"}, nil
	case "web":
		doms, _, err := s.webDomains(ctx, u.ID)
		dirs := []string{"public_html"}
		for _, d := range doms {
			dirs = append(dirs, d.DocRoot)
		}
		return dirs, err
	}
	return nil, badField("invalid_value", "scope")
}

func (s *Server) virusStart(w http.ResponseWriter, r *http.Request) (any, error) {
	var in VirusScanReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := *userOf(r)
	dirs, err := s.virusDirs(r.Context(), &u, in.Scope)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(s.virusScopes(u.Username), in.Scope) {
		return nil, &apiError{Status: 403, Code: "scan_not_allowed", Field: "scope"}
	}
	virus.Lock()
	defer virus.Unlock()
	if virus.stop[s] == nil {
		virus.stop[s] = map[int64]context.CancelFunc{}
	}
	if virus.stop[s][u.ID] != nil {
		return nil, conflict("scan_running")
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT OR REPLACE INTO virus_scans(user_id,scope,status,started) VALUES(?,?,'running',?)`, u.ID, in.Scope, s.Now().Unix()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), virusMaxTime)
	virus.stop[s][u.ID] = cancel
	s.audit(r, "virus_scan.start", u.Username, in.Scope, true)
	go func() {
		defer func() {
			cancel()
			virus.Lock()
			delete(virus.stop[s], u.ID)
			virus.Unlock()
		}()
		s.virusRun(ctx, &u, dirs)
	}()
	return map[string]any{"started": true}, nil
}

func (s *Server) virusStop(w http.ResponseWriter, r *http.Request) (any, error) {
	virus.Lock()
	defer virus.Unlock()
	if c := virus.stop[s][userOf(r).ID]; c != nil {
		c()
	}
	return nil, nil
}

func (s *Server) virusRun(ctx context.Context, u *store.User, dirs []string) {
	var n virusScan
	found := []rpc.ShieldTreeFind{}
	save := func(status, code string) {
		b, err := json.Marshal(found)
		if err == nil {
			fin := int64(0)
			if status != "running" {
				fin = s.Now().Unix()
			}
			_, err = s.Store.DB.ExecContext(context.WithoutCancel(ctx), `UPDATE virus_scans SET status=?, error=?, finished=?, total=?, files=?, bytes=?, skipped=?, current=?, found=? WHERE user_id=?`,
				status, code, fin, n.Total, n.Files, n.Bytes, n.Skipped, n.Current, string(b), u.ID)
		}
		if err != nil {
			s.Log.Warn("virus scan", "user", u.Username, "err", err)
		}
	}
	end := func(err error) {
		n.Current = ""
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			save("stopped", "")
		case ctx.Err() != nil:
			save("failed", "scan_too_long")
		case err != nil:
			s.Log.Warn("virus scan", "user", u.Username, "err", err)
			save("failed", agentCode(err))
		default:
			save("done", "")
		}
		s.shieldPollOnce(context.WithoutCancel(ctx)) // the finds show up in the list right away
	}
	select {
	case virus.slot <- struct{}{}:
		defer func() { <-virus.slot }()
	case <-ctx.Done():
		end(nil)
		return
	}
	for _, count := range []bool{true, false} {
		after := ""
		for {
			var res rpc.ShieldTreeResult
			if err := s.Agent.Call(ctx, rpc.MShieldTree, rpc.ShieldTreeReq{User: u.Username, Dirs: dirs, After: after, Seconds: virusSlice, Count: count}, &res); err != nil {
				end(err)
				return
			}
			if count {
				n.Total += res.Files
			} else {
				n.Files, n.Bytes, n.Skipped, n.Current = n.Files+res.Files, n.Bytes+res.Bytes, n.Skipped+res.Skipped, res.Current
				if len(found) < virusMaxFound {
					found = append(found, res.Found...)
				}
			}
			save("running", "")
			if res.Done {
				break
			}
			if res.Last != "" {
				after = res.Last
			}
			if ctx.Err() != nil {
				end(nil)
				return
			}
		}
	}
	end(nil)
}
