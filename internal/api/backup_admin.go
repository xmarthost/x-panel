// SPDX-License-Identifier: Apache-2.0

package api

// The Backup group of the administrator: which accounts are backed up,
// further destinations for the copies, and the restoration queue.

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/backup"
	"github.com/xmarthost/x-panel/internal/events"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

type BackupUsersReq struct {
	Accounts []int64 `json:"accounts"` // empty = all
	Enabled  bool    `json:"enabled"`
}

type BackupTargetReq struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Host      string `json:"host"`
	User      string `json:"user"`
	Port      int    `json:"port"`
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	AccessKey string `json:"access_key"` // empty = unchanged
	SecretKey string `json:"secret_key"`
	Enabled   bool   `json:"enabled"`
}

type RestoreAddReq struct {
	AccountID int64  `json:"account_id"`
	Target    int64  `json:"target"` // 0 = this server
	Snapshot  string `json:"snapshot"`
	Home      bool   `json:"home"`
	Mail      bool   `json:"mail"`
	Databases bool   `json:"databases"`
}

type backupTargetRow struct {
	ID         int64  `db:"id"`
	Name       string `db:"name"`
	Kind       string `db:"kind"`
	Conf       string `db:"conf"`
	Enabled    int    `db:"enabled"`
	CheckedAt  int64  `db:"checked_at"`
	CheckError string `db:"check_error"`
	CopiedAt   int64  `db:"copied_at"`
	CopyError  string `db:"copy_error"`
}

type restoreRow struct {
	ID         int64  `db:"id" json:"id"`
	AccountID  int64  `db:"account_id" json:"account_id"`
	Username   string `db:"username" json:"username"`
	TargetID   int64  `db:"target_id" json:"target_id"`
	Source     string `db:"source" json:"source"` // name of the destination, empty = this server
	Snapshot   string `db:"snapshot" json:"-"`
	Dumps      string `db:"dumps" json:"-"`
	TakenAt    int64  `db:"taken_at" json:"taken_at"`
	Home       int    `db:"home" json:"home"`
	Mail       int    `db:"mail" json:"mail"`
	Status     string `db:"status" json:"status"`
	Error      string `db:"error" json:"error"`
	FinishedAt int64  `db:"finished_at" json:"finished_at"`
}

// restorePoint is one backup of an account: the files, and the dumps that were
// written after them.
type restorePoint struct {
	Snapshot string        `json:"snapshot"`
	Time     int64         `json:"time"`
	Dumps    []restoreDump `json:"dumps"`
}

type restoreDump struct {
	DB       string `json:"db"` // with "pg:" for PostgreSQL
	Snapshot string `json:"snapshot"`
}

const maxBackupTargets = 10

func (s *Server) mountBackupAdmin(r chi.Router) {
	s.opPerm(r, rbac.BackupsRead, "GET", "/admin/backups/users", "backup", "Accounts and whether they are part of the scheduled backups", nil, s.h(s.backupUsers))
	s.opPerm(r, rbac.BackupsDelete, "PUT", "/admin/backups/users", "backup", "Switch the scheduled backups of accounts on or off", BackupUsersReq{}, s.h(s.backupUsersSet))
	s.opPerm(r, rbac.BackupsRead, "GET", "/admin/backups/targets", "backup", "Additional destinations (without keys)", nil, s.h(s.backupTargets))
	s.opPermReauth(r, rbac.BackupsDelete, "POST", "/admin/backups/targets", "backup", "Add a destination", BackupTargetReq{}, s.h(s.backupTargetSave))
	s.opPermReauth(r, rbac.BackupsDelete, "PUT", "/admin/backups/targets/{id}", "backup", "Change a destination", BackupTargetReq{}, s.h(s.backupTargetSave))
	s.opPermReauth(r, rbac.BackupsDelete, "DELETE", "/admin/backups/targets/{id}", "backup", "Forget a destination; the copies there stay", nil, s.h(s.backupTargetDelete))
	s.opPerm(r, rbac.BackupsDelete, "POST", "/admin/backups/targets/{id}/check", "backup", "Write and read a file at the destination", nil, s.h(s.backupTargetCheck))
	s.opPermReauth(r, rbac.BackupsDelete, "POST", "/admin/backups/keys", "backup", "Passwords of the backups of all accounts (CSV), needed to read copies without this server", nil, s.backupKeys)
	s.opPerm(r, rbac.BackupsRead, "GET", "/admin/restore/runs", "backup", "Successful backups of all accounts (?from=&to= unix time)", nil, s.h(s.restoreRuns))
	s.opPerm(r, rbac.BackupsRead, "GET", "/admin/restore/points", "backup", "Backups of one account (?account=&target=)", nil, s.h(s.restorePoints))
	s.opPerm(r, rbac.BackupsDelete, "GET", "/admin/restore/queue", "backup", "The restoration queue", nil, s.h(s.restoreQueue))
	s.opPerm(r, rbac.BackupsDelete, "POST", "/admin/restore/queue", "backup", "Add an account to the restoration queue", RestoreAddReq{}, s.h(s.restoreAdd))
	s.opPerm(r, rbac.BackupsDelete, "DELETE", "/admin/restore/queue", "backup", "Clear the queue (?what=pending|done|failed|all, or ?id=)", nil, s.h(s.restoreClear))
	s.opPermReauth(r, rbac.BackupsDelete, "POST", "/admin/restore/start", "backup", "Restore everything that is waiting (overwrites files and databases)", nil, s.h(s.restoreStart))
}

