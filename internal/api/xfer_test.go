// SPDX-License-Identifier: Apache-2.0

package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/dnsx"
	"github.com/xmarthost/x-panel/internal/xfer"
)

// xferFakeDir is the fake agent's xfer directory ("" = xfer methods unhandled).
var xferFakeDir string

// xferPackSource gives the archive another server packs.
var xferPackSource func(user string) []byte

// fakeXfer answers xfer.* like the agent, using the real parser.
func fakeXfer(method string, b []byte) (any, bool, error) {
	if !strings.HasPrefix(method, "xfer.") || xferFakeDir == "" {
		return nil, false, nil
	}
	switch method {
	case rpc.MXferList:
		return rpc.XferArchiveList{Archives: []rpc.XferArchive{}, Dir: xferFakeDir}, true, nil
	case rpc.MXferAnalyse:
		var p rpc.XferArchiveRef
		_ = json.Unmarshal(b, &p)
		m, err := xfer.Analyse(filepath.Join(xferFakeDir, filepath.Base(p.Archive)), xfer.DefaultLimits)
		if err != nil {
			var xe *xfer.Error
			code := "action_failed"
			if e, ok := err.(*xfer.Error); ok {
				xe = e
				code = xe.Code.Error()
			}
			return nil, true, &rpc.Error{Code: code, Message: "analyse"}
		}
		return rpc.XferAnalyseResult{Model: *m, Secrets: m.Secrets}, true, nil
	case rpc.MXferRestoreHome:
		return rpc.XferRestoreResult{Files: 1, Bytes: 10}, true, nil
	case rpc.MXferRestoreDB:
		var p rpc.XferRestoreDB
		_ = json.Unmarshal(b, &p)
		if !strings.HasPrefix(p.DB, p.Owner+"_") {
			return nil, true, &rpc.Error{Code: "invalid_db_name"}
		}
		return rpc.XferRestoreResult{Files: 1, Bytes: 25}, true, nil
	case rpc.MXferExport:
		var p rpc.XferExport
		_ = json.Unmarshal(b, &p)
		var man xfer.Manifest
		_ = json.Unmarshal(p.Manifest, &man)
		f, _ := os.Create(filepath.Join(xferFakeDir, p.Archive))
		gz := gzip.NewWriter(f)
		w := xfer.NewWriter(gz)
		_ = w.AddBytes("homedir/public_html/index.html", []byte("hi"))
		for _, d := range p.Databases {
			_ = w.AddBytes("mysql/"+d+".sql", []byte("CREATE TABLE t(i int);"))
		}
		for _, bl := range p.Blobs {
			_ = w.AddBytes(bl.Name, []byte(bl.Content))
		}
		err := w.Close(man)
		gz.Close()
		f.Close()
		if err != nil {
			return nil, true, err
		}
		return rpc.XferExportResult{Archive: p.Archive, Files: 1 + len(p.Databases) + len(p.Blobs)}, true, nil
	case rpc.MXferPassword:
		return rpc.Empty{}, true, nil
	case rpc.MXferFetch: // the other server packs an account
		var p rpc.XferFetch
		_ = json.Unmarshal(b, &p)
		src := xferPackSource(p.Pack)
		return rpc.XferFetchResult{Bytes: int64(len(src))}, true, os.WriteFile(filepath.Join(xferFakeDir, p.Archive), src, 0o600)
	case rpc.MXferDelete:
		return rpc.Empty{}, true, nil
	case rpc.MXferRemote:
		return xfer.ParseScan("XPHOST old.e2e.test\nXPVER 11.136.0.1\nXPUSERS\ncarol:DNS=carol.test\ndave:DNS=dave.test\ndave:OWNER=root\nXPRES dave:create-acct,kill-acct,bogus\n" +
			`XPPKG {"data":{"pkg":[{"name":"gold","QUOTA":"unlimited","MAXSQL":5,"FEATURELIST":"default"}]}}` + "\n" +
			`XPHULKwhite {"data":{"ips_in_list":{"198.51.100.9":"office"}}}` + "\nXPEND\n"), true, nil
	case rpc.MXferLive:
		return rpc.XferLiveResult{Steps: []rpc.XferLiveStep{{Name: "dns", OK: true, Log: "swapped"}, {Name: "mail", OK: true}, {Name: "proxy"}, {Name: "logins", OK: true}}}, true, nil
	case rpc.MXferLog:
		return rpc.XferLogResult{}, true, nil
	}
	return nil, false, nil
}

// "Old-Pass-2026!" as the operating system stores it
const testCrypt = "$6$e2etest$jFlm4EC8QfYETa3BiFESPqzrrrrFNi7zh0VD7HlzZdXqShluXIVoYxpqWzCrbU5so1nWzzLyLXCvlczjkD8nE1"

