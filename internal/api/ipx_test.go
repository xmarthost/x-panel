// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
)

func TestExpandIPs(t *testing.T) {
	for _, c := range []struct {
		in, first, last string
		n               int
	}{
		{"192.0.2.5", "192.0.2.5", "192.0.2.5", 1}, {"192.0.2.0/29", "192.0.2.1", "192.0.2.6", 6}, {"192.0.2.5-9", "192.0.2.5", "192.0.2.9", 5},
		{"192.0.2.5-192.0.2.6\n192.0.2.9", "192.0.2.5", "192.0.2.9", 3}, {"2001:db8::5", "2001:db8::5", "2001:db8::5", 1}, {"192.0.2.4/31", "192.0.2.4", "192.0.2.5", 2},
	} {
		l, err := expandIPs(c.in)
		if err != nil || len(l) != c.n || l[0].String() != c.first || l[len(l)-1].String() != c.last {
			t.Errorf("%s: %v %v", c.in, l, err)
		}
	}
	for _, bad := range []string{"10.0.0.0/8", "192.0.2.9-5", "x", "127.0.0.1", "192.0.2.5-", "-5", "2001:db8::/64", "10.0.0.1-10.9.0.1", "224.0.0.1", "0.0.0.0"} {
		if l, err := expandIPs(bad); err == nil {
			t.Errorf("%s accepted: %v", bad, l)
		}
	}
	if l, err := wantedIPs(IPPoolAddReq{Addresses: "192.0.2.0/29", Exclude: "192.0.2.1-3"}); err != nil || len(l) != 3 {
		t.Errorf("exclude %v %v", l, err)
	}
	pf := netip.MustParsePrefix("2001:db8:1::/126")
	if a := nextIP6(pf, map[string]bool{"2001:db8:1::1": true}); a != "2001:db8:1::2" {
		t.Error(a)
	}
	if a := nextIP6(pf, map[string]bool{"2001:db8:1::1": true, "2001:db8:1::2": true, "2001:db8:1::3": true}); a != "" {
		t.Error(a)
	}
}

func TestZoneAddressChanges(t *testing.T) {
	A, X, T := "A", "AAAA", "TXT"
	sets := map[[2]string][]string{{"a.test", A}: {"192.0.2.1"}, {"mail.a.test", A}: {"192.0.2.1", "192.0.2.10"}, {"ext.a.test", A}: {"198.51.100.1"},
		{"a.test", T}: {"v=spf1 +a +ip4:192.0.2.1 +ip4:192.0.2.10 ~all", "x ip4:192.0.2.1"}, {"a.test", X}: {"2001:db8::9"}}
	swap := map[string]string{"192.0.2.1": "192.0.2.7"}
	out := swapIPs(swap, true)(sets)
	if len(out) != 3 || out[[2]string{"a.test", A}][0] != "192.0.2.7" || !slices.Equal(out[[2]string{"mail.a.test", A}], []string{"192.0.2.7", "192.0.2.10"}) ||
		!slices.Equal(out[[2]string{"a.test", T}], []string{"v=spf1 +a +ip4:192.0.2.7 +ip4:192.0.2.10 ~all", "x ip4:192.0.2.1"}) {
		t.Errorf("%v", out)
	}
	if out := swapIPs(swap, false)(sets); len(out) != 2 {
		t.Errorf("spf touched %v", out)
	}
	on := followIP6("192.0.2.1", "", "2001:db8::5")(sets)
	if len(on) != 2 || !slices.Equal(on[[2]string{"a.test", X}], []string{"2001:db8::9", "2001:db8::5"}) || !slices.Equal(on[[2]string{"mail.a.test", X}], []string{"2001:db8::5"}) {
		t.Errorf("%v", on)
	}
	if off := followIP6("192.0.2.1", "2001:db8::9", "")(sets); len(off) != 1 || len(off[[2]string{"a.test", X}]) != 0 {
		t.Errorf("%v", off)
	}
}

