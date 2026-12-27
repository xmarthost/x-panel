package api

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/store"
)

// ---- files about accounts --------------------------------------------------------------

func (s *Server) compatData(ctx context.Context) (rpc.CompatSync, error) {
	out := rpc.CompatSync{Accounts: []compat.Account{}}
	l, err := store.Select[store.User](ctx, s.Store.R, `SELECT u.*, COALESCE(o.username,'root') AS owner_name, COALESCE(p.name,'') AS package_name FROM users u LEFT JOIN users o ON o.id=u.owner_id LEFT JOIN packages p ON p.id=u.package_id WHERE u.system_user=1 ORDER BY u.username`)
	if err != nil {
		return out, err
	}
	doms, err := store.Select[store.Domain](ctx, s.Store.R, `SELECT * FROM domains ORDER BY name`)
	if err != nil {
		return out, err
	}
	pk, err := store.Select[store.Package](ctx, s.Store.R, `SELECT * FROM packages`)
	if err != nil {
		return out, err
	}
	names := map[int64]string{}
	for _, d := range doms {
		names[d.ID] = d.Name
	}
	boxes, err := store.Select[store.Mailbox](ctx, s.Store.R, `SELECT * FROM mailboxes WHERE out_mode<>'allow' ORDER BY email`)
	if err != nil {
		return out, err
	}
	type dbRow struct {
		UserID int64  `db:"user_id"`
		Name   string `db:"name"`
		DB     string `db:"db"`
	}
	dbs, err := store.Select[dbRow](ctx, s.Store.R, `SELECT user_id, '' AS name, name AS db FROM databases ORDER BY name`)
	if err != nil {
		return out, err
	}
	dbu, err := store.Select[dbRow](ctx, s.Store.R, `SELECT u.user_id, u.name, COALESCE(d.name,'') AS db FROM db_users u LEFT JOIN db_grants g ON g.dbuser_id=u.id LEFT JOIN databases d ON d.id=g.db_id ORDER BY u.name, d.name`)
	if err != nil {
		return out, err
	}
	for i := range l {
		u := &l[i]
		a := compat.Account{User: u.Username, Owner: u.OwnerName, Domain: u.PrimaryDomain, IP: s.accountIP(ctx, u.ID), Home: u.Home, Email: u.Email, Plan: u.PackageName, Lang: u.Lang, Created: u.CreatedAt, Status: u.Status, Resells: u.Role == "reseller", Limits: map[string]string{}}
		for _, p := range pk {
			if u.PackageID != nil && p.ID == *u.PackageID {
				a.Limits = map[string]string{"MAXPOP": lim(p.MaxEmail, ""), "MAXSQL": lim(p.MaxDB, ""), "MAXFTP": lim(p.MaxFTP, ""), "MAXSUB": lim(p.MaxSubdomains, ""), "MAXPARK": lim(p.MaxAliases, ""), "MAXADDON": lim(p.MaxDomains, ""), "MAXLST": lim(p.MaxLists, ""), "BWLIMIT": lim(p.BandwidthMB, "")}
			}
		}
		switch u.MailOut {
		case "hold":
			a.OutHold = append(a.OutHold, u.Username)
		case "suspend":
			a.OutStop = append(a.OutStop, u.Username)
		}
		for _, b := range boxes {
			if b.UserID == u.ID && b.OutMode == "hold" {
				a.OutHold = append(a.OutHold, b.Email)
			} else if b.UserID == u.ID {
				a.OutStop = append(a.OutStop, b.Email)
			}
		}
		for _, d := range dbs {
			if d.UserID == u.ID {
				a.DBs = append(a.DBs, d.DB)
			}
		}
		for _, d := range dbu {
			if d.UserID != u.ID {
				continue
			}
			if a.DBUsers == nil {
				a.DBUsers = map[string][]string{}
			}
			l := a.DBUsers[d.Name]
			if d.DB != "" {
				l = append(l, d.DB)
			}
			a.DBUsers[d.Name] = l // also without a database
		}
		c := compatCall{s: s, user: u}
		for _, d := range doms {
			if d.UserID != u.ID {
				continue
			}
			x := compat.Domain{Name: d.Name, Kind: d.Kind, DocRoot: c.docroot(d)}
			if d.ParentID != nil {
				x.Parent = names[*d.ParentID]
			}
			if v := s.phpFor(u, d); v != "" {
				x.PHP = eaPHP(v)
			}
			a.Domains = append(a.Domains, x)
		}
		out.Accounts = append(out.Accounts, a)
	}
	out.Server = compat.Server{Hostname: s.Cfg.Hostname, IP: s.serverIP(), Email: s.Store.Get("contact_email", ""), Nameservers: s.nameservers(), BruteForce: s.bruteConf().On}
	out.Server.Packages = map[string]map[string]string{}
	for _, p := range pk {
		kv := map[string]string{}
		for k, v := range compatPackage(p) {
			if k != "name" {
				kv[k] = fmt.Sprint(v)
			}
		}
		out.Server.Packages[p.Name] = kv
	}
	return out, nil
}

