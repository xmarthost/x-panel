// SPDX-License-Identifier: Apache-2.0

package mailconf

import (
	"strings"
	"testing"
)

func base() Conf {
	return Conf{Hostname: "server.e2e.test", OwnIPs: []string{"192.0.2.1", "2001:db8::1"}, GreyDelay: 5, GreyExpire: 72, MinTLS: "1.2", SuspendedAction: "deliver",
		MessageMB: 50, QueueDays: 5, RetryMinutes: 5, HourlyPercent: 125}
}

var paths = Paths{MapType: "lmdb", Dir: "/etc/postfix/xpanel", Rspamd: "/etc/rspamd", Rules: "/etc/rspamd/xpanel.d", DKIMDir: "/d", DKIMSel: "xpanel"}

func param(o Out, n string) string {
	for _, p := range o.Params {
		if p.Name == n {
			return p.Value
		}
	}
	return "<missing>"
}

func file(o Out, end string) string {
	for _, f := range o.Files {
		if strings.HasSuffix(f.Path, end) {
			return f.Body
		}
	}
	return "<missing>"
}

func TestRender(t *testing.T) {
	c := base()
	c.RejectScore, c.HeloNotOurs, c.DelaySeconds, c.GreyOn, c.SecureAuth = 15, true, 2, true, true
	c.BlockIPs, c.TrustIPs, c.RBLs = []string{"198.51.100.9"}, []string{"203.0.113.0/24"}, []string{"bl.example.net"}
	c.BlockDomains = []string{"bad.test", "*.worse.test"}
	c.Smarthost, c.SmarthostUser, c.SmarthostPass = "smtp.example.com:587", "me", "p w"
	c.Routes = []Route{{"a.test", "192.0.2.7", ""}, {"b.test", "192.0.2.7", ""}, {"c.test", "", "mail.c.test"}, {"d.test", "", ""}}
	c.Suspended, c.SuspendedAction = []string{"gone.test"}, "queue"
	c.Extra = []Param{{"smtp_connect_timeout", "20s"}}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	o := Render(&c, paths)
	cl := param(o, "smtpd_client_restrictions")
	order := []string{"client_block", "permit_mynetworks", "client_trust", "rbl_skip", "reject_rbl_client bl.example.net"}
	at := -1
	for _, w := range order {
		if i := strings.Index(cl, w); i <= at {
			t.Fatalf("%s is out of order in %q", w, cl)
		} else {
			at = i
		}
	}
	for n, want := range map[string]string{
		"mynetworks":                              "127.0.0.0/8, [::1]/128, 192.0.2.1, [2001:db8::1], 203.0.113.0/24",
		"relayhost":                               "[smtp.example.com]:587",
		"smtp_sasl_security_options":              "noanonymous,noplaintext",
		"smtpd_tls_protocols":                     "!SSLv2, !SSLv3, !TLSv1, !TLSv1.1",
		"message_size_limit":                      "52428800",
		"sender_dependent_default_transport_maps": "lmdb:/etc/postfix/xpanel/sender_route",
		"smtp_connect_timeout":                    "20s",
		"sender_canonical_maps":                   "",
	} {
		if got := param(o, n); got != want {
			t.Errorf("%s = %q, want %q", n, got, want)
		}
	}
	if !strings.HasPrefix(param(o, "smtpd_recipient_restrictions"), RecipientBase("lmdb", "/etc/postfix/xpanel")+",") {
		t.Error("the base checks must come first")
	}
	if len(o.Services) != 2 || !strings.Contains(file(o, "/sender_route"), "@b.test xpout1:\n") {
		t.Errorf("routes: %+v %s", o.Services, file(o, "/sender_route"))
	}
	if s := file(o, "/sender_block"); !strings.Contains(s, "\nbad.test REJECT") || !strings.Contains(s, "\n.worse.test REJECT") || strings.Contains(s, "*") {
		t.Error(s)
	}
	if !strings.Contains(file(o, "/suspended"), "gone.test retry:4.2.1") {
		t.Error("suspended")
	}
	for _, f := range o.Files {
		if strings.Contains(f.Body, "p w") && !f.Secret {
			t.Errorf("%s shows the password", f.Path)
		}
	}
	if s := file(o, "local.d/actions.conf"); !strings.Contains(s, "reject = 15;") || !strings.Contains(s, "greylist = 4;") {
		t.Error(s)
	}
}

