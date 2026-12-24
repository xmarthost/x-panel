// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailconf"
)

func lastConf(t *testing.T, e *env) mailconf.Conf {
	t.Helper()
	cs := e.ag.find(rpc.MMailConfApply)
	if len(cs) == 0 {
		t.Fatal("no mail configuration was sent")
	}
	var c mailconf.Conf
	if err := json.Unmarshal(cs[len(cs)-1].Params, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMailConfig(t *testing.T) {
	e := newEnv(t)
	withSecrets(t, e)
	a := mustLoginAdmin(t, e)
	u := e.tenant("mconf", "mconf.e2e.test")
	const p = "/api/v1/admin/mail-config"
	put := func(v map[string]string) (int, map[string]any) { return a.call("PUT", p, map[string]any{"values": v}) }

	e.ag.reset()
	if c, b := put(map[string]string{"mc_block_domains": "Bad.test, *.worse.test\nbad.test", "mc_conn_rate": "50", "mc_srs": "1"}); c != 200 {
		t.Fatal(c, b)
	}
	c := lastConf(t, e)
	if !slices.Equal(c.BlockDomains, []string{"bad.test", "*.worse.test"}) || c.ConnRate != 50 || !c.SRS || !c.GreyOn {
		t.Fatalf("%+v", c)
	}
	for _, v := range []map[string]string{{"mc_block_ips": "0.0.0.0/0"}, {"mc_block_countries": "Germany"}, {"mc_smarthost": "a b"}, {"mg_on": "0"}, {"session_idle_hours": "3"}, {"mc_min_tls": "0.9"}} {
		if c, _ := put(v); c != 400 {
			t.Errorf("%v: %d", v, c)
		}
	}

	// the password goes to the secret store and is never shown
	if c, _ := put(map[string]string{"mc_smarthost": "smtp.example.com:587", "mc_smarthost_user": "me"}); c != 400 {
		t.Fatal("a user without password", c)
	}
	if e.srv.tweakStr("mc_smarthost") != "" {
		t.Fatal("a refused change stayed")
	}
	if c, b := put(map[string]string{"mc_smarthost": "smtp.example.com:587", "mc_smarthost_user": "me", "mc_smarthost_pass": "s3cr3t-word"}); c != 200 {
		t.Fatal(c, b)
	}
	if lastConf(t, e); e.srv.Store.Get("mc_smarthost_pass", "") != "set" {
		t.Fatal("the password is in the settings")
	}

	// what the mail server refuses is taken back
	e.ag.fail[rpc.MMailConfApply] = &rpc.Error{Code: "mail_config_invalid", Message: "x"}
	if c, _ := put(map[string]string{"mc_conn_rate": "77"}); c < 400 {
		t.Fatal(c)
	}
	if c, _ := a.call("PUT", p+"/advanced", map[string]any{"extra": []map[string]string{{"name": "smtp_connect_timeout", "value": "9s"}}}); c < 400 {
		t.Fatal(c)
	}
	delete(e.ag.fail, rpc.MMailConfApply)
	if e.srv.tweakStr("mc_conn_rate") != "50" || strings.Contains(e.srv.Store.Get(setMailExtra, ""), "9s") {
		t.Fatal("a refused change stayed")
	}

	if c, _ := a.call("PUT", p+"/advanced", map[string]any{"extra": []map[string]string{{"name": "mailbox_command", "value": "/bin/sh"}}}); c != 400 {
		t.Fatal(c)
	}
	if c, b := a.call("POST", p+"/rbls", map[string]any{"name": "mine", "zone": "bl.e2e.test", "url": ""}); c != 200 {
		t.Fatal(c, b)
	}
	if c := lastConfNew(t, e); !slices.Equal(c.RBLs, []string{"bl.e2e.test"}) {
		t.Fatal(c.RBLs)
	}

	// copy, reset, restore
	c1, b := a.call("POST", p+"/copies", map[string]any{"name": ""})
	if c1 != 200 {
		t.Fatal(c1, b)
	}
	name := b["copies"].([]any)[0].(map[string]any)["name"]
	if c, b := a.call("POST", p+"/reset", nil); c != 200 || e.srv.tweakStr("mc_conn_rate") != "100" {
		t.Fatal(c, b)
	}
	if c, b := a.call("POST", p+"/restore", map[string]any{"name": name}); c != 200 || e.srv.tweakStr("mc_conn_rate") != "50" || !strings.Contains(e.srv.Store.Get(setMailRBLs, ""), "mine") {
		t.Fatal(c, b)
	}

	// limits per hour: the account's own number wins; suspended accounts are listed
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET status='suspended' WHERE id=?`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.srv.Store.DB.Exec(`INSERT INTO account_overrides(user_id,hourly_mail) VALUES(?,33) ON CONFLICT(user_id) DO UPDATE SET hourly_mail=33`, u.ID); err != nil {
		t.Fatal(err)
	}
	got, err := e.srv.buildMailConf(context.Background())
	if err != nil || got.Hourly["mconf.e2e.test"] != 33 || !slices.Contains(got.Suspended, "mconf.e2e.test") || got.SmarthostPass != "s3cr3t-word" {
		t.Fatalf("%v hourly=%v suspended=%v", err, got.Hourly, got.Suspended)
	}
	if err := got.Check(); err != nil && !got.SRS {
		t.Fatal(err)
	}
}

func lastConfNew(t *testing.T, e *env) mailconf.Conf {
	t.Helper()
	c, err := e.srv.buildMailConf(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWithIncludes(t *testing.T) {
	for _, x := range []struct {
		rec, want string
		old, now  []string
	}{
		{"v=spf1 +a +mx ~all", "v=spf1 +a +mx +include:s.test ~all", nil, []string{"s.test"}},
		{"v=spf1 include:s.test -all", "v=spf1 include:s.test -all", nil, []string{"s.test"}},
		{"v=spf1 +include:s.test +a ~all", "v=spf1 +a +include:n.test ~all", []string{"s.test"}, []string{"n.test"}},
		{`"v=spf1 +a ~all"`, `"v=spf1 +a +include:s.test ~all"`, nil, []string{"s.test"}},
		{`"v=spf1 +a" " ~all"`, `"v=spf1 +a +include:s.test ~all"`, nil, []string{"s.test"}},
		{"google-site-verification=x", "google-site-verification=x", nil, []string{"s.test"}},
		{"v=spf1 a redirect=x.test", "v=spf1 a +include:s.test redirect=x.test", nil, []string{"s.test"}},
	} {
		if got := withIncludes(x.rec, x.old, x.now); got != x.want {
			t.Errorf("%q -> %q, want %q", x.rec, got, x.want)
		}
	}
}

func TestSPFNets(t *testing.T) {
	old := lookupTXT
	defer func() { lookupTXT = old }()
	lookupTXT = func(_ context.Context, d string) ([]string, error) {
		return map[string][]string{"a.test": {"x", "v=spf1 include:b.test ip4:192.0.2.0/24 ip4:0.0.0.0/1 ~all"}, "b.test": {"v=spf1 ip6:2001:db8::/32 include:a.test -all"}}[d], nil
	}
	left := 5
	if got := spfNets(context.Background(), "a.test", &left); !slices.Contains(got, "192.0.2.0/24") || !slices.Contains(got, "2001:db8::/32") || slices.Contains(got, "0.0.0.0/1") {
		t.Fatal(got)
	}
}
