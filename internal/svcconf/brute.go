// SPDX-License-Identifier: Apache-2.0

package svcconf

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// Brute is the protection against guessed passwords.
type Brute struct {
	On bool `json:"on"`

	UserOn      bool `json:"user_on"`
	UserMinutes int  `json:"user_minutes"`
	UserMax     int  `json:"user_max"`
	UserRemote  bool `json:"user_remote"` // false: only logins that come from the server itself
	UserRoot    bool `json:"user_root"`   // root may be locked too

	IPOn       bool `json:"ip_on"`
	IPMinutes  int  `json:"ip_minutes"`
	IPMax      int  `json:"ip_max"`
	IPFirewall bool `json:"ip_firewall"` // every port instead of the ports for logins

	DayMax      int  `json:"day_max"`
	DayFirewall bool `json:"day_firewall"`

	HistoryMinutes int `json:"history_minutes"`

	NoticeRoot  bool `json:"notice_root"`
	NoticeKnown bool `json:"notice_known"`
	NoticeUser  bool `json:"notice_user"`
}

// DefaultBrute is what a new server starts with.
func DefaultBrute() Brute {
	return Brute{On: true, UserOn: true, UserMinutes: 5, UserMax: 15, IPOn: true, IPMinutes: 15, IPMax: 10, DayMax: 30, DayFirewall: true, HistoryMinutes: 1440}
}

func (b *Brute) Check() error {
	return first(between("user_minutes", b.UserMinutes, 1, 1440), between("user_max", b.UserMax, 1, 1000),
		between("ip_minutes", b.IPMinutes, 1, 1440), between("ip_max", b.IPMax, 1, 1000),
		between("day_max", b.DayMax, 1, 10000), between("history_minutes", b.HistoryMinutes, 5, 43200))
}

// Jails for addresses the panel blocks itself; their filter never reaches maxretry.
const (
	JailIP  = "xpanel-ip"
	JailDay = "xpanel-day"
)

// LoginPorts are the ports people log in at.
func LoginPorts(ssh []string) []string {
	out := []string{}
	for _, p := range append(append([]string{}, ssh...), "21", "110", "143", "465", "587", "993", "995", "2077", "2078", "2082", "2083", "2086", "2087", "2095", "2096") {
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// Jails renders /etc/fail2ban/jail.d/xpanel.local. allow holds checked addresses.
func (b *Brute) Jails(ssh []string, full, panel bool, allow []string) string {
	on, action := b.On && b.IPOn, func(all bool) string {
		if all {
			return "%(banaction_allports)s"
		}
		return "nftables-multiport"
	}
	login := strings.Join(LoginPorts(ssh), ",")
	var s strings.Builder
	fmt.Fprintf(&s, `# Managed by xPanel
[DEFAULT]
banaction = nftables-multiport
banaction_allports = nftables-allports
bantime = %dm
findtime = %dm
maxretry = %d
ignoreip = %s
`, b.IPMinutes, b.IPMinutes, b.IPMax, strings.Join(append([]string{"127.0.0.1/8", "::1"}, allow...), " "))
	jail := func(name, port, more string, all bool) {
		fmt.Fprintf(&s, "\n[%s]\nenabled = %t\nbackend = systemd\nport = %s\n", name, on, port)
		if all {
			fmt.Fprintf(&s, "banaction = %s\n", action(true))
		}
		s.WriteString(more)
	}
	jail("sshd", strings.Join(ssh, ","), "journalmatch = _SYSTEMD_UNIT=ssh.service + _SYSTEMD_UNIT=sshd.service + _COMM=sshd + _COMM=sshd-session\n", b.IPFirewall)
	if panel {
		jail("xpanel", "2077,2078,2082,2083,2086,2087,2095,2096", "filter = xpanel\n", b.IPFirewall)
		jail("pure-ftpd", "21,30000:30100", "journalmatch = _SYSTEMD_UNIT=pure-ftpd.service + _COMM=pure-ftpd\n", b.IPFirewall)
		jail(JailIP, login, "filter = xpanel\nmaxretry = 1000000\n", b.IPFirewall)
		jail(JailDay, login, "filter = xpanel\nmaxretry = 1000000\nbantime = 1d\n", b.DayFirewall)
	}
	if full {
		jail("roundcube-auth", "2095,2096", "", b.IPFirewall)
		jail("dovecot", "pop3,pop3s,imap,imaps,submission,465,sieve", "", b.IPFirewall)
		jail("postfix-sasl", "smtp,465,submission,imap,imaps,pop3,pop3s", "filter = postfix[mode=auth]\n", b.IPFirewall)
	}
	return s.String()
}

// Range is a block of addresses, both ends included.
type Range struct{ From, To netip.Addr }

// Guard renders the nftables table that decides who may open the login ports
// at all: allowed addresses, refused addresses, allowed and refused countries.
func Guard(ports []string, allow, deny, allowCC, denyCC []Range) string {
	var s strings.Builder
	s.WriteString("table inet xpanel_guard\ndelete table inet xpanel_guard\n")
	if len(deny)+len(denyCC) == 0 {
		return s.String()
	}
	s.WriteString("table inet xpanel_guard {\n")
	rules := []string{}
	for _, x := range []struct {
		name, verdict string
		r             []Range
	}{{"allow", "return", allow}, {"deny", "drop", deny}, {"callow", "return", allowCC}, {"cdeny", "drop", denyCC}} {
		for _, v := range []struct {
			n, typ, key string
			six         bool
		}{{"4", "ipv4_addr", "ip", false}, {"6", "ipv6_addr", "ip6", true}} {
			n := 0
			for _, r := range x.r {
				if r.From.Is6() != v.six {
					continue
				}
				if n == 0 {
					fmt.Fprintf(&s, "    set %s%s {\n        type %s; flags interval; auto-merge;\n        elements = {\n", x.name, v.n, v.typ)
				}
				n++
				if r.From == r.To {
					fmt.Fprintf(&s, "%s,\n", r.From)
				} else {
					fmt.Fprintf(&s, "%s-%s,\n", r.From, r.To)
				}
			}
			if n > 0 {
				s.WriteString("        }\n    }\n")
				rules = append(rules, fmt.Sprintf("        %s saddr @%s%s %s\n", v.key, x.name, v.n, x.verdict))
			}
		}
	}
	fmt.Fprintf(&s, "    chain logins {\n%s    }\n    chain input {\n        type filter hook input priority -10; policy accept;\n        iif lo accept\n        ct state new tcp dport { %s } jump logins\n    }\n}\n", strings.Join(rules, ""), strings.Join(ports, ", "))
	return s.String()
}

// ToRange reads an address or a network.
func ToRange(v string) (Range, bool) {
	if a, err := netip.ParseAddr(v); err == nil && a.Zone() == "" {
		a = a.Unmap()
		return Range{a, a}, true
	}
	p, err := netip.ParsePrefix(v)
	if err != nil {
		return Range{}, false
	}
	p = p.Masked()
	b := p.Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 0x80 >> (i % 8)
	}
	to, _ := netip.AddrFromSlice(b)
	return Range{p.Addr(), to}, true
}
