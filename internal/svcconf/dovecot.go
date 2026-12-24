// SPDX-License-Identifier: Apache-2.0

package svcconf

import (
	"fmt"
	"strings"
)

// Dovecot is the mailbox server (IMAP, POP3, delivery).
type Dovecot struct {
	IMAP    bool   `json:"imap"`
	POP3    bool   `json:"pop3"`
	IPv6    bool   `json:"ipv6"`
	Plain   bool   `json:"plain"` // passwords without encryption from other computers
	Ciphers string `json:"ciphers"`
	MinTLS  string `json:"min_tls"` // 1.0 ... 1.3
	SNI     bool   `json:"sni"`     // the domains' own certificates

	MailProcs   int  `json:"mail_procs"`
	MailMB      int  `json:"mail_mb"`
	IMAPPerIP   int  `json:"imap_per_ip"`
	POP3PerIP   int  `json:"pop3_per_ip"`
	IdleNotify  int  `json:"idle_notify"` // minutes
	SpareAuth   int  `json:"spare_auth"`
	AuthProcs   int  `json:"auth_procs"`
	AuthMB      int  `json:"auth_mb"`
	Hibernate   int  `json:"hibernate"` // seconds, 0 = off
	CacheMB     int  `json:"cache_mb"`  // 0 = no cache
	CacheOK     int  `json:"cache_ok"`  // seconds
	CacheFail   int  `json:"cache_fail"`
	NewProcess  bool `json:"new_process"`
	OtherMB     int  `json:"other_mb"`
	IdleCheck   int  `json:"idle_check"` // seconds
	TrashCounts bool `json:"trash_counts"`

	Compress    int    `json:"compress"`   // level 1-9, 0 = off
	TrashDays   int    `json:"trash_days"` // 0 = kept
	SpamDays    int    `json:"spam_days"`  // 0 = kept
	QuotaFull   string `json:"quota_full"` // bounce | defer
	LMTPMin     int    `json:"lmtp_min"`   // waiting delivery processes
	LMTPProcs   int    `json:"lmtp_procs"` // delivery processes at most
	LMTPPerUser int    `json:"lmtp_user"`  // deliveries per mailbox at a time, 0 = no limit
}

func (d *Dovecot) Check() error {
	if !reCipher.MatchString(d.Ciphers) {
		return fmt.Errorf("invalid cipher list")
	}
	if d.SpareAuth > d.AuthProcs {
		return &FieldError{"spare_auth", "more spare processes than processes"}
	}
	if d.LMTPMin > d.LMTPProcs {
		return &FieldError{"lmtp_min", "more spare processes than processes"}
	}
	return first(oneOf("tls", d.MinTLS, "1.0", "1.1", "1.2", "1.3"), oneOf("quota", d.QuotaFull, "bounce", "defer"),
		between("processes", d.MailProcs, 1, 100000), between("memory", d.MailMB, 64, 65536), between("imap", d.IMAPPerIP, 1, 10000), between("pop3", d.POP3PerIP, 1, 10000),
		between("notify", d.IdleNotify, 1, 29), between("spare", d.SpareAuth, 0, 1000), between("auth", d.AuthProcs, 1, 100000), between("memory", d.AuthMB, 32, 65536),
		between("hibernate", d.Hibernate, 0, 86400), between("cache", d.CacheMB, 0, 4096), between("cache", d.CacheOK, 1, 604800), between("cache", d.CacheFail, 0, 604800),
		between("memory", d.OtherMB, 128, 65536), between("idle", d.IdleCheck, 1, 1800), between("compress", d.Compress, 0, 9), between("trash", d.TrashDays, 0, 3650),
		between("spam", d.SpamDays, 0, 3650), between("lmtp", d.LMTPMin, 0, 1000), between("lmtp", d.LMTPProcs, 1, 100000), between("lmtp", d.LMTPPerUser, 0, 1000))
}

// Cert is a certificate the server presents for some names.
type Cert struct {
	Names      []string
	Chain, Key string
}

// Render returns the file read after 99-xpanel.conf. own is the certificate
// for every other name.
// DovecotFirst is read before the main file (2.3 only), whose protocol blocks
// build their plugin lists on it. The plugin stays loaded when compression is
// off, so that messages saved compressed can always be read.
const DovecotFirst = "# Managed by xPanel: changes are overwritten.\nmail_plugins = $mail_plugins zlib\n"

