// SPDX-License-Identifier: Apache-2.0

package api

import (
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (m *sentMail) all() (string, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Join(m.to, " ") + "\n" + strings.Join(m.txt, "\n"), len(m.txt)
}

func waitMails(t *testing.T, m *sentMail, n int) string {
	t.Helper()
	for range 200 {
		if s, c := m.all(); c >= n {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	s, c := m.all()
	t.Fatalf("%d mails, want %d: %s", c, n, s)
	return ""
}

func TestContactAndNotices(t *testing.T) {
	e := newEnv(t)
	mail := catchMail(t)
	a := e.tenant("alice", "alice.test")
	db := e.srv.Store.DB
	db.Exec(`UPDATE users SET email='old@example.org' WHERE id=?`, a.ID)
	us := mustLogin(t, e, e.user, "alice", "192.0.2.51")
	put := func(want int, body map[string]any) map[string]any {
		t.Helper()
		c, m := us.call("PUT", "/api/v1/user/contact", body)
		if c != want {
			t.Fatalf("%v: %d %v", body, c, m)
		}
		return m
	}
	if m := put(400, map[string]any{"email": "new@example.org"}); m["error"] != "wrong_current_password" {
		t.Fatal(m)
	}
	put(200, map[string]any{"email": "new@example.org", "email2": "two@example.org", "password": tPW})
	txt := waitMails(t, mail, 3)
	for _, x := range []string{"old@example.org", "new@example.org", "two@example.org"} {
		if !strings.Contains(txt, x) {
			t.Fatalf("%s not told: %s", x, txt)
		}
	}
	// a wrong field leaves everything as it was
	put(400, map[string]any{"toast": "middle"})
	put(400, map[string]any{"notices": map[string]bool{"nonsense": true}})
	put(200, map[string]any{"toast": "bottom-left", "notices": map[string]bool{"login": true}})
	if c, m := us.call("GET", "/api/v1/auth/me", nil); c != 200 || m["toast"] != "bottom-left" {
		t.Fatalf("me: %d %v", c, m)
	}
	// a login from a known network is quiet, one from elsewhere is not
	_, n := mail.all()
	mustLogin(t, e, e.user, "alice", "192.0.2.99")
	time.Sleep(50 * time.Millisecond)
	if _, c := mail.all(); c != n {
		t.Fatal("notice for a known network")
	}
	mustLogin(t, e, e.user, "alice", "198.51.100.7")
	if txt := waitMails(t, mail, n+2); !strings.Contains(txt, "198.51.100.7") {
		t.Fatal(txt)
	}
	// turning a notice off is told once
	put(200, map[string]any{"notices": map[string]bool{"password": false}})
	waitMails(t, mail, n+4)
	if c, m := us.call("POST", "/api/v1/account/password", map[string]string{"current": tPW, "new": "Another-Pass-778"}); c != 200 {
		t.Fatalf("password: %d %v", c, m)
	}
	time.Sleep(50 * time.Millisecond)
	if _, c := mail.all(); c != n+4 {
		t.Fatal("notice although it is off")
	}
	// quota: once per level
	db.Exec(`UPDATE packages SET disk_mb=100 WHERE id=?`, e.pkg())
	db.Exec(`INSERT OR REPLACE INTO account_usage(user_id,disk_bytes,updated_at) VALUES(?,?,1)`, a.ID, 85<<20)
	ctx := context.Background()
	e.srv.noticeSweep(ctx)
	e.srv.noticeSweep(ctx)
	if txt, c := mail.all(); c != n+6 || !strings.Contains(txt, "85 MB of 100 MB") {
		t.Fatalf("%d mails: %s", c, txt)
	}
	db.Exec(`UPDATE account_usage SET disk_bytes=? WHERE user_id=?`, 99<<20, a.ID)
	e.srv.noticeSweep(ctx)
	db.Exec(`UPDATE account_usage SET disk_bytes=1 WHERE user_id=?`, a.ID)
	e.srv.noticeSweep(ctx)
	db.Exec(`UPDATE account_usage SET disk_bytes=? WHERE user_id=?`, 81<<20, a.ID)
	e.srv.noticeSweep(ctx)
	if _, c := mail.all(); c != n+10 {
		t.Fatalf("%d mails after 98%%, 0%% and 81%%", c-n)
	}
	// own certificate that ends soon
	db.Exec(`UPDATE domains SET ssl_own=1, ssl_status='active', ssl_expires=? WHERE user_id=?`, time.Now().AddDate(0, 0, 10).UTC().Format(time.RFC3339), a.ID)
	e.srv.noticeSweep(ctx)
	e.srv.noticeSweep(ctx)
	if txt, c := mail.all(); c != n+12 || !strings.Contains(txt, "certificate of alice.test") {
		t.Fatalf("%d mails: %s", c-n, txt)
	}
}

func TestSubUsers(t *testing.T) {
	e := newEnv(t)
	mail := catchMail(t)
	e.tenant("alice", "alice.test")
	e.tenant("bob", "bob.test")
	us := mustLogin(t, e, e.user, "alice", "")
	ftp := map[string]any{"dir": "public_html/joe", "quota_mb": nil}
	in := map[string]any{"local": "joe", "domain": "alice.test", "full_name": "Joe Doe", "contact": "joe@example.org", "password": "Joe-Pass-12345",
		"mail": map[string]any{"quota_mb": 100}, "ftp": ftp, "webdisk": map[string]any{"dir": "public_html/joe", "readonly": true}}
	if c, m := us.call("POST", "/api/v1/user/user-manager", in); c != 200 {
		t.Fatalf("create: %d %v", c, m)
	}
	if c, m := us.call("POST", "/api/v1/user/user-manager", in); c != 409 {
		t.Fatalf("twice: %d %v", c, m)
	}
	n := func(q string) int64 { return e.srv.count(q) }
	if n(`SELECT COUNT(*) FROM mailboxes`) != 1 || n(`SELECT COUNT(*) FROM ftp_accounts`) != 1 || n(`SELECT COUNT(*) FROM webdisk_accounts WHERE readonly=1`) != 1 {
		t.Fatal("services missing")
	}
	// a refused service takes the others back
	bad := map[string]any{"local": "sam", "domain": "alice.test", "password": "Sam-Pass-12345", "mail": map[string]any{"quota_mb": 100}, "ftp": map[string]any{"dir": "mail"}}
	if c, _ := us.call("POST", "/api/v1/user/user-manager", bad); c != 400 {
		t.Fatalf("private folder taken: %d", c)
	}
	if n(`SELECT COUNT(*) FROM mailboxes`) != 1 || n(`SELECT COUNT(*) FROM sub_users`) != 1 {
		t.Fatal("half a user left")
	}
	// another account cannot reach it
	bs := mustLogin(t, e, e.user, "bob", "")
	if c, _ := bs.call("DELETE", "/api/v1/user/user-manager/joe@alice.test", nil); c != 404 {
		t.Fatalf("foreign delete: %d", c)
	}
	// the password of one service is the password of all
	var hash, id string
	e.srv.Store.DB.QueryRow(`SELECT hash FROM webdisk_accounts`).Scan(&hash)
	e.srv.Store.DB.QueryRow(`SELECT id FROM mailboxes`).Scan(&id)
	if c, m := us.call("PUT", "/api/v1/user/email/accounts/"+id+"/password", map[string]string{"password": "Joe-Other-12345"}); c != 200 {
		t.Fatalf("password: %d %v", c, m)
	}
	var hash2 string
	e.srv.Store.DB.QueryRow(`SELECT hash FROM webdisk_accounts`).Scan(&hash2)
	if hash == hash2 {
		t.Fatal("Web Disk kept the old password")
	}
	// switch FTP off, then on again: needs a password
	delete(in, "ftp")
	delete(in, "password")
	delete(in, "local")
	delete(in, "domain")
	if c, m := us.call("PUT", "/api/v1/user/user-manager/joe@alice.test", in); c != 200 || n(`SELECT COUNT(*) FROM ftp_accounts`) != 0 {
		t.Fatalf("ftp off: %d %v", c, m)
	}
	in["ftp"] = ftp
	if c, m := us.call("PUT", "/api/v1/user/user-manager/joe@alice.test", in); c != 400 || m["error"] != "sub_password_needed" {
		t.Fatalf("ftp on: %d %v", c, m)
	}
	// by invitation
	inv := map[string]any{"local": "ann", "domain": "alice.test", "contact": "ann@example.org", "invite": true, "ftp": map[string]any{"dir": ""}}
	if c, m := us.call("POST", "/api/v1/user/user-manager", inv); c != 200 {
		t.Fatalf("invite: %d %v", c, m)
	}
	tok := reLink.FindStringSubmatch(mail.wait(t, 1))
	if tok == nil {
		t.Fatal("no link")
	}
	if c, m := e.anon(e.user, "/api/v1/auth/password-link/set", map[string]any{"token": tok[1], "password": "Ann-Pass-123456"}); c != 200 || m["name"] != "ann@alice.test" {
		t.Fatalf("link: %d %v", c, m)
	}
	if c, _ := us.call("DELETE", "/api/v1/user/user-manager/joe%40alice.test", nil); c != 200 || n(`SELECT COUNT(*) FROM mailboxes`) != 0 || n(`SELECT COUNT(*) FROM sub_users`) != 1 {
		t.Fatalf("delete: %d", c)
	}
}

func TestModuleCatalogue(t *testing.T) {
	e := newEnv(t)
	e.srv.Cfg.DBPath = t.TempDir() + "/x.db"
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list.gz":
			z := gzip.NewWriter(w)
			z.Write([]byte("File: x\nLines: 2\n\nJSON::XS 4.03 M/ML/MLEHMANN/JSON-XS-4.03.tar.gz\nCpanel::JSON::XS undef R/RU/RURBAN/Cpanel-JSON-XS-4.37.tar.gz\n"))
			z.Close()
		case "/rest/c/categories.xml":
			w.Write([]byte(`<a xmlns:xlink="http://www.w3.org/1999/xlink"><c xlink:href="/rest/c/Mail/info.xml">Mail</c><c xlink:href="/rest/c/None/info.xml">None</c></a>`))
		case "/rest/c/Mail/packagesinfo.xml":
			w.Write([]byte(`<f><pi><p><n>Mail</n><s>Sends  mail</s></p><a><r><v>2.0b</v><s>beta</s></r><r><v>1.6</v><s>stable</s></r></a></pi><pi><p><n>Never</n></p></pi></f>`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer src.Close()
	oldP, oldC := pearBase, cpanList
	pearBase, cpanList = src.URL+"/rest", src.URL+"/list.gz"
	defer func() { pearBase, cpanList = oldP, oldC }()
	e.tenant("alice", "alice.test")
	us := mustLogin(t, e, e.user, "alice", "")
	c, m := us.call("GET", "/api/v1/user/modules/perl/search?q=json::xs", nil)
	if l, _ := m["items"].([]any); c != 200 || len(l) != 2 || l[0].(map[string]any)["name"] != "JSON::XS" {
		t.Fatalf("perl: %d %v", c, m)
	}
	c, m = us.call("GET", "/api/v1/user/modules/pear/search?q=", nil)
	if l, _ := m["items"].([]any); c != 200 || len(l) != 1 || l[0].(map[string]any)["version"] != "1.6" || l[0].(map[string]any)["info"] != "Sends mail" {
		t.Fatalf("pear: %d %v", c, m)
	}
	if c, _ := us.call("GET", "/api/v1/user/modules/ruby", nil); c != 404 {
		t.Fatalf("kind: %d", c)
	}
}