// ---- which accounts ------------------------------------------------------------

func (s *Server) backupUsers(w http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID       int64  `db:"id" json:"id"`
		Username string `db:"username" json:"username"`
		Domain   string `db:"domain" json:"domain"`
		Off      int    `db:"off" json:"off"`
	}
	l, err := store.Select[row](r.Context(), s.Store.R, `SELECT u.id AS id, u.username AS username, u.primary_domain AS domain,
		EXISTS(SELECT 1 FROM backup_off b WHERE b.user_id=u.id) AS off FROM users u WHERE u.system_user=1 AND u.status<>'deleted' ORDER BY u.username`)
	if err != nil {
		return nil, err
	}
	l = slices.DeleteFunc(l, func(x row) bool { return !s.canManageAccount(r, x.ID) })
	return map[string]any{"accounts": l, "auto": s.backupPolicy().Auto}, nil
}

func (s *Server) backupUsersSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BackupUsersReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	users, err := store.Select[store.User](r.Context(), s.Store.R, userSelect+` WHERE u.system_user=1 AND u.status<>'deleted'`)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, u := range users {
		if len(in.Accounts) > 0 && !slices.Contains(in.Accounts, u.ID) || !s.canManageAccount(r, u.ID) {
			continue
		}
		q := `INSERT OR IGNORE INTO backup_off(user_id) VALUES(?)`
		if in.Enabled {
			q = `DELETE FROM backup_off WHERE user_id=?`
		}
		if _, err := s.Store.DB.ExecContext(r.Context(), q, u.ID); err != nil {
			return nil, err
		}
		names = append(names, u.Username)
	}
	state := "off"
	if in.Enabled {
		state = "on"
	}
	s.audit(r, "backup.users", trunc(strings.Join(names, ","), 200), state, true)
	return s.backupUsers(w, r)
}

// ---- destinations --------------------------------------------------------------

func backupKeySecret(id int64) string { return "backup/dest/" + itoa64(id) }

func (s *Server) targetRows(ctx context.Context, where string, args ...any) ([]backupTargetRow, error) {
	return store.Select[backupTargetRow](ctx, s.Store.R, `SELECT id, name, kind, conf, enabled, checked_at, check_error, copied_at, copy_error FROM backup_targets `+where, args...)
}

func (t backupTargetRow) public() map[string]any {
	var c rpc.BackupTarget
	_ = json.Unmarshal([]byte(t.Conf), &c)
	return map[string]any{"id": t.ID, "name": t.Name, "kind": t.Kind, "path": c.Path, "host": c.Host, "user": c.User, "port": c.Port,
		"endpoint": c.Endpoint, "bucket": c.Bucket, "region": c.Region, "enabled": t.Enabled == 1,
		"checked_at": t.CheckedAt, "check_error": t.CheckError, "copied_at": t.CopiedAt, "copy_error": t.CopyError}
}

