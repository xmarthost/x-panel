// SPDX-License-Identifier: Apache-2.0

package api

// Feature Manager: lists of the functions the accounts of a package may use.
// A function that is off is refused by the API, not only hidden.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

const (
	listDefault  = "default"
	listDisabled = "disabled"
	listMailOnly = "Mail Only"
)

// panelFeature is a function of the user panel. Its ID is the ID of the tool
// (web/src/lib/tools.js). Tools are further tools that go with it. Paths are
// the routes below /user/ that belong to it: "w:" = only changes, because
// other functions read the same list.
type panelFeature struct {
	ID    string
	Mail  bool // part of the list "Mail Only"
	Tools []string
	Paths []string
}

var panelFeatures = []panelFeature{
	{ID: "email_accounts", Mail: true, Paths: []string{"w:email/accounts"}},
	{ID: "forwarders", Mail: true, Tools: []string{"default_address"}, Paths: []string{"email/forwarders"}},
	{ID: "email_routing", Mail: true, Paths: []string{"email/routing"}},
	{ID: "autoresponders", Mail: true, Paths: []string{"email/autoresponders"}},
	{ID: "mailing_lists", Mail: true, Paths: []string{"lists"}},
	{ID: "track_delivery", Mail: true, Paths: []string{"email/track"}},
	{ID: "email_filters", Mail: true, Tools: []string{"global_filters"}, Paths: []string{"email/filters"}},
	{ID: "deliverability", Mail: true, Paths: []string{"email/deliverability"}},
	{ID: "spam_filters", Mail: true, Paths: []string{"email/spam"}},
	{ID: "encryption", Mail: true, Paths: []string{"gpg"}},
	{ID: "boxtrapper", Mail: true, Paths: []string{"email/boxtrapper"}},
	{ID: "greylisting", Mail: true, Paths: []string{"email/greylisting"}},
	{ID: "calendars", Mail: true, Tools: []string{"calendars_sharing", "calendars_manage"}, Paths: []string{"calendars"}},
	{ID: "email_disk_usage", Mail: true, Paths: []string{"email/folders"}},
	{ID: "webmail", Mail: true, Paths: []string{"webmail"}},

	{ID: "file_manager", Paths: []string{"w:files"}},
	{ID: "images", Paths: []string{"images"}},
	{ID: "directory_privacy", Paths: []string{"web/{id}/privacy"}},
	{ID: "disk_usage", Paths: []string{"disk"}},
	{ID: "web_disk", Paths: []string{"webdisk"}},
	{ID: "ftp_accounts", Tools: []string{"ftp_connections"}, Paths: []string{"w:ftp", "ftp/sessions"}},
	{ID: "anonymous_ftp", Paths: []string{"ftp/anonymous"}},
	{ID: "backups", Tools: []string{"backup_wizard", "file_restore"}, Paths: []string{"backups"}},
	{ID: "git", Paths: []string{"git"}},

	{ID: "phpmyadmin", Paths: []string{"phpmyadmin"}},
	{ID: "mysql_databases", Tools: []string{"db_wizard"}, Paths: []string{"w:databases", "db-grants", "w:db-users", "db-wizard"}},
	{ID: "remote_mysql", Paths: []string{"databases/remote"}},
	{ID: "db_processes", Paths: []string{"databases/processes"}},
	{ID: "postgresql", Tools: []string{"pg_wizard"}, Paths: []string{"w:postgresql"}},
	{ID: "pg_browser", Paths: []string{"postgresql/browser"}},

	{ID: "wordpress", Paths: []string{"wordpress"}},
	{ID: "site_publisher", Paths: []string{"site-publisher"}},
	{ID: "domains", Paths: []string{"w:domains"}},
	{ID: "redirects", Paths: []string{"redirects"}},
	{ID: "zone_editor", Paths: []string{"dns"}},
	{ID: "dns_tools", Paths: []string{"dnsx"}},
	{ID: "dynamic_dns", Paths: []string{"ddns"}},
	{ID: "cloudflare", Paths: []string{"cloudflare"}},

	{ID: "visitors", Tools: []string{"traffic_summary"}, Paths: []string{"stats/visitors", "stats/latest"}},
	{ID: "errors", Paths: []string{"stats/errors"}},
	{ID: "bandwidth", Paths: []string{"bandwidth", "stats/traffic"}},
	{ID: "raw_access", Paths: []string{"rawlogs"}},
	{ID: "awstats", Paths: []string{"stats/awstats"}},
	{ID: "webalizer", Tools: []string{"webalizer_ftp"}, Paths: []string{"stats/webalizer", "stats/webalizer-ftp"}},
	{ID: "metrics_editor", Paths: []string{"w:stats/programs"}},
	{ID: "resource_usage", Paths: []string{"usage"}},

	{ID: "ssh_access", Paths: []string{"ssh-keys"}},
	{ID: "terminal", Paths: []string{"terminal"}},
	{ID: "ip_blocker", Paths: []string{"web/account/ip-blocker"}},
	{ID: "ssl_status", Paths: []string{"ssl"}},
	{ID: "hotlink", Paths: []string{"web/account/hotlink"}},
	{ID: "leech_protection", Paths: []string{"web/{id}/leech"}},
	{ID: "modsecurity", Paths: []string{"waf"}},

	{ID: "pear"}, // modules/{kind}, see featureGate
	{ID: "perl_modules"},
	{ID: "nginx_caching", Paths: []string{"web-cache"}},
	{ID: "optimize", Paths: []string{"web/account/compress"}},
	{ID: "multiphp"}, // part of updateDomain
	{ID: "php_ini", Paths: []string{"php-ini"}},
	{ID: "app_installer", Paths: []string{"installer"}},
	{ID: "nodejs", Paths: []string{"apps"}},
	{ID: "cron_jobs", Paths: []string{"cron"}},
	{ID: "track_dns", Paths: []string{"dns-lookup", "traceroute"}},
	{ID: "directory_indexes", Paths: []string{"web/{id}/indexes"}},
	{ID: "error_pages", Paths: []string{"web/{id}/error-pages"}},
	{ID: "apache_handlers", Paths: []string{"web/account/handlers"}},
	{ID: "mime_types", Paths: []string{"web/account/mime"}},
	{ID: "malware_scans", Paths: []string{"virus-scan"}},
	{ID: "user_manager", Paths: []string{"user-manager"}},
}