func writeCpmove(t *testing.T, dir, user, domain string) string {
	t.Helper()
	r := "cpmove-" + user + "/"
	files := []struct{ n, b string }{
		{r + "cp/" + user, "USER=" + user + "\nDNS=" + domain + "\nPLAN=gold\nMAXADDON=3\nMAXSUB=unlimited\nMAXPARK=5\nCONTACTEMAIL=owner@example.org\n"},
		{r + "userdata/main", "---\naddon_domains: {}\nmain_domain: " + domain + "\nparked_domains:\n  - parked-" + domain + "\nsub_domains:\n  - blog." + domain + "\n"},
		{r + "homedir/public_html/index.html", "<h1>synthetic</h1>"},
		{r + "mysql/" + user + "_wp.sql", "CREATE TABLE t (id int);\n"},
		{r + "dnszones/" + domain + ".db", "$TTL 300\nwww 300 IN A 192.0.2.10\n"},
		{r + "va/" + domain, "info@" + domain + ": someone@example.org\n"},
		{r + "etc/" + domain + "/passwd", "info:x:1000:1000::/home/" + user + "/mail/" + domain + "/info:/home/" + user + "\n"},
		{r + "cron/" + user, "* * * * * true\n"},
		{r + "quota", "500\n"},
		{r + "domainkeys/private/" + domain, "-----BEGIN RSA PRIVATE KEY-----\nx\n-----END RSA PRIVATE KEY-----\n"},
		{r + "shadow", testCrypt},
		{r + "proftpdpasswd", "dev@" + domain + ":" + testCrypt + ":1:1:" + user + ":/home/" + user + "/public_html/dev:/bin/ftpsh\n"},
		{r + "mysql.sql", "GRANT USAGE ON *.* TO '" + user + "_u'@'localhost' IDENTIFIED BY PASSWORD '*" + strings.Repeat("C", 40) + "';\nGRANT ALL PRIVILEGES ON `" + user + "\\_wp`.* TO '" + user + "_u'@'localhost';\n"},
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		tw.WriteHeader(&tar.Header{Name: f.n, Mode: 0o644, Size: int64(len(f.b)), Typeflag: tar.TypeReg})
		tw.Write([]byte(f.b))
	}
	tw.Close()
	gz.Close()
	name := "cpmove-" + user + ".tar.gz"
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestXferAnalyseImportExport(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	e := newEnv(t)
	as := mustLoginAdmin(t, e)
	archive := writeCpmove(t, xferFakeDir, "carol", "carol.test")

	code, m := as.call("POST", "/api/v1/admin/xfer/analyse", map[string]any{"archive": archive})
	if code != 200 {
		t.Fatalf("analyse %d %v", code, m)
	}
	model := m["model"].(map[string]any)
	if model["format"] != "cpanel" || len(m["conflicts"].([]any)) != 0 || len(model["unsupported"].([]any)) != 0 {
		t.Fatalf("analyse: %v", m)
	}
	if code, m := as.call("POST", "/api/v1/admin/xfer/analyse", map[string]any{"archive": "../etc/passwd.tar.gz"}); code != 400 || m["error"] != "xfer_invalid_archive" {
		t.Fatalf("bad name: %d %v", code, m)
	}

	// conflict: username / domain already exist
	e.tenant("dave", "dave.test")
	dup := writeCpmove(t, xferFakeDir, "dave", "dave.test")
	_, m = as.call("POST", "/api/v1/admin/xfer/analyse", map[string]any{"archive": dup})
	if c := m["conflicts"].([]any); len(c) < 2 {
		t.Fatalf("conflicts: %v", m["conflicts"])
	}

	code, m = as.call("POST", "/api/v1/admin/xfer/import", map[string]any{"archive": archive, "make_package": true})
	if code != 200 {
		t.Fatalf("import %d %v", code, m)
	}
	for e.srv.Jobs().RunOnce(context.Background()) {
	}
	var status, report string
	if err := e.srv.Store.DB.QueryRow(`SELECT status, report FROM xfer_runs WHERE job_id=?`, m["job_id"]).Scan(&status, &report); err != nil {
		t.Fatal(err)
	}
	if status != "done" {
		t.Fatalf("status %s: %s", status, report)
	}
	var rep XferReport
	json.Unmarshal([]byte(report), &rep)
	got := map[string]string{}
	for _, s := range rep.Steps {
		got[s.Part+":"+s.Item] = s.Status
	}
	for k, want := range map[string]string{"account:carol": "ok", "package:gold": "ok", "ftp:dev@carol.test": "ok", "database_user:carol_u": "ok", "cron:true": "ok", "domain:parked-carol.test": "ok", "domain:blog.carol.test": "ok",
		"dns:carol.test": "ok", "home:": "ok", "database:carol_wp": "ok", "mailbox:info@carol.test": "action_required",
		"forwarder:info@carol.test → someone@example.org": "ok"} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q (report %s)", k, got[k], want, report)
		}
	}
	var n int
	e.srv.Store.DB.QueryRow(`SELECT COUNT(*) FROM domains d JOIN users u ON u.id=d.user_id WHERE u.username='carol'`).Scan(&n)
	if n != 3 {
		t.Fatalf("domains created: %d", n)
	}
	if c, code := e.login(e.user, "carol", "Old-Pass-2026!", "", "198.51.100.71"); c == nil { // the old password still works
		t.Fatalf("login with the old password: %d", code)
	}
	var addons, disk int64
	if err := e.srv.Store.DB.QueryRow(`SELECT p.max_domains, p.disk_mb FROM packages p JOIN users u ON u.package_id=p.id WHERE u.username='carol'`).Scan(&addons, &disk); err != nil || addons != 3 || disk != 500 {
		t.Fatalf("package %v %d %d", err, addons, disk)
	}
	if n := len(e.ag.find(rpc.MXferPassword)); n != 3 {
		t.Fatalf("%d hashes reached the agent", n)
	}
	// importing the conflicting archive fails without creating anything
	_, m = as.call("POST", "/api/v1/admin/xfer/import", map[string]any{"archive": dup})
	for e.srv.Jobs().RunOnce(context.Background()) {
	}
	e.srv.Store.DB.QueryRow(`SELECT status FROM xfer_runs WHERE job_id=?`, m["job_id"]).Scan(&status)
	if status != "failed" {
		t.Fatalf("conflicting import: %s", status)
	}

	// export carol -> xPanel archive -> analyse: round trip of the import model
	var uid int64
	e.srv.Store.DB.QueryRow(`SELECT id FROM users WHERE username='carol'`).Scan(&uid)
	code, m = as.call("POST", "/api/v1/admin/accounts/"+strconv.FormatInt(uid, 10)+"/export", nil)
	if code != 200 {
		t.Fatalf("export %d %v", code, m)
	}
	for e.srv.Jobs().RunOnce(context.Background()) {
	}
	mod, err := xfer.Analyse(filepath.Join(xferFakeDir, m["archive"].(string)), xfer.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if mod.Format != "xpanel" || mod.Account.Username != "carol" || mod.Account.MainDomain != "carol.test" || len(mod.Domains) != 3 ||
		len(mod.Databases) != 1 || len(mod.Mailboxes) != 1 || len(mod.Forwarders) != 1 ||
		len(mod.DBUsers) != 1 || mod.DBUsers[0].Grants[0].DB != "carol_wp" || len(mod.FTP) != 1 || len(mod.Cron) != 1 || mod.Domains[0].DocRoot != "public_html" {
		t.Fatalf("round trip model: %+v", mod)
	}
	code, m = as.call("GET", "/api/v1/admin/xfer/imports", nil)
	if code != 200 || len(m["runs"].([]any)) != 3 {
		t.Fatalf("history %d %v", code, m)
	}
}

