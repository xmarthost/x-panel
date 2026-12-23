// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"context"
	"net"
	"os"
	"time"

	"github.com/miekg/dns"
)

// resolverFiles: systemd-resolved keeps its upstream servers in the first one
// (its stub answers from /etc/hosts too, which must be avoided here).
var resolverFiles = []string{"/run/systemd/resolve/resolv.conf", "/etc/resolv.conf"}

var dnsPort = "53" // changed by tests

// dnsAddrs asks the configured name servers for the addresses of host and does
// not look into /etc/hosts: hosting providers often map the server's own name
// to 127.0.0.1 there, while the public DNS is right.
func dnsAddrs(ctx context.Context, host string) []string {
	var out []string
	for _, f := range resolverFiles {
		if _, err := os.Stat(f); err != nil {
			continue
		}
		cfg, err := dns.ClientConfigFromFile(f)
		if err != nil {
			continue
		}
		for _, s := range cfg.Servers {
			for _, t := range []uint16{dns.TypeA, dns.TypeAAAA} {
				m := new(dns.Msg)
				m.SetQuestion(dns.Fqdn(host), t)
				c := &dns.Client{Timeout: 4 * time.Second}
				r, _, err := c.ExchangeContext(ctx, m, net.JoinHostPort(s, dnsPort))
				if err != nil || r == nil {
					continue
				}
				for _, rr := range r.Answer {
					switch v := rr.(type) {
					case *dns.A:
						out = append(out, v.A.String())
					case *dns.AAAA:
						out = append(out, v.AAAA.String())
					}
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return out
}

// hostAddrs is what the name resolves to for the outside world (DNS) and for
// this server (hosts file included).
func hostAddrs(ctx context.Context, host string) []string {
	out := dnsAddrs(ctx, host)
	if l, err := net.DefaultResolver.LookupHost(ctx, host); err == nil {
		out = append(out, l...)
	}
	return out
}
