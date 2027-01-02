package api

import (
	"encoding/json"
	"fmt"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestCompatMore(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	e.ag.result = map[string]any{rpc.MDNSZoneGet: rpc.DNSZone{Zone: "alice.e2e.test", Records: []rpc.DNSRecord{
		{Name: "www.alice.e2e.test", Type: "A", TTL: 300, Content: "192.0.2.1"},
		{Name: "alice.e2e.test", Type: "SOA", TTL: 3600, Content: "ns1.e2e.test. root.e2e.test. 1 2 3 4 5"},
		{Name: "alice.e2e.test", Type: "MX", TTL: 300, Content: "10 mx1.e2e.test."},
		{Name: "alice.e2e.test", Type: "MX", TTL: 300, Content: "20 mx2.e2e.test."},
		{Name: "alice.e2e.test", Type: "TXT", TTL: 300, Content: `"v=spf1 -all"`},
	}}}
	e.tenant("alice", "alice.e2e.test")
	whm := func(fn string, kv ...string) map[string]any {
		t.Helper()
		return compatAs(t, e, "root", "whm", "", fn, kv...)
	}
	ok := func(fn string, kv ...string) map[string]any {
		t.Helper()
		m := whm(fn, kv...)
		if dig(m, "metadata", "result") != 1.0 {
			t.Errorf("%s %v: %v", fn, kv, m)
		}
		return m
	}
	no := func(fn string, kv ...string) {
		t.Helper()
		if m := whm(fn, kv...); dig(m, "metadata", "result") != 0.0 {
			t.Errorf("%s %v did not fail: %v", fn, kv, m)
		}
	}
	if m := ok("listzones"); dig(m, "data", "zone", 0, "domain") != "alice.e2e.test" {
		t.Errorf("listzones: %v", m)
	}
	recs, _ := dig(ok("dumpzone", "domain", "alice.e2e.test"), "data", "zone", 0, "record").([]any)
	line := map[string]string{}
	for _, r := range recs {
		k := fmt.Sprint(dig(r, "type"))
		if x := dig(r, "exchange"); x != nil {
			k += " " + x.(string)
		}
		line[k] = fmt.Sprint(dig(r, "Line"))
	}
	if len(recs) != 6 || dig(recs, 1, "type") != "SOA" || line["MX mx1.e2e.test"] == "" {
		t.Fatalf("dumpzone: %v", recs)
	}
	last := func() rpc.RRSet {
		t.Helper()
		var in rpc.RRSet
		l := e.ag.find(rpc.MDNSRRSetReplace)
		if len(l) == 0 {
			t.Fatal("no record was written")
		}
		_ = json.Unmarshal(l[len(l)-1].Params, &in)
		return in
	}
	ok("removezonerecord", "zone", "alice.e2e.test", "line", line["MX mx1.e2e.test"])
	if in := last(); len(in.Records) != 1 || in.Records[0] != "20 mx2.e2e.test." {
		t.Errorf("the other MX record must stay: %v", in)
	}
	ok("editzonerecord", "domain", "alice.e2e.test", "line", line["MX mx1.e2e.test"], "preference", "5")
	if in := last(); len(in.Records) != 2 || in.Records[1] != "5 mx1.e2e.test." {
		t.Errorf("edit: %v", in)
	}
	ok("addzonerecord", "domain", "alice.e2e.test", "name", "new", "type", "A", "address", "192.0.2.9", "ttl", "600")
	if in := last(); in.Name != "new.alice.e2e.test" && in.Name != "new.alice.e2e.test." || in.TTL != 600 || in.Records[0] != "192.0.2.9" {
		t.Errorf("add: %v", in)
	}
	no("removezonerecord", "zone", "alice.e2e.test", "line", line["SOA"])
	no("removezonerecord", "zone", "alice.e2e.test", "line", "99")
	no("dumpzone", "domain", "other.e2e.test")

	ok("addpkg", "name", "silver", "quota", "1000", "maxpop", "5", "hasshell", "1")
	if m := ok("getpkginfo", "pkg", "silver"); dig(m, "data", "pkg", "QUOTA") != "1000" || dig(m, "data", "pkg", "HASSHELL") != "y" {
		t.Errorf("addpkg: %v", m)
	}
	ok("editpkg", "name", "silver", "quota", "unlimited")
	if m := ok("getpkginfo", "pkg", "silver"); dig(m, "data", "pkg", "QUOTA") != "unlimited" || dig(m, "data", "pkg", "MAXPOP") != "5" {
		t.Errorf("editpkg: %v", m)
	}
	ok("killpkg", "pkgname", "silver")
	no("killpkg", "pkgname", "silver")
	no("addpkg", "name", "bad", "quota", "many")

	ok("editquota", "user", "alice", "quota", "700")
	if m := ok("accountsummary", "user", "alice"); dig(m, "data", "acct", 0, "disklimit") != "700M" {
		t.Errorf("editquota: %v", dig(m, "data", "acct", 0, "disklimit"))
	}
	ok("limitbw", "user", "alice", "bwlimit", "0")
	ok("modifyacct", "user", "alice", "MAXPOP", "3", "CONTACTEMAIL", "x@alice.e2e.test")
	if m := ok("accountsummary", "user", "alice"); dig(m, "data", "acct", 0, "maxpop") != "3" || dig(m, "data", "acct", 0, "disklimit") != "700M" {
		t.Errorf("modifyacct: %v", dig(m, "data", "acct", 0))
	}
	// a main domain that is not changed must not be reported as done
	if m := compatAs(t, e, "root", "whm", "", "modifyacct", "user", "alice", "domain", "other.e2e.test"); dig(m, "metadata", "result") == 1.0 {
		t.Errorf("modifyacct with another domain: %v", m)
	}
	ok("setupreseller", "user", "alice", "makeowner", "0")
	if m := ok("listresellers"); dig(m, "data", "reseller", 0) != "alice" {
		t.Errorf("setupreseller: %v", m)
	}
	ok("unsetupreseller", "user", "alice")
	ok("acctcounts")
	ok("showbw")
	ok("get_disk_usage")
	ok("list_databases")
	ok("fetch_ssl_vhosts")
	ok("verify_new_username", "user", "carol")
	no("verify_new_username", "user", "alice")
	no("verify_new_username", "user", "root")
	no("restartservice", "service", "nosuch")

	if m := ok("api_token_create", "token_name", "t1"); dig(m, "data", "token") == nil {
		t.Errorf("token: %v", m)
	}
	if m := ok("api_token_list"); dig(m, "data", "tokens", "t1") == nil {
		t.Errorf("tokens: %v", m)
	}
	ok("api_token_revoke", "token_name", "t1")
	no("api_token_revoke", "token_name", "t1")
}

func TestCompatUAPIMore(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	e.tenant("alice", "alice.e2e.test")
	e.tenant("carol", "carol.e2e.test")
	for _, who := range []string{"alice", "root"} {
		as := func(module, fn string, kv ...string) map[string]any {
			t.Helper()
			if who == "root" {
				kv = append(kv, "run_as", "alice")
			}
			return compatAs(t, e, who, "uapi", module, fn, kv...)
		}
		call := func(module, fn string, kv ...string) any {
			t.Helper()
			m := as(module, fn, kv...)
			if m["status"] != 1.0 {
				t.Fatalf("%s %s::%s: %v", who, module, fn, m)
			}
			return m["data"]
		}
		const pw = "Zk38-vwQp-1mnX"
		if d := call("Email", "add_pop", "email", "info", "password", pw, "quota", "100"); d != "info+alice.e2e.test" {
			t.Errorf("add_pop: %v", d)
		}
		call("Email", "edit_pop_quota", "email", "info", "domain", "alice.e2e.test", "quota", "200")
		call("Email", "passwd_pop", "email", "info@alice.e2e.test", "password", pw+"2")
		if d := call("Email", "list_pops"); dig(d, 0, "email") != "info@alice.e2e.test" || dig(d, 0, "diskquota") != "200" {
			t.Errorf("list_pops: %v", d)
		}
		// an account with less disk space than the quota of its package
		if m := compatAs(t, e, "root", "whm", "", "editquota", "user", "alice", "quota", "500"); dig(m, "metadata", "result") != 1.0 {
			t.Fatal(m)
		}
		call("Email", "add_pop", "email", "small", "password", pw)
		if d := call("Email", "list_pops"); dig(d, 1, "diskquota") != "500" {
			t.Errorf("default quota: %v", d)
		}
		call("Email", "delete_pop", "email", "small")
		call("Email", "add_forwarder", "email", "sales", "fwdopt", "fwd", "fwdemail", "x@example.com")
		if d := call("Email", "list_forwarders", "domain", "alice.e2e.test"); dig(d, 0, "forward") != "x@example.com" {
			t.Errorf("forwarders: %v", d)
		}
		call("Email", "delete_forwarder", "address", "sales@alice.e2e.test", "forwarder", "x@example.com")
		call("Email", "delete_pop", "email", "info")
		if m := as("Email", "delete_pop", "email", "info"); m["status"] != 0.0 {
			t.Errorf("deleted twice: %v", m)
		}
		call("Ftp", "add_ftp", "user", "up", "pass", pw, "homedir", "public_html/up")
		if d := call("Ftp", "list_ftp"); dig(d, 1, "login") != "up@alice.e2e.test" {
			t.Errorf("list_ftp: %v", d)
		}
		call("Ftp", "delete_ftp", "user", "up")
		call("SubDomain", "addsubdomain", "domain", "s"+who, "rootdomain", "alice.e2e.test")
		if m := as("SubDomain", "addsubdomain", "domain", "x", "rootdomain", "carol.e2e.test"); m["status"] != 0.0 {
			t.Errorf("subdomain of another account: %v", m)
		}
		call("SSL", "installed_hosts")
		call("SSL", "list_certs")
	}
}
