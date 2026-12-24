// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/base64"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/fileops"
	"github.com/xmarthost/x-panel/internal/logstat"
	"github.com/xmarthost/x-panel/internal/store"
)

// Metrics of an account: latest visitors, error messages, traffic graphs, raw
// logs and their archives, AWStats, Webalizer.

// Logs rotate daily, so every one is read more often than that.

var (
	statsPrograms  = []string{"awstats", "webalizer"}
	reAwstatsPage  = regexp.MustCompile(`^awstats\.xpanel(?:\.([a-z0-9]{1,24}))?\.html$`)
	reAwstatsIcon  = regexp.MustCompile(`^[a-z]{2,10}/[A-Za-z0-9_.-]{1,64}\.png$`)
	reWebalizer    = regexp.MustCompile(`^(index\.html|[a-z_]{2,20}(_20[0-9]{4})?\.(html|png))$`)
	reLogMonth     = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])$`)
	reAwstatsData  = regexp.MustCompile(`^awstats(0[1-9]|1[0-2])(20[0-9]{2})\.xpanel\.txt$`)
	reArchivedLog  = regexp.MustCompile(`^([a-z0-9][a-z0-9.-]*)-([A-Z][a-z]{2})-(20[0-9]{2})\.gz$`)
	awstatsIconDir = []string{"/usr/share/awstats/wwwroot/icon", "/usr/share/awstats/icon"}
)

type LogPrefs struct {
	Archive       bool `json:"archive"`
	DropPrevious  bool `json:"drop_previous"`
	RetentionDays int  `json:"retention_days"` // 0 = keep
}

type StatsSwitch struct {
	Domain  string `json:"domain"`
	Program string `json:"program"`
	On      bool   `json:"on"`
}

func (s *Server) mountMetrics(r chi.Router) {
	s.op(r, "GET", "/user/stats/latest", "stats", "The latest 1,000 requests of one own domain (?domain=)", nil, s.h(s.latestVisitors))
	s.op(r, "GET", "/user/stats/errors", "stats", "The latest error messages of the web server for the own domains", nil, s.h(s.latestErrors))
	s.op(r, "GET", "/user/stats/traffic", "stats", "Traffic of the past 24 hours, week and year, per service", nil, s.h(s.trafficGraphs))
	s.op(r, "GET", "/user/stats/programs", "stats", "Statistics programs per own domain", nil, s.h(s.statsProgramList))
	s.op(r, "PUT", "/user/stats/programs", "stats", "Switch a statistics program on or off for a domain", StatsSwitch{}, s.h(s.statsProgramSet))
	s.op(r, "GET", "/user/stats/awstats/{domain}", "stats", "Months with AWStats data", nil, s.h(s.awstatsMonths))
	s.op(r, "GET", "/user/stats/awstats/{domain}/{month}/*", "stats", "A page or icon of AWStats", nil, s.awstatsPage)
	s.op(r, "GET", "/user/stats/webalizer/{domain}/{file}", "stats", "A page or image of Webalizer", nil, s.webalizerFile)
	s.op(r, "GET", "/user/stats/webalizer-ftp/{file}", "stats", "A page or image of Webalizer for FTP", nil, s.webalizerFTPFile)
	s.op(r, "GET", "/user/rawlogs", "stats", "Current and archived access logs with their settings", nil, s.h(s.rawLogs))
	s.op(r, "PUT", "/user/rawlogs/settings", "stats", "Settings of the log archive", LogPrefs{}, s.h(s.rawLogSettings))
	s.op(r, "GET", "/user/rawlogs/{domain}/download", "stats", "Download the current access log of an own domain", nil, s.rawLogDownload)
	s.op(r, "DELETE", "/user/rawlogs/archives/{file}", "stats", "Delete an archived log", nil, s.h(s.rawLogDelete))
}

func (s *Server) webDomains(ctx context.Context, uid int64) ([]store.Domain, map[string][]string, error) {
	all, err := s.domainsOf(ctx, uid)
	if err != nil {
		return nil, nil, err
	}
	out, linked, name := []store.Domain{}, map[string][]string{}, map[int64]string{}
	for _, d := range all {
		name[d.ID] = d.Name
		if d.Kind != "alias" {
			out = append(out, d)
		}
	}
	for _, d := range all {
		if d.Kind == "alias" && d.ParentID != nil {
			linked[name[*d.ParentID]] = append(linked[name[*d.ParentID]], d.Name)
		}
	}
	return out, linked, nil
}

// ---- latest visitors, errors -------------------------------------------------

func (s *Server) latestVisitors(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.ownDomainByName(r, r.URL.Query().Get("domain"))
	if err != nil || d.Kind == "alias" {
		return nil, notFound()
	}
	var out rpc.LogLines
	if err := s.agentCall(r, rpc.MLogTail, rpc.LogTail{User: userOf(r).Username, Domain: d.Name, Kind: "access", Lines: 1000}, &out); err != nil {
		return nil, err
	}
	type row struct {
		IP       string `json:"ip"`
		URL      string `json:"url"`
		Time     int64  `json:"time"`
		Size     int64  `json:"size"`
		Status   int    `json:"status"`
		Method   string `json:"method"`
		Referrer string `json:"referrer"`
		Agent    string `json:"agent"`
	}
	rows := []row{}
	for _, l := range out.Lines {
		h, ok := logstat.ParseLine([]byte(l))
		if !ok {
			continue
		}
		u := h.Path
		if h.Query != "" {
			u += "?" + h.Query
		}
		rows = append(rows, row{h.IP, u, h.Time.Unix(), h.Bytes, h.Status, h.Method, h.Referrer, h.Agent})
	}
	return map[string]any{"domain": d.Name, "rows": rows}, nil
}

// errorTime reads the time of an nginx or Apache error line; both servers
// write local time.
func errorTime(l string) (time.Time, bool) {
	if len(l) >= 19 {
		if t, err := time.ParseInLocation("2006/01/02 15:04:05", l[:19], time.Local); err == nil {
			return t, true
		}
	}
	if strings.HasPrefix(l, "[") {
		if i := strings.IndexByte(l, ']'); i > 0 {
			if t, err := time.ParseInLocation("Mon Jan 02 15:04:05.999999 2006", l[1:i], time.Local); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func (s *Server) latestErrors(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	doms, _, err := s.webDomains(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	type line struct {
		at   time.Time
		text string
	}
	collect := func(kind string) ([]string, error) {
		all := []line{}
		for _, d := range doms {
			var out rpc.LogLines
			if err := s.agentCall(r, rpc.MLogTail, rpc.LogTail{User: u.Username, Domain: d.Name, Kind: kind, Lines: 300}, &out); err != nil {
				return nil, err
			}
			slices.Reverse(out.Lines) // newest first → oldest first, so continuation lines keep their time
			var at time.Time
			for _, l := range out.Lines {
				if l == "" {
					continue
				}
				if t, ok := errorTime(l); ok {
					at = t
				}
				all = append(all, line{at, l})
			}
		}
		slices.Reverse(all)
		sort.SliceStable(all, func(i, j int) bool { return all[i].at.After(all[j].at) })
		res := []string{}
		for _, l := range all[:min(len(all), 300)] {
			res = append(res, l.text)
		}
		return res, nil
	}
	web, err := collect("error")
	if err != nil {
		return nil, err
	}
	php, err := collect("apache-error")
	if err != nil {
		return nil, err
	}
	return map[string]any{"web": web, "app": php}, nil
}

// ---- traffic -----------------------------------------------------------------

func (s *Server) addHourly(ctx context.Context, domain, service string, hour, n int64) error {
	_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO bw_hourly(domain,service,hour,bytes) VALUES(?,?,?,?)
		ON CONFLICT(domain,service,hour) DO UPDATE SET bytes=bytes+excluded.bytes`, domain, service, hour, n)
	return err
}

