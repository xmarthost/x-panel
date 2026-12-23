// SPDX-License-Identifier: Apache-2.0

package mailauth

import (
	"context"
	"net"
	"testing"
)

type fake struct {
	txt, host, mx, ns, ptr map[string][]string
	down                   map[string]bool
}

func (f fake) get(m map[string][]string, n string) ([]string, error) {
	if f.down[n] {
		return nil, &net.DNSError{Err: "server misbehaving", Name: n, IsTemporary: true}
	}
	if v, ok := m[n]; ok {
		return v, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: n, IsNotFound: true}
}
func (f fake) LookupTXT(_ context.Context, n string) ([]string, error)  { return f.get(f.txt, n) }
func (f fake) LookupHost(_ context.Context, n string) ([]string, error) { return f.get(f.host, n) }
func (f fake) LookupAddr(_ context.Context, n string) ([]string, error) { return f.get(f.ptr, n) }
func (f fake) LookupMX(_ context.Context, n string) (out []*net.MX, err error) {
	v, err := f.get(f.mx, n)
	for _, h := range v {
		out = append(out, &net.MX{Host: h})
	}
	return out, err
}
func (f fake) LookupNS(_ context.Context, n string) (out []*net.NS, err error) {
	v, err := f.get(f.ns, n)
	for _, h := range v {
		out = append(out, &net.NS{Host: h})
	}
	return out, err
}

func input() Input {
	return Input{Domain: "a.test", Helo: "srv.host.test", IP: "192.0.2.10", Selector: "xpanel", DKIMRecord: "v=DKIM1; k=rsa; p=AAAA", OwnNS: []string{"ns1.host.test"}}
}

func TestRun(t *testing.T) {
	good := fake{
		txt:  map[string][]string{"a.test": {"v=spf1 include:_spf.other.test +mx ~all", "other"}, "_spf.other.test": {"v=spf1 ip4:198.51.100.0/24 -all"}, "_dmarc.a.test": {"v=DMARC1; p=reject"}, "xpanel._domainkey.a.test": {"v=DKIM1;k=rsa; p=AA AA"}},
		host: map[string][]string{"mail.a.test": {"192.0.2.10"}, "srv.host.test": {"192.0.2.10"}},
		mx:   map[string][]string{"a.test": {"mail.a.test."}}, ns: map[string][]string{"a.test": {"NS1.host.test."}}, ptr: map[string][]string{"192.0.2.10": {"srv.host.test."}},
	}
	r := Run(context.Background(), good, input())
	if !r.Local || r.DKIM.State != Valid || r.SPF.State != Valid || r.DMARC.State != Valid || r.PTR.State != Valid {
		t.Fatalf("%+v", r)
	}
	r = Run(context.Background(), fake{}, input())
	if r.Local || r.DKIM.State != Missing || r.SPF.State != Missing || r.DMARC.State != Missing || r.PTR.State != Missing {
		t.Fatalf("%+v", r)
	}
	if r.SPF.Value != "v=spf1 +a +mx +ip4:192.0.2.10 ~all" || r.PTR.Name != "10.2.0.192.in-addr.arpa" {
		t.Fatalf("%+v", r)
	}
	bad := fake{txt: map[string][]string{"a.test": {"v=spf1 include:_spf.other.test -all"}, "_spf.other.test": {"v=spf1 ip4:198.51.100.0/24 -all"}, "_dmarc.a.test": {"v=DMARC1; p=none", "v=DMARC1; p=reject"}, "xpanel._domainkey.a.test": {"v=DKIM1; p=BBBB"}}, ptr: map[string][]string{"192.0.2.10": {"x.test."}}}
	r = Run(context.Background(), bad, input())
	if r.DKIM.State != Mismatch || r.SPF.State != Mismatch || r.DMARC.State != Multiple || r.PTR.State != Mismatch || r.SPF.Value != "v=spf1 +ip4:192.0.2.10 include:_spf.other.test -all" {
		t.Fatalf("%+v", r)
	}
	if r = Run(context.Background(), fake{down: map[string]bool{"a.test": true}}, input()); r.SPF.State != Failed {
		t.Fatalf("%+v", r.SPF)
	}
}

func TestSPFLoopAndPrefix(t *testing.T) {
	loop := fake{txt: map[string][]string{"a.test": {"v=spf1 include:a.test -all"}}}
	if r := Run(context.Background(), loop, input()); r.SPF.State != Failed {
		t.Fatalf("loop: %+v", r.SPF)
	}
	for rec, want := range map[string]string{"v=spf1 a/24 -all": Valid, "v=spf1 -ip4:192.0.2.0/24 +all": Mismatch, "v=spf1 redirect=b.test": Valid, "v=spf1": Mismatch} {
		f := fake{txt: map[string][]string{"a.test": {rec}, "b.test": {"v=spf1 ip4:192.0.2.10 -all"}}, host: map[string][]string{"a.test": {"192.0.2.99"}}}
		if r := Run(context.Background(), f, input()); r.SPF.State != want {
			t.Errorf("%s: %s, want %s", rec, r.SPF.State, want)
		}
	}
}

func TestValidSPF(t *testing.T) {
	for rec, want := range map[string]bool{"v=spf1 +a +mx ip4:192.0.2.0/24 include:_spf.x.test ~all": true, "v=spf1 ip6:2001:db8::/32 -all": true, "v=spf1": false, "spf1 -all": false,
		"v=spf1 ip4:300.1.1.1 -all": false, "v=spf1 bogus -all": false, "v=spf1 a\" -all": false, "v=spf1 a/24 redirect=x.test": true} {
		if ValidSPF(rec) != want {
			t.Errorf("%q: want %v", rec, want)
		}
	}
	if n := ReverseName("2001:db8::1"); n != "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa" {
		t.Error(n)
	}
}

// Records are written by strangers: nothing in them may cause a panic.
func FuzzRun(f *testing.F) {
	for _, s := range []string{"v=spf1", "v=spf1 + - a: a/ mx// ip4: include: redirect= exists:%{i}", "v=DMARC1", "v=DMARC1;p", "", "=;=", "v=spf1 ip6:::/0 a//64"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r := fake{txt: map[string][]string{"a.test": {s}, "_dmarc.a.test": {s}, "xpanel._domainkey.a.test": {s}}, host: map[string][]string{"a.test": {"192.0.2.10", "2001:db8::1", "x"}}}
		Run(context.Background(), r, input())
		ValidSPF(s)
	})
}