// featureFor names the function a route belongs to; the longest path wins.
// path is the pattern of the route.
func featureFor(method, path string) string {
	rest, ok := strings.CutPrefix(path, "/user/")
	if !ok {
		return ""
	}
	if method == http.MethodPut && rest == "domains/{id}" {
		return "" // updateDomain asks itself: "domains" or "multiphp"
	}
	id, best := "", 0
	for _, f := range panelFeatures {
		for _, p := range f.Paths {
			p, writes := strings.CutPrefix(p, "w:")
			if writes && method == http.MethodGet || len(p) <= best {
				continue
			}
			if rest == p || strings.HasPrefix(rest, p+"/") {
				id, best = f.ID, len(p)
			}
		}
	}
	return id
}

func asStrings(js string) (out []string) {
	_ = json.Unmarshal([]byte(js), &out) // written by the panel itself
	return out
}

// toolsOff are the tools of the user panel to hide.
func (s *Server) toolsOff(ctx context.Context, u *store.User) []string {
	off, err := s.offOf(ctx, u)
	if err != nil {
		s.Log.Warn("feature list", "account", u.Username, "err", err)
		return nil
	}
	out := slices.Clone(off)
	for _, f := range panelFeatures {
		if slices.Contains(off, f.ID) {
			out = append(out, f.Tools...)
		}
	}
	return out
}

