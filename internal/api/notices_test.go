// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/smtp"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestBasicSetup(t *testing.T) {
	e := newEnv(t)
	withSecrets(t, e)
	a := mustLoginAdmin(t, e)
	e.ag.result = map[string]any{rpc.MNetIPs: rpc.NetIPsResult{Interfaces: []rpc.NetIface{{Name: "lo"}, {Name: "eth0", Up: true}, {Name: "eth1", Up: true}}},
		rpc.MHomePartitions: rpc.HomePartitionsResult{Partitions: []rpc.HomePartition{{Path: "/home", FreeBytes: 10}, {Path: "/home2", FreeBytes: 90}}}}
	for k, v := range map[string]string{"contact_email": "nobody", "contact_reply": "x@y", "contact_name": "a\nb", "net_dev": "eth9", "home_base": "/etc", "zone_ttl": "5",
		"shared_ip6": "2001:db8::1", "home_extra": "yes", "post_urls": "ftp://x.test/", "slack_urls": "https://evil.test/", "push_token": "a b"} {
		if c, _ := a.call("PUT", "/api/v1/admin/settings", map[string]string{k: v}); c != 400 {
			t.Errorf("%s=%q: %d", k, v, c)
		}
	}
	c, m := a.call("PUT", "/api/v1/admin/settings", map[string]string{"contact_email": "one@x.test, two@x.test", "contact_name": "Hosting", "contact_reply": "help@x.test", "net_dev": "eth1",
		"zone_ttl": "600", "ns_ttl": "1200", "post_urls": "https://hook.test/in?key=S3CRET"})
	if c != 200 {
		t.Fatalf("save: %d %v", c, m)
	}
	al := e.ag.find(rpc.MMailRootAlias)
	if len(al) != 1 || !strings.Contains(mustJSONString(al[0]), "two@x.test") {
		t.Fatalf("root alias: %v", al)
	}
	_, m = a.call("GET", "/api/v1/admin/settings", nil)
	if m["post_set"] != true || m["net_dev"] != "eth1" || strings.Contains(mustJSONString(m), "S3CRET") {
		t.Fatalf("settings: %v", m)
	}
	if got := e.srv.newHome(context.Background()); got != "/home2" {
		t.Errorf("home with the most space: %q", got)
	}
	if err := e.srv.Store.Set("home_extra", "0"); err != nil {
		t.Fatal(err)
	}
	if got := e.srv.newHome(context.Background()); got != "" {
		t.Errorf("only the chosen home: %q", got)
	}
	for _, r := range e.srv.zoneTemplate("ttl.test", "") {
		if want := map[bool]int{true: 1200, false: 600}[r.Type == "NS"]; r.TTL != want {
			t.Errorf("%s %s: ttl %d", r.Name, r.Type, r.TTL)
		}
	}
	if e.srv.acmeMail() != "one@x.test" {
		t.Errorf("acme address %q", e.srv.acmeMail())
	}
}

func TestContactManager(t *testing.T) {
	e := newEnv(t)
	withSecrets(t, e)
	var mu sync.Mutex
	var mails, posts []string
	oldMail, oldPost := obsxSendMail, obsxPost
	obsxSendMail = func(_ string, _ smtp.Auth, _ string, to []string, msg []byte) error {
		mu.Lock()
		defer mu.Unlock()
		mails = append(mails, to[0]+"\n"+string(msg))
		return nil
	}
	obsxPost = func(_ *Server, _ context.Context, u, _ string, b []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		posts = append(posts, u+" "+string(b))
		return 200, nil
	}
	t.Cleanup(func() { obsxSendMail, obsxPost = oldMail, oldPost })
	a := mustLoginAdmin(t, e)
	if c, _ := a.call("POST", "/api/v1/admin/contacts/email/test", nil); c != 409 {
		t.Fatalf("test without an address: %d", c)
	}
	if c, m := a.call("PUT", "/api/v1/admin/settings", map[string]string{"contact_email": "root@x.test", "contact_pager": "pager@x.test", "contact_name": "Hosting", "contact_reply": "help@x.test",
		"post_urls": "https://hook.test/in?key=k1"}); c != 200 {
		t.Fatalf("save: %d %v", c, m)
	}
	time.Sleep(50 * time.Millisecond)
	take := func() (string, string) {
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		x, y := strings.Join(mails, "\n==\n"), strings.Join(posts, "\n")
		mails, posts = nil, nil
		return x, y
	}
	take()
	if c, _ := a.call("POST", "/api/v1/admin/contacts/post/test", nil); c != 200 {
		t.Fatalf("test: %d", c)
	}
	_, p := take()
	u, body, _ := strings.Cut(p, " ")
	v, _ := url.ParseQuery(body)
	if u != "https://hook.test/in" || v.Get("key") != "k1" || v.Get("subject") == "" || v.Get("body") == "" {
		t.Fatalf("post: %q", p)
	}
	ctx := context.Background()
	e.srv.noticeServer(ctx, "account_create", "Low one", "text")
	m, p := take()
	if !strings.Contains(m, "root@x.test") || strings.Contains(m, "pager@x.test") || p == "" || !strings.Contains(m, "Reply-To: help@x.test") || !strings.Contains(m, `"Hosting" <`) {
		t.Fatalf("low notice: %q %q", m, p)
	}
	e.srv.noticeServer(ctx, "root_password", "High one", "text")
	if m, _ = take(); !strings.Contains(m, "pager@x.test") {
		t.Fatalf("high notice: %q", m)
	}
	if c, x := a.call("PUT", "/api/v1/admin/contacts", map[string]any{"receives": map[string]string{"email": "high", "post": "none"}, "alerts": map[string]string{"root_password": "low", "disk_full": "disabled"}}); c != 200 {
		t.Fatalf("change: %d %v", c, x)
	}
	take()
	e.srv.noticeServer(ctx, "root_password", "Now low", "text")
	if m, p = take(); m+p != "" {
		t.Fatalf("below every level: %q %q", m, p)
	}
	for _, r := range e.srv.obsxRules(ctx) {
		if r.ID == "disk_full" && r.Enabled {
			t.Fatal("the alert rule is still on")
		}
	}
	for _, b := range []map[string]any{{"receives": map[string]string{"fax": "all"}}, {"alerts": map[string]string{"nope": "low"}}, {"alerts": map[string]string{"autossl": "urgent"}}} {
		if c, _ := a.call("PUT", "/api/v1/admin/contacts", b); c != 400 {
			t.Errorf("%v: %d", b, c)
		}
	}
	// the mail of root is no longer tied to the contact address once it is chosen
	if c, x := a.call("PUT", "/api/v1/admin/system-mail/root", map[string]string{"to": "ops@x.test"}); c != 200 {
		t.Fatalf("system mail: %d %v", c, x)
	}
	e.ag.reset()
	a.call("PUT", "/api/v1/admin/settings", map[string]string{"contact_email": "new@x.test"})
	if l := e.ag.find(rpc.MMailRootAlias); len(l) != 0 {
		t.Fatalf("root alias changed: %v", l)
	}
	if c, _ := a.call("PUT", "/api/v1/admin/system-mail/root", map[string]string{"to": ""}); c != 400 {
		t.Fatalf("root without an address: %d", c)
	}
	take()
}