// compatFiles writes the files when something in them has changed.
func (s *Server) compatFiles(ctx context.Context, force bool) error {
	if !compat.Active() {
		return nil
	}
	s.compatMu.Lock()
	defer s.compatMu.Unlock()
	d, err := s.compatData(ctx)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(mustJSON(d)))
	if !force && sum == s.compatSum {
		return nil
	}
	if err := s.Agent.Call(ctx, rpc.MCompatSync, d, nil); err != nil {
		return err
	}
	s.compatSum = sum
	return nil
}

func (s *Server) compatLoop(ctx context.Context) {
	force, full := true, time.Now()
	for {
		s.compatDaily(ctx)
		if time.Since(full) > time.Hour { // the version of the database server may be another one
			force, full = true, time.Now()
		}
		if err := s.compatFiles(ctx, force); err != nil && ctx.Err() == nil {
			s.Log.Warn("compatibility files", "err", err)
		} else {
			force = false
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
	}
}

// ---- plugins ---------------------------------------------------------------------------

func (s *Server) compatAppList(r *http.Request) []compat.App {
	out := []compat.App{}
	if !compat.Active() {
		return out
	}
	if realmOf(r) == RealmUser {
		off, _ := s.offOf(r.Context(), userOf(r))
		for _, a := range compat.ThemeItems() {
			if a.Feature == "" || !slices.Contains(off, a.Feature) {
				out = append(out, a)
			}
		}
		return out
	}
	for _, a := range compat.Registered("whostmgr") {
		if s.compatAllowed(r, a) {
			a.User, a.URLs, a.Full = "", nil, compat.OwnFrame(a.Name)
			if a.Icon != "" && !strings.HasPrefix(a.Icon, "/") {
				a.Icon = compat.IconPath + "/" + filepath.Base(a.Icon)
			}
			if !strings.HasPrefix(a.Icon, compat.CGIPath+"/") && !strings.HasPrefix(a.Icon, compat.IconPath+"/") {
				a.Icon = ""
			}
			out = append(out, a)
		}
	}
	return out
}

// compatAllowed: root opens every plugin, a reseller those that are for all.
func (s *Server) compatAllowed(r *http.Request, a compat.App) bool {
	u := userOf(r)
	return u.Role == "admin" && u.Username == rootUser || u.Role == "reseller" && slices.Contains(a.ACLs, "any")
}

func pluginPath(p string) bool {
	return strings.HasPrefix(p, compat.CGIPath+"/") || strings.HasPrefix(p, compat.TemplatePath+"/") || strings.HasPrefix(p, compat.ThemePath+"/") || strings.HasPrefix(p, compat.IconPath+"/") ||
		strings.HasPrefix(p, compat.WebPath+"/") && !appPath(p) // webmail programs
}

// mountPlugins serves the pages of plugins at the addresses they expect.
func (s *Server) mountPlugins(r chi.Router, realm string) {
	h := func(w http.ResponseWriter, r *http.Request) { s.compatPage(w, r, realm) }
	at := map[string]string{RealmAdmin: compat.CGIPath, RealmUser: compat.ThemePath, RealmWebmail: compat.WebPath}[realm]
	if realm == RealmAdmin {
		r.Get(compat.IconPath+"/{name}", func(w http.ResponseWriter, r *http.Request) {
			n := chi.URLParam(r, "name")
			f := compat.Root + compat.Icons + "/" + n
			if fi, err := os.Stat(f); userOf(r) == nil || n != filepath.Base(n) || !compat.Static(n) || err != nil || !fi.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "private, max-age=3600")
			http.ServeFile(w, r, f)
		})
	}
	if realm == RealmAdmin { // pictures, scripts and texts next to the templates of a registered plugin
		r.Get(compat.TemplatePath+"/*", func(w http.ResponseWriter, r *http.Request) {
			f, ok := compat.TemplateFile(r.URL.Path), false
			if userOf(r) == nil && f != "" && compatOwnToken(w, r) {
				return
			}
			if u := userOf(r); u != nil && f != "" && compat.Active() {
				dir := "/" + strings.Split(r.URL.Path, "/")[2] + "/"
				for _, a := range compat.Registered("whostmgr") {
					ok = ok || s.compatAllowed(r, a) && slices.ContainsFunc(a.URLs, func(x string) bool { return strings.Contains(x+"/", dir) })
				}
			}
			if fi, err := os.Stat(f); !ok || err != nil || !fi.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "private, max-age=3600")
			http.ServeFile(w, r, f)
		})
	}
	for _, m := range []string{"GET", "HEAD", "POST"} {
		r.MethodFunc(m, at+"/*", h)
		if realm == RealmUser { // what several pages of a plugin share
			r.MethodFunc(m, compat.WebPath+"/*", h)
		}
	}
}

