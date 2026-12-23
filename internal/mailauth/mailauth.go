// SPDX-License-Identifier: Apache-2.0

// Package mailauth checks what the public DNS says about a mail domain: DKIM,
// SPF, DMARC and the reverse name of the sending address (RFC 6376, 7208, 7489).
package mailauth

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
)

// Resolver is the part of net.Resolver used here.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupHost(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupNS(ctx context.Context, name string) ([]*net.NS, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// States of one check.
const (
	Valid    = "valid"
	Missing  = "missing"
	Mismatch = "mismatch" // a record exists, but not one that fits this server
	Multiple = "multiple" // more than one record: receivers treat it as an error
	Failed   = "lookup_failed"
)

// Check is the state of one record and what it should be.
type Check struct {
	State   string   `json:"state"`
	Name    string   `json:"name"`
	Current []string `json:"current"`
	Value   string   `json:"value"`
}

// Report is everything known about one domain.
type Report struct {
	Domain      string   `json:"domain"`
	Helo        string   `json:"helo"`
	IP          string   `json:"ip"`
	Nameservers []string `json:"nameservers"`
	Local       bool     `json:"local"` // the public name servers are this server's
	DKIM        Check    `json:"dkim"`
	SPF         Check    `json:"spf"`
	DMARC       Check    `json:"dmarc"`
	PTR         Check    `json:"ptr"`
}

// Input describes the domain and the server that sends its mail.
type Input struct {
	Domain, Helo, IP     string
	Selector, DKIMRecord string   // DKIMRecord "": this server has no key for the domain
	OwnNS                []string // name servers of this server
}

const DefaultDMARC = "v=DMARC1; p=none;"

func notFound(err error) bool {
	var d *net.DNSError
	return errors.As(err, &d) && d.IsNotFound
}

func host(s string) string { return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), ".")) }

// Run asks the public DNS. It never fails: a lookup that did is a state.
func Run(ctx context.Context, res Resolver, in Input) Report {
	out := Report{Domain: in.Domain, Helo: in.Helo, IP: in.IP, Nameservers: []string{}}
	if ns, err := res.LookupNS(ctx, in.Domain); err == nil {
		for _, n := range ns {
			h := host(n.Host)
			out.Nameservers = append(out.Nameservers, h)
			out.Local = out.Local || out.isOwn(ctx, res, h, in)
		}
	}
	out.DKIM = dkim(ctx, res, in)
	out.SPF = spf(ctx, res, in)
	out.DMARC = dmarc(ctx, res, in)
	out.PTR = ptr(ctx, res, in)
	return out
}

func (Report) isOwn(ctx context.Context, res Resolver, h string, in Input) bool {
	for _, o := range in.OwnNS {
		if host(o) == h {
			return true
		}
	}
	addrs, _ := res.LookupHost(ctx, h)
	for _, a := range addrs {
		if a == in.IP {
			return true
		}
	}
	return false
}

// pick returns the TXT records of name that start with prefix.
func pick(ctx context.Context, res Resolver, name, prefix string) ([]string, string) {
	all, err := res.LookupTXT(ctx, name)
	if err != nil && !notFound(err) {
		return []string{}, Failed
	}
	out := []string{}
	for _, t := range all {
		l := strings.ToLower(strings.TrimSpace(t))
		if l == prefix || strings.HasPrefix(l, prefix) && (strings.HasSuffix(prefix, "=") || strings.ContainsAny(l[len(prefix):len(prefix)+1], " ;\t")) {
			out = append(out, t)
		}
	}
	switch len(out) {
	case 0:
		return out, Missing
	case 1:
		return out, ""
	}
	return out, Multiple
}

func tag(rec, name string) string {
	for _, p := range strings.Split(rec, ";") {
		k, v, ok := strings.Cut(p, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.Join(strings.Fields(v), "")
		}
	}
	return ""
}