func TestXferFetchGuardAndPerms(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	e := newEnv(t)
	as := mustLoginAdmin(t, e)
	for _, c := range []struct {
		body map[string]any
		code string
	}{
		{map[string]any{"host": "127.0.0.1", "user": "root", "remote_path": "/a.tar.gz", "auth": "key", "secret": "k"}, "xfer_remote_blocked"},
		{map[string]any{"host": "169.254.169.254", "user": "root", "remote_path": "/a.tar.gz", "auth": "key", "secret": "k"}, "xfer_remote_blocked"},
		{map[string]any{"host": "h.example", "user": "root", "remote_path": "/a.tar.gz;id", "auth": "key", "secret": "k"}, "xfer_remote_invalid"},
		{map[string]any{"host": "h.example", "user": "root", "remote_path": "/a.tar.gz", "auth": "key", "secret": ""}, "xfer_remote_invalid"},
	} {
		if code, m := as.call("POST", "/api/v1/admin/xfer/fetch", c.body); code != 400 || m["error"] != c.code {
			t.Errorf("%v: %d %v", c.body, code, m)
		}
	}
	e.tenant("erin", "erin.test")
	us := mustLogin(t, e, e.user, "erin", "")
	if code, _ := us.call("GET", "/api/v1/admin/xfer/archives", nil); code == 200 {
		t.Fatal("tenant reached the Transfer Tool")
	}
}

