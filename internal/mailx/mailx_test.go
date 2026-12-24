// SPDX-License-Identifier: Apache-2.0

package mailx

import (
	"errors"
	"strings"
	"testing"
)

// sieveStrings returns the script with every quoted-string removed, i.e. the
// command skeleton. Injection succeeds only if tenant text shows up here.
func sieveSkeleton(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	in, esc := false, false
	for _, r := range s {
		switch {
		case in && esc:
			esc = false
		case in && r == '\\':
			esc = true
		case in && r == '"':
			in = false
		case in:
		case r == '"':
			in = true
			b.WriteString(`""`)
		default:
			b.WriteRune(r)
		}
	}
	if in {
		t.Fatalf("unterminated quoted string in:\n%s", s)
	}
	return b.String()
}

func dropComments(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "#") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestGenerateVacationAndFilters(t *testing.T) {
	s, err := gen("info@example.com", &Vacation{Subject: "Away", Body: "Back on Monday.\n.\nBye", Start: "2026-10-01", End: "2026-10-20", Hours: 72},
		[]Filter{one("news", "from", "contains", "news@", "folder", "Newsletters/Weekly"),
			one("junk", "header:X-Mailer", "begins", "Bulk*", "discard", ""),
			one("boss", "subject", "is", "urgent", "redirect", "Me@Other.org")})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`require ["date", "fileinto", "mailbox", "relational", "vacation", "vacation-seconds", "variables"];`, `vacation :seconds 259200 :handle "`, `:addresses ["info@example.com"] :subject "Away"`,
		`currentdate :value "ge" "date" "2026-10-01"`, `fileinto :create "Newsletters.Weekly";`, `header :matches "X-Mailer" "Bulk\\**"`,
		`redirect "me@other.org";`, `header :contains "from" "news@"`, "discard;", `set "fin" "1";`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "reject = 1") {
		t.Error("the score that refuses mail is a server setting")
	}
	if s2, _ := gen("info@example.com", nil, nil); s2 != "" {
		t.Fatalf("empty config should give empty script, got %q", s2)
	}
}

func TestSieveInjection(t *testing.T) {
	evil := []string{"\"; discard; #", "x\"\r\nredirect \"evil@x.com\";", "a\\\"; keep;", "\\", "\"", "}\nif true { discard; }"}
	for _, e := range evil {
		// subject/value/name reject control characters outright
		if _, err := gen("a@b.com", &Vacation{Subject: e, Body: "x", Hours: 24}, nil); strings.ContainsAny(e, "\r\n") && err == nil {
			t.Errorf("subject with newline accepted: %q", e)
		}
		if _, err := gen("a@b.com", nil, []Filter{one("n", "subject", "is", e, "discard", "")}); strings.ContainsAny(e, "\r\n") && err == nil {
			t.Errorf("value with newline accepted: %q", e)
		}
		// body may contain newlines: it must still stay inside one string
		s, err := gen("a@b.com", &Vacation{Subject: "s", Body: e, Hours: 24}, nil)
		if err != nil {
			t.Fatalf("body %q: %v", e, err)
		}
		sk := dropComments(sieveSkeleton(t, s))
		for _, bad := range []string{"redirect", "keep", "if true", "discard"} {
			if strings.Contains(sk, bad) {
				t.Errorf("body %q leaked %q into commands:\n%s", e, bad, s)
			}
		}
		if !strings.Contains(e, "\n") {
			s, err = gen("a@b.com", &Vacation{Subject: e, Body: "b", Hours: 24}, []Filter{one(e, "subject", "contains", e, "discard", "")})
			if err != nil {
				t.Fatalf("%q: %v", e, err)
			}
			sk = dropComments(sieveSkeleton(t, s))
			for _, bad := range []string{"redirect", "keep", "if true"} {
				if strings.Contains(sk, bad) {
					t.Errorf("%q leaked %q:\n%s", e, bad, s)
				}
			}
			if strings.Count(sk, "discard;") != 1 {
				t.Errorf("%q: expected exactly one discard:\n%s", e, sk)
			}
		}
	}
	// rule names go into comments: a newline there must not be possible
	if _, err := gen("a@b.com", nil, []Filter{one("x\ndiscard;", "subject", "is", "v", "discard", "")}); err == nil {
		t.Error("name with newline accepted")
	}
}

