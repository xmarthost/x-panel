//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"errors"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailconf"
	"github.com/xmarthost/x-panel/internal/mailx"
)

// mockMailx validates like the real agent but never pretends Sieve, Rspamd
// or a mail log exist: it reports not_installed (dev mock agent).
func mockMailx(method string, params any) (any, error) {
	const why = "dev mock agent: no Dovecot Pigeonhole / Rspamd / Postfix log"
	verr := func(err error) error {
		var me *mailx.Error
		if errors.As(err, &me) {
			return &rpc.Error{Code: me.Code, Message: me.Field}
		}
		return err
	}
	switch method {
	case rpc.MMailSieveApply:
		var p rpc.MailSieveReq
		conv(params, &p)
		s, err := mailx.Script{Mailbox: p.Email, User: p.User, Vacation: p.Vacation, Filters: p.Filters, BoxTrapper: p.BoxTrapper, Plus: p.PlusFolders}.Generate()
		if err != nil {
			return nil, verr(err)
		}
		if s == "" {
			return rpc.MailxStatus{Status: "inactive"}, nil
		}
		return rpc.MailxStatus{Status: "not_installed", Reason: why}, nil
	case rpc.MWebmailLogin:
		return nil, &rpc.Error{Code: "not_installed", Message: why}
	case rpc.MMailboxVerify: // the sandbox has no mail server and keeps no passwords
		return nil, &rpc.Error{Code: "not_installed", Message: why}
	case rpc.MMailSieveTest:
		return nil, &rpc.Error{Code: "not_installed", Message: why}
	case rpc.MMailConfApply:
		var c mailconf.Conf
		conv(params, &c)
		if err := c.Check(); err != nil && !c.SRS {
			return nil, &rpc.Error{Code: "bad_params", Message: err.Error()}
		}
		return rpc.MailxStatus{Status: "active"}, nil
	case rpc.MMailRefused:
		return rpc.MailRefusedResult{Entries: []mailx.Refused{{Time: "2026-12-24T10:00:01+00:00", Host: "mail.example.net", IP: "192.0.2.44", From: "news@example.net", To: "info@example.com", Reason: "4.7.1 Try again later", Delayed: true}}}, nil
	case rpc.MMailConfStatus:
		return rpc.MailConfStatus{Postfix: "3.8.6", Rspamd: true, Params: []rpc.MailParam{{Name: "message_size_limit", Value: "52428800", Default: "10240000"}, {Name: "myhostname", Value: "server.example.com", Default: "localhost.localdomain"},
			{Name: "smtp_tls_security_level", Value: "may", May: true}, {Name: "smtpd_client_restrictions", Value: "check_client_access cidr:/etc/postfix/xpanel/client_block,permit_mynetworks,permit_sasl_authenticated"},
			{Name: "smtpd_helo_required", Value: "yes", Default: "no"}, {Name: "smtpd_helo_restrictions", Value: "permit_mynetworks,permit_sasl_authenticated,reject_invalid_helo_hostname"},
			{Name: "smtpd_recipient_restrictions", Value: "permit_mynetworks,permit_sasl_authenticated,reject_unauth_destination"}},
			Known: []rpc.MailParam{{Name: "smtp_connect_timeout", Default: "30s", May: true}, {Name: "smtpd_timeout", Default: "300s", May: true}}}, nil
	case rpc.MMailSpamApply:
		var p rpc.MailSpamReq
		conv(params, &p)
		if _, err := mailx.RenderRspamd(p.User, p.Domains, p.Policy); err != nil {
			return nil, verr(err)
		}
		if _, err := mailx.RenderSpamSieve(map[string]mailx.SpamBox{p.User: {Domains: p.Domains, Off: p.Policy.NoBox, Delete: p.Policy.DeleteScore}}); err != nil {
			return nil, verr(err)
		}
		return rpc.MailxStatus{Status: "not_installed", Reason: why}, nil
	case rpc.MMailLogSearch:
		return rpc.MailLogResult{Status: "not_installed", Reason: why, Entries: []mailx.Delivery{}}, nil
	}
	return nil, &rpc.Error{Code: "unknown_method", Message: method}
}

var ftpAnon rpc.FTPAnon
