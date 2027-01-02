// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xmarthost/x-panel/internal/mailx"
)

// TestCPanelLayout writes an account in the cPanel layout and reads it back
// with the reader for real archives: nothing may be lost on the way.
func TestCPanelLayout(t *testing.T) {
	m := Manifest{Account: Account{Username: "alice", Email: "a@e2e.test", MainDomain: "alice.test", Plan: "gold", IP: "192.0.2.9"},
		Limits: Limitset{"disk_mb": 500, "bandwidth_mb": 1000, "addon": 3, "sub": -1, "email": 10, "db": 2, "ftp": -1, "lists": 0, "parked": 1, "mail_quota_mb": 250, "hourly_mail": 60},
		Domains: []Domain{{Name: "alice.test", Kind: "main", DocRoot: "public_html", PHP: "8.3"}, {Name: "shop.example", Kind: "addon", DocRoot: "shop", PHP: "8.4"},
			{Name: "blog.alice.test", Kind: "sub", DocRoot: "public_html/blog"}, {Name: "alias.example", Kind: "parked"}},
		Databases: []Database{{Name: "alice_wp"}}, PGDatabases: []Database{{Name: "alice_pg"}},
		DBUsers: []DBUser{{Name: "alice_wp", Grants: []DBGrant{{"alice_wp", []string{"ALL"}}}}, {Name: "alice_ro", Grants: []DBGrant{{"alice_wp", []string{"INSERT", "SELECT"}}}}},
		PGUsers: []PGUser{{Name: "alice_pg", DBs: []string{"alice_pg"}}},
		Lists:   []MailList{{Address: "news@alice.test", Owner: "a@e2e.test", Private: true, Members: []string{"m@e2e.test"}}},
		FTP:     []FTPAccount{{Login: "up@alice.test", Dir: "public_html/up"}},
		Cron:    []CronJob{{Schedule: [5]string{"*/5", "*", "*", "*", "*"}, Command: "/usr/bin/php ~/c.php > /dev/null"}, {Schedule: [5]string{"0", "3", "*", "*", "*"}, Command: `date +\%F`}}, CronEmail: "a@e2e.test",
		Forwarders:     []Forwarder{{"sales@alice.test", []string{"x@e2e.test"}}, {"sales@alice.test", []string{"y@e2e.test"}}, {"no@alice.test", []string{":fail: Gone, for good"}}, {"@shop.example", []string{"all@e2e.test"}}},
		Autoresponders: []Autoresponder{{Address: "info@alice.test", Vacation: mailx.Vacation{Subject: "Away", Body: "Back <b>soon</b>", HTML: true, Hours: 24, From: "Alice", Start: "2026-01-02T03:04Z"}}},
		Filters: []MailFilter{{Filter: mailx.Filter{Name: `it's "casino"`, Rules: []mailx.Cond{{Part: "subject", Op: "contains", Value: `a "b" \ $c`}, {Part: "header:X-Test", Op: "is", Value: "1", Or: true}}, Actions: []mailx.Act{{Do: "discard"}}}},
			{Mailbox: "info@alice.test", Filter: mailx.Filter{Name: "news", Rules: []mailx.Cond{{Part: "from", Op: "ends", Value: "@n.example"}}, Actions: []mailx.Act{{Do: "folder", Target: "News/Daily"}, {Do: "stop"}}}}},
	}
	my, pg := "*"+strings.Repeat("A", 40), "SCRAM-SHA-256$4096:c2FsdHNhbHQ=$"+strings.Repeat("A", 43)+"=:"+strings.Repeat("B", 43)+"="
	cert := "-----BEGIN RSA PRIVATE KEY-----\nAA==\n-----END RSA PRIVATE KEY-----\n-----BEGIN CERTIFICATE-----\nAA==\n-----END CERTIFICATE-----\n"
	sec := Secrets{Account: "$6$salt$acc", DB: map[string]string{"alice_wp": my, "alice_ro": my}, PG: map[string]string{"alice_pg": pg}, FTP: map[string]string{"up@alice.test": "$6$salt$ftp"},
		Certs: map[string]string{"shop.example": cert}, DKIM: map[string]string{"alice.test": "k"}}
	boxes := []Mailbox{{Address: "info@alice.test", QuotaMB: 250, Hash: "$6$salt$box"}}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := NewWriter(gz)
	w.Root = "backup-12.26.2026_06-40-24_alice/"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range CPDirs {
		must(w.AddDir(d, 0o700))
	}
	for _, f := range CPanelFiles(&m, boxes, sec, CPEnv{UID: 1001, GID: 1002, Hostname: "h.e2e.test", Now: time.Unix(1798249226, 0)}) {
		must(w.AddBytes(f.Name, []byte(f.Body)))
	}
	must(w.AddDir("homedir", 0o711))
	must(w.AddBytes("homedir/public_html/index.html", []byte("hi")))
	must(w.AddBytes("mysql/alice_wp.sql", []byte("-- x")))
	must(w.AddBytes("psql/alice_pg.tar", []byte("x")))
	must(w.Close(m))
	must(gz.Close())
	file := filepath.Join(t.TempDir(), "backup-12.26.2026_06-40-24_alice.tar.gz")
	must(os.WriteFile(file, buf.Bytes(), 0o600))
	got, err := Analyse(file, DefaultLimits)
	must(err)
	if got.Format != FormatCPanel || got.Account != m.Account {
		t.Fatalf("account %+v", got.Account)
	}
	eq := func(what string, a, b any) {
		t.Helper()
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s:\n got %+v\nwant %+v", what, a, b)
		}
	}
	doms := map[string]Domain{}
	for _, d := range got.Domains {
		doms[d.Name] = d
	}
	eq("domains", len(got.Domains), 4)
	for _, d := range m.Domains {
		if d.Kind == "parked" {
			doms[d.Name] = Domain{Name: d.Name, Kind: doms[d.Name].Kind}
		}
		eq(d.Name, doms[d.Name], d)
	}
	eq("lists", got.Lists, m.Lists)
	eq("limits", got.Limits, m.Limits)
	eq("cron", got.Cron, m.Cron)
	eq("cron mail", got.CronEmail, m.CronEmail)
	eq("responders", got.Autoresponders, m.Autoresponders)
	eq("filters", got.Filters, m.Filters)
	for i := range m.DBUsers {
		m.DBUsers[i].HasHash = true
	}
	eq("db users", len(got.DBUsers), 2)
	eq("db reader", got.DBUsers[0], m.DBUsers[1])
	eq("db owner", got.DBUsers[1], m.DBUsers[0])
	eq("pg users", got.PGUsers, m.PGUsers)
	eq("pg hash", got.Secrets.PG, sec.PG)
	eq("db hash", got.Secrets.DB, sec.DB)
	eq("ftp hash", got.Secrets.FTP, sec.FTP)
	eq("account hash", got.Secrets.Account, sec.Account)
	eq("ftp dir", got.FTP[0].Dir, "public_html/up")
	eq("certificate", got.Secrets.Certs, sec.Certs)
	eq("mailbox", got.Mailboxes, []Mailbox{{Address: "info@alice.test", QuotaMB: 250, HasHash: true, Hash: "$6$salt$box"}})
	fw := map[string]string{}
	for _, f := range got.Forwarders {
		fw[f.From] += strings.Join(f.To, "|")
	}
	eq("forwarders", fw, map[string]string{"sales@alice.test": "x@e2e.test|y@e2e.test", "no@alice.test": ":fail: Gone, for good", "*@shop.example": "all@e2e.test"})
	if len(got.Warnings) > 0 {
		t.Error(got.Warnings)
	}
}