func TestValueFits(t *testing.T) {
	for _, x := range []struct {
		def, v string
		ok     bool
	}{{"30s", "abc", false}, {"30s", "20s", true}, {"30s", "20", true}, {"100", "5s", false}, {"100", "50", true}, {"100", "99999999999", false}, {"no", "maybe", false}, {"no", "yes", true},
		{"", "anything", true}, {"postconf: warning: smtp_x: unknown parameter", "1", false}} {
		if ValueFits(x.def, x.v) != x.ok {
			t.Errorf("%+v", x)
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	for name, f := range map[string]func(*Conf){
		"newline in the password": func(c *Conf) { c.SmarthostPass = "a\nroot x" },
		"everything":              func(c *Conf) { c.TrustIPs = []string{"0.0.0.0/0"} },
		"rbl with options":        func(c *Conf) { c.RBLs = []string{"a.test, permit"} },
		"domain with text":        func(c *Conf) { c.BlockDomains = []string{"a.test OK"} },
		"helo with option":        func(c *Conf) { c.Routes = []Route{{"a.test", "", "x -o y"}} },
		"command":                 func(c *Conf) { c.Extra = []Param{{"mailbox_command", "/bin/sh"}} },
		"value over two lines":    func(c *Conf) { c.Extra = []Param{{"smtp_connect_timeout", "1s\nmailbox_command=x"}} },
		"rule that lets in":       func(c *Conf) { c.Rules = map[string]OwnRules{"rcpt": {Begin: []string{"permit"}}} },
		"rule with a table": func(c *Conf) {
			c.Rules = map[string]OwnRules{"rcpt": {End: []string{"check_client_access pcre:/etc/shadow"}}}
		},
		"two rules in one": func(c *Conf) {
			c.Rules = map[string]OwnRules{"mail": {End: []string{"reject_rbl_client a.test,permit"}}}
		},
		"unknown stage":    func(c *Conf) { c.Rules = map[string]OwnRules{"quit": {}} },
		"srs without port": func(c *Conf) { c.SRS = true },
	} {
		c := base()
		f(&c)
		if c.Check() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, n := range []string{"mynetworks", "smtpd_milters", "smtp_tls_CAfile", "smtpd_recipient_restrictions", "daemon_directory", "smtpd_sasl_path", "smtp_generic_maps", "relayhost", "bounce_service_name", "queue_directory", "smtpd_tls_auth_only"} {
		if PostfixMayChange(n) {
			t.Errorf("%s may be changed", n)
		}
	}
	for _, n := range []string{"smtp_connect_timeout", "smtpd_timeout", "default_destination_concurrency_limit", "maximal_backoff_time"} {
		if !PostfixMayChange(n) {
			t.Errorf("%s may not be changed", n)
		}
	}
}

func TestOwnRules(t *testing.T) {
	c := base()
	c.Rules = map[string]OwnRules{"rcpt": {Begin: []string{"reject_unknown_recipient_domain"}, End: []string{"warn_if_reject reject_rbl_client bl.test", "sleep 2"}},
		"data": {Begin: []string{"reject_unauth_pipelining"}}}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	o := Render(&c, Paths{MapType: "lmdb", Dir: "/etc/postfix/xpanel"})
	r := param(o, "smtpd_recipient_restrictions")
	if !strings.HasPrefix(r, "reject_unknown_recipient_domain,"+RecipientBase("lmdb", "/etc/postfix/xpanel")) || !strings.HasSuffix(r, ",warn_if_reject reject_rbl_client bl.test,sleep 2") {
		t.Error(r)
	}
	if d := param(o, "smtpd_data_restrictions"); d != "reject_unauth_pipelining" {
		t.Error(d)
	}
	if d := param(o, "smtpd_end_of_data_restrictions"); d != "" {
		t.Error(d)
	}
}

func TestSenders(t *testing.T) {
	c := base()
	if v := param(Render(&c, paths), "authorized_submit_users"); v != "" {
		t.Errorf("nobody is stopped: %q", v)
	}
	c.OutStop = []Sender{{User: "alice", Domains: []string{"alice.e2e.test"}}}
	c.OutHold = []Sender{{User: "bob", Domains: []string{"bob.e2e.test"}}}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	o := Render(&c, paths)
	if v := param(o, "authorized_submit_users"); v != "!alice,static:anyone" {
		t.Error(v)
	}
	if !strings.Contains(file(o, "actions.conf"), "quarantine = {") || strings.Contains(file(Render(&Conf{}, paths), "actions.conf"), "quarantine") {
		t.Error("the action for held mail")
	}
	j := file(o, "mail.json")
	for _, w := range []string{`"alice.e2e.test": true`, `"alice@server.e2e.test": true`, `"bob.e2e.test": true`} {
		if !strings.Contains(j, w) {
			t.Errorf("%s missing in %s", w, j)
		}
	}
	c.OutStop[0].User = "a,static:all"
	if c.Check() == nil {
		t.Error("a bad name was accepted")
	}
}
