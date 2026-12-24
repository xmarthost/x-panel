// SPDX-License-Identifier: Apache-2.0

package agentrpc

import "github.com/xmarthost/x-panel/internal/svcconf"

// Brute-force protection of every service with a login.
const (
	MBruteApply = "brute.apply" // BruteApply -> BruteApplied
	MBruteScan  = "brute.scan"  // BruteScan -> BruteFailures
	MBruteBan   = "brute.ban"   // BruteBan -> F2BActionResult
	MBruteBans  = "brute.bans"  // Empty -> BruteBans
	MBruteClear = "brute.clear" // Empty -> F2BActionResult
)

// BruteApply writes the fail2ban jails and the table of the login ports. The
// ranges of the countries come from CountryFile of the panel.
type BruteApply struct {
	Conf    svcconf.Brute `json:"conf"`
	Allow   []string      `json:"allow"`
	Deny    []string      `json:"deny"`
	AllowCC []string      `json:"allow_cc"`
	DenyCC  []string      `json:"deny_cc"`
}

type BruteApplied struct {
	Changed bool   `json:"changed"`
	Status  string `json:"status"` // done | not_installed (fail2ban)
	Guard   string `json:"guard"`  // done | unsupported (no nftables)
}

// BruteScan reads failed logins from the journal after a cursor.
type BruteScan struct {
	Cursor string `json:"cursor"`
}

type BruteFailure struct {
	At      int64  `json:"at"`
	User    string `json:"user"`
	IP      string `json:"ip"`
	Service string `json:"service"` // sshd | dovecot | postfix | pure-ftpd
	Auth    string `json:"auth"`    // imap, pop3, password ...
}

type BruteFailures struct {
	Cursor   string         `json:"cursor"`
	Failures []BruteFailure `json:"failures"`
	More     bool           `json:"more"`
}

type BruteBan struct {
	IP  string `json:"ip"`
	Day bool   `json:"day"`
}

// BruteBanned is an address that fail2ban blocks at the moment.
type BruteBanned struct {
	Jail  string `json:"jail"`
	IP    string `json:"ip"`
	Since int64  `json:"since"`
	Until int64  `json:"until"`
}

type BruteBans struct {
	Status string        `json:"status"`
	Bans   []BruteBanned `json:"bans"`
}
