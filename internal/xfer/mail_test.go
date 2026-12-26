// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
)

// a list as Python 2 writes it, protocols 0, 1 and 2; synthetic
var pickles = []string{
	"KGRwMApTJ3JlYWxfbmFtZScKcDEKUydOZXdzJwpwMgpzUydob3N0X25hbWUnCnAzClMnYWxpY2UudGVzdCcKcDQKc1Mnb3duZXInCnA1CihscDYKUydib3NzQGV4YW1wbGUub3JnJwpwNwphUyd0d29AZXhhbXBsZS5vcmcnCnA4CmFzUydtZW1iZXJzJwpwOQooZHAxMApTJ2JAZXhhbXBsZS5vcmcnCnAxMQpJMApzUydBQGV4YW1wbGUub3JnJwpwMTIKSTAKc3NTJ2RpZ2VzdF9tZW1iZXJzJwpwMTMKKGRwMTQKUydjQGV4YW1wbGUub3JnJwpwMTUKSTAKc3NTJ2FyY2hpdmVfcHJpdmF0ZScKcDE2CkkxCnNTJ3N1YnNjcmliZV9wb2xpY3knCnAxNwpJMwpzUydib3VuY2VfaW5mbycKcDE4CihkcDE5CmcxMQpjY29weV9yZWcKX3JlY29uc3RydWN0b3IKcDIwCihjX19tYWluX18KQm91bmNlCnAyMQpjX19idWlsdGluX18Kb2JqZWN0CnAyMgpOdHAyMwpScDI0CihkcDI1ClMnbWVtYmVyJwpwMjYKUyd4JwpwMjcKc1MnZGF0ZScKcDI4CihJMjAyNgpJMQpJMgp0cDI5CnNic3NTJ2YnCnAzMApGMS41CnNTJ2JpZycKcDMxCkwxMDk5NTExNjI3Nzc2TApzUydub25lJwpwMzIKTnNTJ3QnCnAzMwooSTEKSTIKSTMKSTQKdHAzNApzUydsb25nJwpwMzUKUyd4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHgnCnAzNgpzUydiYWQnCnAzNwooZHAzOApTJ25vdCBhbiBhZGRyZXNzJwpwMzkKSTAKc3Mu",
	"fXEAKFUJcmVhbF9uYW1lcQFVBE5ld3NxAlUJaG9zdF9uYW1lcQNVCmFsaWNlLnRlc3RxBFUFb3duZXJxBV1xBihVEGJvc3NAZXhhbXBsZS5vcmdxB1UPdHdvQGV4YW1wbGUub3JncQhlVQdtZW1iZXJzcQl9cQooVQ1iQGV4YW1wbGUub3JncQtLAFUNQUBleGFtcGxlLm9yZ3EMSwB1VQ5kaWdlc3RfbWVtYmVyc3ENfXEOVQ1jQGV4YW1wbGUub3JncQ9LAHNVD2FyY2hpdmVfcHJpdmF0ZXEQSwFVEHN1YnNjcmliZV9wb2xpY3lxEUsDVQtib3VuY2VfaW5mb3ESfXETaAtjY29weV9yZWcKX3JlY29uc3RydWN0b3IKcRQoY19fbWFpbl9fCkJvdW5jZQpxFWNfX2J1aWx0aW5fXwpvYmplY3QKcRZOdHEXUnEYfXEZKFUGbWVtYmVycRpVAXhxG1UEZGF0ZXEcKE3qB0sBSwJ0cR11YnNVAWZxHkc/+AAAAAAAAFUDYmlncR9MMTA5OTUxMTYyNzc3NkwKVQRub25lcSBOVQF0cSEoSwFLAksDSwR0cSJVBGxvbmdxI1QsAQAAeHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4cSRVA2JhZHElfXEmVQ5ub3QgYW4gYWRkcmVzc3EnSwBzdS4=",
	"gAJ9cQAoVQlyZWFsX25hbWVxAVUETmV3c3ECVQlob3N0X25hbWVxA1UKYWxpY2UudGVzdHEEVQVvd25lcnEFXXEGKFUQYm9zc0BleGFtcGxlLm9yZ3EHVQ90d29AZXhhbXBsZS5vcmdxCGVVB21lbWJlcnNxCX1xCihVDWJAZXhhbXBsZS5vcmdxC0sAVQ1BQGV4YW1wbGUub3JncQxLAHVVDmRpZ2VzdF9tZW1iZXJzcQ19cQ5VDWNAZXhhbXBsZS5vcmdxD0sAc1UPYXJjaGl2ZV9wcml2YXRlcRBLAVUQc3Vic2NyaWJlX3BvbGljeXERSwNVC2JvdW5jZV9pbmZvcRJ9cRNoC2NfX21haW5fXwpCb3VuY2UKcRQpgXEVfXEWKFUGbWVtYmVycRdVAXhxGFUEZGF0ZXEZTeoHSwFLAodxGnVic1UBZnEbRz/4AAAAAAAAVQNiaWdxHIoGAAAAAAABVQRub25lcR1OVQF0cR4oSwFLAksDSwR0cR9VBGxvbmdxIFQsAQAAeHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4cSFVA2JhZHEifXEjVQ5ub3QgYW4gYWRkcmVzc3EkSwBzdS4=",
}