func (s *Server) statsState(ctx context.Context, source string) (ino uint64, off, at int64) {
	var i int64
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT inode, offset, updated_at FROM stats_state WHERE source=?`, source).Scan(&i, &off, &at)
	return uint64(i), off, at
}

func (s *Server) saveStatsState(ctx context.Context, source string, ino uint64, off int64, failed []string) error {
	_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO stats_state(source,inode,offset,failed,updated_at) VALUES(?,?,?,?,?)
		ON CONFLICT(source) DO UPDATE SET inode=excluded.inode, offset=excluded.offset, failed=excluded.failed, updated_at=excluded.updated_at`,
		source, int64(ino), off, strings.Join(failed, ","), time.Now().Unix())
	return err
}

// ftpLogins maps the FTP logins of the server to their accounts.
func (s *Server) ftpLogins(ctx context.Context) (map[string]store.User, error) {
	users, err := store.Select[store.User](ctx, s.Store.DB, `SELECT * FROM users WHERE system_user=1`)
	if err != nil {
		return nil, err
	}
	byID, out := map[int64]store.User{}, map[string]store.User{}
	for _, u := range users {
		byID[u.ID] = u
		out[u.Username] = u
	}
	accts, err := store.Select[store.FTPAccount](ctx, s.Store.DB, `SELECT * FROM ftp_accounts`)
	if err != nil {
		return nil, err
	}
	for _, a := range accts {
		if u, ok := byID[a.UserID]; ok {
			out[a.Login] = u
		}
	}
	return out, nil
}