// offOf lists the functions an account may not use.
func (s *Server) offOf(ctx context.Context, u *store.User) ([]string, error) {
	name := listDefault
	if u.PackageID != nil {
		err := s.Store.R.QueryRowContext(ctx, `SELECT feature_list FROM packages WHERE id=?`, *u.PackageID).Scan(&name)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	type row struct {
		Name string `db:"name"`
		Off  string `db:"off"`
	}
	rows, err := store.Select[row](ctx, s.Store.R, `SELECT name, off FROM feature_lists WHERE name=?1 OR name='disabled'
		OR (name='default' AND NOT EXISTS(SELECT 1 FROM feature_lists WHERE name=?1))`, name)
	if err != nil {
		return nil, err
	}
	out, never := []string{}, []string{} // never: off for everybody, on top of what an account gets
	for _, x := range rows {
		if x.Name == listDisabled {
			never = append(never, asStrings(x.Off)...)
			continue
		}
		out = append(out, asStrings(x.Off)...)
	}
	if out, err = s.enhanced(ctx, u, out); err != nil {
		return nil, err
	}
	return append(out, never...), nil
}

// mayUse is asked before every request for a function that can be off.
func (s *Server) mayUse(r *http.Request, id string) error {
	u := userOf(r)
	if u == nil || realmOf(r) == RealmAdmin { // an administrator works on the account
		return nil
	}
	off, err := s.offOf(r.Context(), u)
	if err != nil {
		return err
	}
	if slices.Contains(off, id) {
		return &apiError{Status: http.StatusForbidden, Code: "feature_off", Field: id}
	}
	return nil
}

// ---- administration -----------------------------------------------------------

type FeatureListReq struct {
	Name string   `json:"name,omitempty"` // only for a new list
	Off  []string `json:"off"`
}

type featureList struct {
	Name     string   `db:"name" json:"name"`
	Owner    string   `db:"owner" json:"owner"`
	OwnerID  int64    `db:"owner_id" json:"-"`
	OffJSON  string   `db:"off" json:"-"`
	Off      []string `db:"-" json:"off"`
	Packages int64    `db:"packages" json:"packages"`
	Mine     bool     `db:"-" json:"mine"` // may be changed by who asks
}

func (s *Server) mountFeatureLists(r chi.Router) {
	s.opPerm(r, rbac.PackagesRead, "GET", "/admin/feature-lists", "packages", "Feature lists and the functions they can switch off", nil, s.h(s.featureListsGet))
	s.opPerm(r, rbac.PackagesWrite, "POST", "/admin/feature-lists", "packages", "Add a feature list (resellers: with their prefix)", FeatureListReq{}, s.h(s.featureListAdd))
	s.opPerm(r, rbac.PackagesWrite, "PUT", "/admin/feature-lists/{name}", "packages", "Change what a feature list switches off", FeatureListReq{}, s.h(s.featureListSet))
	s.opPerm(r, rbac.PackagesWrite, "DELETE", "/admin/feature-lists/{name}", "packages", "Delete a feature list; its packages use the default list", nil, s.h(s.featureListDelete))
}

func fixedList(name string) bool { return name == listDefault || name == listDisabled }

func (s *Server) featureListsGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.seedMailOnly(r.Context()); err != nil {
		return nil, err
	}
	me := userOf(r)
	rows, err := store.Select[featureList](r.Context(), s.Store.DB, `SELECT l.name, COALESCE(l.owner_id,0) AS owner_id, COALESCE(u.username,'') AS owner, l.off,
		(SELECT COUNT(*) FROM packages p WHERE p.feature_list=l.name) AS packages
		FROM feature_lists l LEFT JOIN users u ON u.id=l.owner_id ORDER BY l.name NOT IN ('default','disabled'), l.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	out := []featureList{}
	for _, l := range rows {
		l.Off, l.Mine = asStrings(l.OffJSON), me.Role == "admin" || l.OwnerID == me.ID
		if me.Role == "admin" || l.Mine || l.OwnerID == 0 {
			out = append(out, l)
		}
	}
	ids := []string{}
	for _, f := range panelFeatures {
		ids = append(ids, f.ID)
	}
	return map[string]any{"lists": out, "features": ids}, nil
}

// seedMailOnly creates the third delivered list once; it may be deleted.
func (s *Server) seedMailOnly(ctx context.Context) error {
	if s.Store.Get("feature_lists_seeded", "") != "" {
		return nil
	}
	off := []string{}
	for _, f := range panelFeatures {
		if !f.Mail {
			off = append(off, f.ID)
		}
	}
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO feature_lists(name,off,updated_at) VALUES(?,?,?) ON CONFLICT(name) DO NOTHING`, listMailOnly, mustJSON(off), s.Now().Unix()); err != nil {
		return err
	}
	return s.Store.Set("feature_lists_seeded", "1")
}