var reCompatPage = regexp.MustCompile(`^/cpsess[0-9]{10}`)

// compatOwnToken: pages of plugins name some pictures, scripts and texts
// without the token. It is in the address of the page that asks.
func compatOwnToken(w http.ResponseWriter, r *http.Request) bool {
	u, err := url.Parse(r.Referer())
	if err != nil || u.Host != r.Host || r.Method != "GET" && r.Method != "HEAD" || !strings.HasPrefix(r.URL.Path, "/") || strings.HasPrefix(r.URL.Path, "//") {
		return false
	}
	m := reCompatPage.FindString(u.Path)
	if m == "" || reCompatPage.MatchString(r.URL.Path) {
		return false
	}
	http.Redirect(w, r, m+r.URL.RequestURI(), http.StatusFound)
	return true
}

var compatPass = []string{"Accept", "Accept-Language", "Content-Type", "User-Agent", "Referer", "X-Requested-With", "Origin", "X-Csrftoken"}

func (s *Server) compatPage(w http.ResponseWriter, r *http.Request, realm string) {
	u, ss := userOf(r), sessionOf(r)
	if u == nil && (compat.Static(r.URL.Path) || strings.HasSuffix(r.URL.Path, ".json")) && compatOwnToken(w, r) {
		return
	}
	if u == nil || ss == nil || r.Context().Value(kToken) != nil { // people only, with the token in the address
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	p := r.URL.Path
	if !compat.Active() || filepath.Clean(p) != strings.TrimSuffix(p, "/") {
		http.NotFound(w, r)
		return
	}
	in, most := rpc.CompatRun{Remote: u.Username, Path: p}, int64(16<<20)
	dir, at := compat.Root+compat.CGI, compat.CGIPath
	if realm == RealmWebmail {
		if _, ok := compat.WebmailFor(p); !ok || !u.SystemUser || ss.Mailbox == "" {
			http.NotFound(w, r)
			return
		}
		in.User, in.Remote, in.Mailbox, dir, at, most = u.Username, ss.Mailbox, ss.Mailbox, compat.Root+compat.Web, compat.WebPath, 22<<20 // attachments; the agent takes 32 MB as base64
	} else if realm == RealmUser {
		if !u.SystemUser {
			http.NotFound(w, r)
			return
		}
		in.User, dir, at = u.Username, compat.Root+compat.Theme, compat.ThemePath
		if strings.HasPrefix(p, compat.WebPath+"/") {
			if _, ok := compat.WebmailFor(p); ok { // programs for mailboxes are opened on the webmail port
				http.NotFound(w, r)
				return
			}
			dir, at = compat.Root+compat.Web, compat.WebPath
		}
	} else if a, ok := compat.AppFor("whostmgr", p); !ok || !s.compatAllowed(r, a) {
		http.Error(w, "This plugin is not registered or not for you.", http.StatusForbidden)
		return
	}
	file := dir + strings.TrimPrefix(p, at)
	if fi, err := os.Stat(file); err == nil && fi.IsDir() {
		if !strings.HasSuffix(p, "/") {
			http.Redirect(w, r, compatTokenPath(ss)+p+"/", http.StatusSeeOther)
			return
		}
		for _, n := range []string{"index.live.php", "index.php", "index.cgi", "index.html"} {
			if _, err := os.Stat(file + "/" + n); err == nil {
				in.Path, file = p+n, file+"/"+n
				break
			}
		}
	}
	script := realm == RealmUser && strings.HasSuffix(file, ".html.tt") && isFile(file)
	if base, ok := strings.CutSuffix(file, ".html"); ok && realm == RealmUser && !isFile(file) && isFile(file+".tt") {
		if isFile(base + ".live.php") { // the same page without the frame of the other panel
			http.Redirect(w, r, compatTokenPath(ss)+strings.TrimSuffix(in.Path, ".html")+".live.php", http.StatusSeeOther)
			return
		}
		in.Path, file, script = in.Path+".tt", file+".tt", true
	}
	for _, part := range strings.Split(in.Path, "/") {
		if e := filepath.Ext(part); e == ".php" || e == ".cgi" || e == ".pl" {
			script = true
		}
	}
	if !script {
		if _, err := os.Stat(file); errors.Is(err, fs.ErrPermission) && realm == RealmAdmin && u.Role == "admin" && r.Method != "POST" && compat.Static(file) {
			in.Method, in.Host, in.Token = r.Method, r.Host, compatTokenPath(ss)
			s.compatRun(w, r, in, u.Username) // only root can read it
			return
		}
		if fi, err := os.Stat(file); err != nil || !fi.Mode().IsRegular() || strings.HasPrefix(filepath.Base(file), ".") || strings.HasSuffix(file, ".conf") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(w, r, file)
		return
	}
	if r.Method == "POST" {
		if o := r.Header.Get("Origin"); o != "" && o != "null" && strings.TrimPrefix(strings.TrimPrefix(o, "https://"), "http://") != r.Host {
			http.Error(w, "The request comes from another site.", http.StatusForbidden)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
		if err != nil {
			http.Error(w, fmt.Sprintf("The request is larger than %d MB.", most>>20), http.StatusRequestEntityTooLarge)
			return
		}
		in.Body = b
	}
	in.Method, in.Query, in.Host, in.IP, in.Token = r.Method, r.URL.RawQuery, r.Host, s.clientIP(r), compatTokenPath(ss)
	in.Header = map[string]string{}
	for _, k := range compatPass {
		if v := r.Header.Get(k); v != "" {
			in.Header[k] = v
		}
	}
	if realm == RealmWebmail { // these programs name their own requests with a header
		for k, v := range r.Header {
			if k == "Accept-Encoding" || strings.HasPrefix(k, "X-") && !strings.HasPrefix(k, "X-Forwarded") && !strings.HasPrefix(k, "X-Xpanel") && k != "X-Real-Ip" && k != "X-Csrf-Token" {
				in.Header[k] = v[0]
			}
		}
	}
	cookies := []string{}
	for _, c := range r.Cookies() {
		if !strings.HasPrefix(c.Name, "xp_") { // never the login of the panel
			cookies = append(cookies, c.Name+"="+c.Value)
		}
	}
	if len(cookies) > 0 {
		in.Header["Cookie"] = strings.Join(cookies, "; ")
	}
	s.compatRun(w, r, in, u.Username)
}

func (s *Server) compatRun(w http.ResponseWriter, r *http.Request, in rpc.CompatRun, user string) {
	var page rpc.CompatPage
	if err := s.Agent.Call(r.Context(), rpc.MCompatRun, in, &page); err != nil {
		s.Log.Warn("plugin", "path", in.Path, "user", user, "err", err)
		code := map[string]int{"not_found": 404, "forbidden": 403}[agentCode(err)]
		if code == 0 {
			code = 502
		}
		msg := "The plugin did not answer. The panel's log says why."
		if in.User == "" && userOf(r).Role == "admin" { // root may know at once
			msg += "\n\n" + err.Error()
		}
		http.Error(w, msg, code)
		return
	}
	for _, h := range page.Header {
		switch k := http.CanonicalHeaderKey(h[0]); k {
		case "Content-Length", "Connection", "Transfer-Encoding", "Strict-Transport-Security", "X-Powered-By":
		case "Set-Cookie":
			if !strings.HasPrefix(strings.TrimSpace(h[1]), "xp_") {
				w.Header().Add(k, h[1])
			}
		default:
			w.Header().Set(k, h[1])
		}
	}
	w.WriteHeader(page.Status)
	if r.Method != "HEAD" {
		_ = http.NewResponseController(w).SetWriteDeadline(s.Now().Add(30 * time.Minute))
		_, err := w.Write(page.Body)
		for err == nil && page.Rest != "" {
			id := page.Rest
			page = rpc.CompatPage{}
			if err = s.Agent.Call(r.Context(), rpc.MCompatRun, rpc.CompatRun{User: in.User, Mailbox: in.Mailbox, Rest: id}, &page); err == nil {
				_, err = w.Write(page.Body)
			}
		}
		if err != nil {
			panic(http.ErrAbortHandler) // headers are out: the browser must not take it for a whole file
		}
	}
}

// compatTokenPath is the first part of the address in the form plugins look for.
func compatTokenPath(ss *store.Session) string {
	if ss.URLToken == "" {
		return ""
	}
	return compatPrefix + ss.URLToken
}

var compatEvents = map[string]string{"account.create": "Create", "account.terminate": "Remove", "account.modify": "Modify", "account.suspend": "suspendacct", "account.unsuspend": "unsuspendacct", "account.package": "change_package"}

// compatEvent tells plugins about a finished change of an account.
func (s *Server) compatEvent(action, account string) {
	ev := compatEvents[action]
	if ev == "" || !compat.Active() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := s.compatFiles(ctx, false); err != nil { // they read the files
			s.Log.Warn("compatibility files", "err", err)
		}
		s.compatSend(ctx, "Whostmgr", "Accounts::"+ev, "post", s.compatAbout(ctx, account))
	}()
}

var compatDBEvents = map[string][]string{"db.create": {"create_database"}, "db.delete": {"delete_database"}, "db.rename": {"rename_database"}, "db.adopt": {"create_database"},
	"db.user_create": {"create_user"}, "db.user_delete": {"delete_user"}, "db.user_rename": {"rename_user"}, "db.wizard": {"create_database", "create_user"}}

// compatDBEvent tells plugins about a finished change of databases and their users.
func (s *Server) compatDBEvent(account, action, name, other string) {
	evs := compatDBEvents[action]
	if evs == nil || !compat.Active() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := s.compatFiles(ctx, false); err != nil { // they read the files
			s.Log.Warn("compatibility files", "err", err)
		}
		for _, ev := range evs {
			args := map[string]string{"name": name}
			switch {
			case strings.HasPrefix(ev, "rename_"):
				args = map[string]string{"oldname": name, "newname": other}
			case action == "db.wizard" && ev == "create_user":
				args["name"] = other
			}
			s.compatSend(ctx, "Cpanel", "UAPI::Mysql::"+ev, "post", map[string]any{"user": account, "args": args})
		}
	}()
}

