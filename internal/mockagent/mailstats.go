//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"fmt"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailstat"
)

// mockMailStats reads an invented log with the real parser.
func mockMailStats(params any) mailstat.Report {
	p := params.(rpc.MailStatsReq)
	now := time.Now()
	ps := mailstat.New(time.Unix(p.From, 0), time.Unix(p.To, 0), now)
	var b strings.Builder
	for i := range 60 {
		at := now.Add(time.Duration(i-60) * 24 * time.Minute)
		l := func(prog, f string, a ...any) {
			fmt.Fprintf(&b, "%s server postfix/%s[1]: %s\n", at.Format(time.RFC3339), prog, fmt.Sprintf(f, a...))
		}
		id := fmt.Sprintf("A%05d", i)
		if i%3 == 0 {
			l("smtpd", "%s: client=mail.example.org[198.51.100.%d]", id, i%5+1)
			l("qmgr", "%s: from=<news@example.org>, size=%d, nrcpt=1 (queue active)", id, 3000+i*90)
			l("lmtp", "%s: to=<info@ornek.com.tr>, relay=server[private/dovecot-lmtp], delay=0.4, dsn=2.0.0, status=sent (250 2.0.0 saved)", id)
		} else {
			l("smtpd", "%s: client=localhost[127.0.0.1], sasl_method=PLAIN, sasl_username=info@%s", id, []string{"ornek.com.tr", "anadolukahve.com"}[i%2])
			l("qmgr", "%s: from=<info@%s>, size=%d, nrcpt=1 (queue active)", id, []string{"ornek.com.tr", "anadolukahve.com"}[i%2], 2000+i*150)
			st := "sent (250 2.0.0 OK)"
			if i%7 == 0 {
				st = "bounced (host mx.example.net[203.0.113.9] said: 550 5.1.1 no such user)"
			} else if i%5 == 0 {
				st = "deferred (connect to mx.example.net[203.0.113.9]:25: Connection timed out)"
			}
			l("smtp", "%s: to=<customer%d@example.net>, relay=mx.example.net[203.0.113.9]:25, delay=%d, dsn=2.0.0, status=%s", id, i%9, i*i, st)
		}
		l("qmgr", "%s: removed", id)
		if i%6 == 0 {
			l("smtpd", "NOQUEUE: reject: RCPT from unknown[203.0.113.%d]: 554 5.7.1 <x@example.net>: Relay access denied; from=<a@b.test> to=<x@example.net> proto=ESMTP helo=<x>", i%4+20)
		}
	}
	ps.Read(strings.NewReader(b.String()), 1<<20)
	return ps.Report()
}
