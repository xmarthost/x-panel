// SPDX-License-Identifier: Apache-2.0

package mailstat

import (
	"strings"
	"testing"
	"time"
)

const sample = `2026-12-24T07:00:00+0000 h.test postfix/smtpd[1]: AAAAA1: client=pc.a.test[192.0.2.9], sasl_method=PLAIN, sasl_username=info@a.test
2026-12-24T07:00:00+0000 h.test postfix/cleanup[2]: AAAAA1: message-id=<1@a.test>
2026-12-24T07:00:01+0000 h.test postfix/qmgr[3]: AAAAA1: from=<info@a.test>, size=1000, nrcpt=2 (queue active)
2026-12-24T07:00:02+0000 h.test postfix/smtp[4]: AAAAA1: to=<x@far.test>, relay=mx.far.test[198.51.100.7]:25, delay=2, delays=0/0/1/1, dsn=2.0.0, status=sent (250 ok)
2026-12-24T07:00:02+0000 h.test postfix/smtp[4]: AAAAA1: to=<y@slow.test>, relay=none, delay=2, dsn=4.4.1, status=deferred (connect to mx.slow.test[198.51.100.8]:25: timed out)
2026-12-24T08:10:02+0000 h.test postfix/qmgr[3]: AAAAA1: from=<info@a.test>, size=1000, nrcpt=2 (queue active)
2026-12-24T08:10:02+0000 h.test postfix/smtp[4]: AAAAA1: to=<y@slow.test>, relay=mx.slow.test[198.51.100.8]:25, delay=4202, dsn=5.1.1, status=bounced (host mx.slow.test said: 550 no such user)
2026-12-24T08:10:03+0000 h.test postfix/qmgr[3]: AAAAA1: removed
2026-12-24T08:11:00+0000 h.test postfix/smtpd[1]: BBBBB1: client=mail.out.test[203.0.113.5]
2026-12-24T08:11:00+0000 h.test postfix/qmgr[3]: BBBBB1: from=<z@out.test>, size=500, nrcpt=1 (queue active)
2026-12-24T08:11:01+0000 h.test postfix/lmtp[5]: BBBBB1: to=<info@a.test>, relay=h.test[private/dovecot-lmtp], delay=0.5, dsn=2.0.0, status=sent (250 2.0.0 saved)
2026-12-24T08:11:01+0000 h.test postfix/smtp[4]: BBBBB1: to=<fwd@far.test>, orig_to=<fwd@a.test>, relay=mx.far.test[198.51.100.7]:25, delay=1, dsn=2.0.0, status=sent (250 ok)
2026-12-24T08:11:02+0000 h.test postfix/qmgr[3]: BBBBB1: removed
2026-12-24T08:12:00+0000 h.test postfix/pickup[6]: CCCCC1: uid=1001 from=<bob>
2026-12-24T08:12:00+0000 h.test postfix/qmgr[3]: CCCCC1: from=<bob@h.test>, size=200, nrcpt=1 (queue active)
2026-12-24T08:12:01+0000 h.test postfix/smtp[4]: CCCCC1: to=<x@far.test>, relay=mx.far.test[198.51.100.7]:25, delay=1, dsn=2.0.0, status=sent (250 ok)
2026-12-24T08:13:00+0000 h.test postfix/smtpd[1]: NOQUEUE: reject: RCPT from unknown[203.0.113.66]: 554 5.7.1 <k@far.test>: Relay access denied; from=<a@b.test> to=<k@far.test> proto=ESMTP helo=<x>
2026-12-24T08:13:01+0000 h.test postfix/smtpd[1]: NOQUEUE: reject: RCPT from unknown[203.0.113.66]: 554 5.7.1 <l@far.test>: Relay access denied; from=<a@b.test> to=<l@far.test> proto=ESMTP helo=<x>
2026-12-24T23:00:00+0000 h.test postfix/smtpd[1]: DDDDD1: client=late.test[203.0.113.5]
`

func TestReport(t *testing.T) {
	at := func(s string) time.Time { x, _ := time.Parse(time.RFC3339, s); return x }
	p := New(at("2026-12-24T00:00:00Z"), at("2026-12-24T20:00:00Z"), at("2026-12-24T20:00:00Z"))
	if p.Read(strings.NewReader(sample), 1000) {
		t.Error("the line after the end did not stop it")
	}
	r := p.Report()
	if r.Received != (Total{Bytes: 1700, Messages: 3, Hosts: 2}) || r.Delivered != (Total{Bytes: 2200, Messages: 3, Addresses: 4, Hosts: 1}) || r.Rejected != (Total{Messages: 2, Hosts: 1}) {
		t.Errorf("%+v %+v %+v", r.Received, r.Delivered, r.Rejected)
	}
	if r.Delayed != 1 || r.Failed != 1 || r.HourIn[7] != 1 || r.HourIn[8] != 2 || r.HourOut[8] != 3 {
		t.Error(r.Delayed, r.Failed, r.HourIn, r.HourOut)
	}
	if len(r.Reasons) != 1 || r.Reasons[0].N != 2 || r.Reasons[0].Name != "554 5.7.1 <…>: Relay access denied" || r.RejectedIPs[0].Name != "203.0.113.66" {
		t.Errorf("%+v", r.Reasons)
	}
	if r.Queue[0] != 1 || r.Queue[5] != 1 || r.QueueRemote[5] != 1 {
		t.Error(r.Queue, r.QueueRemote)
	}
	if len(r.Relayed) != 1 || r.Relayed[0].To != "fwd@far.test" || len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Name, "550 no such user") {
		t.Errorf("%+v %+v", r.Relayed, r.Errors)
	}
	if r.OutHosts.ByCount[0] != (Count{"mx.far.test", 3, 1700}) || r.Local.ByCount[0].Name != "info@a.test" || r.Senders.ByBytes[0].Name != "info@a.test" {
		t.Errorf("%+v", r.OutHosts)
	}
	want := map[string]Sender{
		"info@a.test": {Login: "info@a.test", Domain: "a.test", OK: 1, Deferred: 1, Failed: 1, Messages: 1, Bytes: 1000, OutOK: 1, OutBytes: 1000},
		"1001":        {User: "1001", Domain: "h.test", OK: 1, Messages: 1, Bytes: 200, OutOK: 1, OutBytes: 200},
		"":            {Remote: true, OK: 2, Messages: 1, Bytes: 500, OutOK: 1, OutBytes: 500},
	}
	if len(r.Sent) != 3 {
		t.Fatalf("%+v", r.Sent)
	}
	for _, s := range r.Sent {
		if s != want[s.Login+s.User] {
			t.Errorf("%+v", s)
		}
	}
}

func TestSyslogTime(t *testing.T) {
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	p := New(now.AddDate(0, 0, -10), now, now)
	p.Line("Dec 30 10:00:00 h postfix/smtpd[1]: AAAAA1: client=x.test[192.0.2.1]")
	if p.r.First != time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC).Unix() {
		t.Fatal(p.r.First)
	}
}