func (s *Server) compatSend(ctx context.Context, category, event, stage string, data map[string]any) {
	if err := s.Agent.Call(ctx, rpc.MCompatHook, rpc.CompatHook{Category: category, Event: event, Stage: stage, Data: data}, nil); err != nil {
		s.Log.Warn("hooks of plugins", "event", event, "stage", stage, "err", err)
	}
}

// compatAbout is what the commands of plugins are told about an account.
func (s *Server) compatAbout(ctx context.Context, account string) map[string]any {
	data := map[string]any{"user": account, "args": map[string]string{"user": account}}
	if u, err := s.userByName(ctx, account); err == nil {
		data["domain"], data["homedir"], data["contactemail"], data["owner"], data["plan"] = u.PrimaryDomain, u.Home, u.Email, cmpOr(u.OwnerName, rootUser), u.PackageName
	}
	return data
}

// compatBefore tells plugins about a change that comes next. They read the old
// state, so it waits for them, but not for ever.
func (s *Server) compatBefore(category, event string, data map[string]any) {
	if !compat.Active() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s.compatSend(ctx, category, event, "pre", data)
}

// compatRestored: an account came out of a backup.
func (s *Server) compatRestored(account string) {
	if !compat.Active() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := s.compatFiles(ctx, false); err != nil {
			s.Log.Warn("compatibility files", "err", err)
		}
		s.compatSend(ctx, "PkgAcct", "Restore", "post", s.compatAbout(ctx, account))
	}()
}