func (s *Server) ftpCollect(ctx context.Context) error {
	if !s.featureOn("ftp") {
		return nil
	}
	ino, off, _ := s.statsState(ctx, "ftp:")
	var res rpc.FTPScanResult
	if err := s.Agent.Call(ctx, rpc.MFTPScan, rpc.FTPScan{Inode: ino, Offset: off}, &res); err != nil {
		return err
	}
	if len(res.Hours) > 0 {
		logins, err := s.ftpLogins(ctx)
		if err != nil {
			return err
		}
		for _, h := range res.Hours {
			if u, ok := logins[h.Login]; ok {
				if err := s.addHourly(ctx, u.PrimaryDomain, "ftp", h.Hour, h.Bytes); err != nil {
					return err
				}
			}
		}
	}
	return s.saveStatsState(ctx, "ftp:", res.Inode, res.Offset, nil)
}

type trafficPoint struct {
	Time int64 `json:"time"`
	HTTP int64 `json:"http"`
	FTP  int64 `json:"ftp"`
}

func (s *Server) trafficGraphs(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx, uid, now := r.Context(), userOf(r).ID, time.Now().UTC()
	hour, day := now.Truncate(time.Hour), now.Truncate(24*time.Hour)
	series := func(from time.Time, step time.Duration, n int) ([]trafficPoint, error) {
		pts := make([]trafficPoint, n)
		for i := range pts {
			pts[i].Time = from.Add(time.Duration(i) * step).Unix()
		}
		rows, err := s.Store.DB.QueryContext(ctx, `SELECT b.service, (b.hour-?1)/?2, SUM(b.bytes) FROM bw_hourly b JOIN domains d ON d.name=b.domain
			WHERE d.user_id=?3 AND b.hour>=?1 GROUP BY 1,2`, from.Unix(), int64(step/time.Second), uid)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var svc string
			var i, b int64
			if err := rows.Scan(&svc, &i, &b); err != nil {
				return nil, err
			}
			if i >= 0 && i < int64(n) {
				if svc == "ftp" {
					pts[i].FTP += b
				} else {
					pts[i].HTTP += b
				}
			}
		}
		return pts, rows.Err()
	}
	d24, err := series(hour.Add(-23*time.Hour), time.Hour, 24)
	if err != nil {
		return nil, err
	}
	week, err := series(day.AddDate(0, 0, -6), 24*time.Hour, 7)
	if err != nil {
		return nil, err
	}
	// The year goes by calendar month; web traffic comes from the daily sums.
	first := time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, time.UTC)
	year := make([]trafficPoint, 12)
	at := map[string]int{}
	for i := range year {
		m := first.AddDate(0, i, 0)
		year[i].Time, at[m.Format("2006-01")] = m.Unix(), i
	}
	for svc, q := range map[string]string{
		"http": `SELECT substr(b.day,1,7), SUM(b.bytes) FROM bw_daily b JOIN domains d ON d.name=b.domain WHERE d.user_id=? AND b.day>=? GROUP BY 1`,
		"ftp":  `SELECT strftime('%Y-%m',b.hour,'unixepoch'), SUM(b.bytes) FROM bw_hourly b JOIN domains d ON d.name=b.domain WHERE d.user_id=? AND b.service='ftp' AND date(b.hour,'unixepoch')>=? GROUP BY 1`,
	} {
		rows, err := s.Store.DB.QueryContext(ctx, q, uid, first.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m string
			var b int64
			if err := rows.Scan(&m, &b); err != nil {
				rows.Close()
				return nil, err
			}
			if i, ok := at[m]; ok && svc == "http" {
				year[i].HTTP = b
			} else if ok {
				year[i].FTP = b
			}
		}
		rows.Close()
	}
	return map[string]any{"day": d24, "week": week, "year": year}, nil
}

