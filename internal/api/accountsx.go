package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/events"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/secrets"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// List Accounts: the list with its search, sorting and cached disk usage,
// custom limits per account, and moving / renaming accounts (jobs).

const (
	jobAccountMove   = "account.move"
	jobAccountRename = "account.rename"

	usageFresh = 15 * time.Minute // older values are refreshed when the list is opened
	usageStale = 6 * time.Hour    // older values are refreshed in the background
)

func (s *Server) mountAccountsX(r chi.Router) {
	s.opPerm(r, rbac.AccountsWrite, "GET", "/admin/partitions", "accounts", "Home partitions (/home, /home2, ...) with free space (administrators)", nil, s.h(s.listPartitions))
	s.opPerm(r, rbac.AccountsWrite, "POST", "/admin/accounts/{id}/move", "accounts", "Move an account's home to another partition (administrators; background job)", MoveAccountReq{}, s.h(s.moveAccount))
	s.opPerm(r, rbac.AccountsWrite, "POST", "/admin/accounts/{id}/rename", "accounts", "Change an account's username (background job; databases keep their names)", RenameAccountReq{}, s.h(s.renameAccount))
	s.opPerm(r, rbac.AccountsRead, "POST", "/admin/accounts/usage", "accounts", "Measure disk usage of the visible accounts again (runs in the background)", nil, s.h(s.refreshUsage))
	s.Jobs().Register(jobAccountMove, s.runRelocate)
	s.Jobs().Register(jobAccountRename, s.runRelocate)
}

// ---- list -----------------------------------------------------------------------

type accountItem struct {
	store.User
	IP          string `json:"ip"`
	DedicatedIP bool   `json:"dedicated_ip"`
	Partition   string `json:"partition"`
	QuotaMB     int64  `json:"quota_mb"`     // -1 = unlimited
	BandwidthMB int64  `json:"bandwidth_mb"` // the same
	DiskBytes   int64  `json:"disk_bytes"`   // -1 = not measured yet
	DiskAt      int64  `json:"disk_at"`
	Busy        bool   `json:"busy"` // being moved or renamed
}

type accountExtra struct {
	ID      int64  `db:"id"`
	IP      string `db:"ip"`
	Shared  bool   `db:"shared"`
	QuotaMB int64  `db:"quota_mb"`
	BWMB    int64  `db:"bw_mb"`
	Disk    int64  `db:"disk"`
	DiskAt  int64  `db:"disk_at"`
	Busy    bool   `db:"busy"`
}

const accountJoins = ` LEFT JOIN account_ips ai ON ai.user_id=u.id LEFT JOIN account_usage au ON au.user_id=u.id
	LEFT JOIN account_overrides ov ON ov.user_id=u.id LEFT JOIN account_relocations ar ON ar.user_id=u.id`

// accountSort maps ?sort= to SQL (never taken from the request itself).
var accountSort = map[string]string{
	"domain": "u.primary_domain", "username": "u.username", "email": "u.email", "created": "u.created_at",
	"package": "p.name COLLATE NOCASE", "owner": "o.username", "partition": "u.home", "theme": "u.theme",
	"quota":     "CASE WHEN COALESCE(ov.disk_mb,p.disk_mb,-1)<0 THEN 9223372036854775807 ELSE COALESCE(ov.disk_mb,p.disk_mb) END",
	"disk":      "COALESCE(au.disk_bytes,-1)",
	"suspended": "u.suspended_at",
	"ip":        "COALESCE(ai.ip,'')",
}

