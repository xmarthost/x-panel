// SPDX-License-Identifier: Apache-2.0

package agentrpc

import "github.com/xmarthost/x-panel/internal/mailx"

// v0.4 user mail tools (autoresponders, filters, spam filters, track delivery).
const (
	MMailSieveApply = "mail.sieve.apply"   // write + compile + activate the managed Sieve script of one mailbox
	MMailSpamApply  = "mail.spam.apply"    // render the account's Rspamd settings rules and reload rspamd
	MWebmailLogin   = "mail.webmail.login" // MailboxRef -> WebmailLogin: a login for Roundcube, valid on this server only
	MMailboxVerify  = "mail.box.verify"    // Mailbox -> MailboxVerifyResult: is this the password?
	MMailSieveTest  = "mail.sieve.test"    // run filters on a pasted message without delivering anything
	MMailLogSearch  = "mail.log.search"    // search the Postfix log for the account's mail domains
)

// MailSieveReq replaces the managed script of one mailbox (nil Vacation and
// no Filters = remove it).
type MailSieveReq struct {
	User     string          `json:"user"`
	Email    string          `json:"email"`
	Vacation *mailx.Vacation `json:"vacation,omitempty"`
	Filters  []mailx.Filter  `json:"filters"`
	// BoxTrapper (v1.1): optional quarantine section, nil/disabled = none.
	BoxTrapper *mailx.BoxTrapper `json:"boxtrapper,omitempty"`
	// PlusFolders files mail for name+folder@domain into "folder".
	PlusFolders bool `json:"plus_folders,omitempty"`
}

// MailxStatus: active | inactive (nothing configured) | not_installed.
type MailxStatus struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// MailSieveTest tries filters on one message.
type MailSieveTest struct {
	User    string         `json:"user"`
	Email   string         `json:"email"`
	Filters []mailx.Filter `json:"filters"`
	Message string         `json:"message"`
}

type MailSieveTestResult struct {
	Output string `json:"output"`
}

type MailSpamReq struct {
	User    string     `json:"user"`
	Domains []string   `json:"domains"`
	Policy  mailx.Spam `json:"policy"`
}

type MailLogReq struct {
	User    string   `json:"user"`
	Domains []string `json:"domains"`
	Query   string   `json:"query,omitempty"`
	Limit   int      `json:"limit,omitempty"`
}

type MailLogResult struct {
	Status  string           `json:"status"` // ok | not_installed
	Reason  string           `json:"reason,omitempty"`
	Source  string           `json:"source,omitempty"`
	Scanned int              `json:"scanned"`
	Entries []mailx.Delivery `json:"entries"`
}

type WebmailLogin struct {
	Password string `json:"password"`
}

type MailboxVerifyResult struct {
	OK bool `json:"ok"`
}

// Server-wide mail tools and the hunt for unwanted programs (administrator only).
const (
	MMailStats   = "mail.stats"       // MailStatsReq -> mailstat.Report
	MMailPerms   = "mail.perms"       // MailPermsReq -> MailPermsResult
	MMailConvert = "mail.convert"     // MailConvertReq -> MailConvertResult
	MMailFormats = "mail.formats"     // Empty -> MailFormats
	MSpamdSet    = "mail.spamd.set"   // SpamdConf -> Empty
	MProcHunt    = "system.proc.hunt" // ProcHuntReq -> ProcHuntResult
)

type MailStatsReq struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// MailConvertReq changes how a mailbox is stored: maildir | mdbox.
type MailConvertReq struct {
	User      string `json:"user"`
	Email     string `json:"email"`
	Format    string `json:"format"`
	DeleteOld bool   `json:"delete_old"`
}

type MailConvertResult struct {
	State string `json:"state"` // converted | same
}

// MailFormats: every other mailbox is a maildir.
type MailFormats struct {
	Mdbox []string `json:"mdbox"`
}

type MailPermsReq struct {
	Users []string `json:"users"`
}

type MailPermsAccount struct {
	User    string `json:"user"`
	Checked int    `json:"checked"`
	Fixed   int    `json:"fixed"`
	Error   string `json:"error,omitempty"`
}

type MailPermsResult struct {
	Accounts []MailPermsAccount `json:"accounts"`
}

// SpamdConf are the limits of the scanning processes; 0 = default.
type SpamdConf struct {
	Children     int `json:"children"`
	PerChild     int `json:"per_child"`
	Timeout      int `json:"timeout"`
	ChildTimeout int `json:"child_timeout"`
}

type ProcHuntReq struct {
	Kinds   []string `json:"kinds"`
	Trusted []string `json:"trusted"`
}

type ProcHit struct {
	PID     int    `json:"pid"`
	User    string `json:"user"`
	Kind    string `json:"kind"`
	Command string `json:"command"`
}

type ProcHuntResult struct {
	Killed []ProcHit `json:"killed"`
}