func TestMailmanList(t *testing.T) {
	for p, x := range pickles {
		b, err := base64.StdEncoding.DecodeString(x)
		if err != nil {
			t.Fatal(err)
		}
		l, err := parseList("news_alice.test", b)
		if err != nil {
			t.Fatalf("protocol %d: %v", p, err)
		}
		if l.Address != "news@alice.test" || l.Owner != "boss@example.org" || !l.Private || !slices.Equal(l.Members, []string{"a@example.org", "b@example.org", "c@example.org"}) {
			t.Errorf("protocol %d: %+v", p, l)
		}
		for i := 0; i < len(b); i += 7 { // cut off anywhere: an error, never a crash
			if _, err := parseList("x", b[:i]); err == nil {
				t.Errorf("protocol %d cut at %d was read", p, i)
			}
		}
	}
}

func FuzzPickle(f *testing.F) {
	for _, x := range pickles {
		b, _ := base64.StdEncoding.DecodeString(x)
		f.Add(b)
	}
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = parseList("a_b.test", b) })
}

func TestCPanelMail(t *testing.T) {
	r := "cpmove-alice/"
	news, _ := base64.StdEncoding.DecodeString(pickles[1])
	p := writeTGZ(t, append(cpmoveFixture(), []member{
		{name: r + "homedir/.autorespond/info@alice.test", body: "From: \"Alice\" <info@alice.test>\nSubject: Away: %subject%\nContent-type: text/html; charset=utf-8\n\n<b>Back soon</b>\n"},
		{name: r + "homedir/.autorespond/info@alice.test.conf", body: "---\ninterval: 24\nstart: 1767225600\nstop: ~\n"},
		{name: r + "homedir/.autorespond/info@alice.test.json", body: "{}"},
		{name: r + "homedir/.cpanel/filter.yaml", body: "---\nfilter:\n  -\n    actions:\n      -\n        action: save\n        dest: /dev/null\n    enabled: 1\n    filtername: 'it''s spam'\n    rules:\n      -\n        match: contains\n        opt: or\n        part: '$header_subject:'\n        val: \"casino\"\nversion: '2.2'\n"},
		{name: r + "homedir/etc/alice.test/info/filter.yaml", body: `---
filter:
- actions:
  - action: save
    dest: $home/mail/alice.test/info/.Work.Bills
  - action: finish
    dest: ''
  enabled: 1
  filtername: bills
  rules:
  - match: is
    opt: and
    part: '$header_from:'
    val: 'a: b@example.org'
  - match: does not contain
    opt: or
    part: "$message_body"
    val: test
  - match: matches
    opt: or
    part: '$h_X-Mailer:'
    val: ^Foo
- actions:
  - action: deliver
    dest: other@example.org
  enabled: 0
  filtername: off
  rules:
  - match: contains
    part: '$header_to:'
    val: x
- actions:
  - action: teleport
    dest: x
  enabled: 1
  filtername: odd
  rules:
  - match: contains
    part: '$header_to:'
    val: x
version: '2.2'
`},
		{name: r + "mm/news_alice.test/config.pck", body: string(news)},
		{name: r + "mm/news_alice.test/config.pck.last", body: "x"},
		{name: r + "psql/alice_shop.tar", body: "dump"},
		{name: r + "psql_users.sql", body: "CREATE USER \"alice\" WITH PASSWORD 'md5x';\nCREATE USER \"alice_app\" WITH PASSWORD 'md5y';\n"},
		{name: r + "psql_grants.sql", body: "GRANT ALL ON DATABASE \"alice_shop\" TO \"alice_app\";\nGRANT ALL ON DATABASE \"other\" TO \"alice_app\";\n"},
	}...))
	m, err := Analyse(p, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Autoresponders) != 1 {
		t.Fatalf("autoresponders: %+v", m.Autoresponders)
	}
	if a := m.Autoresponders[0]; a.Address != "info@alice.test" || a.Subject != "Away:" || a.Body != "<b>Back soon</b>" || !a.HTML || a.Hours != 24 || a.Start != "2026-01-01T00:00Z" || a.End != "" || a.From != "Alice" {
		t.Errorf("%+v", a)
	}
	if len(m.Filters) != 2 {
		t.Fatalf("filters: %+v %v", m.Filters, m.Warnings)
	}
	if f := m.Filters[0]; f.Mailbox != "" || f.Name != "it's spam" || f.Rules[0].Part != "subject" || f.Actions[0].Do != "discard" {
		t.Errorf("%+v", f)
	}
	f := m.Filters[1]
	if f.Mailbox != "info@alice.test" || f.Name != "bills" || len(f.Rules) != 3 || len(f.Actions) != 2 || f.Note == "" {
		t.Fatalf("%+v", f)
	}
	if f.Rules[0].Value != "a: b@example.org" || f.Rules[1].Or || f.Rules[1].Op != "not_contains" || !f.Rules[2].Or || f.Rules[2].Part != "header:X-Mailer" || f.Actions[0].Target != "Work/Bills" || f.Actions[1].Do != "stop" {
		t.Errorf("%+v", f)
	}
	if w := strings.Join(m.Warnings, "\n"); !strings.Contains(w, "off info@alice.test: is switched off") || !strings.Contains(w, "odd info@alice.test: unknown action: teleport") {
		t.Errorf("warnings: %s", w)
	}
	if len(m.Lists) != 1 || len(m.Lists[0].Members) != 3 {
		t.Errorf("lists: %+v", m.Lists)
	}
	if len(m.PGDatabases) != 1 || m.PGDatabases[0].Dump != "psql/alice_shop.tar" || len(m.PGUsers) != 1 || !slices.Equal(m.PGUsers[0].DBs, []string{"alice_shop"}) {
		t.Errorf("postgresql: %+v %+v", m.PGDatabases, m.PGUsers)
	}
	for _, u := range m.Unsupported {
		if u.Part == "mm" || u.Part == "psql" {
			t.Errorf("%s is still called unsupported", u.Part)
		}
	}
}
