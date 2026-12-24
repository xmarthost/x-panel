// SPDX-License-Identifier: Apache-2.0

// Package mailx holds the pure (no I/O) parts of the v0.4 user mail tools:
// the Sieve generator for autoresponders and filters (Dovecot Pigeonhole),
// the Rspamd settings renderer for per-account spam filters and the Postfix
// mail log parser for "Track Delivery". Everything a tenant types is
// validated here and escaped again on output, so no input can break out of
// a quoted string and add Sieve or UCL commands.
package mailx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/mail"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Error is a validation error with a stable API error code.
type Error struct{ Code, Field string }

func (e *Error) Error() string { return e.Code + ": " + e.Field }

func bad(code, field string) error { return &Error{Code: code, Field: field} }

// Vacation is one mailbox autoresponder (Sieve "vacation", RFC 5230).
// Subject and Body know the tags %subject%, %from% and %email%.
type Vacation struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	HTML    bool   `json:"html,omitempty"`
	Start   string `json:"start,omitempty"` // YYYY-MM-DD (server time) or YYYY-MM-DDTHH:MMZ, inclusive; empty = now
	End     string `json:"end,omitempty"`   // the same, inclusive; empty = open-ended
	Hours   int    `json:"interval_hours"`  // 0..720: one reply per sender in N hours, 0 = always
	From    string `json:"from,omitempty"`  // the reply's sender: an own address or a name; empty = the mailbox
}

const (
	MaxSubjectLen = 200
	MaxBodyLen    = 8000
)

var (
	reDate   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}Z)?$`)
	reHeader = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,62}$`)
	reFolder = regexp.MustCompile(`^[\p{L}\p{N} _.\-/]+$`)
	reEmail  = regexp.MustCompile(`^[a-z0-9!#$%&'*+/=?^_{|}~.-]{1,64}@[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	reDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
)

// hasCtl reports control characters (newline included).
func hasCtl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// IsEmail is a strict lowercase address check (no quoted local parts).
func IsEmail(s string) bool { return len(s) <= 254 && reEmail.MatchString(s) }

// IsDomain is a strict lowercase hostname check.
func IsDomain(s string) bool { return len(s) <= 253 && reDomain.MatchString(s) }

// Normalize trims and validates a vacation; it returns a copy.
func (v Vacation) Normalize() (Vacation, error) {
	v.Subject = strings.TrimSpace(v.Subject)
	v.Body = strings.ReplaceAll(strings.ReplaceAll(v.Body, "\r\n", "\n"), "\r", "\n")
	if v.From = strings.TrimSpace(v.From); strings.Contains(v.From, "@") {
		v.From = strings.ToLower(v.From)
	}
	switch {
	case v.Subject == "" || utf8.RuneCountInString(v.Subject) > MaxSubjectLen || hasCtl(v.Subject) || !utf8.ValidString(v.Subject):
		return v, bad("invalid_autoresponder_subject", "subject")
	case strings.TrimSpace(v.Body) == "" || len(v.Body) > MaxBodyLen || !utf8.ValidString(v.Body) || strings.ContainsAny(strings.ReplaceAll(v.Body, "\n", ""), "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f\x7f"):
		return v, bad("invalid_autoresponder_body", "body")
	case v.Hours < 0 || v.Hours > 720:
		return v, bad("invalid_autoresponder_interval", "interval_hours")
	case strings.Contains(v.From, "@") && !IsEmail(v.From), len(v.From) > 254, hasCtl(v.From), !utf8.ValidString(v.From):
		return v, bad("invalid_email", "from")
	}
	var st, en time.Time
	for _, f := range []struct {
		s     string
		t     *time.Time
		field string
	}{{v.Start, &st, "start"}, {v.End, &en, "end"}} {
		if f.s == "" {
			continue
		}
		t, err := time.Parse("2006-01-02T15:04Z", f.s)
		if len(f.s) == 10 {
			t, err = time.Parse("2006-01-02", f.s)
		}
		if !reDate.MatchString(f.s) || err != nil {
			return v, bad("invalid_autoresponder_dates", f.field)
		}
		*f.t = t
	}
	if !st.IsZero() && !en.IsZero() && en.Before(st) {
		return v, bad("invalid_autoresponder_dates", "end")
	}
	return v, nil
}

// Quote renders s as a Sieve quoted-string (RFC 5228 §2.4.2): only '"' and
// '\' are special inside it, so escaping both keeps every input inside the
// string. Bare CR/LF are normalised to CRLF (allowed inside quoted-strings).
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString("\r\n")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// comment makes a single-line Sieve "#" comment from text (no line breaks).
func comment(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// BoxTrapper (cPanel's challenge/response filter, free variant): mail from
// a sender that is neither whitelisted nor of the mailbox's own domain is
// filed into Folder (quarantine) instead of the inbox; blacklisted senders
// are discarded. No challenge mail is sent (it would create backscatter);
// the owner releases messages from the folder and whitelists the sender.
type BoxTrapper struct {
	Enabled   bool     `json:"enabled"`
	Whitelist []string `json:"whitelist"` // addresses or "@domain"
	Blacklist []string `json:"blacklist"`
	Folder    string   `json:"folder"`
	Ignore    []string `json:"ignorelist"` // dropped without a message
	Forwards  []string `json:"forwards"`   // get a copy of accepted mail
	KeepDays  int      `json:"keep_days"`  // held mail is deleted after this many days
	// Confirm answers an unknown sender once with Subject and Body; %link% in
	// the text is Link, where the sender asks to be let through.
	Confirm   bool   `json:"confirm"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	BlackBody string `json:"black_body"` // answer to the blacklist, "" = none
	Link      string `json:"link,omitempty"`
}