func TestRuleValidation(t *testing.T) {
	cases := []struct {
		r    Filter
		code string
	}{
		{one("n", "nothing", "is", "v", "discard", ""), "invalid_filter_field"},
		{one("n", "header:"+"X Bad", "is", "v", "discard", ""), "invalid_filter_header"},
		{one("n", "header:"+"X\"", "is", "v", "discard", ""), "invalid_filter_header"},
		{one("n", "from", "regex", "v", "discard", ""), "invalid_filter_op"},
		{one("n", "from", "is", "v", "folder", "../etc"), "invalid_filter_folder"},
		{one("n", "from", "is", "v", "folder", "a\"b"), "invalid_filter_folder"},
		{one("n", "from", "is", "v", "folder", "/abs/"), "invalid_filter_folder"},
		{one("n", "from", "is", "v", "redirect", "x\"@y.com"), "invalid_email"},
		{one("n", "from", "is", "v", "vacation", ""), "invalid_filter_action"},
		{one("n", "from", "is", "", "discard", ""), "invalid_filter_value"},
	}
	for _, c := range cases {
		_, err := c.r.Normalize()
		var me *Error
		if !errors.As(err, &me) || me.Code != c.code {
			t.Errorf("%+v: got %v want %s", c.r, err, c.code)
		}
	}
	for _, v := range []Vacation{{Subject: "s", Body: "b", Hours: -1}, {Subject: "s", Body: "b", Hours: 721}, {Subject: "s", Body: "b", Hours: 24, Start: "2026-13-01"},
		{Subject: "s", Body: "b", Hours: 24, Start: "2026-10-10", End: "2026-10-01"}, {Subject: "", Body: "b", Hours: 24}, {Subject: "s", Body: " ", Hours: 24}} {
		if _, err := v.Normalize(); err == nil {
			t.Errorf("accepted %+v", v)
		}
	}
}