// target is what the agent needs for one destination, with the keys.
func (s *Server) backupTarget(ctx context.Context, id int64) (rpc.BackupTarget, error) {
	var t rpc.BackupTarget
	l, err := s.targetRows(ctx, `WHERE id=?`, id)
	if err != nil {
		return t, err
	}
	if len(l) == 0 {
		return t, notFound()
	}
	if err := json.Unmarshal([]byte(l[0].Conf), &t); err != nil {
		return t, err
	}
	if t.Kind == backup.KindS3 {
		st, ok := s.secretsUsable()
		if !ok {
			return t, errSecretsUnavailable
		}
		b, err := st.Get(ctx, backupKeySecret(id))
		if err != nil {
			return t, err
		}
		var k [2]string
		if err := json.Unmarshal(b, &k); err != nil {
			return t, err
		}
		t.AccessKey, t.SecretKey = k[0], k[1]
	}
	return t, nil
}

func (s *Server) backupTargets(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.targetRows(r.Context(), `ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, t := range l {
		out = append(out, t.public())
	}
	return map[string]any{"targets": out}, nil
}

func (s *Server) backupTargetSave(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BackupTargetReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx, id := r.Context(), idParam(r, "id")
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len(in.Name) > 60 || strings.ContainsAny(in.Name, "\r\n\x00") {
		return nil, badField("invalid_name", "name")
	}
	conf := rpc.BackupTarget{Kind: in.Kind, Path: strings.TrimSpace(in.Path)}
	switch in.Kind {
	case backup.KindSFTP:
		conf.Host, conf.User, conf.Port = strings.TrimSpace(in.Host), strings.TrimSpace(in.User), in.Port
	case backup.KindS3:
		conf.Endpoint, conf.Bucket, conf.Region = strings.TrimSpace(in.Endpoint), strings.TrimSpace(in.Bucket), strings.TrimSpace(in.Region)
		if len(conf.Region) > 40 || strings.ContainsFunc(conf.Region, func(c rune) bool { return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789-", c) }) {
			return nil, badField("invalid_value", "region")
		}
	}
	if err := (backup.Target{Kind: conf.Kind, Path: conf.Path, Host: conf.Host, User: conf.User, Port: conf.Port, Endpoint: conf.Endpoint, Bucket: conf.Bucket}).Validate(); err != nil {
		return nil, &apiError{Status: 400, Code: "invalid_backup_target", Message: err.Error()}
	}
	if len(in.AccessKey) > 256 || len(in.SecretKey) > 256 || strings.ContainsAny(in.AccessKey+in.SecretKey, "\r\n\x00") {
		return nil, badField("invalid_value", "secret_key")
	}
	st, usable := s.secretsUsable()
	keys := in.AccessKey != "" && in.SecretKey != ""
	if in.Kind == backup.KindS3 {
		if !usable {
			return nil, errSecretsUnavailable
		}
		if !keys {
			if _, err := st.Get(ctx, backupKeySecret(id)); id == 0 || err != nil {
				return nil, badField("invalid_value", "access_key")
			}
		}
	}
	on := 0
	if in.Enabled {
		on = 1
	}
	if id == 0 {
		if s.count(`SELECT COUNT(*) FROM backup_targets`) >= maxBackupTargets {
			return nil, limitReached("backup_targets")
		}
		res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO backup_targets(name, kind, conf, enabled) VALUES(?,?,?,?)`, in.Name, in.Kind, mustJSON(conf), on)
		if err != nil {
			return nil, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := s.Store.DB.ExecContext(ctx, `UPDATE backup_targets SET name=?, kind=?, conf=?, enabled=?, checked_at=0, check_error='' WHERE id=?`, in.Name, in.Kind, mustJSON(conf), on, id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, notFound()
		}
	}
	if in.Kind == backup.KindS3 && keys {
		if err := st.Put(ctx, backupKeySecret(id), []byte(mustJSON([2]string{in.AccessKey, in.SecretKey}))); err != nil {
			return nil, err
		}
	}
	s.audit(r, "backup.target_save", in.Name, in.Kind, true)
	return s.backupTargets(w, r)
}

func (s *Server) backupTargetDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	l, err := s.targetRows(r.Context(), `WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, notFound()
	}
	if s.count(`SELECT COUNT(*) FROM restore_queue WHERE target_id=? AND status IN ('pending','running')`, id) > 0 {
		return nil, conflict("restore_running")
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM backup_targets WHERE id=?`, id); err != nil {
		return nil, err
	}
	if st, ok := s.secretsUsable(); ok {
		_ = st.Delete(r.Context(), backupKeySecret(id))
	}
	s.audit(r, "backup.target_delete", l[0].Name, l[0].Kind, true)
	return s.backupTargets(w, r)
}

