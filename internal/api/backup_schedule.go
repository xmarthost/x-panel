package api

// v0.4 backup part B: scheduled backups with automatic retention, plus the
// admin overview (last verification + last scheduled run per account) and the
// backup policy settings.
//
// Housekeeping runs at most ONE scheduled backup per tick (oldest first) when
// backup_auto=1. After a successful backup the configured keep-* policy is
// applied with backup.forget (restic forget --prune), bounded by
// backupRetentionTimeout; its outcome is stored in backup_runs and a failure
// is published as event backup.retention_failed. A failed backup never prunes.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/events"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

const backupRetentionTimeout = 30 * time.Minute

// BackupPolicy is the schedule and the retention of the backups of all accounts.
type BackupPolicy struct {
	Cron        string `json:"cron,omitempty"` // read only; set on the Cron Jobs page, "" = at the hour
	Auto        bool   `json:"auto"`
	Hour        int    `json:"hour"`
	Daily       bool   `json:"daily"`
	DailyDays   []int  `json:"daily_days"` // 0 = Sunday
	KeepDaily   int    `json:"keep_daily"`
	Weekly      bool   `json:"weekly"`
	WeeklyDay   int    `json:"weekly_day"`
	KeepWeekly  int    `json:"keep_weekly"`
	Monthly     bool   `json:"monthly"`
	MonthlyDays []int  `json:"monthly_days"` // of 1 and 15
	KeepMonthly int    `json:"keep_monthly"`
	Strict      bool   `json:"strict"` // old backups are removed after a failed backup too
	Suspended   bool   `json:"suspended"`
	Databases   bool   `json:"databases"`
	CheckSpace  bool   `json:"check_space"`
	MinFree     int    `json:"min_free"`
	MinFreeUnit string `json:"min_free_unit"` // pct | mb
	RunTimeout  int    `json:"run_timeout"`   // seconds, for one account
	RestTimeout int    `json:"restore_timeout"`
}

func (s *Server) settingInt(key string, def int) int {
	n, err := strconv.Atoi(s.Store.Get(key, strconv.Itoa(def)))
	if err != nil {
		return def
	}
	return n
}