func TestPush(t *testing.T) {
	for _, n := range []string{"cpmove-alice.tar.gz", "backup-12.26.2026_06-40-24_alice.tar.gz"} {
		if p, err := PushPath(n, "alice"); err != nil || p != "/home/"+n {
			t.Errorf("%s: %q %v", n, p, err)
		}
	}
	for _, n := range []string{"xpanel-alice.tar.gz", "cpmove-bob.tar.gz", "cpmove-alice.tar.gz;id", "../cpmove-alice.tar.gz"} {
		if _, err := PushPath(n, "alice"); err == nil {
			t.Errorf("%s accepted", n)
		}
	}
	for _, a := range []string{"a;id@alice.test", "news@alice.test;id", "news", "$(id)@alice.test"} {
		if _, err := PushList("alice", MailList{Address: a}, "Abc123"); err == nil {
			t.Errorf("%s accepted", a)
		}
	}
}

func TestZoneWithSOA(t *testing.T) {
	head, a, b := "; Zone x\n$ORIGIN x.test.\n$TTL 3600\n", "www 60 IN A 192.0.2.1\n", "@ 60 IN MX 0 x.test.\n"
	soa := "@                        3600   IN SOA    ns1.x.test. h.x.test. 1 2 3 4 5\n"
	for _, in := range []string{head + a + "; " + soa + b, head + "; " + soa + a + b} {
		if got := ZoneWithSOA(in); got != head+soa+a+b {
			t.Errorf("got\n%s", got)
		}
	}
	if got := ZoneWithSOA(head + a); got != head+a {
		t.Errorf("changed\n%s", got)
	}
}
