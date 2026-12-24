// SPDX-License-Identifier: Apache-2.0

package webx

import (
	"strings"
	"testing"
)

func TestParseBlock(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.7":               "192.0.2.7 192.0.2.7 192.0.2.7",
		"192.0.2.1-192.0.2.6":     "192.0.2.1 192.0.2.6 192.0.2.1,192.0.2.2/31,192.0.2.4/31,192.0.2.6",
		"192.0.2.0-127":           "192.0.2.0 192.0.2.127 192.0.2.0/25",
		"192.0.2.9/24":            "192.0.2.0 192.0.2.255 192.0.2.0/24",
		"192.":                    "192.0.0.0 192.255.255.255 192.0.0.0/8",
		"192.0.*.*":               "192.0.0.0 192.0.255.255 192.0.0.0/16",
		"192.0.2.*":               "192.0.2.0 192.0.2.255 192.0.2.0/24",
		"2001:db8::/32":           "2001:db8:: 2001:db8:ffff:ffff:ffff:ffff:ffff:ffff 2001:db8::/32",
		"255.255.255.254-255":     "255.255.255.254 255.255.255.255 255.255.255.254/31",
		"2001:db8::1-2001:db8::2": "2001:db8::1 2001:db8::2 2001:db8::1,2001:db8::2",
	} {
		b, host, err := ParseBlock(in)
		if got := b.First + " " + b.Last + " " + strings.Join(b.Nets, ","); err != nil || host || got != want {
			t.Errorf("%s: %q %v %v", in, got, host, err)
		}
		for _, n := range b.Nets {
			if v, err := ParseDeny(n); err != nil || v != n {
				t.Errorf("%s: %s is not canonical: %s %v", in, n, v, err)
			}
		}
	}
	if _, host, err := ParseBlock("bad.e2e.test"); err != nil || !host {
		t.Error("host name", host, err)
	}
	for _, in := range []string{"", "0.0.0.0/0", "0.0.0.0-255.255.255.255", "::/0", "1.2.3", "300.1.1.1", "300.", "1.2.3.4-1.2.3.1", "1.2.3.4-2001:db8::1", "1.2.3.4; allow all", "a b", "fe80::1%eth0", "1.2.3.4-999"} {
		if b, host, err := ParseBlock(in); err == nil {
			t.Errorf("%q accepted: %+v %v", in, b, host)
		}
	}
}