// ---- AWStats and Webalizer -----------------------------------------------------

func (s *Server) installedStats(ctx context.Context) ([]string, error) {
	var have rpc.StatsHave
	if err := s.agentCallCtx(ctx, rpc.MStatsHave, rpc.Empty{}, &have); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(have.Programs, func(p string) bool { return tweakByKey["stats_"+p].Key != "" && !s.tweakOn("stats_"+p) }), nil
}

func (s *Server) statsOff(ctx context.Context, domain string) ([]string, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT program FROM stats_off WHERE domain=?`, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, p := range statsPrograms { // off unless somebody switched it on
		if !s.tweakOn("stats_def_"+p) && !slices.Contains(out, p) {
			var n int
			if err := s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM stats_on WHERE domain=? AND program=?`, domain, p).Scan(&n); err != nil {
				return nil, err
			}
			if n == 0 {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func (s *Server) statsProgramList(w http.ResponseWriter, r *http.Request) (any, error) {
	doms, linked, err := s.webDomains(r.Context(), userOf(r).ID)
	if err != nil {
		return nil, err
	}
	have, err := s.installedStats(r.Context())
	if err != nil {
		return nil, err
	}
	type row struct {
		Domain   string          `json:"domain"`
		Linked   []string        `json:"linked"`
		Programs map[string]bool `json:"programs"`
		Updated  int64           `json:"updated"`
	}
	out := []row{}
	for _, d := range doms {
		off, err := s.statsOff(r.Context(), d.Name)
		if err != nil {
			return nil, err
		}
		x := row{Domain: d.Name, Linked: linked[d.Name], Programs: map[string]bool{}}
		if x.Linked == nil {
			x.Linked = []string{}
		}
		_, _, x.Updated = s.statsState(r.Context(), "web:"+d.Name)
		for _, p := range have {
			x.Programs[p] = !slices.Contains(off, p)
		}
		out = append(out, x)
	}
	_, _, ftp := s.statsState(r.Context(), "ftp:"+strconv.FormatInt(userOf(r).ID, 10))
	return map[string]any{"installed": have, "domains": out, "ftp_updated": ftp, "fixed": !s.mayChooseStats(userOf(r).ID)}, nil
}

func (s *Server) statsProgramSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in StatsSwitch
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	d, err := s.ownDomainByName(r, in.Domain)
	if err != nil || d.Kind == "alias" {
		return nil, notFound()
	}
	if !slices.Contains(statsPrograms, in.Program) {
		return nil, badField("bad_params", "program")
	}
	if !s.mayChooseStats(userOf(r).ID) && realmOf(r) == RealmUser {
		return nil, forbiddenCode("stats_fixed")
	}
	add, del := "stats_off", "stats_on"
	if in.On {
		add, del = del, add
	}
	if err := s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `INSERT OR IGNORE INTO `+add+`(domain,program) VALUES(?,?)`, d.Name, in.Program); err != nil { // #nosec G202 -- fixed names
			return err
		}
		_, err := tx.ExecContext(r.Context(), `DELETE FROM `+del+` WHERE domain=? AND program=?`, d.Name, in.Program) // #nosec G202 -- the same
		return err
	}); err != nil {
		return nil, err
	}
	s.audit(r, "stats.program", d.Name, in.Program+"="+strconv.FormatBool(in.On), true)
	return map[string]any{"ok": true}, nil
}

