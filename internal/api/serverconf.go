// SPDX-License-Identifier: Apache-2.0

package api

// Server configuration: when the panel's own jobs run, how the statistics
// programs work, and the news shown on the start pages.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

const jobStatsUser = "stats.user"

type CronTime struct {
	Job  string   `json:"job"`  // updates | backup
	Time []string `json:"time"` // minute, hour, day, month, weekday
}

type StatsConfig struct {
	Available map[string]bool `json:"available"`
	Default   map[string]bool `json:"default"`
	AllUsers  bool            `json:"all_users"` // every account may choose its programs
	Users     []int64         `json:"users"`     // otherwise only these
	Hours     int             `json:"hours"`
	Bandwidth int             `json:"bandwidth_minutes"`
	Quiet     []int           `json:"quiet"` // hours of the day without processing
}

type NewsReq struct {
	All      *string `json:"all,omitempty"`      // every user panel
	WHM      *string `json:"whm,omitempty"`      // administration panel of resellers
	Resold   *string `json:"resold,omitempty"`   // accounts of resellers
	Accounts *string `json:"accounts,omitempty"` // accounts that belong to who asks
}

func (s *Server) mountServerConf(r chi.Router) {
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/cron-times", "server", "When updates and backups start", nil, s.h(s.cronTimes))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/cron-times", "server", "Change when updates or backups start", CronTime{}, s.h(s.cronTimeSet))
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/stats-config", "stats", "Statistics programs, permissions, schedule and state per account", nil, s.h(s.statsConfigGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/stats-config", "stats", "Change the statistics settings", StatsConfig{}, s.h(s.statsConfigSet))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/stats-config/run/{id}", "stats", "Process the statistics of an account now (background job)", nil, s.h(s.statsRunNow))
	s.opPerm(r, rbac.PackagesRead, "GET", "/admin/news", "server", "News shown on the start pages", nil, s.h(s.newsGet))
	s.opPerm(r, rbac.PackagesRead, "PUT", "/admin/news", "server", "Change the news", NewsReq{}, s.h(s.newsSet))
	s.Jobs().Register(jobStatsUser, s.runStatsUser)
}

// ---- when the panel's own jobs run ----------------------------------------------

func (s *Server) updateTimes() string {
	if v := s.Store.Get("update_cron", ""); v != "" {
		return v
	}
	return "0 " + strconv.Itoa(s.settingInt("update_hour", 3)) + " * * *"
}

func (s *Server) cronTimes(_ http.ResponseWriter, _ *http.Request) (any, error) {
	p := s.backupPolicy()
	return map[string]any{"updates": strings.Fields(s.updateTimes()), "backup": strings.Fields(p.cron()),
		"updates_on": s.updatePrefs().Policy != "manual", "backup_on": p.Auto, "now": s.Now().Format("2006-01-02 15:04 MST")}, nil
}

func (s *Server) cronTimeSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in CronTime
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	keys, ok := map[string][3]string{"updates": {"update_cron", "update_hour", "update_auto_slot"}, "backup": {"backup_cron", "backup_hour", "backup_since"}}[in.Job]
	if !ok {
		return nil, badField("bad_params", "job")
	}
	if err := validate.CronSchedule(in.Time); err != nil {
		return nil, badField("invalid_cron", "time")
	}
	expr, hour := strings.Join(in.Time, " "), ""
	if n, err := strconv.Atoi(in.Time[1]); err == nil {
		hour = strconv.Itoa(n) // the other page shows the hour
	}
	set := map[string]string{keys[0]: expr, keys[2]: strconv.FormatInt(s.Now().Unix(), 10)} // a time that is over does not start now
	order := []string{keys[0], keys[2]}
	if hour != "" {
		set[keys[1]] = hour
		order = append(order, keys[1])
	}
	if err := s.setAll(order, set); err != nil {
		return nil, err
	}
	s.audit(r, "server.cron_time", in.Job, expr, true)
	return s.cronTimes(w, r)
}

// ---- statistics software -----------------------------------------------------------

func (s *Server) statsEvery(context.Context) time.Duration {
	return time.Duration(s.tweakInt("stats_hours", 20)) * time.Hour
}

func (s *Server) statsQuiet(now time.Time) bool {
	return slices.Contains(intList(s.Store.Get("stats_quiet_hours", "")), now.Hour())
}

func (s *Server) statsUsers() []int64 {
	out := []int64{}
	_ = json.Unmarshal([]byte(s.Store.Get("stats_users", "[]")), &out) // written by the panel itself
	return out
}

func (s *Server) mayChooseStats(uid int64) bool {
	return s.tweakOn("stats_users_choose") || slices.Contains(s.statsUsers(), uid)
}

func (s *Server) statsConfigGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := StatsConfig{Available: map[string]bool{}, Default: map[string]bool{}, AllUsers: s.tweakOn("stats_users_choose"), Users: s.statsUsers(),
		Hours: s.tweakInt("stats_hours", 20), Bandwidth: s.tweakInt("bandwidth_minutes", 15), Quiet: intList(s.Store.Get("stats_quiet_hours", ""))}
	for _, p := range statsPrograms {
		c.Available[p], c.Default[p] = s.tweakOn("stats_"+p), s.tweakOn("stats_def_"+p)
	}
	type row struct {
		ID       int64  `db:"id" json:"id"`
		Username string `db:"username" json:"username"`
		Domain   string `db:"domain" json:"domain"`
		Updated  int64  `db:"updated" json:"updated"` // of the site that waits longest, 0 = never
		Behind   bool   `db:"-" json:"behind"`
	}
	rows, err := store.Select[row](r.Context(), s.Store.DB, `SELECT u.id, u.username, u.primary_domain AS domain, COALESCE(MIN(COALESCE(st.updated_at,0)),0) AS updated
		FROM users u LEFT JOIN domains d ON d.user_id=u.id AND d.kind<>'alias' LEFT JOIN stats_state st ON st.source='web:'||d.name
		WHERE u.system_user=1 AND u.status<>'deleted' GROUP BY u.id ORDER BY u.username`)
	if err != nil {
		return nil, err
	}
	late := s.Now().Add(-s.statsEvery(r.Context()) - 6*time.Hour).Unix()
	behind := 0
	for i := range rows {
		if rows[i].Behind = rows[i].Updated > 0 && rows[i].Updated < late; rows[i].Behind {
			behind++
		}
	}
	return map[string]any{"config": c, "accounts": rows, "behind": behind}, nil
}