const (
	MaxBoxTrapperEntries  = 500
	MaxBoxTrapperForwards = 20
)

// Texts used when the owner wrote none.
const (
	DefaultConfirmSubject = "Please confirm your message: %subject%"
	DefaultConfirmBody    = "Hello,\n\nyour message to %mailbox% was received, but it is on hold: this mailbox\naccepts mail from unknown senders only after a short confirmation.\n\nOpen this page once to have it delivered:\n%link%\n\nYou do not need to do this again for later messages.\n"
)

// Normalize validates the lists (lower-case, de-duplicated, sorted).
func (bt BoxTrapper) Normalize() (BoxTrapper, error) {
	if bt.Folder == "" {
		bt.Folder = "BoxTrapper"
	}
	if len(bt.Folder) > MaxFolderLen || !reFolder.MatchString(bt.Folder) || hasCtl(bt.Folder) || strings.Contains(bt.Folder, "..") {
		return bt, bad("invalid_folder", "folder")
	}
	clean := func(in []string, field string) ([]string, error) {
		if len(in) > MaxBoxTrapperEntries {
			return nil, bad("too_many_entries", field)
		}
		seen := map[string]bool{}
		out := []string{}
		for _, x := range in {
			x = strings.ToLower(strings.TrimSpace(x))
			if x == "" {
				continue
			}
			ok := IsEmail(x) || strings.HasPrefix(x, "@") && IsDomain(x[1:])
			if !ok {
				return nil, bad("invalid_sender", field)
			}
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
		sort.Strings(out)
		return out, nil
	}
	var err error
	if bt.Whitelist, err = clean(bt.Whitelist, "whitelist"); err != nil {
		return bt, err
	}
	if bt.Blacklist, err = clean(bt.Blacklist, "blacklist"); err != nil {
		return bt, err
	}
	if bt.Ignore, err = clean(bt.Ignore, "ignorelist"); err != nil {
		return bt, err
	}
	if bt.Forwards, err = clean(bt.Forwards, "forwards"); err != nil {
		return bt, err
	}
	if len(bt.Forwards) > MaxBoxTrapperForwards {
		return bt, bad("too_many_entries", "forwards")
	}
	for _, x := range bt.Forwards {
		if !IsEmail(x) {
			return bt, bad("invalid_email", "forwards")
		}
	}
	if bt.KeepDays == 0 {
		bt.KeepDays = 15
	}
	if bt.KeepDays < 1 || bt.KeepDays > 365 {
		return bt, bad("invalid_keep_days", "keep_days")
	}
	if bt.Subject = strings.TrimSpace(bt.Subject); bt.Subject == "" {
		bt.Subject = DefaultConfirmSubject
	}
	if strings.TrimSpace(bt.Body) == "" {
		bt.Body = DefaultConfirmBody
	}
	if strings.TrimSpace(bt.BlackBody) == "" {
		bt.BlackBody = ""
	}
	v, err := Vacation{Subject: bt.Subject, Body: bt.Body}.Normalize()
	if err != nil {
		return bt, err
	}
	bt.Body = v.Body
	if bt.BlackBody != "" {
		if v, err = (Vacation{Subject: bt.Subject, Body: bt.BlackBody}).Normalize(); err != nil {
			return bt, bad("invalid_autoresponder_body", "black_body")
		}
		bt.BlackBody = v.Body
	}
	if bt.Confirm && !strings.Contains(bt.Body, "%link%") {
		return bt, bad("missing_confirm_link", "body")
	}
	return bt, nil
}

func splitSenders(list []string) (addrs, domains []string) {
	for _, x := range list {
		if strings.HasPrefix(x, "@") {
			domains = append(domains, qv(x[1:]))
		} else {
			addrs = append(addrs, qv(x))
		}
	}
	return
}

// senderTest is true for the listed senders.
func senderTest(list []string, more ...string) string {
	a, d := splitSenders(list)
	d = append(d, more...)
	var t []string
	if len(a) > 0 {
		t = append(t, "address :is :all \"from\" ["+strings.Join(a, ", ")+"]")
	}
	if len(d) > 0 {
		t = append(t, "address :is :domain \"from\" ["+strings.Join(d, ", ")+"]")
	}
	return "anyof(" + strings.Join(t, ", ") + ")"
}

func (bt BoxTrapper) sieve(mailbox string, req map[string]bool) string {
	own := mailbox[strings.LastIndex(mailbox, "@")+1:]
	var b strings.Builder
	b.WriteString("# BoxTrapper\n")
	if bt.Confirm || bt.BlackBody != "" {
		b.WriteString(senderTags(req))
	}
	if bt.Confirm {
		req["enotify"] = true
		b.WriteString("set :encodeurl \"maddr\" \"${mail}\";\n")
	}
	answer := func(kind, subject, body string) string {
		req["vacation"], req["vacation-seconds"] = true, true
		tags := strings.NewReplacer("%subject%", "${subj}", "%from%", "${name}", "%email%", "${mail}", "%mailbox%", mailbox, "%link%", bt.Link+"#${maddr}")
		text := func(s string) string { return Quote(tags.Replace(strings.ReplaceAll(s, "${", "${dl}{"))) }
		sum := sha256.Sum256([]byte(kind + "\x00" + subject + "\x00" + body))
		return fmt.Sprintf("  if not header :contains [\"X-Spam\", \"X-Spam-Flag\"] [\"Yes\", \"YES\", \"yes\"] {\n    vacation :seconds 86400 :handle %s :addresses [%s] :subject %s\n      %s;\n  }\n",
			Quote(hex.EncodeToString(sum[:8])), qv(mailbox), text(subject), text(body))
	}
	if len(bt.Ignore) > 0 {
		b.WriteString("if " + senderTest(bt.Ignore) + " {\n  discard;\n  stop;\n}\n")
	}
	if len(bt.Blacklist) > 0 {
		b.WriteString("if " + senderTest(bt.Blacklist) + " {\n")
		if bt.BlackBody != "" {
			b.WriteString(answer("black", "Re: %subject%", bt.BlackBody))
		}
		b.WriteString("  discard;\n  stop;\n}\n")
	}
	req["fileinto"], req["mailbox"] = true, true
	b.WriteString("if not " + senderTest(bt.Whitelist, Quote(own)) + " {\n")
	if bt.Confirm && bt.Link != "" {
		b.WriteString(answer("confirm", bt.Subject, bt.Body))
	}
	b.WriteString("  fileinto :create " + qv(strings.ReplaceAll(bt.Folder, "/", ".")) + ";\n  stop;\n}\n")
	for _, x := range bt.Forwards {
		if x != mailbox {
			req["copy"] = true
			b.WriteString("redirect :copy " + qv(x) + ";\n")
		}
	}
	return b.String()
}

// senderTags sets the variables the message texts use.
func senderTags(req map[string]bool) string {
	req["envelope"], req["regex"] = true, true
	return "if header :matches \"subject\" \"*\" { set \"subj\" \"${1}\"; }\n" +
		"if envelope :matches \"from\" \"*\" { set \"mail\" \"${1}\"; }\n" +
		"if address :matches \"from\" \"*\" { set \"mail\" \"${1}\"; }\n" +
		"set \"name\" \"${mail}\";\n" +
		"if header :regex \"from\" \"^[ \\\"]*([^\\\"<@]*[^\\\"<@ ])[ \\\"]*<\" { set \"name\" \"${1}\"; }\n"
}

// Script is everything the managed Sieve script of one mailbox does.
type Script struct {
	Mailbox    string
	User       string // the account, for programs mail is piped to
	Vacation   *Vacation
	Filters    []Filter // the account's global ones first
	BoxTrapper *BoxTrapper
	Plus       bool // folders for plus addressing (name+folder@domain)
}

// Generate builds the script; "" when there is nothing to do. BoxTrapper runs
// first (a quarantined message gets no autoresponse and no filter), then the
// filters, the autoresponder and the plus folders.
func (sc Script) Generate() (string, error) {
	mailbox, bt, plus := sc.Mailbox, sc.BoxTrapper, sc.Plus
	if !IsEmail(mailbox) {
		return "", bad("invalid_email", "email")
	}
	if len(sc.Filters) > MaxFilters {
		return "", bad("too_many_filters", "rules")
	}
	var nv *Vacation
	if sc.Vacation != nil {
		v, err := sc.Vacation.Normalize()
		if err != nil {
			return "", err
		}
		nv = &v
	}
	nr := make([]Filter, 0, len(sc.Filters))
	for _, f := range sc.Filters {
		x, err := f.Normalize()
		if err != nil {
			return "", err
		}
		nr = append(nr, x)
	}
	var nbt *BoxTrapper
	if bt != nil && bt.Enabled {
		x, err := bt.Normalize()
		if err != nil {
			return "", err
		}
		nbt = &x
	}
	if nv == nil && len(nr) == 0 && nbt == nil && !plus {
		return "", nil
	}
	req := map[string]bool{"variables": true}
	var body strings.Builder
	if nbt != nil {
		body.WriteString(nbt.sieve(mailbox, req))
	}
	for i, f := range nr {
		body.WriteString(f.sieve(i+1, sc.User, req))
	}
	if nv != nil {
		body.WriteString(nv.sieve(mailbox, req))
	}
	if plus {
		// the sender chooses the name: only plain, short ones become a folder
		req["envelope"], req["fileinto"], req["mailbox"], req["regex"], req["subaddress"], req["variables"] = true, true, true, true, true, true
		body.WriteString("# plus addressing\nif allof(string :is \"${fin}${done}\" \"\", envelope :detail :regex \"to\" \"^([A-Za-z0-9_-]{1,40})$\") {\n  fileinto :create \"${1}\";\n  stop;\n}\n")
	}
	var b strings.Builder
	b.WriteString("# Managed by xPanel (autoresponder + filters for " + comment(mailbox) + ").\n# Changes made here are overwritten.\n")
	var names []string
	for _, n := range []string{"body", "comparator-i;ascii-numeric", "copy", "date", "enotify", "envelope", "fileinto", "mailbox", "regex", "reject", "relational", "subaddress", "vacation",
		"vacation-seconds", "variables"} {
		if req[n] {
			names = append(names, Quote(n))
		}
	}
	b.WriteString("require [" + strings.Join(names, ", ") + "];\n\nset \"dl\" \"$\";\n")
	b.WriteString(body.String())
	return b.String(), nil
}

// sieve renders the autoresponder.
func (v Vacation) sieve(mailbox string, req map[string]bool) string {
	req["vacation"], req["vacation-seconds"] = true, true
	conds := []string{`string :is "${lost}" ""`, `not header :contains ["X-Spam", "X-Spam-Flag"] ["Yes", "YES", "yes"]`}
	for _, x := range [][2]string{{"ge", v.Start}, {"le", v.End}} {
		if x[1] == "" {
			continue
		}
		req["date"], req["relational"] = true, true
		if len(x[1]) == 10 {
			conds = append(conds, `currentdate :value "`+x[0]+`" "date" `+Quote(x[1]))
		} else { // compared as text: 2026-01-31T10:00:59Z is before 2026-01-31T10:01
			conds = append(conds, `currentdate :zone "+0000" :value "`+x[0]+`" "iso8601" `+Quote(strings.TrimSuffix(x[1], "Z")))
		}
	}
	var b strings.Builder
	b.WriteString("# autoresponder\n")
	tags := strings.NewReplacer("%subject%", "${subj}", "%from%", "${name}", "%email%", "${mail}")
	text := func(s string) string {
		return Quote(tags.Replace(strings.ReplaceAll(s, "${", "${dl}{")))
	}
	if all := v.Subject + v.Body; strings.Contains(all, "%") {
		b.WriteString(senderTags(req))
	}
	from := ""
	if v.From != "" {
		a := v.From
		if !strings.Contains(a, "@") {
			a = (&mail.Address{Name: a, Address: mailbox}).String()
		}
		from = " :from " + qv(a)
	}
	body, mime := text(v.Body), ""
	if v.HTML {
		mime = " :mime"
		body = text("MIME-Version: 1.0\nContent-Type: text/html; charset=utf-8\n\n" + v.Body)
	}
	// the tags change the text from sender to sender: a fixed handle keeps the
	// interval, a new text starts it again
	sum := sha256.Sum256([]byte(v.Subject + "\x00" + v.Body + "\x00" + v.From))
	fmt.Fprintf(&b, "if allof(%s) {\n  vacation :seconds %d :handle %s :addresses [%s]%s :subject %s%s\n    %s;\n}\n",
		strings.Join(conds, ",\n         "), v.Hours*3600, Quote(hex.EncodeToString(sum[:8])), qv(mailbox), from, text(v.Subject), mime, body)
	return b.String()
}
