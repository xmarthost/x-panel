// SPDX-License-Identifier: Apache-2.0

package webx

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/validate"
)

// Block is one entry of the IP blocker: what was typed and what it means.
type Block struct {
	Setting string   `json:"setting"`
	First   string   `json:"first"`
	Last    string   `json:"last"`
	Nets    []string `json:"nets"`
}

var reStem = regexp.MustCompile(`^(\d{1,3}\.){1,3}$`)

// ParseBlock understands an address, a range (a-b), a short range
// (192.0.2.1-40), a network in CIDR form and the start of an IPv4 address
// (192.0. or 192.0.*). host is true when the text is a host name instead.
func ParseBlock(s string) (b Block, host bool, err error) {
	s = strings.TrimSpace(s)
	b.Setting = s
	refuse := bad("webx_invalid_ip", "invalid address or range")
	var first, last netip.Addr
	stem := s
	for strings.HasSuffix(stem, ".*") {
		stem = strings.TrimSuffix(stem, "*")
		if strings.HasSuffix(stem, ".*.") {
			stem = strings.TrimSuffix(stem, ".")
		}
	}
	switch from, to, isRange := strings.Cut(s, "-"); {
	case reStem.MatchString(stem):
		parts := strings.Split(strings.TrimSuffix(stem, "."), ".")
		lo, hi := append([]string{}, parts...), append([]string{}, parts...)
		for len(lo) < 4 {
			lo, hi = append(lo, "0"), append(hi, "255")
		}
		if first, err = netip.ParseAddr(strings.Join(lo, ".")); err != nil {
			return b, false, refuse
		}
		last, _ = netip.ParseAddr(strings.Join(hi, "."))
	case strings.Contains(s, "/"):
		p, perr := netip.ParsePrefix(s)
		if perr != nil {
			return b, false, refuse
		}
		first, last = p.Masked().Addr(), lastOf(p.Masked())
	case strings.Contains(s, ":") || reFour.MatchString(strings.TrimSpace(from)):
		if first, err = netip.ParseAddr(strings.TrimSpace(from)); err != nil {
			return b, false, refuse
		}
		last = first
		if isRange {
			to = strings.TrimSpace(to)
			if n, e := strconv.Atoi(to); e == nil && first.Is4() {
				if n > 255 || n < 0 {
					return b, false, refuse
				}
				v := first.As4()
				v[3] = byte(n)
				last = netip.AddrFrom4(v)
			} else if last, err = netip.ParseAddr(to); err != nil {
				return b, false, refuse
			}
		}
	case validate.Domain(strings.ToLower(s)) == nil && strings.ContainsAny(strings.ToLower(s[strings.LastIndex(s, ".")+1:]), "abcdefghijklmnopqrstuvwxyz"):
		return b, true, nil
	default:
		return b, false, refuse
	}
	return blockOf(b, first, last)
}

var reFour = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)

func blockOf(b Block, first, last netip.Addr) (Block, bool, error) {
	first, last = first.Unmap(), last.Unmap()
	if first.Zone() != "" || last.Zone() != "" || first.BitLen() != last.BitLen() || last.Less(first) {
		return b, false, bad("webx_invalid_ip", "invalid address or range")
	}
	b.First, b.Last, b.Nets = first.String(), last.String(), []string{}
	for _, p := range networks(first, last) {
		if p.Bits() == 0 {
			return b, false, bad("webx_invalid_ip", "refusing to block every address")
		}
		if p.IsSingleIP() {
			b.Nets = append(b.Nets, p.Addr().String())
		} else {
			b.Nets = append(b.Nets, p.String())
		}
	}
	return b, false, nil
}

// BlockAddr is the entry for one address a host name leads to.
func BlockAddr(setting string, a netip.Addr) (Block, error) {
	b, _, err := blockOf(Block{Setting: setting}, a, a)
	return b, err
}

func lastOf(p netip.Prefix) netip.Addr {
	b := p.Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// networks splits first..last into the fewest networks.
func networks(first, last netip.Addr) []netip.Prefix {
	out := []netip.Prefix{}
	for {
		bits := first.BitLen()
		for bits > 0 {
			p := netip.PrefixFrom(first, bits-1)
			if p.Masked().Addr() != first || last.Less(lastOf(p)) {
				break
			}
			bits--
		}
		p := netip.PrefixFrom(first, bits)
		out = append(out, p)
		end := lastOf(p)
		if end == last || !end.Next().IsValid() {
			return out
		}
		first = end.Next()
	}
}
