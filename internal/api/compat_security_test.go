// SPDX-License-Identifier: Apache-2.0

package api

import (
	"slices"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/modsec"
)

func TestCompatSecurity(t *testing.T) {
	e := newEnv(t)
	if _, err := EnsureRoot(t.Context(), e.srv.Store, ""); err != nil {
		t.Fatal(err)
	}
	st := modsec.Default()
	e.ag.result = map[string]any{rpc.MModSecGet: rpc.ModSec{Available: true, State: st, Files: map[string][]string{modsec.CRS: {"rules/A.conf"}}}, rpc.MMailUnhold: rpc.MailRestrictResult{Released: 3}}
	e.tenant("alice", "alice.e2e.test")
	whm := func(ok bool, fn string, kv ...string) map[string]any {
		t.Helper()
		m := compatAs(t, e, "root", "whm", "", fn, kv...)
		if (dig(m, "metadata", "result") == 1.0) != ok {
			t.Fatalf("%s: %v", fn, m)
		}
		return m
	}
	m := whm(true, "modsec_get_vendors")
	if dig(m, "data", "vendors", 0, "vendor_id") != "OWASP3" || dig(m, "data", "vendors", 0, "enabled") != 1.0 {
		t.Errorf("%v", m)
	}
	whm(true, "modsec_enable_vendor", "vendor_id", "OWASP3") // is on: nothing to do
	whm(false, "modsec_enable_vendor", "vendor_id", "nobody")
	whm(false, "modsec_disable_vendor")
	whm(false, "modsec_remove_vendor", "vendor_id", "OWASP3")

	whm(true, "create_cphulk_record", "list_name", "black", "ip", "198.51.100.7", "comment", "guard")
	if m := whm(true, "read_cphulk_records", "list_name", "black"); dig(m, "data", "ips_in_list", "198.51.100.7") != "guard" {
		t.Errorf("%v", m)
	}
	whm(false, "create_cphulk_record", "list_name", "black", "ip", "no address")
	whm(false, "create_cphulk_record", "list_name", "grey", "ip", "198.51.100.7")
	whm(true, "delete_cphulk_record", "list_name", "black", "ip", "198.51.100.7")
	if m := whm(true, "read_cphulk_records", "list_name", "black"); dig(m, "data", "ips_in_list", "198.51.100.7") != nil {
		t.Errorf("not removed: %v", m)
	}
	whm(true, "flush_cphulk_login_history_for_ips", "ip", "198.51.100.7")

	mode := func(want string) {
		t.Helper()
		u, err := e.srv.userByName(t.Context(), "alice")
		if err != nil || u.MailOut != want {
			t.Fatalf("mode %q, want %q (%v)", u.MailOut, want, err)
		}
	}
	mode("allow")
	whm(true, "hold_outgoing_email", "user", "alice")
	mode("hold")
	c, err := e.srv.buildMailConf(t.Context())
	if err != nil || len(c.OutHold) != 1 || c.OutHold[0].User != "alice" || !slices.Contains(c.OutHold[0].Domains, "alice.e2e.test") {
		t.Errorf("%+v %v", c.OutHold, err)
	}
	whm(true, "unsuspend_outgoing_email", "user", "alice") // not suspended: the hold stays
	mode("hold")
	whm(true, "release_outgoing_email", "user", "alice")
	mode("allow")
	if len(e.ag.find(rpc.MMailUnhold)) != 1 {
		t.Error("the waiting mail was not released")
	}
	whm(true, "suspend_outgoing_email", "user", "alice")
	mode("suspend")
	whm(false, "suspend_outgoing_email", "user", "nobody")
}
