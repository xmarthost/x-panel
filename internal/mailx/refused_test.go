// SPDX-License-Identifier: Apache-2.0

package mailx

import "testing"

func TestParseRefused(t *testing.T) {
	x, ok := ParseRefused("Dec 24 10:00:01 server postfix/cleanup[123]: 4ABCDEF0: milter-reject: END-OF-MESSAGE from mail.example.net[192.0.2.44]: 4.7.1 Try again later; from=<a@example.net> to=<b@e2e.test> proto=ESMTP helo=<mail.example.net>")
	if !ok || !x.Delayed || x.IP != "192.0.2.44" || x.From != "a@example.net" || x.To != "b@e2e.test" || x.Reason != "4.7.1 Try again later" {
		t.Fatalf("%v %+v", ok, x)
	}
	x, ok = ParseRefused("2026-12-24T10:00:01.123+00:00 server postfix/smtpd[9]: NOQUEUE: reject: RCPT from unknown[192.0.2.45]: 554 5.7.1 <x@bad.test>: Sender address rejected: Mail from this domain is not accepted; from=<x@bad.test> to=<b@e2e.test> proto=ESMTP helo=<h>")
	if !ok || x.Delayed || x.Host != "unknown" || x.To != "b@e2e.test" {
		t.Fatalf("%v %+v", ok, x)
	}
	if _, ok := ParseRefused("Dec 24 10:00:01 server postfix/qmgr[1]: 4ABC: removed"); ok {
		t.Fatal("not a refusal")
	}
}