func (s *Server) accountFiles(r *http.Request, dir string) ([]rpc.FileEntry, error) {
	var res rpc.FileResult
	err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "list", Path: dir}, &res)
	if agentCode(err) == "not_found" {
		return nil, nil
	}
	return res.Entries, err
}

func (s *Server) awstatsMonths(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.ownDomainByName(r, chi.URLParam(r, "domain"))
	if err != nil {
		return nil, err
	}
	l, err := s.accountFiles(r, "tmp/awstats/"+d.Name)
	if err != nil {
		return nil, err
	}
	months := []string{}
	for _, f := range l {
		if m := reAwstatsData.FindStringSubmatch(f.Name); m != nil {
			months = append(months, m[2]+"-"+m[1])
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(months)))
	return map[string]any{"months": months}, nil
}

// statsHeaders keeps a page of a statistics program from running anything.
func statsHeaders(w http.ResponseWriter, ct string) {
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'")
	h.Set("Cache-Control", "private, no-store")
}

func (s *Server) awstatsPage(w http.ResponseWriter, r *http.Request) {
	d, err := s.ownDomainByName(r, chi.URLParam(r, "domain"))
	month, file := chi.URLParam(r, "month"), chi.URLParam(r, "*")
	if err != nil || !reLogMonth.MatchString(month) {
		s.fail(w, r, notFound())
		return
	}
	if ic, ok := strings.CutPrefix(file, "icon/"); ok && reAwstatsIcon.MatchString(ic) {
		for _, dir := range awstatsIconDir {
			if b, err := os.ReadFile(filepath.Join(dir, ic)); err == nil {
				statsHeaders(w, "image/png")
				w.Header().Set("Cache-Control", "private, max-age=86400")
				_, _ = w.Write(b)
				return
			}
		}
		s.fail(w, r, notFound())
		return
	}
	m := reAwstatsPage.FindStringSubmatch(file)
	if m == nil {
		s.fail(w, r, notFound())
		return
	}
	var out rpc.StatsText
	if err := s.agentCall(r, rpc.MStatsPage, rpc.StatsPage{User: userOf(r).Username, Domain: d.Name, Month: month, Output: m[1], Lang: "en"}, &out); err != nil {
		s.fail(w, r, err)
		return
	}
	statsHeaders(w, "text/html; charset=utf-8")
	_, _ = io.WriteString(w, out.Text)
}

func (s *Server) webalizerFile(w http.ResponseWriter, r *http.Request) {
	d, err := s.ownDomainByName(r, chi.URLParam(r, "domain"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sendStatsFile(w, r, "tmp/webalizer/"+d.Name)
}

func (s *Server) webalizerFTPFile(w http.ResponseWriter, r *http.Request) {
	s.sendStatsFile(w, r, "tmp/webalizerftp")
}

func (s *Server) sendStatsFile(w http.ResponseWriter, r *http.Request, dir string) {
	f := chi.URLParam(r, "file")
	if !reWebalizer.MatchString(f) {
		s.fail(w, r, notFound())
		return
	}
	var res rpc.FileResult
	if err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "read_chunk", Path: dir + "/" + f, Length: fileops.MaxChunkBytes}, &res); err != nil {
		s.fail(w, r, err)
		return
	}
	b, err := base64.StdEncoding.DecodeString(res.Content)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ct := "text/html; charset=utf-8"
	if strings.HasSuffix(f, ".png") {
		ct = "image/png"
	}
	statsHeaders(w, ct)
	_, _ = w.Write(b)
}

// ---- raw logs --------------------------------------------------------------------