// listAccounts pages on the server (R2-PERF-8): ?limit=1..1000&offset= &q=
// with &by=user_domain|domain|username|owner|package|ip (empty: username,
// domain or email) &role=user|reseller &status=active|suspended|provisioning|
// terminating &sort=<accountSort>&dir=asc|desc. The body is a JSON array;
// X-Total-Count carries the number of matching rows. Without limit every
// row is returned.
func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) (any, error) {
	me := userOf(r)
	limit, offset := pageParams(r)
	where, args := ` WHERE u.role<>'admin'`, []any{}
	if me.Role == "reseller" {
		where, args = ` WHERE u.owner_id=?`, []any{me.ID}
	}
	qv := r.URL.Query()
	if q := strings.TrimSpace(qv.Get("q")); q != "" {
		if len(q) > 253 {
			return nil, tooLong("q", 253)
		}
		like := "%" + likeEscape(strings.ToLower(q)) + "%"
		const anyDomain = `EXISTS (SELECT 1 FROM domains d WHERE d.user_id=u.id AND d.name LIKE ? ESCAPE '\')`
		add := func(cond string, n int) {
			where += " AND (" + cond + ")"
			for i := 0; i < n; i++ {
				args = append(args, like)
			}
		}
		switch qv.Get("by") {
		case "":
			add(`u.username LIKE ? ESCAPE '\' OR u.primary_domain LIKE ? ESCAPE '\' OR u.email LIKE ? ESCAPE '\'`, 3)
		case "user_domain":
			add(`u.username LIKE ? ESCAPE '\' OR `+anyDomain, 2)
		case "domain":
			add(anyDomain, 1)
		case "username":
			add(`u.username LIKE ? ESCAPE '\'`, 1)
		case "owner":
			add(`o.username LIKE ? ESCAPE '\'`, 1)
		case "package":
			add(`p.name LIKE ? ESCAPE '\'`, 1)
		case "ip":
			// accounts without a dedicated address use the shared one
			if strings.Contains(s.serverIP(), strings.ToLower(q)) {
				add(`ai.ip IS NULL OR ai.ip LIKE ? ESCAPE '\'`, 1)
			} else {
				add(`ai.ip LIKE ? ESCAPE '\'`, 1)
			}
		default:
			return nil, badField("invalid_filter", "by")
		}
	}
	if role := qv.Get("role"); role == "user" || role == "reseller" {
		where += ` AND u.role=?`
		args = append(args, role)
	}
	if st := qv.Get("status"); st == "active" || st == "suspended" || st == "provisioning" || st == "terminating" {
		where += ` AND u.status=?`
		args = append(args, st)
	}
	order := ` ORDER BY u.username`
	if key := qv.Get("sort"); key != "" {
		col, ok := accountSort[key]
		if !ok {
			return nil, badField("invalid_filter", "sort")
		}
		dir := " ASC"
		if qv.Get("dir") == "desc" {
			dir = " DESC"
		}
		order = ` ORDER BY ` + col + dir + `, u.username`
	}
	from := ` FROM users u LEFT JOIN packages p ON p.id=u.package_id LEFT JOIN users o ON o.id=u.owner_id`
	var total int64
	if err := s.Store.R.QueryRowContext(r.Context(), `SELECT COUNT(*)`+from+accountJoins+where, args...).Scan(&total); err != nil {
		return nil, err
	}
	w.Header().Set("X-Total-Count", strconv.FormatInt(total, 10))
	w.Header().Set("Access-Control-Expose-Headers", "X-Total-Count")
	page := append(append([]any{}, args...), limit, offset)
	users, err := store.Select[store.User](r.Context(), s.Store.R, userSelect+accountJoins+where+order+` LIMIT ? OFFSET ?`, page...)
	if err != nil {
		return nil, err
	}
	extra, err := store.Select[accountExtra](r.Context(), s.Store.R, `SELECT u.id, COALESCE(ai.ip,'') AS ip, COALESCE(ai.shared,0) AS shared, COALESCE(ov.disk_mb,p.disk_mb,-1) AS quota_mb, COALESCE(ov.bandwidth_mb,p.bandwidth_mb,-1) AS bw_mb,
		COALESCE(au.disk_bytes,-1) AS disk, COALESCE(au.updated_at,0) AS disk_at, ar.user_id IS NOT NULL AS busy`+from+accountJoins+where+order+` LIMIT ? OFFSET ?`, page...)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]accountExtra, len(extra))
	for _, x := range extra {
		byID[x.ID] = x
	}
	shared := s.serverIP()
	out := make([]accountItem, 0, len(users))
	stale := false
	for _, u := range users {
		x, ok := byID[u.ID]
		if !ok {
			x = accountExtra{QuotaMB: Unlimited, BWMB: Unlimited, Disk: -1}
		}
		it := accountItem{User: u, IP: x.IP, DedicatedIP: x.IP != "" && x.IP != shared && !x.Shared, QuotaMB: x.QuotaMB, BandwidthMB: x.BWMB, DiskBytes: x.Disk, DiskAt: x.DiskAt, Busy: x.Busy}
		if it.IP == "" {
			it.IP = shared
		}
		if u.Home != "" {
			it.Partition = path.Dir(u.Home)
		}
		stale = stale || u.SystemUser && s.Now().Sub(time.Unix(x.DiskAt, 0)) > usageFresh
		out = append(out, it)
	}
	if stale {
		s.wakeUsage()
	}
	return out, nil
}

