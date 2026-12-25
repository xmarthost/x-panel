package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/store"
)

// compatAs calls a function the way the commands on the server do.
func compatAs(t *testing.T, e *env, user, api, module, fn string, kv ...string) map[string]any {
	t.Helper()
	u, err := store.One[store.User](t.Context(), e.srv.Store.DB, `SELECT * FROM users WHERE username=?`, user)
	if err != nil {
		t.Fatal(err)
	}
	args := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		args.Add(kv[i], kv[i+1])
	}
	r := httptest.NewRequest("POST", "/", nil)
	c := e.srv.compatLocalCall(r, &u, args)
	if u.Role != "admin" {
		c.user = &u
	} else if api != "whm" {
		if c.user, err = e.srv.compatAccount(c, c.arg("run_as")); err != nil {
			t.Fatal(err)
		}
	}
	var out any
	switch api {
	case "whm":
		out = c.whm(fn)
	case "uapi":
		out = c.uapi(module, fn)
	default:
		out = c.api2(module, fn)
	}
	b, _ := json.Marshal(out)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

func dig(m any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			x, _ := m.(map[string]any)
			m = x[k]
		case int:
			l, _ := m.([]any)
			if k >= len(l) {
				return nil
			}
			m = l[k]
		}
	}
	return m
}

func TestCompatWHM(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	e.ag.result = map[string]any{rpc.MPHPVersions: rpc.PHPVersionsResult{Versions: []rpc.PHPVersion{{Version: "8.3", Installed: true, Default: true}, {Version: "8.4"}}}}
	e.tenant("alice", "alice.e2e.test")
	whm := func(fn string, kv ...string) map[string]any {
		t.Helper()
		return compatAs(t, e, "root", "whm", "", fn, kv...)
	}
	must := func(m map[string]any, what string) {
		t.Helper()
		if dig(m, "metadata", "result") != 1.0 {
			t.Fatalf("%s: %v", what, m)
		}
	}
	if m := whm("version"); dig(m, "data", "version") != CompatVersion || dig(m, "metadata", "command") != "version" || dig(m, "metadata", "version") != 1.0 {
		t.Errorf("version: %v", m)
	}
	if m := whm("no_such"); dig(m, "metadata", "result") != 0.0 || !strings.Contains(dig(m, "metadata", "reason").(string), "no_such") || m["data"] != nil {
		t.Errorf("unknown function: %v", m)
	}
	m := whm("listaccts")
	must(m, "listaccts")
	a := dig(m, "data", "acct", 0).(map[string]any)
	if a["user"] != "alice" || a["domain"] != "alice.e2e.test" || a["suspended"] != 0.0 {
		t.Errorf("listaccts: %v", a)
	}
	for _, k := range []string{"disklimit", "diskused", "plan", "owner", "ip", "startdate", "unix_startdate", "suspendreason", "maxpop", "maxsql", "theme", "uid", "email", "partition", "shell"} {
		if a[k] == nil {
			t.Errorf("listaccts has no %s", k)
		}
	}
	if m := whm("listaccts", "search", "nobody", "searchtype", "user"); len(dig(m, "data", "acct").([]any)) != 0 {
		t.Errorf("search: %v", m)
	}
	if m := whm("listaccts", "want", "user,ip"); len(dig(m, "data", "acct", 0).(map[string]any)) != 2 {
		t.Errorf("want: %v", m)
	}
	pk := dig(whm("listpkgs"), "data", "pkg", 0, "name")
	if pk == nil {
		t.Fatal("no package")
	}
	must(whm("suspendacct", "user", "alice", "reason", "unpaid"), "suspend")
	if a := dig(whm("accountsummary", "user", "alice"), "data", "acct", 0); dig(a, "suspended") != 1.0 || dig(a, "suspendreason") != "unpaid" {
		t.Errorf("suspended: %v", a)
	}
	must(whm("unsuspendacct", "user", "alice"), "unsuspend")
	must(whm("passwd", "user", "alice", "password", "Zk38-vwQp-1mnX"), "passwd")
	must(whm("changepackage", "user", "alice", "pkg", pk.(string)), "changepackage")
	if m := whm("createacct", "username", "bob", "domain", "bob.e2e.test"); dig(m, "metadata", "result") != 0.0 {
		t.Errorf("without a password: %v", m)
	}
	m = whm("createacct", "username", "bob", "domain", "bob.e2e.test", "password", "Zk38-vwQp-1mnX", "plan", pk.(string), "contactemail", "b@bob.e2e.test")
	must(m, "createacct")
	if dig(m, "data", "package") != pk || dig(m, "data", "nameserver") == nil {
		t.Errorf("createacct: %v", m)
	}
	if u := dig(whm("create_user_session", "user", "bob", "service", "cpaneld"), "data", "url"); u == nil || !strings.Contains(u.(string), "/login/once/") {
		t.Errorf("session: %v", u)
	}
	if m := whm("domainuserdata", "domain", "bob.e2e.test"); dig(m, "data", "userdata", "documentroot") != "/home/bob/public_html" || dig(m, "data", "userdata", "user") != "bob" {
		t.Errorf("domainuserdata: %v", m)
	}
	v := dig(whm("php_get_installed_versions"), "data", "versions", 0)
	if s, _ := v.(string); !strings.HasPrefix(s, "ea-php") {
		t.Fatalf("php: %v", v)
	}
	must(whm("php_set_vhost_versions", "version", v.(string), "vhost-0", "bob.e2e.test"), "php_set_vhost_versions")
	if m := whm("php_set_vhost_versions", "version", "ea-php12", "vhost", "bob.e2e.test"); dig(m, "metadata", "result") != 0.0 {
		t.Errorf("unknown PHP version: %v", m)
	}
	if m := whm("removeacct", "domain", "bob.e2e.test"); dig(m, "metadata", "result") != 0.0 {
		t.Errorf("remove by domain: %v", m)
	}
	must(whm("removeacct", "username", "bob"), "removeacct")
}