func (s *Server) statsConfigSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in StatsConfig
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Hours < 1 || in.Hours > 720 {
		return nil, badField("invalid_value", "hours")
	}
	if in.Bandwidth < 5 || in.Bandwidth > 1440 {
		return nil, badField("invalid_value", "bandwidth_minutes")
	}
	slices.Sort(in.Quiet)
	in.Quiet = slices.Compact(in.Quiet)
	if len(in.Quiet) > 23 || slices.ContainsFunc(in.Quiet, func(h int) bool { return h < 0 || h > 23 }) {
		return nil, badField("invalid_value", "quiet")
	}
	for _, id := range in.Users {
		if _, err := s.accountName(r.Context(), id); err != nil {
			return nil, err
		}
	}
	if in.Users == nil {
		in.Users = []int64{}
	}
	b := map[bool]string{true: "1", false: "0"}
	set := map[string]string{"stats_users_choose": b[in.AllUsers], "stats_users": mustJSON(in.Users), "stats_hours": strconv.Itoa(in.Hours),
		"bandwidth_minutes": strconv.Itoa(in.Bandwidth), "stats_quiet_hours": joinInts(in.Quiet)}
	for _, p := range statsPrograms {
		set["stats_"+p], set["stats_def_"+p] = b[in.Available[p]], b[in.Default[p]]
	}
	if err := s.setAll(sortedKeys(set), set); err != nil {
		return nil, err
	}
	s.audit(r, "stats.config", "", "", true)
	return s.statsConfigGet(w, r)
}

func (s *Server) statsRunNow(_ http.ResponseWriter, r *http.Request) (any, error) {
	name, err := s.accountName(r.Context(), idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobStatsUser, ActorID: userOf(r).ID, Payload: idParam(r, "id")})
	if err != nil {
		return nil, err
	}
	s.audit(r, "stats.run", name, "", true)
	return map[string]any{"job_id": id}, nil
}

func (s *Server) runStatsUser(ctx context.Context, j *jobs.Job) (any, error) {
	var id int64
	if err := json.Unmarshal(j.Payload, &id); err != nil {
		return nil, err
	}
	u, err := s.userByID(ctx, id)
	if err != nil {
		return nil, err
	}
	have, err := s.installedStats(ctx)
	if err != nil {
		return nil, err
	}
	logins, err := s.ftpLogins(ctx)
	if err != nil {
		return nil, err
	}
	mine := []string{}
	for l, o := range logins {
		if o.ID == u.ID {
			mine = append(mine, l)
		}
	}
	// everything of the account is due now; what fails here is tried again by the hourly run
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE stats_state SET updated_at=0 WHERE source='ftp:'||? OR source IN (SELECT 'web:'||name FROM domains WHERE user_id=?)`, u.ID, u.ID); err != nil {
		return nil, err
	}
	return map[string]any{"programs": have}, s.statsAccount(ctx, u, have, mine, time.Now())
}

// ---- news ------------------------------------------------------------------------------

const maxNews = 10000

// newsKeys are the settings somebody may write.
func newsKeys(u *store.User) map[string]string {
	if u.Role == "admin" {
		return map[string]string{"all": "news_all", "whm": "news_whm", "resold": "news_resold", "accounts": "news_owner_0"}
	}
	return map[string]string{"accounts": "news_owner_" + strconv.FormatInt(u.ID, 10)}
}

func (s *Server) newsGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := map[string]string{}
	for k, key := range newsKeys(userOf(r)) {
		out[k] = s.Store.Get(key, "")
	}
	return out, nil
}

func (s *Server) newsSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in NewsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	keys := newsKeys(userOf(r))
	for k, v := range map[string]*string{"all": in.All, "whm": in.WHM, "resold": in.Resold, "accounts": in.Accounts} {
		if v == nil {
			continue
		}
		if keys[k] == "" {
			return nil, forbidden()
		}
		if len(*v) > maxNews {
			return nil, tooLong(k, maxNews)
		}
		if err := s.Store.Set(keys[k], strings.TrimSpace(*v)); err != nil {
			return nil, err
		}
	}
	s.audit(r, "server.news", "", "", true)
	return s.newsGet(w, r)
}

// newsFor are the texts for the start page of a user.
func (s *Server) newsFor(ctx context.Context, u *store.User, realm string) []string {
	keys := []string{}
	switch {
	case realm == RealmAdmin && u.Role == "reseller":
		keys = append(keys, "news_whm")
	case realm == RealmUser:
		owner := int64(0)
		if u.OwnerID != nil {
			if o, err := s.userByID(ctx, *u.OwnerID); err == nil && o.Role == "reseller" {
				owner = o.ID
			}
		}
		keys = append(keys, "news_all")
		if owner != 0 {
			keys = append(keys, "news_resold")
		}
		keys = append(keys, "news_owner_"+strconv.FormatInt(owner, 10))
	}
	out := []string{}
	for _, k := range keys {
		if v := s.Store.Get(k, ""); v != "" {
			out = append(out, v)
		}
	}
	return out
}
