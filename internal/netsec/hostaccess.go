// SPDX-License-Identifier: Apache-2.0

package netsec

import (
	"net/netip"
	"strconv"
	"strings"
)

// HostRule is one line of Host Access Control: the first rule that fits a new
// connection decides.
type HostRule struct {
	Port   int    `json:"port"`
	IP     string `json:"ip"`     // address, network or ALL
	Proto  string `json:"proto"`  // tcp | udp
	Action string `json:"action"` // accept | reject | drop
}

// HostTable is the nftables table of these rules.
const HostTable = "xpanel_access"

// MaxHostRules bounds the list.
const MaxHostRules = 500

// CleanHostRule returns the rule in its normal form.
func CleanHostRule(r HostRule) (HostRule, error) {
	if r.Port < 1 || r.Port > 65535 {
		return r, errc("fw_bad_port", "port %d", r.Port)
	}
	if r.Proto != "tcp" && r.Proto != "udp" {
		return r, errc("fw_bad_proto", "%q", r.Proto)
	}
	if r.Action != "accept" && r.Action != "reject" && r.Action != "drop" {
		return r, errc("fw_bad_action", "%q", r.Action)
	}
	if strings.EqualFold(strings.TrimSpace(r.IP), "ALL") {
		r.IP = "ALL"
		return r, nil
	}
	p, err := ParseCIDR(r.IP)
	if err != nil {
		return r, err
	}
	r.IP = fmtPrefix(p)
	return r, nil
}

// HostAllows tells whether a new TCP connection from ip to port gets through.
func HostAllows(rules []HostRule, ip netip.Addr, port int) bool {
	for _, r := range rules {
		if r.Port != port || r.Proto != "tcp" {
			continue
		}
		if r.IP != "ALL" {
			if p, err := ParseCIDR(r.IP); err != nil || !p.Contains(ip.Unmap()) {
				continue
			}
		}
		return r.Action == "accept"
	}
	return true
}

// RenderHost writes the table. Open connections and the server itself are
// never cut.
func RenderHost(rules []HostRule) (string, error) {
	t := TableFamily + " " + HostTable
	b := "table " + t + "\ndelete table " + t + "\ntable " + t + " {\n\tchain input {\n\t\ttype filter hook input priority -10; policy accept;\n" +
		"\t\tct state established,related accept\n\t\tiifname \"lo\" accept\n"
	for _, r := range rules {
		c, err := CleanHostRule(r)
		if err != nil {
			return "", err
		}
		from := ""
		if c.IP != "ALL" {
			from = "ip saddr " + c.IP + " "
			if strings.Contains(c.IP, ":") {
				from = "ip6 saddr " + c.IP + " "
			}
		}
		act := c.Action
		if act == "reject" && c.Proto == "tcp" {
			act = "reject with tcp reset"
		}
		b += "\t\t" + from + c.Proto + " dport " + strconv.Itoa(c.Port) + " " + act + "\n"
	}
	return b + "\t}\n}\n", nil
}