// compatDomain tells plugins about a new, a removed or a moved website.
func (s *Server) compatDomain(account, change string, d store.Domain, folder string) {
	if !compat.Active() {
		return
	}
	label := strings.TrimSuffix(d.Name, "."+d.ParentName)
	args := map[string]string{"dir": folder, "domain": d.Name, "newdomain": d.Name, "subdomain": label, "rootdomain": d.ParentName}
	data := map[string]any{"user": account, "domain": d.Name, "subdomain": label, "rootdomain": d.ParentName, "args": args}
	category, event := "Cpanel", "Api2::SubDomain::addsubdomain"
	switch {
	case change == "moved":
		event = "Api2::SubDomain::changedocroot"
	case change == "removed" && d.Kind == "sub":
		category, event = "Whostmgr", "Domain::delsubdomain"
	case change == "removed":
		category, event = "Whostmgr", "Domain::unpark"
	case d.Kind == "addon":
		event = "Api2::AddonDomain::addaddondomain"
	case d.Kind == "alias":
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := s.compatFiles(ctx, false); err != nil {
			s.Log.Warn("compatibility files", "err", err)
		}
		s.compatSend(ctx, category, event, "post", data)
	}()
}

// compatDaily is the nightly maintenance other software waits for.
func (s *Server) compatDaily(ctx context.Context) {
	if !compat.Active() || s.Now().Hour() != 4 {
		return
	}
	day := s.Now().Format("2006-01-02")
	if s.Store.Get("compat_daily", "") == day {
		return
	}
	if err := s.Store.Set("compat_daily", day); err != nil {
		return
	}
	for _, stage := range []string{"pre", "post"} {
		if err := s.Agent.Call(ctx, rpc.MCompatHook, rpc.CompatHook{Category: "System", Event: "upcp", Stage: stage}, nil); err != nil {
			s.Log.Warn("hooks of plugins", "event", "upcp", "err", err)
		}
	}
}
