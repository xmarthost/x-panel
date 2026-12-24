// SPDX-License-Identifier: Apache-2.0

package agentrpc

import (
	"github.com/xmarthost/x-panel/internal/mailx"
)

// The mail server's configuration as a whole.
const (
	MMailConfApply  = "mail.conf.apply"  // mailconf.Conf -> MailxStatus: active | not_installed
	MMailRefused    = "mail.refused"     // MailRefusedReq -> MailRefusedResult
	MMailConfStatus = "mail.conf.status" // Empty -> MailConfStatus
)

type MailConfStatus struct {
	Postfix string      `json:"postfix"` // version, "" = not installed
	Rspamd  bool        `json:"rspamd"`
	Clamd   string      `json:"clamd"`  // socket of a running virus scanner, "" = none
	Params  []MailParam `json:"params"` // set in main.cf
	Known   []MailParam `json:"known"`  // others the advanced editor may set
}

type MailParam struct {
	Name    string `json:"name"`
	Value   string `json:"value,omitempty"`
	Default string `json:"default"`
	May     bool   `json:"may,omitempty"` // the advanced editor may set it
}

type MailRefusedReq struct {
	Delayed bool `json:"delayed,omitempty"` // only greylisted messages
}

type MailRefusedResult struct {
	Entries []mailx.Refused `json:"entries"` // newest first
}