func (s *Server) logPrefs(ctx context.Context, uid int64) LogPrefs {
	p := LogPrefs{Archive: s.tweakOn("stats_archive"), DropPrevious: s.tweakOn("stats_drop_previous"), RetentionDays: s.tweakInt("stats_retention_days", 0)}
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT archive, drop_previous, CASE WHEN retention_set=1 THEN retention_days ELSE ? END FROM log_prefs WHERE user_id=?`, p.RetentionDays, uid).
		Scan(&p.Archive, &p.DropPrevious, &p.RetentionDays)
	return p
}

func (s *Server) rawLogs(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	doms, linked, err := s.webDomains(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	cur := []map[string]any{}
	for _, d := range doms {
		var c rpc.LogChunkData
		if err := s.agentCall(r, rpc.MLogChunk, rpc.LogChunk{User: u.Username, Domain: d.Name}, &c); err != nil {
			return nil, err
		}
		l := linked[d.Name]
		if l == nil {
			l = []string{}
		}
		cur = append(cur, map[string]any{"domain": d.Name, "size": c.Size, "updated": c.ModUnix, "linked": l})
	}
	files, err := s.accountFiles(r, "logs")
	if err != nil {
		return nil, err
	}
	arch := []map[string]any{}
	for _, f := range files {
		if !f.IsDir && !f.IsLink && reArchivedLog.MatchString(f.Name) {
			arch = append(arch, map[string]any{"name": f.Name, "size": f.Size, "updated": f.ModUnix})
		}
	}
	return map[string]any{"settings": s.logPrefs(r.Context(), u.ID), "current": cur, "archived": arch}, nil
}

func (s *Server) rawLogSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var in LogPrefs
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.RetentionDays < 0 || in.RetentionDays > 3650 {
		return nil, badField("bad_params", "retention_days")
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO log_prefs(user_id,archive,drop_previous,retention_days) VALUES(?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET archive=excluded.archive, drop_previous=excluded.drop_previous, retention_days=excluded.retention_days, retention_set=1`,
		userOf(r).ID, in.Archive, in.DropPrevious, in.RetentionDays); err != nil {
		return nil, err
	}
	s.audit(r, "stats.log_settings", "", "", true)
	return in, nil
}

func (s *Server) rawLogDownload(w http.ResponseWriter, r *http.Request) {
	d, err := s.ownDomainByName(r, chi.URLParam(r, "domain"))
	if err != nil || d.Kind == "alias" {
		s.fail(w, r, notFound())
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(s.Now().Add(60 * time.Minute))
	var total, off int64
	for first := true; first || off < total; first = false {
		var c rpc.LogChunkData
		err := s.agentCall(r, rpc.MLogChunk, rpc.LogChunk{User: userOf(r).Username, Domain: d.Name, Offset: off, Length: fileops.MaxChunkBytes}, &c)
		var b []byte
		if err == nil {
			b, err = base64.StdEncoding.DecodeString(c.Content)
		}
		if first {
			if err != nil {
				s.fail(w, r, err)
				return
			}
			total = c.Size // what comes in meanwhile is not part of it
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.Name + ".log"}))
			w.Header().Set("Content-Length", strconv.FormatInt(total, 10))
			w.Header().Set("X-Content-Type-Options", "nosniff")
		} else if err != nil || len(b) == 0 {
			panic(http.ErrAbortHandler) // headers are out; the log was rotated meanwhile
		}
		if int64(len(b)) > total-off {
			b = b[:total-off]
		}
		if _, err := w.Write(b); err != nil {
			return
		}
		off += int64(len(b))
	}
}

func (s *Server) rawLogDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	f := path.Base(chi.URLParam(r, "file"))
	if !reArchivedLog.MatchString(f) {
		return nil, notFound()
	}
	if err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "delete", Path: "logs/" + f}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "stats.log_delete", f, "", true)
	return map[string]any{"ok": true}, nil
}

// ---- processing --------------------------------------------------------------------

func (s *Server) statsLoop(ctx context.Context) {
	t := time.NewTimer(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if s.statsQuiet(s.Now()) {
				t.Reset(10 * time.Minute)
				continue
			}
			if err := s.statsAll(ctx, time.Now()); err != nil && ctx.Err() == nil {
				s.Log.Warn("statistics", "err", err)
			}
			t.Reset(time.Hour)
		}
	}
}