func dkim(ctx context.Context, res Resolver, in Input) Check {
	c := Check{Name: in.Selector + "._domainkey." + in.Domain, Value: in.DKIMRecord, Current: []string{}}
	all, err := res.LookupTXT(ctx, c.Name)
	switch {
	case err != nil && !notFound(err):
		c.State = Failed
	case len(all) == 0:
		c.State = Missing
	case len(all) > 1:
		c.State, c.Current = Multiple, all
	default:
		c.State, c.Current = Mismatch, all
		if p := tag(all[0], "p"); p != "" && p == tag(in.DKIMRecord, "p") {
			c.State = Valid
		}
	}
	return c
}

func dmarc(ctx context.Context, res Resolver, in Input) Check {
	c := Check{Name: "_dmarc." + in.Domain, Value: DefaultDMARC}
	c.Current, c.State = pick(ctx, res, c.Name, "v=dmarc1")
	if c.State == "" {
		switch strings.ToLower(tag(c.Current[0], "p")) {
		case "none", "quarantine", "reject":
			c.State, c.Value = Valid, c.Current[0]
		default:
			c.State = Mismatch
		}
	}
	return c
}

func ipTerm(ip string) string {
	if strings.Contains(ip, ":") {
		return "+ip6:" + ip
	}
	return "+ip4:" + ip
}

func spf(ctx context.Context, res Resolver, in Input) Check {
	c := Check{Name: in.Domain, Value: "v=spf1 +a +mx " + ipTerm(in.IP) + " ~all"}
	c.Current, c.State = pick(ctx, res, c.Name, "v=spf1")
	if c.State != "" {
		return c
	}
	ip, err := netip.ParseAddr(in.IP)
	if err != nil {
		c.State = Failed
		return c
	}
	budget := 10 // RFC 7208 4.6.4
	switch evalSPF(ctx, res, c.Current[0], in.Domain, ip.Unmap(), &budget) {
	case "pass":
		c.State, c.Value = Valid, c.Current[0]
	case "error":
		c.State = Failed
	default:
		// the domain's own record stays, this server is added in front
		c.State = Mismatch
		c.Value = "v=spf1 " + ipTerm(in.IP) + strings.TrimRight(" "+strings.Join(strings.Fields(c.Current[0])[1:], " "), " ")
	}
	return c
}

// evalSPF returns pass, fail, none or error for one sending address.
func evalSPF(ctx context.Context, res Resolver, rec, domain string, ip netip.Addr, budget *int) string {
	redirect := ""
	for _, term := range strings.Fields(rec)[1:] {
		l := strings.ToLower(term)
		if v, ok := strings.CutPrefix(l, "redirect="); ok {
			redirect = v
			continue
		}
		if strings.Contains(l, "=") && !strings.ContainsAny(l[:strings.Index(l, "=")], ":/") {
			continue // another modifier
		}
		q := byte('+')
		if strings.ContainsRune("+-~?", rune(l[0])) {
			q, l = l[0], l[1:]
		}
		name, arg, _ := strings.Cut(l, ":")
		cidr := ""
		if name != "ip4" && name != "ip6" {
			if arg != "" {
				arg, cidr, _ = strings.Cut(arg, "/")
			} else {
				name, cidr, _ = strings.Cut(name, "/")
			}
		}
		target := arg
		if target == "" {
			target = domain
		}
		hit := false
		switch name {
		case "all":
			hit = true
		case "ip4", "ip6":
			if p, err := netip.ParsePrefix(arg); err == nil {
				hit = p.Contains(ip)
			} else if a, err := netip.ParseAddr(arg); err == nil {
				hit = a.Unmap() == ip
			}
		case "a", "mx", "include", "exists", "ptr":
			if *budget--; *budget < 0 {
				return "error"
			}
			if strings.Contains(target, "%") {
				continue // macros depend on the message
			}
			switch name {
			case "a":
				hit = hostHas(ctx, res, target, ip, cidr)
			case "mx":
				mx, _ := res.LookupMX(ctx, target)
				for _, m := range mx {
					hit = hit || hostHas(ctx, res, host(m.Host), ip, cidr)
				}
			case "include":
				recs, state := pick(ctx, res, target, "v=spf1")
				if state != "" {
					if state == Failed {
						return "error"
					}
					continue
				}
				r := evalSPF(ctx, res, recs[0], target, ip, budget)
				if r == "error" {
					return r
				}
				hit = r == "pass"
			}
		}
		if hit {
			if q == '+' {
				return "pass"
			}
			return "fail"
		}
	}
	if redirect != "" {
		if *budget--; *budget < 0 {
			return "error"
		}
		if recs, state := pick(ctx, res, redirect, "v=spf1"); state == "" {
			return evalSPF(ctx, res, recs[0], redirect, ip, budget)
		}
	}
	return "none"
}