func (s *Server) backupTargetCheck(w http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	t, err := s.backupTarget(r.Context(), id)
	if err != nil {
		return nil, err
	}
	err = s.Agent.Call(r.Context(), rpc.MBackupProbe, t, nil)
	msg := ""
	if err != nil {
		msg = agentCode(err)
		if re := (*rpc.Error)(nil); errors.As(err, &re) && re.Message != "" {
			msg = re.Message
		}
	}
	if _, derr := s.Store.DB.ExecContext(context.WithoutCancel(r.Context()), `UPDATE backup_targets SET checked_at=?, check_error=? WHERE id=?`, s.Now().Unix(), trunc(msg, 500), id); derr != nil {
		return nil, derr
	}
	s.audit(r, "backup.target_check", itoa64(id), trunc(msg, 200), err == nil)
	return s.backupTargets(w, r)
}

// copyBackups sends the backups of one account to every destination.
func (s *Server) copyBackups(ctx context.Context, id int64, user string, pol BackupPolicy) {
	l, err := s.targetRows(ctx, `WHERE enabled=1 ORDER BY id`)
	if err != nil {
		s.Log.Warn("backup destinations", "err", err)
		return
	}
	for _, row := range l {
		t, err := s.backupTarget(ctx, row.ID)
		if err == nil {
			c, cancel := context.WithTimeout(ctx, time.Duration(pol.RunTimeout)*time.Second)
			err = s.agentCallCtx(c, rpc.MBackupCopy, rpc.BackupCopy{User: user, Target: t, Policy: pol.retention()}, nil)
			cancel()
		}
		q, msg := `UPDATE backup_targets SET copied_at=?, copy_error='' WHERE id=?`, ""
		args := []any{s.Now().Unix(), row.ID}
		if err != nil {
			msg = agentCode(err)
			if re := (*rpc.Error)(nil); errors.As(err, &re) && re.Message != "" {
				msg = re.Message
			}
			q, args = `UPDATE backup_targets SET copy_error=? WHERE id=?`, []any{trunc(user+": "+msg, 500), row.ID}
			events.Publish(ctx, events.Event{Type: "backup.failed", Severity: events.Warning, AccountID: id, Data: map[string]any{"code": agentCode(err), "destination": row.Name}})
		}
		s.auditSystem("backup.copy", user, row.Name, err == nil)
		_, _ = s.Store.DB.ExecContext(context.WithoutCancel(ctx), q, args...)
	}
}

func (s *Server) backupKeys(w http.ResponseWriter, r *http.Request) {
	s.h(func(http.ResponseWriter, *http.Request) (any, error) {
		users, err := store.Select[store.User](r.Context(), s.Store.R, userSelect+` WHERE u.system_user=1 AND u.status<>'deleted' ORDER BY u.username`)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		c := csv.NewWriter(&b)
		_ = c.Write([]string{"account", "restic_password"})
		for _, u := range users {
			pw, _, err := s.backupPassword(r.Context(), u.Username)
			if err != nil {
				return nil, err
			}
			_ = c.Write([]string{u.Username, pw})
		}
		c.Flush()
		s.audit(r, "backup.keys", "", itoa64(int64(len(users))), true)
		return map[string]any{"csv": b.String()}, nil
	})(w, r)
}

// ---- restoration ---------------------------------------------------------------

