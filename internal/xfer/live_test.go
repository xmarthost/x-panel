// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"os/exec"
	"strings"
	"testing"
)

func TestLiveCommand(t *testing.T) {
	ok := Live{User: "dave", Domain: "dave.test", From: "192.0.2.1", To: "192.0.2.2", NS: []string{"ns1.e2e.test", "ns2.e2e.test"}, DNS: true}
	c, err := LiveCommand(ok)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"/scripts/xferpoint $u -1 $to dave.test ns1.e2e.test ns2.e2e.test", "--swapip $u", "--changenameservers $u ns1.e2e.test", "--setupmaildest $u secondary", "general=$to", "--disallowlogins $u"} {
		if !strings.Contains(c, w) {
			t.Errorf("no %q", w)
		}
	}
	nodns := ok
	nodns.DNS, nodns.Suspended = false, true
	d, _ := LiveCommand(nodns)
	if strings.Contains(d, "swapip") || strings.Contains(d, "disallowlogins") {
		t.Error("more than was asked")
	}
	mail, _ := PackCommand("dave", PackOptions{MailSince: 1700000000})
	if sh, err := exec.LookPath("sh"); err == nil {
		for _, x := range []string{c, d, mail} {
			if out, err := exec.Command(sh, "-n", "-c", x).CombinedOutput(); err != nil {
				t.Errorf("%v %s\n%s", err, out, x)
			}
		}
	}
	for _, f := range []func(*Live){func(l *Live) { l.User = "a;b" }, func(l *Live) { l.Domain = "$(id)" }, func(l *Live) { l.To = "::1" }, func(l *Live) { l.From = "x" }, func(l *Live) { l.NS = []string{"a b"} }} {
		l := ok
		f(&l)
		if _, err := LiveCommand(l); err == nil {
			t.Errorf("accepted %+v", l)
		}
	}
	if n, good, is := LiveStep("XPSTEP dns 1"); n != "dns" || good || !is {
		t.Error("step")
	}
}
