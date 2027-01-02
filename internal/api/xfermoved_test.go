// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/dnsx"
	"github.com/xmarthost/x-panel/internal/store"
)

func TestPointRecords(t *testing.T) {
	sets := []dnsx.RRSet{
		{Name: "a.test", Type: "A", TTL: 300, Records: []string{"192.0.2.1"}},
		{Name: "far.a.test", Type: "A", TTL: 300, Records: []string{"192.0.2.10"}},
		{Name: "a.test", Type: "AAAA", TTL: 300, Records: []string{"2001:db8::1"}},
		{Name: "far.a.test", Type: "AAAA", TTL: 300, Records: []string{"2001:db8::2"}},
		{Name: "a.test", Type: "TXT", TTL: 300, Records: []string{`"v=spf1 +ip4:192.0.2.1 ~all"`}},
		{Name: "a.test", Type: "NS", TTL: 300, Records: []string{"ns1.old.test."}},
		{Name: "sub.a.test", Type: "NS", TTL: 300, Records: []string{"ns1.other.test."}},
	}
	from := []string{"192.0.2.1", "2001:db8:0::1"}
	got := map[string][]string{}
	for _, x := range pointRecords("a.test", sets, from, "198.51.100.7", []string{"ns1.new.test."}) {
		got[x.Name+"/"+x.Type] = x.Records
	}
	want := map[string][]string{"a.test/A": {"198.51.100.7"}, "a.test/AAAA": {}, "a.test/TXT": {`"v=spf1 +ip4:198.51.100.7 ~all"`}, "a.test/NS": {"ns1.new.test."}}
	if len(got) != len(want) {
		t.Errorf("changed: %v", got)
	}
	for k, v := range want {
		if !slices.Equal(got[k], v) {
			t.Errorf("%s: %v, want %v", k, got[k], v)
		}
	}
	if l := pointRecords("a.test", sets[:2], from, "198.51.100.7", nil); len(l) != 1 {
		t.Errorf("only the first is ours: %v", l)
	}
}

func TestMovedAccount(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	e.tenant("alice", "alice.e2e.test")
	ip := e.srv.serverIP()
	e.ag.result = map[string]any{rpc.MDNSZoneGet: rpc.DNSZone{Zone: "alice.e2e.test", Records: []rpc.DNSRecord{
		{Name: "alice.e2e.test", Type: "A", TTL: 300, Content: ip}, {Name: "alice.e2e.test", Type: "NS", TTL: 300, Content: "ns1.old.test."}}},
		rpc.MDNSSEC: rpc.DNSSECStatus{}, rpc.MMailRoutingSet: rpc.MailRoutingResult{}}
	root, err := store.One[store.User](t.Context(), e.srv.Store.DB, `SELECT * FROM users WHERE username='root'`)
	if err != nil {
		t.Fatal(err)
	}
	call := func(uid int64, fn func(*compatCall) (any, error), kv ...string) error {
		args := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			args.Set(kv[i], kv[i+1])
		}
		r := httptest.NewRequest("POST", "/", nil)
		c := e.srv.compatLocalCall(r, &root, args)
		c.r = c.r.WithContext(context.WithValue(c.r.Context(), compatPeer{}, uid))
		_, err := fn(c)
		return err
	}
	point := []string{"user", "alice", "ip", "198.51.100.7", "ns", "ns3.new.test ns4.new.test"}
	if call(1000, whmPoint, point...) == nil {
		t.Error("someone who is not root changed the DNS")
	}
	if call(0, whmPoint, "user", "alice", "ip", "nonsense") == nil || call(0, whmPoint, "user", "nobody", "ip", "198.51.100.7") == nil {
		t.Error("wrong arguments were accepted")
	}
	if err := call(0, whmPoint, point...); err != nil {
		t.Fatal(err)
	}
	if n := len(e.ag.find(rpc.MDNSRRSetReplace)); n != 2 {
		t.Errorf("A and NS must change: %d", n)
	}
	// a signed zone keeps its name servers
	e.ag.result[rpc.MDNSSEC] = rpc.DNSSECStatus{Keys: []rpc.DNSKey{{}}}
	if err := call(0, whmPoint, point...); err != nil || len(e.ag.find(rpc.MDNSRRSetReplace)) != 3 {
		t.Errorf("signed zone: %v, %d", err, len(e.ag.find(rpc.MDNSRRSetReplace)))
	}
	if err := call(0, whmMailDest, "user", "alice", "mode", "secondary"); err != nil {
		t.Fatal(err)
	}
	var eff string
	if _ = e.srv.Store.DB.QueryRow(`SELECT effective FROM mail_routing WHERE domain='alice.e2e.test'`).Scan(&eff); eff != "backup" {
		t.Errorf("mail routing: %q", eff)
	}
	off := func() bool {
		u, err := e.srv.userByName(t.Context(), "alice")
		if err != nil {
			t.Fatal(err)
		}
		return e.srv.loginsOff(&u)
	}
	if err := call(0, whmLogins, "user", "alice", "off", "1"); err != nil || !off() {
		t.Errorf("logins off: %v", err)
	}
	var n int
	if _ = e.srv.Store.DB.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id=(SELECT id FROM users WHERE username='alice')`).Scan(&n); n != 0 {
		t.Errorf("%d sessions left", n)
	}
	if err := call(0, whmLogins, "user", "alice"); err != nil || off() {
		t.Errorf("logins on: %v", err)
	}
}