func (s *Server) restoreRuns(w http.ResponseWriter, r *http.Request) (any, error) {
	type run struct {
		AccountID int64  `db:"account_id" json:"account_id"`
		Username  string `db:"username" json:"username"`
		Time      int64  `db:"started_at" json:"time"`
	}
	l, err := store.Select[run](r.Context(), s.Store.R, `SELECT b.account_id AS account_id, u.username AS username, b.started_at AS started_at FROM backup_runs b JOIN users u ON u.id=b.account_id
		WHERE b.status='ok' AND u.status<>'deleted' AND b.started_at BETWEEN ? AND ? ORDER BY u.username, b.started_at LIMIT 50000`, idQuery(r, "from"), idQuery(r, "to"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"runs": slices.DeleteFunc(l, func(x run) bool { return !s.canManageAccount(r, x.AccountID) })}, nil
}

func (s *Server) pointsOf(ctx context.Context, user string, target int64) ([]restorePoint, error) {
	req := rpc.BackupListReq{User: user}
	if target > 0 {
		t, err := s.backupTarget(ctx, target)
		if err != nil {
			return nil, err
		}
		req.From = &t
	}
	var l rpc.BackupList
	if err := s.agentCallCtx(ctx, rpc.MBackupList, req, &l); err != nil {
		return nil, err
	}
	out := []restorePoint{}
	for _, sn := range slices.Backward(l.Snapshots) { // oldest first
		at, err := time.Parse(time.RFC3339Nano, sn.Time)
		if err != nil {
			continue
		}
		switch n := len(out) - 1; {
		case slices.Contains(sn.Tags, "files"):
			out = append(out, restorePoint{Snapshot: sn.ID, Time: at.Unix(), Dumps: []restoreDump{}})
		case n >= 0 && len(sn.Tags) == 2:
			name := ""
			for _, t := range sn.Tags {
				if t != "db" && t != "pgdb" {
					name = t
				}
			}
			if slices.Contains(sn.Tags, "pgdb") {
				name = "pg:" + name
			}
			out[n].Dumps = append(slices.DeleteFunc(out[n].Dumps, func(d restoreDump) bool { return d.DB == name }), restoreDump{name, sn.ID})
		}
	}
	slices.Reverse(out)
	return out, nil
}

func (s *Server) restorePoints(w http.ResponseWriter, r *http.Request) (any, error) {
	id := idQuery(r, "account")
	if !s.canManageAccount(r, id) {
		return nil, forbidden()
	}
	user, err := s.accountName(r.Context(), id)
	if err != nil {
		return nil, err
	}
	p, err := s.pointsOf(r.Context(), user, idQuery(r, "target"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"points": p}, nil
}

func (s *Server) restoreRows(ctx context.Context, where string, args ...any) ([]restoreRow, error) {
	return store.Select[restoreRow](ctx, s.Store.R, `SELECT q.id AS id, q.account_id AS account_id, u.username AS username, q.target_id AS target_id, COALESCE(t.name,'') AS source, q.snapshot AS snapshot, q.dumps AS dumps,
		q.taken_at AS taken_at, q.home AS home, q.mail AS mail, q.status AS status, q.error AS error, q.finished_at AS finished_at
		FROM restore_queue q JOIN users u ON u.id=q.account_id LEFT JOIN backup_targets t ON t.id=q.target_id `+where+` ORDER BY q.id`, args...)
}

func (s *Server) restoreQueue(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.restoreRows(r.Context(), "")
	if err != nil {
		return nil, err
	}
	running := !restoreMu.TryLock()
	if !running {
		restoreMu.Unlock()
	}
	type item struct {
		restoreRow
		Databases []string `json:"databases"`
	}
	out := []item{}
	for _, q := range l {
		if !s.canManageAccount(r, q.AccountID) {
			continue
		}
		var d []restoreDump
		_ = json.Unmarshal([]byte(q.Dumps), &d)
		it := item{q, []string{}}
		for _, x := range d {
			it.Databases = append(it.Databases, strings.TrimPrefix(x.DB, "pg:"))
		}
		out = append(out, it)
	}
	return map[string]any{"queue": out, "running": running}, nil
}

func (s *Server) restoreAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in RestoreAddReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !s.canManageAccount(r, in.AccountID) {
		return nil, forbidden()
	}
	if validate.Snapshot(in.Snapshot) != nil {
		return nil, bad("invalid_snapshot")
	}
	user, err := s.accountName(r.Context(), in.AccountID)
	if err != nil {
		return nil, err
	}
	pts, err := s.pointsOf(r.Context(), user, in.Target)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(pts, func(p restorePoint) bool { return p.Snapshot == in.Snapshot })
	if i < 0 {
		return nil, notFound()
	}
	dumps := pts[i].Dumps
	if !in.Databases {
		dumps = []restoreDump{}
	}
	if !in.Home && !in.Mail && len(dumps) == 0 {
		return nil, bad("restore_nothing")
	}
	if s.count(`SELECT COUNT(*) FROM restore_queue WHERE account_id=? AND status IN ('pending','running')`, in.AccountID) > 0 {
		return nil, conflict("restore_queued")
	}
	b := map[bool]int{true: 1}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO restore_queue(account_id, target_id, snapshot, dumps, taken_at, home, mail, created_at) VALUES(?,?,?,?,?,?,?,?)`,
		in.AccountID, in.Target, in.Snapshot, mustJSON(dumps), pts[i].Time, b[in.Home], b[in.Mail], s.Now().Unix()); err != nil {
		return nil, err
	}
	return s.restoreQueue(w, r)
}

func (s *Server) restoreClear(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.restoreRows(r.Context(), "")
	if err != nil {
		return nil, err
	}
	what, id := r.URL.Query().Get("what"), idQuery(r, "id")
	for _, q := range l {
		if q.Status == "running" || !s.canManageAccount(r, q.AccountID) || (id != q.ID && what != "all" && what != q.Status) {
			continue
		}
		// the status is part of the condition: the queue may have reached it meanwhile
		if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM restore_queue WHERE id=? AND status<>'running'`, q.ID); err != nil {
			return nil, err
		}
	}
	return s.restoreQueue(w, r)
}