func cleanFeatures(in []string) ([]string, error) {
	out := []string{}
	for _, f := range panelFeatures {
		if slices.Contains(in, f.ID) {
			out = append(out, f.ID)
		}
	}
	for _, x := range in {
		if !slices.Contains(out, x) {
			return nil, badField("bad_params", "off")
		}
	}
	return out, nil
}

func (s *Server) featureListAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FeatureListReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	me := userOf(r)
	var owner any
	if me.Role == "reseller" {
		owner = me.ID
		if !strings.HasPrefix(in.Name, me.Username+"_") {
			in.Name = me.Username + "_" + in.Name
		}
	} else if u, _, ok := strings.Cut(in.Name, "_"); ok {
		if x, err := s.userByName(r.Context(), u); err == nil && x.Role == "reseller" {
			owner = x.ID
		}
	}
	if err := validate.PackageName(in.Name); err != nil {
		return nil, fieldErr(err, "name", 64)
	}
	off, err := cleanFeatures(in.Off)
	if err != nil {
		return nil, err
	}
	if err := s.seedMailOnly(r.Context()); err != nil {
		return nil, err
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO feature_lists(name,owner_id,off,updated_at) SELECT ?1,?2,?3,?4
		WHERE NOT EXISTS(SELECT 1 FROM feature_lists WHERE name=?1 COLLATE NOCASE)`, in.Name, owner, mustJSON(off), s.Now().Unix())
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, conflict("feature_list_exists")
	}
	s.audit(r, "feature_list.create", in.Name, "", true)
	out, err := s.featureListsGet(w, r)
	if m, ok := out.(map[string]any); ok {
		m["name"] = in.Name
	}
	return out, err
}

func (s *Server) ownFeatureList(r *http.Request) (string, error) {
	name, me := chi.URLParam(r, "name"), userOf(r)
	var owner int64
	err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(owner_id,0) FROM feature_lists WHERE name=?`, name).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound()
	}
	if err == nil && me.Role != "admin" && owner != me.ID {
		return "", forbidden()
	}
	return name, err
}

func (s *Server) featureListSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FeatureListReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name, err := s.ownFeatureList(r)
	if err != nil {
		return nil, err
	}
	off, err := cleanFeatures(in.Off)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE feature_lists SET off=?, updated_at=? WHERE name=?`, mustJSON(off), s.Now().Unix(), name); err != nil {
		return nil, err
	}
	s.audit(r, "feature_list.update", name, strings.Join(off, " "), true)
	return s.featureListsGet(w, r)
}

func (s *Server) featureListDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	name, err := s.ownFeatureList(r)
	if err != nil {
		return nil, err
	}
	if fixedList(name) {
		return nil, forbiddenCode("feature_list_fixed")
	}
	if err := s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `UPDATE packages SET feature_list='default', version=version+1 WHERE feature_list=?`, name); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `DELETE FROM feature_lists WHERE name=?`, name)
		return err
	}); err != nil {
		return nil, err
	}
	s.audit(r, "feature_list.delete", name, "", true)
	return s.featureListsGet(w, r)
}

// checkFeatureList: a package may use the server's lists and those of its owner.
func (s *Server) checkFeatureList(r *http.Request, p *store.Package) error {
	if p.FeatureList == "" {
		p.FeatureList = listDefault
	}
	me := userOf(r)
	var owner int64
	err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(owner_id,0) FROM feature_lists WHERE name=?`, p.FeatureList).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || p.FeatureList == listDisabled || err == nil && me.Role == "reseller" && owner != 0 && owner != me.ID {
		return badField("bad_params", "feature_list")
	}
	return err
}
