// SPDX-License-Identifier: Apache-2.0

package svcconf

import (
	"strings"
	"testing"
)

func TestBrute(t *testing.T) {
	b := DefaultBrute()
	if err := b.Check(); err != nil {
		t.Fatal(err)
	}
	j := b.Jails([]string{"22", "2222"}, true, true, []string{"203.0.113.0/24"})
	for _, want := range []string{"ignoreip = 127.0.0.1/8 ::1 203.0.113.0/24\n", "[sshd]\nenabled = true\nbackend = systemd\nport = 22,2222\n", "[xpanel-day]", "bantime = 1d", "[pure-ftpd]", "maxretry = 10\n"} {
		if !strings.Contains(j, want) {
			t.Errorf("missing %q in\n%s", want, j)
		}
	}
	b.On = false
	if strings.Contains(b.Jails([]string{"22"}, true, true, nil), "enabled = true") {
		t.Error("switched off, but a jail is on")
	}
	b.IPMax = 0
	if b.Check() == nil {
		t.Error("0 failures accepted")
	}
	r := func(v string) []Range { x, _ := ToRange(v); return []Range{x} }
	g := Guard([]string{"22"}, r("192.0.2.4"), r("198.51.100.0/24"), nil, r("2001:db8::/32"))
	for _, want := range []string{"192.0.2.4,", "198.51.100.0-198.51.100.255,", "2001:db8::-2001:db8:ffff:ffff:ffff:ffff:ffff:ffff,", "ip saddr @allow4 return\n        ip saddr @deny4 drop\n        ip6 saddr @cdeny6 drop"} {
		if !strings.Contains(g, want) {
			t.Errorf("missing %q in\n%s", want, g)
		}
	}
	if strings.Contains(Guard([]string{"22"}, r("192.0.2.4"), nil, nil, nil), "chain") {
		t.Error("nobody is refused: no table needed")
	}
}