var restoreMu sync.Mutex

func (s *Server) restoreStart(w http.ResponseWriter, r *http.Request) (any, error) {
	if s.count(`SELECT COUNT(*) FROM restore_queue WHERE status='pending'`) == 0 {
		return nil, conflict("restore_empty")
	}
	if !restoreMu.TryLock() {
		return nil, conflict("restore_running")
	}
	s.audit(r, "backup.restore_queue", "", "", true)
	go func() {
		defer restoreMu.Unlock()
		s.runRestoreQueue(context.WithoutCancel(r.Context()))
	}()
	return map[string]any{"running": true}, nil
}

// restoreInterrupted marks what was running when the panel stopped.
func (s *Server) restoreInterrupted(ctx context.Context) {
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE restore_queue SET status='failed', error='interrupted', finished_at=? WHERE status='running'`, s.Now().Unix())
}

func (s *Server) runRestoreQueue(ctx context.Context) {
	for {
		l, err := s.restoreRows(ctx, `WHERE q.status='pending'`)
		if err != nil || len(l) == 0 {
			return
		}
		q := l[0]
		res, err := s.Store.DB.ExecContext(ctx, `UPDATE restore_queue SET status='running' WHERE id=? AND status='pending'`, q.ID)
		if err != nil {
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue // taken out of the queue
		}
		status, msg := "done", ""
		if err := s.restoreAccount(ctx, q); err != nil {
			status, msg = "failed", err.Error()
		}
		if _, err := s.Store.DB.ExecContext(ctx, `UPDATE restore_queue SET status=?, error=?, finished_at=? WHERE id=?`, status, trunc(msg, 500), s.Now().Unix(), q.ID); err != nil {
			return
		}
		s.auditSystem("backup.restore", q.Username, msg, msg == "")
	}
}

func (s *Server) restoreAccount(ctx context.Context, q restoreRow) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.backupPolicy().RestTimeout)*time.Second)
	defer cancel()
	base := rpc.BackupRestore{User: q.Username, InPlace: true}
	if q.TargetID > 0 {
		t, err := s.backupTarget(ctx, q.TargetID)
		if err != nil {
			return errors.New(agentCode(err))
		}
		base.From = &t
	}
	var reqs []rpc.BackupRestore
	if q.Home == 1 || q.Mail == 1 {
		p := base
		p.Snapshot = q.Snapshot
		switch {
		case q.Home == 0:
			p.Path = "mail"
		case q.Mail == 0:
			p.Skip = []string{"mail"}
		}
		reqs = append(reqs, p)
	}
	var dumps []restoreDump
	_ = json.Unmarshal([]byte(q.Dumps), &dumps)
	for _, d := range dumps {
		p := base
		p.Snapshot, p.Path = d.Snapshot, "db:"+d.DB
		if strings.HasPrefix(d.DB, "pg:") {
			p.Path = d.DB
		}
		reqs = append(reqs, p)
	}
	var bad []string
	for _, p := range reqs { // one failure does not keep the rest from being restored
		if err := s.agentCallCtx(ctx, rpc.MBackupRestore, p, nil); err != nil {
			what := p.Path
			if what == "" {
				what = "home"
			}
			bad = append(bad, what+": "+agentCode(err))
		}
	}
	if len(bad) > 0 {
		return errors.New(strings.Join(bad, ", "))
	}
	return nil
}