func TestCompatUAPI(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	e.tenant("alice", "alice.e2e.test")
	e.tenant("carol", "carol.e2e.test")
	for _, who := range []string{"alice", "root"} { // the account itself, and root for it
		name := "wp" + who
		call := func(module, fn string, kv ...string) any {
			t.Helper()
			if who == "root" {
				kv = append(kv, "run_as", "alice")
			}
			m := compatAs(t, e, who, "uapi", module, fn, kv...)
			if m["status"] != 1.0 || m["errors"] != nil {
				t.Fatalf("%s %s::%s: %v", who, module, fn, m)
			}
			return m["data"]
		}
		if d := call("DomainInfo", "list_domains"); dig(d, "main_domain") != "alice.e2e.test" || dig(d, "addon_domains") == nil {
			t.Errorf("list_domains: %v", d)
		}
		if d := call("DomainInfo", "domains_data"); dig(d, "main_domain", "documentroot") != "/home/alice/public_html" || dig(d, "main_domain", "type") != "main_domain" {
			t.Errorf("domains_data: %v", d)
		}
		if d := call("Mysql", "get_restrictions"); dig(d, "prefix") != "alice_" {
			t.Errorf("restrictions: %v", d)
		}
		call("Mysql", "create_database", "name", "alice_"+name)
		call("Mysql", "create_user", "name", "alice_"+name, "password", "Zk38-vwQp-1mnX")
		call("Mysql", "set_privileges_on_database", "user", "alice_"+name, "database", "alice_"+name, "privileges", "ALL PRIVILEGES")
		if d := call("Mysql", "list_databases"); dig(d, 0, "database") != "alice_"+name || !slices.Contains(dig(d, 0, "users").([]any), any("alice_"+name)) {
			t.Errorf("list_databases: %v", d)
		}
		call("Mysql", "delete_user", "name", "alice_"+name)
		call("Mysql", "delete_database", "name", "alice_"+name)
		if d := call("Quota", "get_quota_info"); dig(d, "megabytes_used") == nil || dig(d, "megabyte_limit") == nil {
			t.Errorf("quota: %v", d)
		}
		if d := call("Variables", "get_user_information"); dig(d, "user") != "alice" || dig(d, "home") != "/home/alice" {
			t.Errorf("user: %v", d)
		}
	}
	if m := compatAs(t, e, "alice", "uapi", "Nope", "nothing"); m["status"] != 0.0 || !strings.Contains(dig(m, "errors", 0).(string), "Nope::nothing") {
		t.Errorf("unknown function: %v", m)
	}
	m := compatAs(t, e, "alice", "api2", "Cron", "add_line", "command", "/usr/bin/true", "minute", "5", "hour", "*", "day", "*", "month", "*", "weekday", "*")
	key := dig(m, "cpanelresult", "data", 0, "linekey")
	if dig(m, "cpanelresult", "event", "result") != 1.0 || key == nil {
		t.Fatalf("cron: %v", m)
	}
	if m := compatAs(t, e, "alice", "api2", "Cron", "listcron"); dig(m, "cpanelresult", "data", 0, "command") != "/usr/bin/true" {
		t.Errorf("listcron: %v", m)
	}
	if m := compatAs(t, e, "carol", "api2", "Cron", "remove_line", "linekey", key.(string)); dig(m, "cpanelresult", "event", "result") != 0.0 {
		t.Errorf("another account removed the cron job: %v", m)
	}
}