func TestRenderRspamd(t *testing.T) {
	s, err := RenderRspamd("alice", []string{"example.com", "b.org"}, Spam{Enabled: true, RequiredScore: 5, Allow: []string{"Friend@x.com", "trusted.net"}, Deny: []string{"@spam.biz"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`rcpt = ["@b.org", "@example.com"];`, `from = ["@trusted.net", "friend@x.com"];`, `from = ["@spam.biz"];`, `"add header" = 5.0;`, "want_spam = yes;", "priority = high;"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	off, _ := RenderRspamd("alice", []string{"example.com"}, Spam{Enabled: false})
	if !strings.Contains(off, "want_spam = yes;") || strings.Contains(off, "add header") {
		t.Errorf("disabled:\n%s", off)
	}
	for _, e := range []string{`a"b@x.com`, "x.com\n}", "x.com; reject=0", "@", "a b.com"} {
		if _, err := RenderRspamd("alice", []string{"example.com"}, Spam{Enabled: true, Allow: []string{e}}); err == nil {
			t.Errorf("entry %q accepted", e)
		}
	}
	if _, err := RenderRspamd("Alice;", []string{"example.com"}, Spam{}); err == nil {
		t.Error("bad account accepted")
	}
	if _, err := RenderRspamd("alice", []string{"example.com"}, Spam{RequiredScore: 99}); err == nil {
		t.Error("bad score accepted")
	}
	if s, _ := RenderRspamd("alice", nil, Spam{Enabled: true}); s != "" {
		t.Error("no domains should render nothing")
	}
}

func TestRenderSpamSieve(t *testing.T) {
	def, err := RenderSpamSieve(nil)
	if err != nil || !strings.Contains(def, "if header :contains \"X-Spam\" \"Yes\" {\n  fileinto :create \"Junk\";") || strings.Contains(def, "discard") {
		t.Fatalf("default: %v\n%s", err, def)
	}
	s, err := RenderSpamSieve(map[string]SpamBox{"alice": {Domains: []string{"B.org", "a.com"}, Off: true}, "bob": {Domains: []string{"c.net"}, Delete: 5}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`not envelope :domain :is "to" ["a.com", "b.org"]`, `envelope :domain :is "to" ["c.net"], header :contains "X-Spam-Level" "*****"`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if _, err := RenderSpamSieve(map[string]SpamBox{"x": {Domains: []string{`a"b`}, Off: true}}); err == nil {
		t.Error("bad domain accepted")
	}
}

var sampleLog = strings.Split(`Oct 10 12:00:01 mx postfix/smtpd[100]: 4A1B2C3D4E: client=mail.other.net[203.0.113.5]
Oct 10 12:00:01 mx postfix/cleanup[101]: 4A1B2C3D4E: message-id=<abc@other.net>
Oct 10 12:00:01 mx postfix/qmgr[102]: 4A1B2C3D4E: from=<bob@other.net>, size=1234, nrcpt=2 (queue active)
Oct 10 12:00:02 mx postfix/lmtp[103]: 4A1B2C3D4E: to=<info@example.com>, relay=mx[private/dovecot-lmtp], delay=0.4, delays=0.1/0/0/0.3, dsn=2.0.0, status=sent (250 2.0.0 <info@example.com> Saved)
Oct 10 12:00:02 mx postfix/lmtp[103]: 4A1B2C3D4E: to=<carol@tenant2.com>, relay=mx[private/dovecot-lmtp], delay=0.4, dsn=2.0.0, status=sent (250 2.0.0 Saved)
2026-10-10T12:05:00.123456+03:00 mx postfix/qmgr[102]: 5B2C3D4E5F: from=<sales@example.com>, size=900, nrcpt=1 (queue active)
2026-10-10T12:05:03.000001+03:00 mx postfix/smtp[104]: 5B2C3D4E5F: to=<x@gmail.com>, orig_to=<alias@example.com>, relay=gmail-smtp-in.l.google.com[142.250.1.1]:25, delay=3, dsn=4.7.1, status=deferred (host gmail-smtp-in.l.google.com said: 421-4.7.1 try again later)
Oct 10 12:06:00 mx postfix/smtpd[105]: NOQUEUE: reject: RCPT from unknown[198.51.100.7]: 554 5.7.1 Service unavailable; Client host blocked; from=<spam@bad.biz> to=<info@example.com> proto=ESMTP helo=<x>
Oct 10 12:06:30 mx postfix/smtpd[105]: NOQUEUE: reject: RCPT from unknown[198.51.100.7]: 550 5.1.1 User unknown; from=<spam@bad.biz> to=<dave@tenant2.com> proto=ESMTP helo=<x>
Oct 10 12:07:00 mx postfix/bounce[106]: 6C3D4E5F6A: sender non-delivery notification: 7D4E5F6A7B
Oct 10 12:07:00 mx dovecot: lmtp(info@example.com): msgid=<abc@other.net>: saved mail to INBOX
garbage line`, "\n")

func TestParseLogOwnership(t *testing.T) {
	got := ParseLog(sampleLog, map[string]bool{"example.com": true}, "", 100)
	if len(got) != 3 {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	// newest first
	if got[0].Status != "rejected" || got[0].From != "spam@bad.biz" || got[0].To != "info@example.com" || !strings.Contains(got[0].Detail, "Client host blocked") {
		t.Errorf("reject: %+v", got[0])
	}
	if got[1].Status != "deferred" || got[1].From != "sales@example.com" || got[1].To != "x@gmail.com" || got[1].DSN != "4.7.1" ||
		got[1].Relay != "gmail-smtp-in.l.google.com[142.250.1.1]:25" || !strings.HasPrefix(got[1].Time, "2026-10-10T12:05:03") {
		t.Errorf("deferred: %+v", got[1])
	}
	if got[2].Status != "sent" || got[2].From != "bob@other.net" || got[2].To != "info@example.com" || got[2].QueueID != "4A1B2C3D4E" || got[2].Delay != "0.4" {
		t.Errorf("sent: %+v", got[2])
	}
	for _, d := range got {
		if strings.Contains(d.To, "tenant2") || strings.Contains(d.From, "tenant2") {
			t.Errorf("other tenant leaked: %+v", d)
		}
	}
	if q := ParseLog(sampleLog, map[string]bool{"example.com": true}, "gmail", 100); len(q) != 1 {
		t.Errorf("query filter: %+v", q)
	}
	if l := ParseLog(sampleLog, map[string]bool{"example.com": true}, "", 1); len(l) != 1 || l[0].Status != "rejected" {
		t.Errorf("limit: %+v", l)
	}
	if n := ParseLog(sampleLog, map[string]bool{}, "", 100); len(n) != 0 {
		t.Errorf("no domains must give nothing: %+v", n)
	}
}

func TestBoxTrapperSieve(t *testing.T) {
	bt := &BoxTrapper{Enabled: true, Whitelist: []string{"Friend@Example.org", "@partner.test", "friend@example.org"}, Blacklist: []string{"spam@bad.test"}}
	s, err := Script{Mailbox: "me@site.test", BoxTrapper: bt}.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`require ["fileinto", "mailbox", "variables"];`, `if anyof(address :is :all "from" ["spam@bad.test"]) {`,
		`address :is :domain "from" ["partner.test", "site.test"]`, `address :is :all "from" ["friend@example.org"]`, `fileinto :create "BoxTrapper";`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if s, _ := (Script{Mailbox: "me@site.test", BoxTrapper: &BoxTrapper{Enabled: false}}).Generate(); s != "" {
		t.Fatalf("disabled: %q", s)
	}
	for _, b := range []BoxTrapper{{Enabled: true, Whitelist: []string{"not an address"}}, {Enabled: true, Folder: "../x"},
		{Enabled: true, Blacklist: []string{"@\"; discard"}}} {
		if _, err := (Script{Mailbox: "me@site.test", BoxTrapper: &b}).Generate(); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}

func TestPlusFolders(t *testing.T) {
	s, err := Script{Mailbox: "me@site.test", Plus: true}.Generate()
	if err != nil || !strings.Contains(s, `require ["envelope", "fileinto", "mailbox", "regex", "subaddress", "variables"]`) || !strings.Contains(s, `fileinto :create "${1}"`) {
		t.Fatalf("%v\n%s", err, s)
	}
}

func TestDestination(t *testing.T) {
	for in, want := range map[string]string{
		" A@B.test ": "a@b.test", "@B.test": "@b.test", ":fail:": ":fail: " + DefaultFailText, ":fail: Gone  away": ":fail: Gone  away",
		":blackhole:": ":blackhole:", ":system:": ":system:", "| in.php --x=1": "|in.php --x=1", "|/bin/in.sh": "|bin/in.sh",
	} {
		d, err := ParseDestination(in)
		if err != nil || d.String() != want {
			t.Errorf("%q: %q %v", in, d, err)
		}
	}
	for _, in := range []string{"", "x", "@", "@com", ":fail: ö", ":fail: a\nb", "|", "|../x", "|a/../../b", "|a;rm", "|a $(x)", "|a \"b", "|-x", "|a\nb", "a@b.test,c@d.test", ":other:"} {
		if d, err := ParseDestination(in); err == nil {
			t.Errorf("%q taken as %v", in, d)
		}
	}
}

func gen(box string, v *Vacation, f []Filter) (string, error) {
	return Script{Mailbox: box, User: "acct", Vacation: v, Filters: f}.Generate()
}

func one(name, part, op, value, do, target string) Filter {
	return Filter{Name: name, Rules: []Cond{{Part: part, Op: op, Value: value}}, Actions: []Act{{Do: do, Target: target}, {Do: "stop"}}}
}

func TestFilterLogic(t *testing.T) {
	s, err := gen("a@b.com", nil, []Filter{{Name: "x", Rules: []Cond{{Part: "from", Op: "contains", Value: "a"}, {Part: "subject", Op: "not_contains", Value: "${b}"},
		{Part: "spam_score", Op: "above", Value: "3", Or: true}, {Part: "body", Op: "matches", Value: `\d+$`, Or: true}},
		Actions: []Act{{Do: "pipe", Target: "in.php x"}, {Do: "fail", Target: "No"}, {Do: "folder", Target: "never"}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`anyof(allof(header :contains "from" "a", not header :contains "subject" "${dl}{b}"),`, `header :contains "x-spam-level" "****"`,
		`body :text :regex "[0-9]+$"`, `redirect "` + PipeAddress("acct", "in.php x") + `";`, `reject "No";`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in\n%s", w, s)
		}
	}
	if strings.Contains(s, "never") {
		t.Error("an action after the refusal was kept")
	}
	for _, c := range []Cond{{Part: "from", Op: "matches", Value: "(a"}, {Part: "spam_score", Op: "contains", Value: "1"}, {Part: "to", Op: "above", Value: "x"}, {Part: "to", Op: "not_", Value: "x"}} {
		if _, err := (Filter{Name: "x", Rules: []Cond{c}, Actions: []Act{{Do: "stop"}}}).Normalize(); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

func TestSpamScoresAndProgress(t *testing.T) {
	got := SpamScores([]string{`2026-12-23 20:51:56 #7326(normal) <6d8774>; task; rspamd_task_write_log: id: <x@y>, qid: <004DD32D14>, ip: 127.0.0.1, from: <a@b.example>, (default: F (no action): [0.40/15.00] [R(0.50){}]), len: 1`})
	if got["004DD32D14"] != "0.40" {
		t.Fatalf("%v", got)
	}
	l := ParseLog([]string{"Oct 10 12:00:01 h postfix/qmgr[1]: 4XyZab12cd: from=<me@a.test>, size=812, nrcpt=1 (queue active)"}, map[string]bool{"a.test": true}, "", 9)
	if len(l) != 1 || l[0].Status != "active" || l[0].Size != 812 {
		t.Fatalf("%+v", l)
	}
}
