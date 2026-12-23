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