func TestCompatHTTP(t *testing.T) {
	e := newEnv(t)
	e.tenant("alice", "alice.e2e.test")
	s := e.adminLogin(t)
	tok, _ := mkToken(t, s, map[string]any{"name": "billing", "privs": []string{"list-accts"}})
	me := "admin"
	if err := e.srv.Store.DB.QueryRow(`SELECT u.username FROM api_tokens t JOIN users u ON u.id=t.user_id`).Scan(&me); err != nil {
		t.Fatal(err)
	}
	get := func(path, auth string) (int, map[string]any) {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = "192.0.2.77:999"
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h := e.admin
		if strings.HasPrefix(path, "/execute") {
			h = e.user
		}
		h.ServeHTTP(w, r)
		m := map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	if code, m := get("/json-api/listaccts?api.version=1", "whm "+me+":"+tok); code != 200 || dig(m, "data", "acct", 0, "user") != "alice" {
		t.Errorf("listaccts: %d %v", code, m)
	}
	if code, m := get("/json-api/removeacct?api.version=1&username=alice", "whm "+me+":"+tok); code != 200 || dig(m, "metadata", "result") != 0.0 {
		t.Errorf("a token without that privilege removed an account: %d %v", code, m)
	}
	for _, a := range []string{"", "whm other:" + tok, "whm " + me + ":xpt_0000", "cpanel " + me + ":" + tok} {
		if code, _ := get("/json-api/listaccts?api.version=1", a); code != 401 && code != 403 {
			t.Errorf("%q: %d", a, code)
		}
	}
	if code, _ := get("/execute/DomainInfo/list_domains", "cpanel "+me+":"+tok); code != 401 && code != 403 {
		t.Errorf("a token of the administration on the hosting port: %d", code)
	}
}

func TestCompatPlugins(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	old := compat.Root
	compat.Root = t.TempDir()
	t.Cleanup(func() { compat.Root = old })
	put := func(f, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(compat.Root+f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(compat.Root+f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("/usr/local/bin/x", "")
	e.tenant("alice", "alice.e2e.test")
	if err := compat.On(); err != nil {
		t.Fatal(err)
	}
	put(compat.Items+"/dynamicui_hi.conf", "file=>hi,itemdesc=>Hi,url=>hi/index.live.php,group=>files\n")
	put(compat.Theme+"/hi/index.live.php", "<?php")
	put(compat.Theme+"/hi/hi.css", "body{}")
	put(compat.CGI+"/adm/index.php", "<?php")
	put(compat.Apps+"/adm.conf", "name=adm\nservice=whostmgr\nurl=/cgi/adm\n")
	e.ag.result = map[string]any{rpc.MCompatRun: rpc.CompatPage{Status: 200, Header: [][2]string{{"Content-Type", "text/html"}, {"Set-Cookie", "xp_user_session=stolen"}, {"Set-Cookie", "own=1"}}, Body: []byte("page")}}

	s := mustLogin(t, e, e.user, "alice", "")
	if c, m := s.call("GET", "/api/v1/auth/me", nil); c != 200 || dig(m, "plugins", 0, "name") != "hi" {
		t.Errorf("plugins of the account: %d %v", c, m["plugins"])
	}
	get := func(h http.Handler, s *sess, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = "192.0.2.1:9"
		if s != nil {
			r.AddCookie(s.cookie)
			r.RemoteAddr = s.ip + ":9"
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	cp := strings.Replace(s.base, "/xpsess", "/cpsess", 1)
	for _, b := range []string{s.base, cp} {
		w := get(e.user, s, b+"/frontend/jupiter/hi/index.live.php?a=1")
		if w.Code != 200 || w.Body.String() != "page" || w.Header().Get("X-Frame-Options") != "SAMEORIGIN" || len(w.Header()["Set-Cookie"]) != 1 {
			t.Errorf("page at %s: %d %v", b, w.Code, w.Header())
		}
	}
	var run rpc.CompatRun
	_ = json.Unmarshal(e.ag.find(rpc.MCompatRun)[0].Params, &run)
	if run.User != "alice" || run.Query != "a=1" || run.Token != cp || strings.Contains(run.Header["Cookie"], "xp_") {
		t.Errorf("request: %+v", run)
	}
	if w := get(e.user, s, s.base+"/frontend/jupiter/hi/hi.css"); w.Code != 200 || w.Body.String() != "body{}" {
		t.Errorf("css: %d", w.Code)
	}
	if w := get(e.user, s, "/frontend/jupiter/hi/index.live.php"); w.Code != 303 {
		t.Errorf("without the token in the address: %d", w.Code)
	}
	for _, x := range []struct{ path, referer, to string }{
		{"/3rdparty/x/en.json", "http://example.com" + cp + "/frontend/jupiter/hi/index.live.php", cp + "/3rdparty/x/en.json"},
		{"/3rdparty/x/en.json", "http://evil.e2e.test" + cp + "/a", "/login"}, {"/3rdparty/x/en.json", "http://example.com/login", "/login"},
		{"/3rdparty/x/a.cgi", "http://example.com" + cp + "/a", "/login"}, {"/3rdparty/x/en.json", "", "/login"},
	} { // a text that the page names without its token
		r := httptest.NewRequest("GET", x.path, nil)
		r.AddCookie(s.cookie)
		r.RemoteAddr = s.ip + ":9"
		r.Header.Set("Referer", x.referer)
		w := httptest.NewRecorder()
		e.user.ServeHTTP(w, r)
		if l := w.Header().Get("Location"); l != x.to {
			t.Errorf("%+v: %d %q", x, w.Code, l)
		}
	}
	if w := get(e.user, s, s.base+"/frontend/jupiter/dynamicui/dynamicui_hi.conf"); w.Code != 404 {
		t.Errorf("conf: %d", w.Code)
	}
	e.ag.rootPW = tPW
	root := mustLogin(t, e, e.admin, "root", "")
	if w := get(e.admin, root, root.base+"/cgi/adm/"); w.Code != 200 {
		t.Errorf("root: %d %s", w.Code, w.Body)
	}
	if w := get(e.admin, root, root.base+"/cgi/other/index.php"); w.Code != 403 {
		t.Errorf("not registered: %d", w.Code)
	}
	for _, x := range []struct {
		base, origin string
		want         int
	}{{root.base, "", 200}, {root.base, "http://evil.e2e.test", 403}, {sessPrefix + "0000000000", "", 415}} {
		r := httptest.NewRequest("POST", x.base+"/cgi/adm/index.php", strings.NewReader("a=1"))
		r.AddCookie(root.cookie)
		r.RemoteAddr = root.ip + ":9"
		r.Header.Set("Origin", x.origin)
		w := httptest.NewRecorder()
		if e.admin.ServeHTTP(w, r); w.Code != x.want {
			t.Errorf("form at %s from %q: %d", x.base, x.origin, w.Code)
		}
	}
	e.reseller("resi")
	rs, _ := e.login(e.admin, "resi", tPW, "", "192.0.2.9")
	if w := get(e.admin, rs, rs.base+"/cgi/adm/"); w.Code != 403 {
		t.Errorf("a reseller opened a plugin of root: %d", w.Code)
	}
	if err := e.srv.compatFiles(t.Context(), true); err != nil || len(e.ag.find(rpc.MCompatSync)) != 1 {
		t.Error("account files", err)
	}
	var files rpc.CompatSync
	_ = json.Unmarshal(e.ag.find(rpc.MCompatSync)[0].Params, &files)
	if a := files.Accounts; len(a) != 2 || a[0].User != "alice" || a[0].Domain != "alice.e2e.test" || a[0].Owner != "rootadmin" || len(a[0].Domains) != 1 || a[0].Domains[0].DocRoot != "/home/alice/public_html" {
		t.Errorf("account files: %+v", files)
	}
}