func hostHas(ctx context.Context, res Resolver, name string, ip netip.Addr, cidr string) bool {
	addrs, _ := res.LookupHost(ctx, name)
	four, six, _ := strings.Cut(cidr, "//")
	bits := four
	if ip.Is6() {
		bits = six
	}
	for _, a := range addrs {
		x, err := netip.ParseAddr(a)
		if err != nil {
			continue
		}
		if x = x.Unmap(); x == ip {
			return true
		}
		if bits != "" {
			if p, err := netip.ParsePrefix(x.String() + "/" + bits); err == nil && p.Contains(ip) {
				return true
			}
		}
	}
	return false
}

// ReverseName is the name of the PTR record of an address.
func ReverseName(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	a = a.Unmap()
	b, sb := a.AsSlice(), strings.Builder{}
	const hex = "0123456789abcdef"
	for i := len(b) - 1; i >= 0; i-- {
		if a.Is4() {
			sb.WriteString(netip.AddrFrom4([4]byte{0, 0, 0, b[i]}).String()[6:] + ".")
		} else {
			sb.WriteString(string(hex[b[i]&15]) + "." + string(hex[b[i]>>4]) + ".")
		}
	}
	if a.Is4() {
		return sb.String() + "in-addr.arpa"
	}
	return sb.String() + "ip6.arpa"
}

func ptr(ctx context.Context, res Resolver, in Input) Check {
	c := Check{Name: ReverseName(in.IP), Value: in.Helo, Current: []string{}}
	names, err := res.LookupAddr(ctx, in.IP)
	if err != nil && !notFound(err) {
		c.State = Failed
		return c
	}
	c.State = Missing
	for _, n := range names {
		n = host(n)
		c.Current = append(c.Current, n)
		c.State = Mismatch
	}
	for _, n := range c.Current {
		addrs, _ := res.LookupHost(ctx, n)
		for _, a := range addrs {
			if a == in.IP && n == host(in.Helo) {
				c.State = Valid
			}
		}
	}
	return c
}

// ValidSPF accepts one SPF record a user typed.
func ValidSPF(rec string) bool {
	f := strings.Fields(rec)
	if len(f) < 2 || strings.ToLower(f[0]) != "v=spf1" || len(rec) > 450 {
		return false
	}
	for _, t := range f[1:] {
		for _, r := range t {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+-~?:=/._%{}", r)) {
				return false
			}
		}
		l := strings.ToLower(strings.TrimLeft(t, "+-~?"))
		if v, ok := strings.CutPrefix(l, "ip4:"); ok {
			if !isNet(v, false) {
				return false
			}
			continue
		}
		if v, ok := strings.CutPrefix(l, "ip6:"); ok {
			if !isNet(v, true) {
				return false
			}
			continue
		}
		n := l[:len(l)-len(strings.TrimLeft(l, "abcdefghijklmnopqrstuvwxyz"))]
		switch n {
		case "all", "a", "mx", "include", "exists", "ptr", "redirect", "exp":
		default:
			return false
		}
	}
	return true
}

func isNet(v string, six bool) bool {
	if p, err := netip.ParsePrefix(v); err == nil {
		return p.Addr().Is6() == six
	}
	a, err := netip.ParseAddr(v)
	return err == nil && a.Is6() == six
}