// ---- cached disk usage ------------------------------------------------------------

func (s *Server) wakeUsage() {
	select {
	case s.usageWake <- struct{}{}:
	default:
	}
}

func (s *Server) refreshUsage(w http.ResponseWriter, r *http.Request) (any, error) {
	me := userOf(r)
	q, args := `UPDATE account_usage SET updated_at=0`, []any{}
	if me.Role == "reseller" {
		q, args = q+` WHERE user_id IN (SELECT id FROM users WHERE owner_id=?)`, append(args, me.ID)
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), q, args...); err != nil {
		return nil, err
	}
	s.wakeUsage()
	return map[string]any{"started": true}, nil
}

// diskUsageLoop measures homes one after another, never two at once.
func (s *Server) diskUsageLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Minute)
	defer t.Stop()
	for {
		age := usageStale
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.usageWake:
			age = usageFresh
		}
		s.measureUsage(ctx, age)
	}
}

func (s *Server) measureUsage(ctx context.Context, age time.Duration) {
	users, err := store.Select[store.User](ctx, s.Store.R, userSelect+` LEFT JOIN account_usage au ON au.user_id=u.id
		WHERE u.system_user=1 AND u.status IN ('active','suspended') AND COALESCE(au.updated_at,0)<? ORDER BY COALESCE(au.updated_at,0)`, s.Now().Add(-age).Unix())
	if err != nil {
		s.Log.Warn("disk usage", "err", err)
		return
	}
	for _, u := range users {
		if ctx.Err() != nil {
			return
		}
		var du rpc.DiskUsage
		if err := s.Agent.Call(ctx, rpc.MDiskUsage, rpc.DiskUsageReq{User: u.Username}, &du); err != nil {
			if agentCode(err) == "agent_unreachable" {
				return
			}
			continue
		}
		s.saveUsage(ctx, u.ID, du.TotalBytes)
	}
}

func (s *Server) saveUsage(ctx context.Context, uid, bytes int64) {
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO account_usage(user_id,disk_bytes,updated_at) SELECT id,?,? FROM users WHERE id=?
		ON CONFLICT(user_id) DO UPDATE SET disk_bytes=excluded.disk_bytes, updated_at=excluded.updated_at`, bytes, s.Now().Unix(), uid); err != nil {
		s.Log.Warn("disk usage: save", "err", err)
	}
}

// ---- custom limits ------------------------------------------------------------------

// limitFields are the package limits Modify Account can set per account, apart
// from the two domain limits that existed before (same table, own columns).
var limitFields = []struct {
	key  string
	size bool // a size: 0 is not allowed
	ptr  func(*store.Package) *int64
}{
	{"disk_mb", true, func(p *store.Package) *int64 { return &p.DiskMB }},
	{"bandwidth_mb", true, func(p *store.Package) *int64 { return &p.BandwidthMB }},
	{"max_aliases", false, func(p *store.Package) *int64 { return &p.MaxAliases }},
	{"max_email", false, func(p *store.Package) *int64 { return &p.MaxEmail }},
	{"max_db", false, func(p *store.Package) *int64 { return &p.MaxDB }},
	{"max_ftp", false, func(p *store.Package) *int64 { return &p.MaxFTP }},
	{"max_lists", false, func(p *store.Package) *int64 { return &p.MaxLists }},
	{"max_team", false, func(p *store.Package) *int64 { return &p.MaxTeam }},
	{"mail_quota_mb", true, func(p *store.Package) *int64 { return &p.MailQuotaMB }},
	{"hourly_mail", true, func(p *store.Package) *int64 { return &p.HourlyMail }},
}

func limitOverrides(ctx context.Context, q rowQuerier, uid int64) map[string]int64 {
	out := map[string]int64{}
	vals := make([]sql.NullInt64, len(limitFields))
	ptrs := make([]any, len(limitFields))
	cols := make([]string, len(limitFields))
	for i, f := range limitFields {
		ptrs[i], cols[i] = &vals[i], f.key
	}
	if q.QueryRowContext(ctx, `SELECT `+strings.Join(cols, ",")+` FROM account_overrides WHERE user_id=?`, uid).Scan(ptrs...) != nil {
		return out
	}
	for i, f := range limitFields {
		if vals[i].Valid {
			out[f.key] = vals[i].Int64
		}
	}
	return out
}

func setLimits(p *store.Package, limits map[string]int64) {
	for _, f := range limitFields {
		if v, ok := limits[f.key]; ok {
			*f.ptr(p) = v
		}
	}
}

func effectiveLimits(p store.Package) map[string]int64 {
	out := map[string]int64{"max_addon_domains": p.MaxDomains, "max_subdomains": p.MaxSubdomains}
	for _, f := range limitFields {
		out[f.key] = *f.ptr(&p)
	}
	return out
}

func (s *Server) checkLimitOverrides(ctx context.Context, in map[string]*int64, me *store.User) error {
	open := func(string) bool { return true }
	if me.Role == "reseller" {
		open = s.unlimitedOK(ctx, s.Store.R, me)
	}
	known := map[string]bool{}
	for _, f := range limitFields {
		known[f.key] = true
		v := in[f.key]
		if v == nil {
			continue
		}
		var err error
		if f.size {
			err = checkSize(f.key, *v, maxSizeMB)
		} else {
			err = checkCount(f.key, *v)
		}
		if err != nil {
			return err
		}
		if !limited(*v) && !open(f.key) {
			return &apiError{Status: 403, Code: "reseller_unlimited_not_allowed", Message: f.key, Field: f.key}
		}
	}
	for k := range in {
		if !known[k] {
			return badField("invalid_limit", k)
		}
	}
	return nil
}

func saveLimitOverrides(ctx context.Context, tx *sql.Tx, uid int64, limits map[string]int64) error {
	set, args := []string{}, []any{}
	for _, f := range limitFields {
		set = append(set, f.key+"=?")
		if v, ok := limits[f.key]; ok {
			args = append(args, v)
		} else {
			args = append(args, nil)
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE account_overrides SET `+strings.Join(set, ", ")+` WHERE user_id=?`, append(args, uid)...)
	return err
}