func TestXferCopy(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	xferPackSource = func(user string) []byte {
		dir := t.TempDir()
		b, _ := os.ReadFile(filepath.Join(dir, writeCpmove(t, dir, user, user+".test")))
		return b
	}
	e := newEnv(t)
	withSecrets(t, e)
	as := mustLoginAdmin(t, e)
	srv := XferRemoteReq{Host: "192.0.2.80", Port: 22, User: "root", Auth: "password", Secret: "pw"}
	if c, b := as.call("POST", "/api/v1/admin/xfer/remote/copy", XferCopyReq{Server: srv, Accounts: []string{"a;b"}}); c != 400 {
		t.Fatalf("bad name: %d %v", c, b)
	}
	c, b := as.call("POST", "/api/v1/admin/xfer/remote/copy", XferCopyReq{Server: srv, Accounts: []string{"carol"}})
	if c != 200 {
		t.Fatalf("%d %v", c, b)
	}
	e.runJobs()
	var status, report string
	if err := e.srv.Store.DB.QueryRow(`SELECT status, report FROM xfer_runs WHERE kind='copy'`).Scan(&status, &report); err != nil || status != "done" {
		t.Fatalf("%v %s %s", err, status, report)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM users WHERE username='carol'`); n != 1 {
		t.Fatal("no account")
	}
	var p rpc.XferFetch
	if calls := e.ag.find(rpc.MXferFetch); len(calls) != 1 || json.Unmarshal(calls[0].Params, &p) != nil || p.Pack != "carol" || p.Secret != "pw" {
		t.Fatalf("fetch: %+v", p)
	}
}

func TestXferPushLinked(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	e := newEnv(t)
	withSecrets(t, e)
	as := mustLoginAdmin(t, e)
	e.tenant("dora", "dora.test")
	srv := XferRemoteReq{Host: "192.0.2.80", Port: 22, User: "root", Auth: "password", Secret: "s3cret-pw"}
	if c, b := as.call("POST", "/api/v1/admin/xfer/servers", srv); c != 200 {
		t.Fatalf("link: %d %v", c, b)
	}
	c, b := as.call("GET", "/api/v1/admin/xfer/servers", nil)
	l, _ := b["servers"].([]any)
	if js, _ := json.Marshal(b); c != 200 || len(l) != 1 || strings.Contains(string(js), "s3cret") {
		t.Fatalf("list: %d %v", c, b)
	}
	id := int64(l[0].(map[string]any)["id"].(float64))
	body := func(who string) map[string]any {
		return map[string]any{"server": map[string]any{"server_id": id}, "accounts": []string{who}}
	}
	if c, b := as.call("POST", "/api/v1/admin/xfer/remote/push", body("nobody1")); c == 200 {
		t.Fatalf("unknown account: %v", b)
	}
	if c, b := as.call("POST", "/api/v1/admin/xfer/remote/push", body("dora")); c != 200 {
		t.Fatalf("push: %d %v", c, b)
	}
	e.runJobs()
	var status, report string
	if err := e.srv.Store.DB.QueryRow(`SELECT status, report FROM xfer_runs WHERE kind='push'`).Scan(&status, &report); err != nil || status != "done" || strings.Contains(report, "s3cret") {
		t.Fatalf("%v %s %s", err, status, report)
	}
	var p rpc.XferPush
	if calls := e.ag.find(rpc.MXferPush); len(calls) != 1 || json.Unmarshal(calls[0].Params, &p) != nil || p.User != "dora" || p.Secret != "s3cret-pw" || p.Overwrite {
		t.Fatalf("push call: user %q overwrite %v", p.User, p.Overwrite)
	}
	// what still waits can be stopped, and its copy of the password goes
	e.tenant("emma", "emma.test")
	secrets := e.srv.count(`SELECT COUNT(*) FROM secrets`)
	both := body("dora")
	both["accounts"] = []string{"dora", "emma"}
	if c, b := as.call("POST", "/api/v1/admin/xfer/remote/push", both); c != 200 {
		t.Fatalf("push: %d %v", c, b)
	}
	if c, b := as.call("POST", "/api/v1/admin/xfer/remote/push/stop", nil); c != 200 || b["stopped"] != 2.0 {
		t.Fatalf("stop: %d %v", c, b)
	}
	e.runJobs()
	if n := len(e.ag.find(rpc.MXferPush)); n != 1 {
		t.Fatalf("%d accounts sent", n)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM secrets`); n != secrets {
		t.Fatalf("secrets: %d, before %d", n, secrets)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM xfer_runs WHERE kind='push' AND status='failed' AND report LIKE '%xfer_push_stopped%'`); n != 2 {
		t.Fatalf("%d stopped", n)
	}
	if c, _ := as.call("DELETE", fmt.Sprintf("/api/v1/admin/xfer/servers/%d", id), nil); c != 200 {
		t.Fatal("unlink")
	}
	if c, _ := as.call("POST", "/api/v1/admin/xfer/remote/push", body("dora")); c == 200 {
		t.Fatal("a removed server can still be used")
	}
	us := mustLogin(t, e, e.user, "dora", "")
	if c, _ := us.call("GET", "/api/v1/admin/xfer/servers", nil); c == 200 {
		t.Fatal("an account reached the linked servers")
	}
}

func TestXferZone(t *testing.T) {
	const z = "a.test"
	cur := []dnsx.RRSet{{Name: z, Type: "NS", Records: []string{"ns1.new.test."}}, {Name: z, Type: "A", Records: []string{"192.0.2.2"}},
		{Name: "www." + z, Type: "CNAME", Records: []string{"a.test."}}, {Name: z, Type: "TXT", Records: []string{`"v=spf1 ip4:192.0.2.2 -all"`}}}
	old := []dnsx.RRSet{{Name: z, Type: "NS", Records: []string{"ns1.old.test."}}, {Name: z, Type: "A", Records: []string{"192.0.2.1"}},
		{Name: "shop." + z, Type: "A", Records: []string{"192.0.2.1"}}, {Name: "ext." + z, Type: "A", Records: []string{"192.0.2.10"}},
		{Name: "default._domainkey." + z, Type: "TXT", Records: []string{`"v=DKIM1"`}},
		{Name: z, Type: "TXT", Records: []string{`"v=spf1 ip4:192.0.2.1 ip4:192.0.2.10 -all"`, `"token"`}}}
	got := xferZone(z, cur, old, "192.0.2.1", "192.0.2.2", false)
	val := func(n, typ string) string {
		if s := dnsx.Find(got, n, typ); s != nil {
			return strings.Join(s.Records, "|")
		}
		return ""
	}
	if val(z, "NS") != "" || val(z, "A") != "192.0.2.2" || val("shop."+z, "A") != "192.0.2.2" || val("ext."+z, "A") != "192.0.2.10" ||
		val("default._domainkey."+z, "TXT") != "" || val(z, "TXT") != `"token"|"v=spf1 ip4:192.0.2.2 ip4:192.0.2.10 -all"` {
		t.Fatalf("%+v", got)
	}
	got = xferZone(z, cur, old, "192.0.2.1", "192.0.2.2", true)
	if val(z, "A") != "192.0.2.2" || val("shop."+z, "A") != "192.0.2.1" {
		t.Fatalf("basic: %+v", got)
	}
}

func TestXferConvertAddon(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	e := newEnv(t)
	as := mustLoginAdmin(t, e)
	e.tenant("dora", "dora.test")
	u := mustLogin(t, e, e.user, "dora", "198.51.100.72")
	if c, b := u.call("POST", "/api/v1/user/domains", map[string]any{"name": "dorashop.test", "kind": "addon", "docroot": "shop"}); c != 200 {
		t.Fatalf("addon: %d %v", c, b)
	}
	if c, b := u.call("POST", "/api/v1/user/email/accounts", map[string]any{"local": "info", "domain": "dorashop.test", "password": tPW}); c != 200 {
		t.Fatalf("mailbox: %d %v", c, b)
	}
	c, b := as.call("GET", "/api/v1/admin/xfer/addons", nil)
	l := b["domains"].([]any)
	if c != 200 || len(l) != 1 {
		t.Fatalf("%d %v", c, b)
	}
	req := map[string]any{"domain_id": l[0].(map[string]any)["id"], "username": "dora", "password": tPW}
	if c, b := as.call("POST", "/api/v1/admin/xfer/convert", req); c != 409 {
		t.Fatalf("taken name: %d %v", c, b)
	}
	req["username"] = "dorashop"
	if c, b := as.call("POST", "/api/v1/admin/xfer/convert", req); c != 200 {
		t.Fatalf("%d %v", c, b)
	}
	e.runJobs()
	var status, report string
	if err := e.srv.Store.DB.QueryRow(`SELECT status, report FROM xfer_runs WHERE kind='convert'`).Scan(&status, &report); err != nil || status != "done" {
		t.Fatalf("%v %s %s", err, status, report)
	}
	var p rpc.XferExport
	if x := e.ag.find(rpc.MXferExport); len(x) != 1 || json.Unmarshal(x[0].Params, &p) != nil || p.User != "dora" || len(p.Paths) != 2 || p.Paths[0] != (rpc.XferPath{From: "shop", To: "public_html"}) || !strings.HasPrefix(p.PanelHash, "$6$") {
		t.Fatalf("export: %+v", p)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM domains d JOIN users u ON u.id=d.user_id WHERE d.name='dorashop.test' AND d.kind='main' AND u.username='dorashop'`); n != 1 {
		t.Fatalf("domain not moved: %s", report)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM mailboxes m JOIN users u ON u.id=m.user_id WHERE m.email='info@dorashop.test' AND u.username='dorashop'`); n != 1 {
		t.Fatalf("mailbox not moved: %s", report)
	}
	if s := e.srv; strings.Contains(string(mustJSON(p)), tPW) || s.count(`SELECT COUNT(*) FROM jobs WHERE payload LIKE ?`, "%"+tPW+"%") > 0 {
		t.Fatal("the password is stored")
	}
}

func TestXferOverwrite(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	e := newEnv(t)
	as := mustLoginAdmin(t, e)
	e.tenant("carol", "carol.test")
	e.tenant("dave", "blog.dave.test")
	var before int64
	_ = e.srv.Store.DB.QueryRow(`SELECT id FROM users WHERE username='carol'`).Scan(&before)
	run := func(user, dom string) string {
		if c, b := as.call("POST", "/api/v1/admin/xfer/import", map[string]any{"archive": writeCpmove(t, xferFakeDir, user, dom), "overwrite": true}); c != 200 {
			t.Fatalf("%d %v", c, b)
		}
		e.runJobs()
		var st string
		var report string
		_ = e.srv.Store.DB.QueryRow(`SELECT status, report FROM xfer_runs ORDER BY id DESC LIMIT 1`).Scan(&st, &report)
		return st
	}
	if st := run("carol", "carol.test"); st != "done" || e.srv.count(`SELECT COUNT(*) FROM users WHERE id=?`, before) != 0 {
		t.Fatalf("not replaced: %s", st)
	}
	// a domain of someone else keeps both accounts as they are
	if st := run("carol", "dave.test"); st != "failed" || e.srv.count(`SELECT COUNT(*) FROM users WHERE username='carol'`) != 1 {
		t.Fatalf("conflict ignored: %s", st)
	}
}

// Overwrite without delete keeps the account, and Live Transfer ends the work
// of the other server.
func TestXferMergeAndLive(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	xferPackSource = func(user string) []byte {
		dir := t.TempDir()
		b, _ := os.ReadFile(filepath.Join(dir, writeCpmove(t, dir, user, user+".test")))
		return b
	}
	e := newEnv(t)
	withSecrets(t, e)
	as := mustLoginAdmin(t, e)
	const base = "/api/v1/admin/xfer/sessions"
	run := func(restricted bool, l ...XferItemReq) map[string]any {
		t.Helper()
		_, b := as.call("POST", base, XferSessionReq{Server: XferRemoteReq{Host: "old.e2e.test", Port: 22, User: "root", Auth: "password", Secret: "s3cret-pw"}, Options: XferSessionOpts{Restricted: restricted}})
		id, _ := b["id"].(string)
		if c, b := as.call("POST", base+"/"+id+"/start", XferStartReq{Accounts: l}); c != 200 {
			t.Fatalf("start: %d %v", c, b)
		}
		e.runJobs()
		_, m := as.call("GET", base+"/"+id, nil)
		return m
	}
	text := func(m map[string]any, n int) string {
		_, lg := as.call("GET", base+"/"+fmt.Sprint(m["id"])+"/log?phase=restore&item="+fmt.Sprint(dig(m, "items", n, "id")), nil)
		raw, _ := json.Marshal(lg["lines"])
		return string(raw)
	}
	m := run(true, XferItemReq{Username: "dave", Options: XferImportReq{Live: true}})
	if lg := text(m, 0); !strings.Contains(lg, "parked-dave.test” was not taken over") || !strings.Contains(lg, "send") {
		t.Errorf("restricted: %s", lg)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM cron_jobs`) + e.srv.count(`SELECT COUNT(*) FROM users WHERE role='reseller'`) + e.srv.count(`SELECT COUNT(*) FROM domains WHERE name='parked-dave.test'`); n != 0 {
		t.Errorf("restricted: %d things too many", n)
	}
	var dk rpc.DKIMImport
	if l := e.ag.find(rpc.MMailDKIMImport); len(l) != 1 || json.Unmarshal(l[0].Params, &dk) != nil || dk.Domain != "dave.test" || dk.Selector != "default" || !strings.Contains(dk.Key, "PRIVATE KEY") {
		t.Errorf("DKIM key: %+v", dk)
	}
	calls := e.ag.find(rpc.MXferLive)
	var p rpc.XferLive
	if len(calls) != 1 || json.Unmarshal(calls[0].Params, &p) != nil || p.Live.User != "dave" || p.Live.Domain != "dave.test" || !p.Live.DNS || p.Live.To == "" || len(p.Live.NS) < 2 || p.Secret != "s3cret-pw" {
		t.Fatalf("live: %+v", p)
	}
	if got := dig(m, "items", 0, "restore"); got != "warnings" { // the visitors were not sent on
		t.Errorf("restore %v", got)
	}
	warn, _ := dig(m, "items", 0, "notes").([]any)
	if len(warn) == 0 || !strings.Contains(fmt.Sprint(warn), "Visitors who still come there get the old site") {
		t.Errorf("notes: %v", warn)
	}
	var before int64
	_ = e.srv.Store.DB.QueryRow(`SELECT id FROM users WHERE username='dave'`).Scan(&before)
	_ = e.srv.Store.Set(movedKey(before), "1")
	for range 2 { // the second time everything is here already
		m = run(false, XferItemReq{Username: "dave", Options: XferImportReq{Overwrite: true, Merge: true, SkipDNS: true}})
		if st := dig(m, "items", 0, "restore"); st == "failed" || strings.Contains(text(m, 0), "Failed:") {
			t.Fatalf("merge: %v %s", st, text(m, 0))
		}
	}
	if e.srv.count(`SELECT COUNT(*) FROM users WHERE username='dave' AND id=? AND role='reseller'`, before) != 1 {
		t.Error("the account was not kept or is no reseller")
	}
	if e.srv.Store.Get(movedKey(before), "") != "" {
		t.Error("the logins are still off")
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM cron_jobs WHERE user_id=?`, before); n != 1 {
		t.Errorf("%d cron jobs", n)
	}
	var privs string
	_ = e.srv.Store.DB.QueryRow(`SELECT privs FROM reseller_limits WHERE user_id=?`, before).Scan(&privs)
	if privs != `["create-acct","kill-acct"]` {
		t.Errorf("privileges %s", privs)
	}
	if len(e.ag.find(rpc.MXferLive)) != 1 {
		t.Error("the other server was changed without Live Transfer")
	}
	// a reseller deleted and made again keeps its accounts and packages
	sub := e.tenant("subacct", "sub.test").ID
	e.srv.Store.DB.Exec(`UPDATE users SET owner_id=? WHERE id=?`, before, sub)
	e.srv.Store.DB.Exec(`INSERT INTO packages(name,owner_id,created_at) VALUES('dave_p',?,1)`, before)
	m = run(false, XferItemReq{Username: "dave", Options: XferImportReq{Overwrite: true, SkipDNS: true}})
	if e.srv.count(`SELECT COUNT(*) FROM users s JOIN users d ON d.id=s.owner_id WHERE s.username='subacct' AND d.username='dave' AND d.role='reseller' AND d.id<>?`, before) != 1 ||
		e.srv.count(`SELECT COUNT(*) FROM packages p JOIN users d ON d.id=p.owner_id WHERE p.name='dave_p' AND d.username='dave'`) != 1 {
		var q [4]any
		_ = e.srv.Store.DB.QueryRow(`SELECT (SELECT owner_id FROM users WHERE username='subacct'),(SELECT id FROM users WHERE username='dave'),(SELECT role FROM users WHERE username='dave'),(SELECT owner_id FROM packages WHERE name='dave_p')`).Scan(&q[0], &q[1], &q[2], &q[3])
		t.Errorf("owned by the reseller: %v (before %d) %v", q, before, dig(m, "items", 0, "notes"))
	}
}

func TestXferSession(t *testing.T) {
	xferFakeDir = t.TempDir()
	t.Cleanup(func() { xferFakeDir = "" })
	xferPackSource = func(user string) []byte {
		dir := t.TempDir()
		b, _ := os.ReadFile(filepath.Join(dir, writeCpmove(t, dir, user, user+".test")))
		return b
	}
	e := newEnv(t)
	withSecrets(t, e)
	as := mustLoginAdmin(t, e)
	const base = "/api/v1/admin/xfer/sessions"
	req := XferSessionReq{Server: XferRemoteReq{Host: "old.e2e.test", Port: 22, User: "root", Auth: "password", Secret: "s3cret-pw"}, Options: XferSessionOpts{Transfers: 2}}
	bad := req
	bad.Server.User = "admin"
	if c, b := as.call("POST", base, bad); c != 400 || b["field"] != "escalate" {
		t.Fatalf("login without sudo or su: %d %v", c, b)
	}
	// the password of this server is not asked for again
	if _, err := e.srv.Store.DB.Exec(`UPDATE sessions SET created_at=?, reauth_at=0`, time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	c, b := as.call("POST", base, req)
	if c != 200 {
		t.Fatalf("open: %d %v", c, b)
	}
	id, _ := b["id"].(string)
	if !strings.HasPrefix(id, "olde2etest20") {
		t.Errorf("id %q", id)
	}
	_, m := as.call("GET", base+"/"+id, nil)
	if l, _ := m["accounts"].([]any); m["state"] != "pending" || len(l) != 2 || len(m["packages"].([]any)) != 1 || dig(m, "source", "version") != "136.0.1" {
		t.Fatalf("session: %v", m)
	}
	if raw, _ := json.Marshal(m); strings.Contains(string(raw), "s3cret") {
		t.Error("the password is in the answer")
	}
	if c, _ := as.call("POST", base+"/"+id+"/start", XferStartReq{Accounts: []XferItemReq{{Username: "nobody1"}}}); c != 400 {
		t.Errorf("unknown account: %d", c)
	}
	start := XferStartReq{Packages: []string{"gold"}, Configs: []string{"hulk"}, Accounts: []XferItemReq{{Username: "carol"}, {Username: "dave", NewName: "david", Options: XferImportReq{SkipHome: true}}}}
	if c, b := as.call("POST", base+"/"+id+"/start", start); c != 200 {
		t.Fatalf("start: %d %v", c, b)
	}
	if c, _ := as.call("POST", base+"/"+id+"/start", start); c != 409 {
		t.Errorf("second start: %d", c)
	}
	e.runJobs()
	_, m = as.call("GET", base+"/"+id, nil)
	if m["state"] != "completed" {
		t.Fatalf("after the run: %v", m)
	}
	for _, x := range m["items"].([]any) {
		i := x.(map[string]any)
		_, lg := as.call("GET", base+"/"+id+"/log?phase=restore&item="+fmt.Sprint(i["id"]), nil)
		if st := i["restore"]; st != "ok" && st != "warnings" || i["restore_pct"] != 100.0 || len(lg["lines"].([]any)) < 2 {
			t.Errorf("%v %v: %v", i, st, lg)
		}
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM users WHERE username IN ('carol','david')`); n != 2 {
		t.Errorf("%d accounts", n)
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM packages WHERE name='gold' AND max_db=5 AND disk_mb=-1`); n != 1 {
		t.Error("the package was not made")
	}
	if n := e.srv.count(`SELECT COUNT(*) FROM xfer_sessions WHERE secret_name<>''`); n != 0 {
		t.Error("the password was kept")
	}
	for _, x := range e.ag.find(rpc.MXferFetch) {
		var p rpc.XferFetch
		_ = json.Unmarshal(x.Params, &p)
		if p.Pack == "dave" && !p.SkipHome || p.Pack == "carol" && p.SkipHome || p.Secret != "s3cret-pw" {
			t.Errorf("fetch: %+v", p)
		}
	}
	// a restore that the end of the panel interrupted begins again, over what it made by half
	_, b = as.call("POST", base, req)
	id = b["id"].(string)
	as.call("POST", base+"/"+id+"/start", XferStartReq{Accounts: []XferItemReq{{Username: "carol"}}})
	db := e.srv.Store.DB
	var item int64
	if err := db.QueryRow(`SELECT id FROM xfer_items WHERE session_id=?`, id).Scan(&item); err != nil {
		t.Fatal(err)
	}
	arch := "copy-" + id + "-again-carol.tar.gz"
	_ = os.WriteFile(filepath.Join(xferFakeDir, arch), xferPackSource("carol"), 0o600)
	_, _ = db.Exec(`UPDATE xfer_items SET transfer='ok', restore='running', archive=? WHERE id=?`, arch, item)
	(&xferLogger{s: e.srv, item: item, phase: "restore"}).line("", 1, "Making the account “carol” ...")
	e.runJobs()
	_, m = as.call("GET", base+"/"+id, nil)
	if r := dig(m, "items", 0, "restore"); m["state"] != "completed" || r != "ok" && r != "warnings" {
		t.Errorf("begun again: %v", m)
	}
	// an aborted session leaves what was not begun
	_, b = as.call("POST", base, req)
	id = b["id"].(string)
	as.call("POST", base+"/"+id+"/start", XferStartReq{Accounts: []XferItemReq{{Username: "carol"}}})
	if c, b := as.call("POST", base+"/"+id+"/abort", nil); c != 200 {
		t.Fatalf("abort: %d %v", c, b)
	}
	e.runJobs()
	if _, m = as.call("GET", base+"/"+id, nil); m["state"] != "aborted" || dig(m, "items", 0, "transfer") != "aborted" {
		t.Errorf("aborted: %v", m)
	}
	if _, m = as.call("GET", base, nil); len(m["sessions"].([]any)) != 3 {
		t.Errorf("list: %v", m)
	}
	e.tenant("erin", "erin.test")
	if c, _ := mustLogin(t, e, e.user, "erin", "").call("GET", base, nil); c == 200 {
		t.Error("an account reached the sessions")
	}
}