func (d *Dovecot) Render(v24 bool, own Cert, sites []Cert) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("# Managed by xPanel (Mailserver Configuration): changes are overwritten.")
	protos := []string{"lmtp"}
	if d.POP3 {
		protos = append([]string{"pop3"}, protos...)
	}
	if d.IMAP {
		protos = append([]string{"imap"}, protos...)
	}
	yes := map[bool]string{true: "yes", false: "no"}
	p("protocols = %s", strings.Join(protos, " "))
	p("listen = %s", map[bool]string{true: "*, ::", false: "*"}[d.IPv6])
	p("ssl = %s", map[bool]string{true: "yes", false: "required"}[d.Plain])
	if v24 {
		p("auth_allow_cleartext = %s", yes[d.Plain])
	} else {
		p("disable_plaintext_auth = %s", yes[!d.Plain])
	}
	p("ssl_min_protocol = %s", map[string]string{"1.0": "TLSv1", "1.1": "TLSv1.1", "1.2": "TLSv1.2", "1.3": "TLSv1.3"}[d.MinTLS])
	if d.Ciphers != "" {
		p("ssl_cipher_list = %s", d.Ciphers)
	}
	cert := func(in, chain, key string) {
		if v24 {
			p("%sssl_server_cert_file = %s\n%sssl_server_key_file = %s", in, chain, in, key)
		} else {
			p("%sssl_cert = <%s\n%sssl_key = <%s", in, chain, in, key)
		}
	}
	cert("", own.Chain, own.Key)
	if d.SNI {
		for _, c := range sites {
			for _, n := range c.Names {
				p("local_name %s {", n)
				cert("  ", c.Chain, c.Key)
				p("}")
			}
		}
	}
	p("default_vsz_limit = %dM", d.OtherMB)
	p("auth_cache_size = %dM\nauth_cache_ttl = %d secs\nauth_cache_negative_ttl = %d secs", d.CacheMB, d.CacheOK, d.CacheFail)
	p("mailbox_idle_check_interval = %d secs", d.IdleCheck)
	p("quota_full_tempfail = %s", yes[d.QuotaFull == "defer"])
	p("imap_hibernate_timeout = %d secs", d.Hibernate)
	if d.Hibernate > 0 {
		p("service imap {\n  extra_groups = $default_internal_group\n  unix_listener imap-master {\n    user = $default_internal_user\n  }\n}")
		p("service imap-hibernate {\n  unix_listener imap-hibernate {\n    mode = 0660\n    group = $default_internal_group\n  }\n}")
	}
	for _, s := range []string{"imap", "pop3"} {
		p("service %s {\n  process_limit = %d\n  vsz_limit = %dM\n}", s, d.MailProcs, d.MailMB)
		n := 0
		if d.NewProcess {
			n = 1
		}
		p("service %s-login {\n  service_count = %d\n  process_min_avail = %d\n  process_limit = %d\n  vsz_limit = %dM\n}", s, n, d.SpareAuth, d.AuthProcs, d.AuthMB)
	}
	p("service lmtp {\n  process_min_avail = %d\n  process_limit = %d\n}", d.LMTPMin, d.LMTPProcs)
	// every login and delivery process holds a connection to the auth service
	p("service auth {\n  client_limit = %d\n}", 1000+2*d.AuthProcs+d.LMTPProcs)
	p("service anvil {\n  client_limit = %d\n}", 1000+2*d.AuthProcs+d.LMTPProcs)
	if v24 {
		p("mail_plugins {\n  mail_compress = yes\n}")
		if d.Compress > 0 {
			p("mail_compress_write_method = gz\ncompress_gz_level = %d", d.Compress)
		}
		p("protocol imap {\n  mail_max_userip_connections = %d\n  imap_idle_notify_interval = %d mins\n}", d.IMAPPerIP, d.IdleNotify)
		p("protocol pop3 {\n  mail_max_userip_connections = %d\n}", d.POP3PerIP)
		p("protocol lmtp {\n  lmtp_user_concurrency_limit = %d\n}", d.LMTPPerUser)
	} else {
		p("protocol imap {\n  mail_max_userip_connections = %d\n  imap_idle_notify_interval = %d mins\n}", d.IMAPPerIP, d.IdleNotify)
		p("protocol pop3 {\n  mail_max_userip_connections = %d\n}", d.POP3PerIP)
		p("protocol lmtp {\n  lmtp_user_concurrency_limit = %d\n}", d.LMTPPerUser)
		p("plugin {")
		if d.Compress > 0 {
			p("  zlib_save = gz\n  zlib_save_level = %d", d.Compress)
		}
		if !d.TrashCounts {
			p("  quota_rule2 = Trash:ignore")
		}
		p("}")
	}
	boxes := []string{}
	box := func(name string, days int, trash bool) {
		s := ""
		if days > 0 {
			s += fmt.Sprintf("    autoexpunge = %dd\n", days)
		}
		if v24 && trash && !d.TrashCounts {
			s += "    quota_ignore = yes\n"
		}
		if s != "" {
			boxes = append(boxes, fmt.Sprintf("  mailbox %s {\n%s  }", name, s))
		}
	}
	box("Trash", d.TrashDays, true)
	box(`"Deleted Messages"`, d.TrashDays, false)
	box("Junk", d.SpamDays, false)
	if len(boxes) > 0 {
		p("namespace inbox {\n%s\n}", strings.Join(boxes, "\n"))
	}
	return b.String()
}