// clearLimitOverrides puts every limit back to the package value and keeps
// what is not a limit (shell access).
func clearLimitOverrides(ctx context.Context, tx *sql.Tx, uid int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE account_overrides SET max_addon_domains=NULL, max_subdomains=NULL WHERE user_id=?`, uid); err != nil {
		return err
	}
	return saveLimitOverrides(ctx, tx, uid, nil)
}

// plainPackage is the account's package without its custom limits.
func (s *Server) plainPackage(ctx context.Context, u *store.User) store.Package {
	if u.PackageID != nil {
		if p, err := store.One[store.Package](ctx, s.Store.R, `SELECT * FROM packages WHERE id=?`, *u.PackageID); err == nil {
			return p
		}
	}
	return unlimitedPackage()
}

func quotaOf(user string, p store.Package) rpc.AccountQuota {
	return rpc.AccountQuota{User: user, QuotaMB: agentLimit(p.DiskMB), CPUQuota: int(agentLimit(p.CPUPercent)),
		MemoryMB: agentLimit(p.MemoryMB), MaxTasks: int(agentLimit(p.MaxTasks))}
}

// ---- move and rename ------------------------------------------------------------------

type MoveAccountReq struct {
	Partition string `json:"partition"` // e.g. "/home2"
}

type RenameAccountReq struct {
	Username string `json:"username"`
}

type relocatePayload struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"` // before the job
	Target   string `json:"target"`   // partition, or the new username
	Actor    string `json:"actor"`
}

