// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/miekg/dns"
)

// A name that /etc/hosts maps to loopback ("localhost" always does) must still
// be answered with its address in the DNS.
func TestDNSAddrsIgnoresHostsFile(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(q)
		if q.Question[0].Qtype == dns.TypeA {
			rr, _ := dns.NewRR(q.Question[0].Name + " 60 IN A 192.0.2.10")
			m.Answer = append(m.Answer, rr)
		}
		_ = w.WriteMsg(m)
	})}
	go srv.ActivateAndServe()
	defer srv.Shutdown()

	_, port, _ := net.SplitHostPort(pc.LocalAddr().String())
	old, oldPort := resolverFiles, dnsPort
	defer func() { resolverFiles, dnsPort = old, oldPort }()
	f := filepath.Join(t.TempDir(), "resolv.conf")
	if err := os.WriteFile(f, []byte("nameserver 127.0.0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolverFiles, dnsPort = []string{filepath.Join(t.TempDir(), "missing"), f}, port

	if got := dnsAddrs(context.Background(), "localhost"); !slices.Equal(got, []string{"192.0.2.10"}) {
		t.Fatalf("dnsAddrs = %v", got)
	}
	if got := hostAddrs(context.Background(), "localhost"); !slices.Contains(got, "192.0.2.10") || !slices.Contains(got, "127.0.0.1") {
		t.Fatalf("hostAddrs = %v", got)
	}
}

// Every stage has a readable name in every language.
func TestStageLabels(t *testing.T) {
	for _, lang := range []string{"en", "tr"} {
		for _, s := range (&Installer{}).stages() {
			if k := "stage." + s.name; T(lang, k) == k {
				t.Errorf("%s: no text for %s", lang, k)
			}
		}
	}
}