// statsAll processes the logs that are due, one after the other.
func (s *Server) statsAll(ctx context.Context, now time.Time) error {
	have, err := s.installedStats(ctx)
	if err != nil {
		return err
	}
	users, err := store.Select[store.User](ctx, s.Store.DB, `SELECT * FROM users WHERE system_user=1 ORDER BY id`)
	if err != nil {
		return err
	}
	logins, err := s.ftpLogins(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s.statsQuiet(s.Now()) {
			return nil // goes on after the quiet hours
		}
		mine := []string{}
		for l, o := range logins {
			if o.ID == u.ID {
				mine = append(mine, l)
			}
		}
		if err := s.statsAccount(ctx, u, have, mine, now); err != nil {
			s.Log.Warn("statistics", "account", u.Username, "err", err)
		}
	}
	return nil
}

func (s *Server) statsAccount(ctx context.Context, u store.User, have, ftp []string, now time.Time) error {
	doms, _, err := s.webDomains(ctx, u.ID)
	if err != nil {
		return err
	}
	prefs, due := s.logPrefs(ctx, u.ID), false
	run := func(source string, p rpc.StatsRun) error {
		ino, off, at := s.statsState(ctx, source)
		if now.Sub(time.Unix(at, 0)) < s.statsEvery(ctx) {
			return nil
		}
		due = true
		for range 20 { // a large log takes several rounds
			p.User, p.Inode, p.Offset = u.Username, ino, off
			var res rpc.StatsRunResult
			if err := s.agentCallCtx(ctx, rpc.MStatsRun, p, &res); err != nil {
				return err
			}
			if err := s.saveStatsState(ctx, source, res.Inode, res.Offset, res.Failed); err != nil {
				return err
			}
			if res.Bytes == 0 || res.Inode == ino && res.Offset == off || len(p.FTP) > 0 {
				break
			}
			ino, off = res.Inode, res.Offset
		}
		return nil
	}
	for _, d := range doms {
		off, err := s.statsOff(ctx, d.Name)
		if err != nil {
			return err
		}
		p := rpc.StatsRun{Domain: d.Name, Programs: []string{}}
		for _, x := range have {
			if !slices.Contains(off, x) {
				p.Programs = append(p.Programs, x)
			}
		}
		if prefs.Archive {
			p.Archive = d.Name + "-" + now.Format("Jan-2006") + ".gz"
		}
		if err := run("web:"+d.Name, p); err != nil {
			return err
		}
	}
	if s.featureOn("ftp") && slices.Contains(have, "webalizer") && u.PrimaryDomain != "" {
		if err := run("ftp:"+strconv.FormatInt(u.ID, 10), rpc.StatsRun{Domain: u.PrimaryDomain, FTP: ftp, Programs: []string{"webalizer"}}); err != nil {
			return err
		}
	}
	if !due {
		return nil
	}
	return s.dropOldLogs(ctx, u, prefs, now)
}

// dropOldLogs removes archives the account no longer wants.
func (s *Server) dropOldLogs(ctx context.Context, u store.User, p LogPrefs, now time.Time) error {
	if !p.DropPrevious && p.RetentionDays == 0 {
		return nil
	}
	var res rpc.FileResult
	if err := s.agentCallCtx(ctx, rpc.MFiles, rpc.FileOp{User: u.Username, Op: "list", Path: "logs"}, &res); err != nil {
		if agentCode(err) == "not_found" {
			return nil
		}
		return err
	}
	old := []string{}
	for _, f := range res.Entries {
		m := reArchivedLog.FindStringSubmatch(f.Name)
		if m == nil || f.IsDir {
			continue
		}
		month, err := time.Parse("Jan-2006", m[2]+"-"+m[3])
		if err != nil {
			continue
		}
		before := month.Year()*12+int(month.Month()) < now.Year()*12+int(now.Month())
		if p.DropPrevious && before || p.RetentionDays > 0 && f.ModUnix < now.AddDate(0, 0, -p.RetentionDays).Unix() {
			old = append(old, "logs/"+f.Name)
		}
	}
	if len(old) == 0 {
		return nil
	}
	return s.agentCallCtx(ctx, rpc.MFiles, rpc.FileOp{User: u.Username, Op: "delete", Paths: old}, nil)
}