func (s *Server) relocating(ctx context.Context, uid int64) bool {
	var n int
	return s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_relocations WHERE user_id=?`, uid).Scan(&n) == nil && n > 0
}

// refuseWhileRelocating: an account being moved or renamed can look at its
// panel but not change anything, or the change could be lost.
func (s *Server) refuseWhileRelocating(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := userOf(r); u != nil && r.Method != http.MethodGet && r.Method != http.MethodHead && s.relocating(r.Context(), u.ID) {
			writeJSON(w, 409, apiError{Code: "account_busy"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) listPartitions(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	var res rpc.HomePartitionsResult
	if err := s.agentCall(r, rpc.MHomePartitions, struct{}{}, &res); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Server) moveAccount(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	var in MoveAccountReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	if !u.SystemUser {
		return nil, bad("no_hosting_account")
	}
	if path.Dir(u.Home) == in.Partition {
		return nil, conflict("already_on_partition")
	}
	var res rpc.HomePartitionsResult
	if err := s.agentCall(r, rpc.MHomePartitions, struct{}{}, &res); err != nil {
		return nil, err
	}
	for _, p := range res.Partitions {
		if p.Path == in.Partition {
			return s.enqueueRelocate(w, r, jobAccountMove, u, in.Partition)
		}
	}
	return nil, badField("partition_not_found", "partition")
}

func (s *Server) renameAccount(w http.ResponseWriter, r *http.Request) (any, error) {
	var in RenameAccountReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	if !u.SystemUser {
		return nil, bad("no_hosting_account")
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	if err := validate.Username(name); err != nil {
		return nil, badField(err.Error(), "username")
	}
	if name == u.Username {
		return nil, conflict("username_taken")
	}
	if s.count(`SELECT COUNT(*) FROM users WHERE username=?`, name) > 0 {
		return nil, conflict("username_taken")
	}
	var ex rpc.AccountExistsResult
	if err := s.agentCall(r, rpc.MAccountExists, rpc.AccountRef{User: name}, &ex); err != nil {
		return nil, err
	}
	if ex.Exists && !s.wasNameOf(r.Context(), name, u.ID) {
		return nil, conflict("username_taken_on_server")
	}
	return s.enqueueRelocate(w, r, jobAccountRename, u, name)
}

// wasNameOf: the account had this name before (it may take it back).
func (s *Server) wasNameOf(ctx context.Context, name string, uid int64) bool {
	for _, n := range strings.Fields(s.Store.Get("former_names:"+strconv.FormatInt(uid, 10), "")) {
		if n == name {
			return true
		}
	}
	return false
}

func (s *Server) enqueueRelocate(w http.ResponseWriter, r *http.Request, kind string, u store.User, target string) (any, error) {
	me := userOf(r)
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT OR IGNORE INTO account_relocations(user_id,created_at) VALUES(?,?)`, u.ID, s.Now().Unix())
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, conflict("account_busy")
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: kind, ActorID: me.ID,
		Payload: relocatePayload{UserID: u.ID, Username: u.Username, Target: target, Actor: me.Username}})
	if err != nil {
		s.endRelocation(u.ID)
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE account_relocations SET job_id=? WHERE user_id=?`, id, u.ID); err != nil {
		s.Log.Warn("relocation job id", "err", err)
	}
	s.audit(r, kind, u.Username, target, true)
	return map[string]any{"job_id": id}, nil
}

func (s *Server) endRelocation(uid int64) {
	if _, err := s.Store.DB.Exec(`DELETE FROM account_relocations WHERE user_id=?`, uid); err != nil {
		s.Log.Error("relocation: release account", "err", err)
	}
}

// runRelocate runs a move or a rename. It may run again after a restart: the
// agent then answers already_on_partition / no_such_user and the panel side
// is completed.
func (s *Server) runRelocate(ctx context.Context, j *jobs.Job) (any, error) {
	var pl relocatePayload
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	defer s.endRelocation(pl.UserID)
	// copying a large account takes longer than the general job limit
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Hour)
	defer cancel()
	res, err := s.relocate(ctx, j.Kind, pl)
	detail := pl.Target
	if err != nil {
		detail += ": " + agentCode(err)
	}
	s.auditSystem(j.Kind+".finished", pl.Username, detail+" (by "+pl.Actor+")", err == nil)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Server) relocate(ctx context.Context, kind string, pl relocatePayload) (any, error) {
	u, err := s.userByID(ctx, pl.UserID)
	if err != nil {
		return nil, err
	}
	var res rpc.AccountRelocateResult
	newName := u.Username
	switch kind {
	case jobAccountMove:
		err = s.Agent.Call(ctx, rpc.MAccountMove, rpc.AccountMove{User: u.Username, To: pl.Target}, &res)
		if agentCode(err) == "already_on_partition" {
			err, res.Home, res.Quota = nil, path.Join(pl.Target, u.Username), true
		}
	case jobAccountRename:
		newName = pl.Target
		if u.Username != newName {
			if s.count(`SELECT COUNT(*) FROM users WHERE username=?`, newName) > 0 {
				return nil, conflict("username_taken")
			}
			err = s.Agent.Call(ctx, rpc.MAccountRename, rpc.AccountRename{User: u.Username, NewUser: newName}, &res)
			if c := agentCode(err); c == "no_such_user" || c == "not_managed" {
				var ex rpc.AccountExistsResult
				if e2 := s.Agent.Call(ctx, rpc.MAccountExists, rpc.AccountRef{User: newName}, &ex); e2 == nil && ex.Managed {
					err, res.Home, res.Quota = nil, path.Join(path.Dir(u.Home), newName), true
				}
			}
		} else {
			res.Home = u.Home
		}
	}
	if err != nil {
		return nil, err
	}
	warnings := []string{}
	warnings = append(warnings, res.Warnings...)
	oldName := u.Username
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET username=?, home=?, version=version+1 WHERE id=?`, newName, res.Home, u.ID); err != nil {
			return err
		}
		if newName == oldName {
			return nil
		}
		for _, q := range []string{`UPDATE backup_verifications SET username=? WHERE account_id=?`, `UPDATE backup_runs SET username=? WHERE account_id=?`,
			`UPDATE shield_detections SET account=? WHERE account_id=?`, `UPDATE shield_quarantine_index SET account=? WHERE account_id=?`} {
			if _, err := tx.ExecContext(ctx, q, newName, u.ID); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, u.ID)
		return err
	}); err != nil {
		return nil, err
	}
	u.Username, u.Home = newName, res.Home
	if newName != oldName {
		warnings = append(warnings, s.afterRename(ctx, &u, oldName)...)
	}
	// the new partition does not know the account's quota yet
	pkg := s.packageOf(ctx, &u)
	if err := s.Agent.Call(ctx, rpc.MAccountQuota, quotaOf(newName, pkg), nil); err != nil {
		warnings = append(warnings, WarnQuotaUpdateFailed)
	} else if kind == jobAccountMove && limited(pkg.DiskMB) && !res.Quota {
		warnings = append(warnings, "quota_not_enforced")
	}
	if res.Bytes > 0 {
		s.saveUsage(ctx, u.ID, res.Bytes)
	}
	data := map[string]any{"username": newName, "home": res.Home}
	typ := "account.moved"
	if newName != oldName {
		typ, data["old_username"] = "account.renamed", oldName
	}
	events.Publish(ctx, events.Event{Type: typ, Severity: events.Info, AccountID: u.ID, Data: data})
	return map[string]any{"username": newName, "home": res.Home, "bytes": res.Bytes, "warnings": warnings}, nil
}