func TestIPFunctions(t *testing.T) {
	e := newEnv(t)
	st := dnsxOn(e.ag)
	tu := e.tenant("ipx", "ipx.test")
	root := mustLoginAdmin(t, e)
	const A = "/api/v1/admin"
	id := itoa64(tu.ID)
	if err := e.srv.Store.Set("server_ip", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	has := func(name, typ, content string) bool {
		return slices.ContainsFunc(st.zones["ipx.test"], func(r rpc.DNSRecord) bool { return r.Name == name && r.Type == typ && r.Content == content })
	}
	st.zones["ipx.test"] = []rpc.DNSRecord{{Name: "ipx.test", Type: "A", TTL: 300, Content: "192.0.2.1"}, {Name: "mail.ipx.test", Type: "A", TTL: 300, Content: "192.0.2.1"},
		{Name: "far.ipx.test", Type: "A", TTL: 300, Content: "198.51.100.9"}}
	// reserved addresses are not given out
	if code, m := root.call("PUT", A+"/ip-pool/reserved", map[string]any{"reserved": []map[string]string{{"ip": "10.0.0.5", "reason": "later"}}}); code != 200 {
		t.Fatal(code, m)
	}
	if code, m := root.call("PUT", A+"/accounts/"+id+"/ip", map[string]any{"ip": "10.0.0.5"}); code != 409 || m["error"] != "ip_reserved" {
		t.Fatal(code, m)
	}
	if code, _ := root.call("PUT", A+"/ip-pool/reserved", map[string]any{"reserved": []any{}}); code != 200 {
		t.Fatal(code)
	}
	// all records of the old address follow, others stay
	if code, m := root.call("PUT", A+"/accounts/"+id+"/ip", map[string]any{"ip": "10.0.0.5"}); code != 200 || !has("mail.ipx.test", "A", "10.0.0.5") || !has("far.ipx.test", "A", "198.51.100.9") {
		t.Fatal(code, m, st.zones)
	}
	// IPv6
	if code, m := root.call("PUT", A+"/accounts/"+id+"/ip6", map[string]any{"enabled": true}); code != 409 || m["error"] != "no_free_ip6" {
		t.Fatal(code, m)
	}
	if code, m := root.call("POST", A+"/ip6-ranges", map[string]any{"name": "sites", "cidr": "2001:db8:5::/64"}); code != 200 {
		t.Fatal(code, m)
	}
	if code, m := root.call("POST", A+"/ip6-ranges", map[string]any{"name": "b", "cidr": "2001:db8:5::/72"}); code != 409 || m["error"] != "ip_range_overlaps" {
		t.Fatal(code, m)
	}
	if code, m := root.call("PUT", A+"/accounts/"+id+"/ip6", map[string]any{"enabled": true, "range_id": 1}); code != 200 || m["ip"] != "2001:db8:5::1" || !has("mail.ipx.test", "AAAA", "2001:db8:5::1") || has("far.ipx.test", "AAAA", "2001:db8:5::1") {
		t.Fatal(code, m, st.zones)
	}
	if code, m := root.call("DELETE", A+"/ip6-ranges/1", nil); code != 409 {
		t.Fatal(code, m)
	}
	if code, m := root.call("PUT", A+"/accounts/"+id+"/ip6", map[string]any{"enabled": false}); code != 200 || has("mail.ipx.test", "AAAA", "2001:db8:5::1") {
		t.Fatal(code, m)
	}
	// moving
	code, m := root.call("POST", A+"/ip-migration/plan", map[string]any{"addresses": "198.51.100.20-21", "prefix": 24})
	if code != 200 || len(m["pairs"].([]any)) != 2 {
		t.Fatal(code, m)
	}
	if code, m := root.call("POST", A+"/ip-migration", map[string]any{"pairs": []map[string]any{{"old": "192.0.2.99", "new": "198.51.100.20", "prefix": 24}}}); code != 400 {
		t.Fatal(code, m)
	}
	raw, _ := json.Marshal(map[string]any{"pairs": m["pairs"]})
	if _, err := e.srv.runIPMigrate(context.Background(), &jobs.Job{Payload: raw}); err != nil {
		t.Fatal(err)
	}
	if e.srv.serverIP() != "198.51.100.20" || e.srv.accountIP(context.Background(), tu.ID) != "198.51.100.21" || !has("ipx.test", "A", "198.51.100.21") {
		t.Fatal(e.srv.serverIP(), st.zones)
	}
	if code, m := root.call("PUT", A+"/remote-ips", map[string]any{"mail": []string{"x"}, "dns": []string{}}); code != 400 || m["field"] != "mail" {
		t.Fatal(code, m)
	}
}