func intList(v string) []int {
	out := []int{}
	for _, f := range strings.Split(v, ",") {
		if n, err := strconv.Atoi(f); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func joinInts(l []int) string {
	o := make([]string, len(l))
	for i, n := range l {
		o[i] = strconv.Itoa(n)
	}
	return strings.Join(o, ",")
}

func (s *Server) backupPolicy() BackupPolicy {
	on := func(k, def string) bool { return s.Store.Get(k, def) == "1" }
	daily := "1"
	if s.settingInt("backup_interval_hours", 24) > 24 { // how older versions named "not every day"
		daily = "0"
	}
	p := BackupPolicy{
		Cron: s.Store.Get("backup_cron", ""), Auto: on("backup_auto", "0"), Hour: s.settingInt("backup_hour", 2),
		Daily: on("backup_daily", daily), DailyDays: intList(s.Store.Get("backup_daily_days", "0,1,2,3,4,5,6")), KeepDaily: s.settingInt("backup_keep_daily", 7),
		Weekly: on("backup_weekly", "1"), WeeklyDay: s.settingInt("backup_weekly_day", 0), KeepWeekly: s.settingInt("backup_keep_weekly", 4),
		Monthly: on("backup_monthly", "1"), MonthlyDays: intList(s.Store.Get("backup_monthly_days", "1")), KeepMonthly: s.settingInt("backup_keep_monthly", 6),
		Strict: on("backup_strict", "0"), Suspended: on("backup_suspended", "0"), Databases: on("backup_auto_databases", "1"),
		CheckSpace: on("backup_check_space", "1"), MinFree: s.settingInt("backup_min_free", 5), MinFreeUnit: s.Store.Get("backup_min_free_unit", "pct"),
		RunTimeout: s.settingInt("backup_run_timeout", 7200), RestTimeout: s.settingInt("backup_restore_timeout", 21600),
	}
	p.Daily, p.Weekly, p.Monthly = p.Daily && p.KeepDaily > 0, p.Weekly && p.KeepWeekly > 0, p.Monthly && p.KeepMonthly > 0
	return p
}

func (p BackupPolicy) retention() rpc.RetentionPolicy {
	var r rpc.RetentionPolicy
	if p.Daily {
		r.Daily = p.KeepDaily
	}
	if p.Weekly {
		r.Weekly = p.KeepWeekly
	}
	if p.Monthly {
		r.Monthly = p.KeepMonthly
	}
	return r
}

func (p BackupPolicy) validate() error {
	days := func(l []int, field string, ok func(int) bool) error {
		if len(l) == 0 || len(l) > 7 {
			return badField("invalid_value", field)
		}
		for _, d := range l {
			if !ok(d) {
				return badField("invalid_value", field)
			}
		}
		return nil
	}
	if p.Hour < 0 || p.Hour > 23 {
		return badField("invalid_value", "hour")
	}
	week := func(d int) bool { return d >= 0 && d <= 6 }
	if p.Daily {
		if err := days(p.DailyDays, "daily_days", week); err != nil {
			return err
		}
	}
	if !week(p.WeeklyDay) {
		return badField("invalid_value", "weekly_day")
	}
	if p.Monthly {
		if err := days(p.MonthlyDays, "monthly_days", func(d int) bool { return d == 1 || d == 15 }); err != nil {
			return err
		}
	}
	for _, k := range []struct {
		on    bool
		n     int
		field string
	}{{p.Daily, p.KeepDaily, "keep_daily"}, {p.Weekly, p.KeepWeekly, "keep_weekly"}, {p.Monthly, p.KeepMonthly, "keep_monthly"}} {
		if k.on && (k.n < 1 || k.n > 1000) || k.n < 0 {
			return badField("invalid_retention", k.field)
		}
	}
	if p.retention() == (rpc.RetentionPolicy{}) {
		return &apiError{Status: 400, Code: "invalid_retention", Message: "policy keeps nothing"}
	}
	if p.MinFreeUnit != "pct" && p.MinFreeUnit != "mb" {
		return badField("invalid_value", "min_free_unit")
	}
	if p.CheckSpace && (p.MinFree < 1 || p.MinFreeUnit == "pct" && p.MinFree > 99 || p.MinFree > 100<<20) {
		return badField("invalid_value", "min_free")
	}
	if p.RunTimeout < 600 || p.RunTimeout > 43200 {
		return badField("invalid_value", "run_timeout")
	}
	if p.RestTimeout < 600 || p.RestTimeout > 43200 {
		return badField("invalid_value", "restore_timeout")
	}
	return nil
}

// slot is the last moment at which a backup was due, or zero (within the last two days).
func (p BackupPolicy) slot(now time.Time) time.Time {
	return validate.CronPrev(strings.Fields(p.cron()), now, func(t time.Time) bool {
		return p.Daily && slices.Contains(p.DailyDays, int(t.Weekday())) || p.Weekly && p.WeeklyDay == int(t.Weekday()) || p.Monthly && slices.Contains(p.MonthlyDays, t.Day())
	})
}

// cron is the time of the backups: the Cron Jobs page can set more than the hour.
func (p BackupPolicy) cron() string {
	if p.Cron != "" {
		return p.Cron
	}
	return "0 " + strconv.Itoa(p.Hour) + " * * *"
}

func (s *Server) mountBackupSchedule(r chi.Router) {
	s.opPerm(r, rbac.BackupsRead, "GET", "/admin/backups/overview", "backup", "Per account: last restore verification and last scheduled backup/retention", nil, s.h(s.backupOverview))
	s.opPerm(r, rbac.BackupsRead, "GET", "/admin/backups/policy", "backup", "Scheduled backup + retention policy", nil, s.h(s.getBackupPolicy))
	s.opPermReauth(r, rbac.BackupsDelete, "PUT", "/admin/backups/policy", "backup", "Update the scheduled backup + retention policy (retention deletes snapshots)", BackupPolicy{}, s.h(s.putBackupPolicy))
	s.mountBackupAdmin(r)   // backup_admin.go
	s.mountSecretsRotate(r) // backup_secrets.go
}

func (s *Server) getBackupPolicy(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.backupPolicy(), nil
}

func (s *Server) putBackupPolicy(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BackupPolicy
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	if old := s.backupPolicy(); in.Auto && (!old.Auto || old.Hour != in.Hour) {
		// the hour of today that is already over does not start one now
		if err := s.Store.Set("backup_since", strconv.FormatInt(s.Now().Unix(), 10)); err != nil {
			return nil, err
		}
	}
	if s.settingInt("backup_hour", 2) != in.Hour {
		if err := s.Store.Set("backup_cron", ""); err != nil {
			return nil, err
		}
	}
	for k, v := range map[string]string{"backup_auto": b(in.Auto), "backup_auto_databases": b(in.Databases),
		"backup_hour": strconv.Itoa(in.Hour), "backup_daily": b(in.Daily), "backup_daily_days": joinInts(in.DailyDays), "backup_keep_daily": strconv.Itoa(in.KeepDaily),
		"backup_weekly": b(in.Weekly), "backup_weekly_day": strconv.Itoa(in.WeeklyDay), "backup_keep_weekly": strconv.Itoa(in.KeepWeekly),
		"backup_monthly": b(in.Monthly), "backup_monthly_days": joinInts(in.MonthlyDays), "backup_keep_monthly": strconv.Itoa(in.KeepMonthly),
		"backup_strict": b(in.Strict), "backup_suspended": b(in.Suspended), "backup_check_space": b(in.CheckSpace),
		"backup_min_free": strconv.Itoa(in.MinFree), "backup_min_free_unit": in.MinFreeUnit,
		"backup_run_timeout": strconv.Itoa(in.RunTimeout), "backup_restore_timeout": strconv.Itoa(in.RestTimeout)} {
		if err := s.Store.Set(k, v); err != nil {
			return nil, err
		}
	}
	s.audit(r, "backup.policy", "", "auto="+b(in.Auto), true)
	return s.backupPolicy(), nil
}

type backupOverviewRow struct {
	AccountID    int64                  `json:"account_id"`
	Username     string                 `json:"username"`
	Verification *BackupVerificationRow `json:"verification"`
	LastRun      *backupRunRow          `json:"last_run"`
}

type backupRunRow struct {
	StartedAt       int64  `json:"started_at"`
	FinishedAt      int64  `json:"finished_at"`
	Status          string `json:"status"`
	Error           string `json:"error"`
	RetentionStatus string `json:"retention_status"`
	RetentionError  string `json:"retention_error"`
	Removed         int    `json:"removed"`
}

func (s *Server) backupOverview(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT id, username FROM users WHERE system_user=1 AND status<>'deleted' ORDER BY username LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	var list []backupOverviewRow
	for rows.Next() {
		var o backupOverviewRow
		if rows.Scan(&o.AccountID, &o.Username) == nil {
			list = append(list, o)
		}
	}
	rows.Close()
	out := []backupOverviewRow{}
	for _, o := range list {
		if !s.canManageAccount(r, o.AccountID) {
			continue
		}
		if v, err := scanBV(s.Store.DB.QueryRowContext(ctx, `SELECT `+bvCols+` FROM backup_verifications WHERE account_id=? ORDER BY started_at DESC, id DESC LIMIT 1`, o.AccountID)); err == nil {
			o.Verification = &v
		}
		var br backupRunRow
		err := s.Store.DB.QueryRowContext(ctx, `SELECT started_at, finished_at, status, error, retention_status, retention_error, removed FROM backup_runs WHERE account_id=? ORDER BY started_at DESC, id DESC LIMIT 1`, o.AccountID).
			Scan(&br.StartedAt, &br.FinishedAt, &br.Status, &br.Error, &br.RetentionStatus, &br.RetentionError, &br.Removed)
		if err == nil {
			o.LastRun = &br
		}
		out = append(out, o)
	}
	return map[string]any{"accounts": out, "policy": s.backupPolicy()}, nil
}

var backupTickMu sync.Mutex

// backupScheduleTick backs up every account that is due, one after the other.
// Housekeeping does not wait for it; a second call while it runs does nothing.
func (s *Server) backupScheduleTick(ctx context.Context) {
	pol := s.backupPolicy()
	if !pol.Auto || !backupTickMu.TryLock() {
		return
	}
	defer backupTickMu.Unlock()
	slot := pol.slot(s.Now()).Unix()
	if slot < 0 || slot < int64(s.settingInt("backup_since", 0)) {
		return
	}
	states := `u.status='active'`
	if pol.Suspended {
		states = `u.status IN ('active','suspended')`
	}
	due, err := store.Select[store.User](ctx, s.Store.R, userSelect+` WHERE u.system_user=1 AND `+states+` AND u.id NOT IN (SELECT user_id FROM backup_off)
		AND COALESCE((SELECT MAX(started_at) FROM backup_runs b WHERE b.account_id=u.id AND b.trigger='scheduled'),0) < ? ORDER BY u.id`, slot)
	if err != nil {
		s.Log.Warn("scheduled backups", "err", err)
		return
	}
	for _, u := range due {
		if ctx.Err() != nil {
			return
		}
		s.runScheduledBackup(ctx, u.ID, u.Username, pol)
	}
}

// runScheduledBackup: backup, then (only on success) retention. Every outcome
// is recorded in backup_runs; error texts are the agent's scrubbed codes.
func (s *Server) runScheduledBackup(ctx context.Context, id int64, user string, pol BackupPolicy) {
	start := time.Now().Unix()
	res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO backup_runs(account_id, username, trigger, started_at) VALUES(?,?, 'scheduled', ?)`, id, user, start)
	if err != nil {
		return
	}
	runID, _ := res.LastInsertId()
	finish := func(status, errText, rs, rerr string, removed int, snaps string) {
		_, _ = s.Store.DB.ExecContext(context.WithoutCancel(ctx), `UPDATE backup_runs SET finished_at=?, status=?, error=?, retention_status=?, retention_error=?, removed=?, snapshot_ids=? WHERE id=?`,
			time.Now().Unix(), status, trunc(errText, 500), rs, trunc(rerr, 500), removed, snaps, runID)
	}
	req := rpc.BackupRun{User: user}
	if pol.CheckSpace && pol.MinFreeUnit == "mb" {
		req.MinFreeMB = int64(pol.MinFree)
	} else if pol.CheckSpace {
		req.MinFreePct = pol.MinFree
	}
	if pol.Databases {
		if dbs, err := store.Select[store.Database](ctx, s.Store.DB, `SELECT *, '' AS users FROM databases WHERE user_id=?`, id); err == nil {
			for _, d := range dbs {
				req.Databases = append(req.Databases, d.Name)
			}
		}
	}
	bctx, cancel := context.WithTimeout(ctx, time.Duration(pol.RunTimeout)*time.Second)
	var out rpc.BackupRunResult
	err = s.agentCallCtx(bctx, rpc.MBackupRun, req, &out)
	cancel()
	snaps := strings.Join(out.SnapshotIDs, ",")
	if err != nil {
		if pol.Strict {
			rs, rerr, removed := s.applyRetention(ctx, id, user, pol)
			finish("failed", agentCode(err), rs, rerr, removed, "")
		} else {
			finish("failed", agentCode(err), "skipped", "", 0, "")
		}
		s.auditSystem("backup.run", user, "scheduled: "+agentCode(err), false)
		events.Publish(ctx, events.Event{Type: "backup.failed", Severity: events.Warning, AccountID: id, Data: map[string]any{"code": agentCode(err)}})
		return
	}
	s.auditSystem("backup.run", user, "scheduled: "+snaps, true)
	rs, rerr, removed := s.applyRetention(ctx, id, user, pol)
	finish("ok", "", rs, rerr, removed, snaps)
	s.copyBackups(ctx, id, user, pol)
}

// applyRetention runs restic forget --prune with the policy, bounded.
func (s *Server) applyRetention(ctx context.Context, id int64, user string, pol BackupPolicy) (status, errText string, removed int) {
	if pol.validate() != nil {
		s.auditSystem("backup.retention", user, "invalid_retention", false)
		return "failed", "invalid_retention", 0
	}
	rctx, cancel := context.WithTimeout(ctx, backupRetentionTimeout)
	defer cancel()
	var out rpc.BackupForgetResult
	if err := s.agentCallCtx(rctx, rpc.MBackupForget, rpc.BackupForget{User: user, Policy: pol.retention()}, &out); err != nil {
		code := agentCode(err)
		if rctx.Err() == context.DeadlineExceeded {
			code = "retention_timeout"
		}
		s.auditSystem("backup.retention", user, code, false)
		events.Publish(ctx, events.Event{Type: "backup.retention_failed", Severity: events.Warning, AccountID: id, Data: map[string]any{"code": code}})
		return "failed", code, 0
	}
	s.auditSystem("backup.retention", user, "removed "+strconv.Itoa(out.Removed)+", kept "+strconv.Itoa(out.Kept), true)
	return "ok", "", out.Removed
}

// agentCallCtx is agentCall with an explicit context (housekeeping has no request).
func (s *Server) agentCallCtx(ctx context.Context, method string, params, out any) error {
	if err := s.preBackupCall(ctx, method, params); err != nil {
		return err
	}
	err := s.Agent.Call(ctx, method, params, out)
	s.obsxAgent(method, err) // v0.4 obsx.go metrics
	return err
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
