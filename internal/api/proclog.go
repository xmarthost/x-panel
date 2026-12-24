// SPDX-License-Identifier: Apache-2.0

package api

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

// Daily Process Log and Task Queue Monitor.

const (
	procLogEvery = 5 * time.Minute
	procLogKeep  = 31 // days
)

type procTop struct {
	CPU     float64 `json:"cpu"`
	Command string  `json:"command"`
}

type procDay struct {
	User    string    `db:"user" json:"user"`
	Domain  string    `db:"domain" json:"domain"`
	CPU     float64   `db:"cpu" json:"cpu"` // average over the day, per cent of one processor
	Mem     float64   `db:"mem" json:"mem"`
	Procs   float64   `db:"procs" json:"procs"`
	TopJSON string    `db:"top" json:"-"`
	Top     []procTop `db:"-" json:"top"`
}

type taskRow struct {
	ID      string `db:"id" json:"id"`
	Kind    string `db:"kind" json:"kind"`
	Status  string `db:"status" json:"status"`
	Owner   string `db:"owner" json:"owner"`
	Error   string `db:"error" json:"error"`
	Created int64  `db:"created_at" json:"created_at"`
	Updated int64  `db:"updated_at" json:"updated_at"`
}

func (s *Server) procLogRoutes(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/process-log", "server", "Average CPU, memory and processes of every user on one day (?day=YYYY-MM-DD)", nil, s.h(s.procLogGet))
	s.opPerm(r, rbac.JobsRead, "GET", "/admin/tasks", "jobs", "Waiting and running background jobs, and the last 100 finished ones", nil, s.h(s.taskList))
}

func (s *Server) taskList(w http.ResponseWriter, r *http.Request) (any, error) {
	const q = `SELECT j.id, j.kind, j.status, COALESCE(u.username,'') AS owner, j.error, j.created_at, j.updated_at FROM jobs j LEFT JOIN users u ON u.id=j.owner_id `
	open, err := store.Select[taskRow](r.Context(), s.Store.DB, q+`WHERE j.status IN ('queued','running') ORDER BY j.created_at LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	done, err := store.Select[taskRow](r.Context(), s.Store.DB, q+`WHERE j.status NOT IN ('queued','running') ORDER BY j.updated_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"open": append([]taskRow{}, open...), "done": append([]taskRow{}, done...)}, nil
}

func (s *Server) procLogGet(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	days := []string{}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT day FROM process_days ORDER BY day DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		days = append(days, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	day := r.URL.Query().Get("day")
	if day == "" {
		day = s.Now().UTC().Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, day); err != nil {
		return nil, badField("invalid_value", "day")
	}
	l, err := store.Select[procDay](ctx, s.Store.DB, `SELECT p.user, COALESCE(u.primary_domain,'') AS domain, p.cpu/d.samples AS cpu, p.mem/d.samples AS mem, 1.0*p.procs/d.samples AS procs, p.top
		FROM process_log p JOIN process_days d ON d.day=p.day AND d.samples>0 LEFT JOIN users u ON u.username=p.user WHERE p.day=? ORDER BY p.cpu DESC, p.mem DESC`, day)
	if err != nil {
		return nil, err
	}
	for i := range l {
		l[i].Top = []procTop{}
		_ = json.Unmarshal([]byte(l[i].TopJSON), &l[i].Top)
	}
	return map[string]any{"day": day, "days": days, "users": append([]procDay{}, l...)}, nil
}

func (s *Server) procLogLoop(ctx context.Context) {
	t := time.NewTicker(procLogEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.procLogSample(ctx); err != nil && ctx.Err() == nil {
				s.Log.Warn("process log", "err", err)
			}
		}
	}
}

func (s *Server) procLogSample(ctx context.Context) error {
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var out rpc.ProcListResult
	if err := s.Agent.Call(cctx, rpc.MProcList, rpc.Empty{}, &out); err != nil {
		return err
	}
	type sum struct {
		cpu, mem float64
		n        int
		top      []procTop
	}
	users := map[string]*sum{}
	for _, p := range out.Processes {
		x := users[p.User]
		if x == nil {
			x = &sum{}
			users[p.User] = x
		}
		x.cpu, x.mem, x.n = x.cpu+p.CPU, x.mem+p.Mem, x.n+1
		c := p.Command
		if r := []rune(c); len(r) > 160 {
			c = string(r[:160])
		}
		x.top = append(x.top, procTop{p.CPU, c})
	}
	now := s.Now().UTC()
	day := now.Format(time.DateOnly)
	return s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO process_days(day,samples) VALUES(?,1) ON CONFLICT(day) DO UPDATE SET samples=samples+1`, day); err != nil {
			return err
		}
		for name, x := range users {
			var old string
			if err := tx.QueryRowContext(ctx, `SELECT top FROM process_log WHERE day=? AND user=?`, day, name).Scan(&old); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var before []procTop
			_ = json.Unmarshal([]byte(old), &before)
			b, err := json.Marshal(topThree(append(before, x.top...)))
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO process_log(day,user,cpu,mem,procs,top) VALUES(?,?,?,?,?,?)
				ON CONFLICT(day,user) DO UPDATE SET cpu=cpu+excluded.cpu, mem=mem+excluded.mem, procs=procs+excluded.procs, top=excluded.top`, day, name, x.cpu, x.mem, x.n, string(b)); err != nil {
				return err
			}
		}
		cut := now.AddDate(0, 0, -procLogKeep).Format(time.DateOnly)
		if _, err := tx.ExecContext(ctx, `DELETE FROM process_log WHERE day<?`, cut); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM process_days WHERE day<?`, cut)
		return err
	})
}

// topThree keeps the highest value of each command, three commands at most.
func topThree(l []procTop) []procTop {
	slices.SortStableFunc(l, func(a, b procTop) int { return cmp.Compare(b.CPU, a.CPU) })
	out := []procTop{}
	for _, x := range l {
		if len(out) < 3 && !slices.ContainsFunc(out, func(y procTop) bool { return y.Command == x.Command }) {
			out = append(out, x)
		}
	}
	return out
}
