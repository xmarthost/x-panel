// SPDX-License-Identifier: Apache-2.0

package netsec

import (
	"net/netip"
	"strings"
	"testing"
)

func TestHostRules(t *testing.T) {
	rules := []HostRule{{22, "192.0.2.0/24", "tcp", "accept"}, {22, "2001:db8::5", "tcp", "accept"}, {22, "ALL", "tcp", "reject"}, {53, "ALL", "udp", "drop"}}
	for ip, want := range map[string]bool{"192.0.2.9": true, "::ffff:192.0.2.9": true, "2001:db8::5": true, "198.51.100.1": false} {
		if got := HostAllows(rules, netip.MustParseAddr(ip), 22); got != want {
			t.Errorf("%s: %v", ip, got)
		}
	}
	if !HostAllows(rules, netip.MustParseAddr("198.51.100.1"), 2087) {
		t.Error("a port without rules is open")
	}
	out, err := RenderHost(rules)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"ip saddr 192.0.2.0/24 tcp dport 22 accept", "ip6 saddr 2001:db8::5 tcp dport 22 accept", "\t\ttcp dport 22 reject with tcp reset", "udp dport 53 drop"} {
		if !strings.Contains(out, l) {
			t.Errorf("missing %q in\n%s", l, out)
		}
	}
	for _, r := range []HostRule{{0, "ALL", "tcp", "accept"}, {22, "1.2.3.4; drop", "tcp", "accept"}, {22, "ALL", "icmp", "accept"}, {22, "ALL", "tcp", "jump x"}} {
		if _, err := RenderHost([]HostRule{r}); err == nil {
			t.Errorf("%+v accepted", r)
		}
	}
}