// afterRename renews what the panel wrote under the old name.
func (s *Server) afterRename(ctx context.Context, u *store.User, oldName string) (warnings []string) {
	key := "former_names:" + strconv.FormatInt(u.ID, 10)
	if err := s.Store.Set(key, strings.TrimSpace(s.Store.Get(key, "")+" "+oldName)); err != nil {
		s.Log.Warn("rename: former name", "err", err)
	}
	if st, ok := s.secretsUsable(); ok {
		if pw, err := st.Get(ctx, backupRepoSecret(oldName)); err == nil {
			if err := st.Put(ctx, backupRepoSecret(u.Username), pw); err != nil {
				warnings = append(warnings, "backup_password")
			} else if err := s.loadBackupCreds(ctx, u.Username); err != nil {
				warnings = append(warnings, "backup_password")
			}
			// the old entry stays when anything failed: it is the only key to the backups
			if len(warnings) == 0 {
				if err := st.Delete(ctx, backupRepoSecret(oldName)); err != nil {
					s.Log.Warn("rename: old backup secret", "err", err)
				}
			}
		} else if !errors.Is(err, secrets.ErrNotFound) {
			warnings = append(warnings, "backup_password")
		}
	}
	// the phpMyAdmin sign-on user is made again on the next use
	if err := s.Agent.Call(ctx, rpc.MDBUserDrop, rpc.DBUserRef{Owner: u.Username, User: pmaUserName(oldName)}, nil); err != nil {
		s.Log.Info("rename: old phpMyAdmin user", "err", err)
	}
	if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM pma_users WHERE owner_id=?`, u.ID); err != nil {
		s.Log.Warn("rename: phpMyAdmin rows", "err", err)
	}
	if err := s.davRenamed(ctx, u, oldName); err != nil {
		s.Log.Warn("rename: calendars", "err", err)
		warnings = append(warnings, "calendars")
	}
	s.resyncSpam(ctx, u)
	s.resyncSieve(ctx, u)
	if err := s.applyWeb(ctx, u); err != nil {
		s.Log.Error("rename: web configuration", "user", u.Username, "err", err)
		warnings = append(warnings, "web_apply")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
	if err == nil {
		if st := s.applySSHJail(req); st != "applied" {
			warnings = append(warnings, WarnSSHJailNotApplied)
		}
	}
	return warnings
}
