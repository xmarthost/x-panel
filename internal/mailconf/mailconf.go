// SPDX-License-Identifier: Apache-2.0

// Package mailconf turns the mail settings of the panel into the files and
// parameters of Postfix and Rspamd. It only renders; the agent applies.
package mailconf

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/validate"
)

// Route: mail of a domain leaves from its own address or with its own name.
type Route struct {
	Domain string `json:"domain"`
	IP     string `json:"ip"`   // "" = the main address
	Helo   string `json:"helo"` // "" = the server's name
}

type Param struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Conf is every setting. The zero value is not the default; the panel fills it.
type Conf struct {
	Hostname string   `json:"hostname"`
	OwnIPs   []string `json:"own_ips"`

	// what is accepted
	RejectScore    int    `json:"reject_score"` // 0 = never by score
	Dictionary     bool   `json:"dictionary"`   // slow down and drop who guesses addresses
	BlockHostname  bool   `json:"block_hostname"`
	ConnRate       int    `json:"conn_rate"` // connections per minute and address, 0 = no limit
	RequireHelo    bool   `json:"require_helo"`
	HeloNotOurs    bool   `json:"helo_not_ours"`    // refuse our own name or address as a greeting
	HeloNotLocal   bool   `json:"helo_not_local"`   // refuse a hosted domain as a greeting
	HeloSyntax     bool   `json:"helo_syntax"`      // refuse a greeting that is no full name
	DelaySeconds   int    `json:"delay_seconds"`    // for unknown servers
	DKIMVerify     bool   `json:"dkim_verify"`      //
	DKIMReject     bool   `json:"dkim_reject"`      //
	RcptLimit      int    `json:"rcpt_limit"`       // 0 = default of the mail server
	SenderDomain   bool   `json:"sender_domain"`    // the sender's domain must exist
	SenderCallout  bool   `json:"sender_callout"`   // ask the sender's server for the address
	Attachments    bool   `json:"attachments"`      // refuse dangerous attachments
	SpamPrefix     string `json:"spam_prefix"`      // "" = leave the subject alone
	ScanFailAccept bool   `json:"scan_fail_accept"` // deliver when the scanner does not answer
	Virus          bool   `json:"virus"`
	ClamSocket     string `json:"clam_socket"`

	// lists
	BlockIPs       []string `json:"block_ips"`
	TrustIPs       []string `json:"trust_ips"`        // may do everything, relay as well
	NoSpamCheck    []string `json:"no_spam_check"`    // only the recipient is checked
	NoCallout      []string `json:"no_callout"`       //
	BackupMX       []string `json:"backup_mx"`        // no connection limits
	BlockDomains   []string `json:"block_domains"`    // sender domains
	BlockCountries []string `json:"block_countries"`  // two letters
	RBLs           []string `json:"rbls"`             // DNS zones
	RBLSkip        []string `json:"rbl_skip"`         //
	RBLNeighbours  bool     `json:"rbl_neighbours"`   // skip servers of our own network
	RBLSkipTrusted bool     `json:"rbl_skip_trusted"` // skip the trusted hosts of greylisting
	RBLSkipKnown   bool     `json:"rbl_skip_known"`   // skip the big providers

	// greylisting
	GreyOn       bool     `json:"grey_on"`
	GreyDelay    int      `json:"grey_delay"`    // minutes
	GreyExpire   int      `json:"grey_expire"`   // hours
	GreySPF      bool     `json:"grey_spf"`      // not for senders with a valid SPF record
	GreyTrusted  []string `json:"grey_trusted"`  // addresses
	GreyKnown    []string `json:"grey_known"`    // networks of big providers
	DelayTrusted bool     `json:"delay_trusted"` // delay them too
	DelayKnown   bool     `json:"delay_known"`

	// what leaves
	Routes        []Route `json:"routes"`
	MainHelo      string  `json:"main_helo"` // "" = the hostname
	Smarthost     string  `json:"smarthost"` // host or host:port
	SmarthostUser string  `json:"smarthost_user"`
	SmarthostPass string  `json:"smarthost_pass"`
	OutScore      int     `json:"out_score"` // refuse own mail from this score on, 0 = never
	ARC           bool    `json:"arc"`
	SRS           bool    `json:"srs"`
	SRSPort       int     `json:"srs_port"`
	LoginHeader   bool    `json:"login_header"`
	LineLimit     int     `json:"line_limit"`
	NoPipelining  bool    `json:"no_pipelining"`

	// protocol, queue
	DSN          bool   `json:"dsn"`
	SMTPUTF8     bool   `json:"smtputf8"`
	WeakCiphers  bool   `json:"weak_ciphers"`
	SecureAuth   bool   `json:"secure_auth"`
	MinTLS       string `json:"min_tls"` // 1.0 | 1.1 | 1.2 | 1.3
	Ciphers      string `json:"ciphers"` // "" = built in
	MessageMB    int    `json:"message_mb"`
	QueueDays    int    `json:"queue_days"`
	RetryMinutes int    `json:"retry_minutes"`

	// accounts
	Suspended       []string       `json:"suspended"`        // their mail domains
	SuspendedAction string         `json:"suspended_action"` // deliver | discard | block | queue
	HourlyDefault   int            `json:"hourly_default"`   // recipients per domain and hour, 0 = no limit
	Hourly          map[string]int `json:"hourly"`           // domains with their own limit; 0 = none
	HourlyPercent   int            `json:"hourly_percent"`   // queue up to this share of the limit, then refuse
	OutStop         []Sender       `json:"out_stop"`         // accounts that may not send
	OutHold         []Sender       `json:"out_hold"`         // accounts whose mail waits in the queue

	Extra []Param             `json:"extra"` // the advanced editor
	Rules map[string]OwnRules `json:"rules"` // by stage: connect | helo | mail | rcpt | data | end
}

// Sender is an account with its mail domains.
type Sender struct {
	User    string   `json:"user"`
	Domains []string `json:"domains"`
}

var reSender = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// senders are the names the mail filter looks for: the domains, and the
// address programs of the account send with when they name none.
func senders(l []Sender, host string) map[string]bool {
	out := map[string]bool{}
	for _, x := range l {
		out[x.User+"@"+strings.ToLower(host)] = true
		for _, d := range x.Domains {
			out[d] = true
		}
	}
	return out
}

// OwnRules stand before and after the rules of the panel.
type OwnRules struct {
	Begin []string `json:"begin"`
	End   []string `json:"end"`
}

// Stages of a delivery with the parameter that holds their rules.
var Stages = [][2]string{{"connect", "smtpd_client_restrictions"}, {"helo", "smtpd_helo_restrictions"}, {"mail", "smtpd_sender_restrictions"},
	{"rcpt", "smtpd_recipient_restrictions"}, {"data", "smtpd_data_restrictions"}, {"end", "smtpd_end_of_data_restrictions"}}

// RuleWords are the rules without an argument. All of them only refuse: an
// own rule can never open the server for relaying or read a file.
var RuleWords = []string{"reject_unknown_client_hostname", "reject_unknown_reverse_client_hostname", "reject_invalid_helo_hostname", "reject_non_fqdn_helo_hostname", "reject_unknown_helo_hostname",
	"reject_non_fqdn_sender", "reject_unknown_sender_domain", "reject_unlisted_sender", "reject_unverified_sender", "reject_non_fqdn_recipient", "reject_unknown_recipient_domain",
	"reject_unlisted_recipient", "reject_unauth_pipelining", "reject_multi_recipient_bounce", "reject_plaintext_session"}

// RuleLists take the zone of a DNS list.
var RuleLists = []string{"reject_rbl_client", "reject_rhsbl_client", "reject_rhsbl_reverse_client", "reject_rhsbl_helo", "reject_rhsbl_sender", "reject_rhsbl_recipient"}

// RuleOK tells whether an own rule is allowed.
func RuleOK(rule string) bool {
	f := strings.Split(rule, " ")
	if f[0] == "warn_if_reject" {
		f = f[1:]
	}
	switch {
	case len(f) == 1:
		return slices.Contains(RuleWords, f[0])
	case len(f) == 2 && f[0] == "sleep" && len(f) == len(strings.Split(rule, " ")):
		n, err := strconv.Atoi(f[1])
		return err == nil && n >= 1 && n <= 30 && strconv.Itoa(n) == f[1]
	case len(f) == 2:
		return slices.Contains(RuleLists, f[0]) && reRBL.MatchString(f[1]) && strings.Contains(f[1], ".")
	}
	return false
}

// CheckRules names the first rule or stage that is not allowed.
func CheckRules(r map[string]OwnRules) string {
	for stage, x := range r {
		if !slices.ContainsFunc(Stages, func(s [2]string) bool { return s[0] == stage }) {
			return stage
		}
		for _, v := range slices.Concat(x.Begin, x.End) {
			if !RuleOK(v) {
				return v
			}
		}
		if len(x.Begin)+len(x.End) > 50 {
			return stage
		}
	}
	return ""
}

// Paths tells where things are on this server.
type Paths struct {
	MapType string // lmdb | hash
	Dir     string // /etc/postfix/xpanel
	Rspamd  string // /etc/rspamd
	Rules   string // /etc/rspamd/xpanel.d
	DKIMDir string
	DKIMSel string
	Lists   string // transport table of the mailing lists, "" = none
}

// File is one file to write. Map: postmap has to run on it.
type File struct {
	Path   string
	Body   string
	Map    bool
	Secret bool
}

// Out is the result. An empty parameter means "back to the built-in default".
type Out struct {
	Params   []Param
	Services []Service // transports of their own in master.cf
	Files    []File
}

type Service struct {
	Name, IP, Helo string
}

// ServicePrefix marks the transports the panel owns.
const ServicePrefix = "xpout"

const mark = "# Managed by xPanel. Changes are overwritten.\n"

var (
	reRBL      = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,250}[a-z0-9])?$`)
	reCiphers  = regexp.MustCompile(`^[A-Za-z0-9:!+@=_-]+$`)
	reHostPort = regexp.MustCompile(`^([A-Za-z0-9.-]{1,253}|\[[0-9a-fA-F:.]{2,45}\])(:[0-9]{1,5})?$`)
	reParam    = regexp.MustCompile(`^[a-z][a-z0-9_]{2,60}$`)
	reCountry  = regexp.MustCompile(`^[A-Z]{2}$`)
)

// Dangerous are the attachment types refused by the filter.
var Dangerous = []string{"ade", "adp", "bat", "chm", "cmd", "com", "cpl", "exe", "hta", "ins", "isp", "jar", "jse", "lib", "lnk", "mde", "msc", "msi", "msp", "mst",
	"pif", "ps1", "scr", "sct", "shb", "sys", "vb", "vbe", "vbs", "vxd", "wsc", "wsf", "wsh"}

// Err names the field that is wrong.
type Err struct{ Field, Msg string }

func (e *Err) Error() string { return e.Field + ": " + e.Msg }

// Net normalizes an address or a network.
func Net(s string) (string, error) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil && a.Zone() == "" {
		return a.Unmap().String(), nil
	}
	p, err := netip.ParsePrefix(s)
	if err != nil || p.Bits() == 0 {
		return "", fmt.Errorf("%q is not an address or network", s)
	}
	return p.Masked().String(), nil
}

// PostfixMayChange tells whether the advanced editor may set a parameter.
// Names that point to programs, folders or tables could run code as root or
// open files, and the ones the panel writes itself would be lost.
func PostfixMayChange(name string) bool {
	if !reParam.MatchString(name) {
		return false
	}
	for _, bad := range []string{"directory", "command", "program", "path", "_maps", "database", "_file", "_owner", "privs", "environment", "milter", "sasl_type", "_group", "CAfile", "CApath", "restrictions", "access", "service_name", "transport", "_checks", "mynetworks", "config", "shlib", "random"} {
		if strings.Contains(name, bad) {
			return false
		}
	}
	for _, own := range Managed {
		if name == own {
			return false
		}
	}
	for _, p := range []string{"smtp_", "smtpd_", "lmtp_", "tls_", "bounce_", "address_verify_", "anvil_", "header_", "body_", "message_", "qmgr_", "queue_", "default_destination_", "default_process_limit", "initial_destination_", "minimal_backoff_time", "in_flow_delay", "smtputf8_", "local_destination_", "virtual_destination_", "delay_", "ipc_", "line_length_limit", "hopcount_limit", "strict_", "swap_bangpath", "disable_", "maximal_backoff_time", "notify_classes", "soft_bounce"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

var (
	reInt  = regexp.MustCompile(`^[0-9]{1,10}$`)
	reTime = regexp.MustCompile(`^[0-9]{1,8}[smhdw]$`)
)

// ValueFits compares a value with the kind of the built-in one. Postfix itself
// finds a wrong number only when a program starts, and then no mail moves.
func ValueFits(def, v string) bool {
	switch {
	case strings.Contains(def, "unknown parameter"):
		return false
	case def == "yes" || def == "no":
		return v == "yes" || v == "no"
	case reTime.MatchString(def):
		return reTime.MatchString(v) || reInt.MatchString(v)
	case reInt.MatchString(def):
		n, err := strconv.ParseInt(v, 10, 32)
		return err == nil && n >= 0 && reInt.MatchString(v)
	}
	return true
}

// Managed are the parameters this package sets.
var Managed = []string{"smtpd_data_restrictions", "smtpd_end_of_data_restrictions", "parent_domain_matches_subdomains", "mynetworks", "smtpd_client_restrictions", "smtpd_helo_required", "smtpd_helo_restrictions", "smtpd_sender_restrictions", "smtpd_recipient_restrictions",
	"smtpd_soft_error_limit", "smtpd_hard_error_limit", "smtpd_client_connection_rate_limit", "smtpd_client_event_limit_exceptions", "smtpd_recipient_limit",
	"sender_dependent_default_transport_maps", "smtp_helo_name", "mime_header_checks", "relayhost", "smtp_sasl_auth_enable", "smtp_sasl_password_maps", "smtp_sasl_security_options",
	"smtp_sasl_tls_security_options", "smtpd_sasl_authenticated_header", "smtputf8_enable", "smtpd_discard_ehlo_keywords", "smtp_discard_ehlo_keywords", "smtp_line_length_limit",
	"milter_default_action", "message_size_limit", "maximal_queue_lifetime", "bounce_queue_lifetime", "minimal_backoff_time", "queue_run_delay", "smtpd_tls_auth_only", "smtpd_tls_protocols", "smtpd_tls_mandatory_protocols",
	"smtpd_tls_ciphers", "smtpd_tls_mandatory_ciphers", "tls_high_cipherlist", "transport_maps", "sender_canonical_maps", "sender_canonical_classes", "recipient_canonical_maps", "recipient_canonical_classes"}

// RecipientBase are the checks every installation has (installer and agent write the same).
func RecipientBase(mapType, dir string) string {
	m := " " + mapType + ":" + dir + "/"
	return "check_recipient_access" + m + "vreject,check_recipient_access" + m + "vnorecv,check_sasl_access" + m + "vnosend,check_recipient_access" + m +
		"vdefault,permit_mynetworks,permit_sasl_authenticated,reject_unauth_destination"
}

// Check refuses values that would break a file or mean something else in it.
func (c *Conf) Check() error {
	if validate.Domain(c.Hostname) != nil {
		return &Err{"hostname", c.Hostname}
	}
	for f, l := range map[string]*[]string{"own_ips": &c.OwnIPs, "block_ips": &c.BlockIPs, "trust_ips": &c.TrustIPs, "no_spam_check": &c.NoSpamCheck, "no_callout": &c.NoCallout,
		"rbl_skip": &c.RBLSkip, "grey_trusted": &c.GreyTrusted, "grey_known": &c.GreyKnown} {
		if len(*l) > 5000 {
			return &Err{f, "too many entries"}
		}
		out := make([]string, 0, len(*l))
		for _, x := range *l {
			n, err := Net(x)
			if err != nil {
				return &Err{f, err.Error()}
			}
			out = append(out, n)
		}
		*l = out
	}
	for _, x := range c.BackupMX {
		if _, err := Net(x); err != nil && validate.Domain(strings.TrimPrefix(x, ".")) != nil {
			return &Err{"backup_mx", x}
		}
	}
	for f, l := range map[string][]string{"block_domains": c.BlockDomains, "suspended": c.Suspended} {
		for _, x := range l {
			if validate.Domain(strings.TrimPrefix(x, "*.")) != nil {
				return &Err{f, x}
			}
		}
	}
	for _, x := range c.RBLs {
		if !reRBL.MatchString(x) || !strings.Contains(x, ".") {
			return &Err{"rbls", x}
		}
	}
	for _, x := range c.BlockCountries {
		if !reCountry.MatchString(x) {
			return &Err{"block_countries", x}
		}
	}
	for _, r := range c.Routes {
		a, err := netip.ParseAddr(r.IP)
		if validate.Domain(r.Domain) != nil || r.IP != "" && (err != nil || a.Zone() != "") || r.Helo != "" && validate.Domain(r.Helo) != nil {
			return &Err{"routes", r.Domain}
		}
	}
	for _, x := range slices.Concat(c.OutStop, c.OutHold) {
		if !reSender.MatchString(x.User) || slices.ContainsFunc(x.Domains, func(d string) bool { return validate.Domain(d) != nil }) {
			return &Err{"senders", x.User}
		}
	}
	for d := range c.Hourly {
		if validate.Domain(d) != nil {
			return &Err{"hourly", d}
		}
	}
	if c.MainHelo != "" && validate.Domain(c.MainHelo) != nil {
		return &Err{"main_helo", c.MainHelo}
	}
	if c.Smarthost != "" && !reHostPort.MatchString(c.Smarthost) {
		return &Err{"smarthost", c.Smarthost}
	}
	if strings.ContainsAny(c.SmarthostUser+c.SmarthostPass, "\r\n\x00") || strings.ContainsAny(c.SmarthostUser, ": \t") || c.SmarthostPass != strings.TrimSpace(c.SmarthostPass) {
		return &Err{"smarthost_user", "not allowed"}
	}
	if len(c.SpamPrefix) > 60 || strings.ContainsFunc(c.SpamPrefix, func(r rune) bool { return r < 32 || r == '"' || r == '\\' || r == '%' }) {
		return &Err{"spam_prefix", "not allowed"}
	}
	if c.Ciphers != "" && (len(c.Ciphers) > 2000 || !reCiphers.MatchString(c.Ciphers)) {
		return &Err{"ciphers", "not allowed"}
	}
	if !slices.Contains([]string{"1.0", "1.1", "1.2", "1.3"}, c.MinTLS) {
		return &Err{"min_tls", c.MinTLS}
	}
	if !slices.Contains([]string{"deliver", "discard", "block", "queue"}, c.SuspendedAction) {
		return &Err{"suspended_action", c.SuspendedAction}
	}
	if c.ClamSocket != "" && !strings.HasPrefix(c.ClamSocket, "/") {
		return &Err{"clam_socket", c.ClamSocket}
	}
	for f, r := range map[string][3]int{"reject_score": {c.RejectScore, 0, 100}, "conn_rate": {c.ConnRate, 0, 100000}, "delay_seconds": {c.DelaySeconds, 0, 30}, "rcpt_limit": {c.RcptLimit, 0, 10000},
		"grey_delay": {c.GreyDelay, 1, 240}, "grey_expire": {c.GreyExpire, 1, 2160}, "out_score": {c.OutScore, 0, 100}, "line_limit": {c.LineLimit, 0, 1000000}, "message_mb": {c.MessageMB, 1, 2000},
		"queue_days": {c.QueueDays, 1, 100}, "retry_minutes": {c.RetryMinutes, 1, 1440}, "hourly_default": {c.HourlyDefault, 0, 1000000}, "hourly_percent": {c.HourlyPercent, 100, 10000}, "srs_port": {c.SRSPort, 0, 65535}} {
		if r[0] < r[1] || r[0] > r[2] {
			return &Err{f, "out of range"}
		}
	}
	if c.SRS && c.SRSPort == 0 {
		return &Err{"srs_port", "missing"}
	}
	for _, p := range c.Extra {
		if !PostfixMayChange(p.Name) || len(p.Value) > 1000 || strings.ContainsAny(p.Value, "\r\n\x00") {
			return &Err{"extra", p.Name}
		}
	}
	if bad := CheckRules(c.Rules); bad != "" {
		return &Err{"rules", bad}
	}
	return nil
}

func yes(b bool) string { return map[bool]string{true: "yes", false: "no"}[b] }

// table renders "key value" lines, sorted and without doubles.
func table(lines []string) string {
	l := slices.Clone(lines)
	slices.Sort(l)
	return mark + strings.Join(append(slices.Compact(l), ""), "\n")
}

func each(l []string, f func(string) string) []string {
	out := make([]string, 0, len(l))
	for _, x := range l {
		out = append(out, f(x))
	}
	return out
}

// Neighbours is the network around an address: /24 or /48.
func Neighbours(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	bits := 24
	if a.Is6() {
		bits = 48
	}
	p, _ := a.Prefix(bits)
	return p.String()
}

// Render makes everything out of a checked configuration.
func Render(c *Conf, p Paths) Out {
	var o Out
	set := func(name, value string) {
		for _, st := range Stages {
			if own := c.Rules[st[0]]; st[1] == name {
				l := slices.Clone(own.Begin)
				if value != "" {
					l = append(l, value)
				}
				value = strings.Join(append(l, own.End...), ",")
			}
		}
		o.Params = append(o.Params, Param{name, value})
	}
	num := func(name string, n int, def string) {
		if n == 0 {
			set(name, def)
		} else {
			set(name, strconv.Itoa(n))
		}
	}
	file := func(name string, lines []string) string { // a hash/lmdb table
		o.Files = append(o.Files, File{Path: p.Dir + "/" + name, Body: table(lines), Map: true})
		return p.MapType + ":" + p.Dir + "/" + name
	}
	cidr := func(name string, nets []string, act string) string {
		o.Files = append(o.Files, File{Path: p.Dir + "/" + name, Body: table(each(nets, func(n string) string { return n + " " + act }))})
		return "cidr:" + p.Dir + "/" + name
	}

	// "example.com" in a table means only that name, ".example.com" the names below it
	set("parent_domain_matches_subdomains", "debug_peer_list,fast_flush_domains,mynetworks,permit_mx_backup_networks,qmqpd_authorized_clients,relay_domains")

	// ---- who may connect
	trusted := slices.Concat(c.TrustIPs, c.NoSpamCheck)
	blockMap := cidr("client_block", c.BlockIPs, "REJECT Your server is blocked here")
	trustMap := cidr("client_trust", trusted, "OK")
	skip := slices.Clone(c.RBLSkip)
	if c.RBLNeighbours {
		for _, ip := range c.OwnIPs {
			if n := Neighbours(ip); n != "" {
				skip = append(skip, n)
			}
		}
	}
	if c.RBLSkipTrusted {
		skip = append(skip, c.GreyTrusted...)
	}
	if c.RBLSkipKnown {
		skip = append(skip, c.GreyKnown...)
	}
	rblMap := cidr("rbl_skip", skip, "OK")
	quick := []string{}
	if !c.DelayTrusted {
		quick = append(quick, c.GreyTrusted...)
	}
	if !c.DelayKnown {
		quick = append(quick, c.GreyKnown...)
	}
	for _, x := range c.BackupMX {
		if n, err := Net(x); err == nil {
			quick = append(quick, n)
		}
	}
	const permit = "permit_mynetworks,permit_sasl_authenticated"
	client := []string{"check_client_access " + blockMap, permit, "check_client_access " + trustMap}
	if len(c.RBLs) > 0 {
		// the delay comes last, so a list that lets a server through early only skips the delay
		for _, z := range c.RBLs {
			client = append(client, "reject_rbl_client "+z)
		}
		client = slices.Insert(client, 3, "check_client_access "+rblMap)
	}
	set("smtpd_client_restrictions", strings.Join(client, ","))

	helo := []string{permit, "check_client_access " + trustMap}
	if c.HeloSyntax {
		helo = append(helo, "reject_invalid_helo_hostname", "reject_non_fqdn_helo_hostname")
	}
	heloOwn := []string{c.Hostname + " REJECT This is our own name"}
	for _, ip := range c.OwnIPs {
		lit := ip
		if strings.Contains(ip, ":") {
			lit = "ipv6:" + ip
		}
		heloOwn = append(heloOwn, "["+lit+"] REJECT This is our own address", ip+" REJECT This is our own address")
	}
	if m := file("helo_own", heloOwn); c.HeloNotOurs {
		helo = append(helo, "check_helo_access "+m)
	}
	if c.HeloNotLocal {
		helo = append(helo, "check_helo_access "+p.MapType+":"+p.Dir+"/helo_local") // the agent writes it with the list of mail domains
	}
	set("smtpd_helo_required", yes(c.RequireHelo))
	set("smtpd_helo_restrictions", strings.Join(helo, ","))

	bad := []string{}
	for _, d := range c.BlockDomains {
		bad = append(bad, strings.TrimPrefix(d, "*")+" REJECT Mail from this domain is not accepted") // "*.d" = the subdomains, ".d" for Postfix
	}
	sender := []string{permit, "check_sender_access " + file("sender_block", bad), "check_client_access " + trustMap}
	if c.SenderDomain {
		sender = append(sender, "reject_non_fqdn_sender", "reject_unknown_sender_domain")
	}
	callMap := cidr("no_callout", c.NoCallout, "OK")
	if c.SenderCallout {
		sender = append(sender, "check_client_access "+callMap, "reject_unverified_sender")
	}
	set("smtpd_sender_restrictions", strings.Join(sender, ","))

	rcpt := RecipientBase(p.MapType, p.Dir)
	if m := file("rcpt_host", []string{c.Hostname + " REJECT No mail is accepted for the name of this server"}); c.BlockHostname {
		if c.SRS { // bounces of forwarded mail come back to rewritten addresses at the hostname
			o.Files = append(o.Files, File{Path: p.Dir + "/rcpt_srs", Body: mark + "/^SRS[01]=/ OK\n"})
			rcpt += ",check_recipient_access regexp:" + p.Dir + "/rcpt_srs"
		}
		rcpt += ",check_recipient_access " + m
	}
	quickMap := cidr("no_delay", quick, "OK")
	if c.DelaySeconds > 0 {
		rcpt += ",check_client_access " + trustMap + ",check_client_access " + quickMap + ",sleep " + strconv.Itoa(c.DelaySeconds) + ",reject_unauth_pipelining"
	}
	set("smtpd_recipient_restrictions", rcpt)
	set("smtpd_data_restrictions", "")
	set("smtpd_end_of_data_restrictions", "")

	if c.Dictionary {
		set("smtpd_soft_error_limit", "4")
		set("smtpd_hard_error_limit", "10")
	} else {
		set("smtpd_soft_error_limit", "")
		set("smtpd_hard_error_limit", "")
	}
	num("smtpd_client_connection_rate_limit", c.ConnRate, "")
	set("smtpd_client_event_limit_exceptions", strings.Join(append([]string{"$mynetworks"}, slices.Concat(trusted, c.BackupMX)...), ", "))
	num("smtpd_recipient_limit", c.RcptLimit, "")
	if len(c.TrustIPs) > 0 {
		nets := []string{"127.0.0.0/8", "[::1]/128"}
		for _, x := range slices.Concat(c.OwnIPs, c.TrustIPs) {
			ip, bits, has := strings.Cut(x, "/")
			if strings.Contains(ip, ":") {
				ip = "[" + ip + "]"
			}
			if has {
				ip += "/" + bits
			}
			nets = append(nets, ip)
		}
		set("mynetworks", strings.Join(nets, ", "))
	} else {
		set("mynetworks", "")
	}

	// ---- content
	if c.Attachments {
		o.Files = append(o.Files, File{Path: p.Dir + "/mime_checks", Body: mark +
			`/^[[:space:]]*Content-(Disposition|Type):.*name[[:space:]]*\*?[0-9]*\*?[[:space:]]*=[[:space:]]*"?[^;"]*\.(` + strings.Join(Dangerous, "|") + `)(\?=)?"?[[:space:]]*(;|$)/ REJECT Attachments of this type are not accepted` + "\n"})
		set("mime_header_checks", "regexp:"+p.Dir+"/mime_checks")
	} else {
		set("mime_header_checks", "")
	}
	set("milter_default_action", map[bool]string{true: "accept", false: "tempfail"}[c.ScanFailAccept])

	// ---- what leaves
	senders, seen := []string{}, map[string]string{}
	for _, r := range c.Routes {
		if r.IP == "" && r.Helo == "" {
			continue
		}
		k := r.IP + " " + r.Helo
		n := seen[k]
		if n == "" {
			n = ServicePrefix + strconv.Itoa(len(seen)+1)
			seen[k] = n
			o.Services = append(o.Services, Service{n, r.IP, r.Helo})
		}
		senders = append(senders, "@"+r.Domain+" "+n+":")
	}
	m := file("sender_route", senders)
	if len(senders) == 0 {
		m = ""
	}
	set("sender_dependent_default_transport_maps", m)
	set("smtp_helo_name", c.MainHelo)
	if c.Smarthost != "" {
		host, port := c.Smarthost, ""
		if i := strings.LastIndex(host, ":"); i > strings.LastIndex(host, "]") {
			host, port = host[:i], host[i:]
		}
		if strings.HasPrefix(host, "[") {
			host = "[ipv6:" + strings.TrimPrefix(host, "[")
		} else {
			host = "[" + host + "]"
		}
		set("relayhost", host+port)
		if c.SmarthostUser != "" {
			o.Files = append(o.Files, File{Path: p.Dir + "/relay_login", Body: mark + host + port + " " + c.SmarthostUser + ":" + c.SmarthostPass + "\n", Map: true, Secret: true})
			set("smtp_sasl_auth_enable", "yes")
			set("smtp_sasl_password_maps", p.MapType+":"+p.Dir+"/relay_login")
			set("smtp_sasl_security_options", "noanonymous,noplaintext") // the password goes out only
			set("smtp_sasl_tls_security_options", "noanonymous")         // over an encrypted connection
		}
	} else {
		set("relayhost", "")
	}
	if c.Smarthost == "" || c.SmarthostUser == "" {
		for _, k := range []string{"smtp_sasl_auth_enable", "smtp_sasl_password_maps", "smtp_sasl_security_options", "smtp_sasl_tls_security_options"} {
			set(k, "")
		}
	}
	if c.SRS {
		at := "socketmap:inet:127.0.0.1:" + strconv.Itoa(c.SRSPort) + ":"
		set("sender_canonical_maps", at+"forward")
		set("sender_canonical_classes", "envelope_sender")
		set("recipient_canonical_maps", at+"back")
		set("recipient_canonical_classes", "envelope_recipient")
	} else {
		for _, k := range []string{"sender_canonical_maps", "sender_canonical_classes", "recipient_canonical_maps", "recipient_canonical_classes"} {
			set(k, "")
		}
	}
	set("smtpd_sasl_authenticated_header", yes(c.LoginHeader))
	num("smtp_line_length_limit", c.LineLimit, "")
	set("smtp_discard_ehlo_keywords", map[bool]string{true: "pipelining", false: ""}[c.NoPipelining])

	// ---- protocol and queue
	set("smtputf8_enable", yes(c.SMTPUTF8))
	set("smtpd_discard_ehlo_keywords", map[bool]string{true: "", false: "dsn, silent-discard"}[c.DSN])
	set("smtpd_tls_auth_only", yes(c.SecureAuth))
	off := []string{"!SSLv2", "!SSLv3"}
	for _, v := range [][2]string{{"1.0", "!TLSv1"}, {"1.1", "!TLSv1.1"}, {"1.2", "!TLSv1.2"}} {
		if v[0] < c.MinTLS {
			off = append(off, v[1])
		}
	}
	set("smtpd_tls_protocols", strings.Join(off, ", "))
	set("smtpd_tls_mandatory_protocols", strings.Join(off, ", "))
	level := map[bool]string{true: "low", false: "medium"}[c.WeakCiphers]
	if c.Ciphers != "" {
		level = "high"
	}
	set("smtpd_tls_ciphers", level)
	set("smtpd_tls_mandatory_ciphers", level)
	set("tls_high_cipherlist", c.Ciphers)
	set("message_size_limit", strconv.Itoa(c.MessageMB*1048576))
	set("maximal_queue_lifetime", strconv.Itoa(c.QueueDays)+"d")
	set("bounce_queue_lifetime", strconv.Itoa(c.QueueDays)+"d")
	set("minimal_backoff_time", strconv.Itoa(c.RetryMinutes)+"m")
	set("queue_run_delay", strconv.Itoa(min(c.RetryMinutes, 5))+"m")

	// ---- accounts that may not send: their programs cannot hand mail over either
	submit := ""
	if len(c.OutStop) > 0 {
		for _, x := range c.OutStop {
			submit += "!" + x.User + ","
		}
		submit += "static:anyone"
	}
	set("authorized_submit_users", submit)

	// ---- suspended accounts
	act := map[string]string{"discard": "discard:", "block": "error:5.2.1 This mailbox is suspended", "queue": "retry:4.2.1 This mailbox is suspended"}[c.SuspendedAction]
	hold := []string{}
	if act != "" {
		hold = each(c.Suspended, func(d string) string { return d + " " + act })
	}
	tm := file("suspended", hold)
	if p.Lists != "" {
		tm += "," + p.MapType + ":" + p.Lists
	}
	set("transport_maps", tm)

	o.Params = append(o.Params, c.Extra...)
	c.rspamd(&o, p)
	return o
}

func (c *Conf) rspamd(o *Out, p Paths) {
	add := func(path, body string) { o.Files = append(o.Files, File{Path: path, Body: mark + body}) }
	loc := p.Rspamd + "/local.d/"
	reject := "null"
	if c.RejectScore > 0 {
		reject = strconv.Itoa(c.RejectScore)
	}
	grey := "4"
	if !c.GreyOn {
		grey = "null"
	}
	hold := ""
	if len(c.OutHold) > 0 { // rspamd knows the action only when it is named here
		hold = "quarantine = { flags = [\"no_threshold\"]; };\n"
	}
	add(loc+"actions.conf", "reject = "+reject+";\nadd_header = 6;\ngreylist = "+grey+";\n"+hold)
	add(loc+"greylist.conf", fmt.Sprintf("enabled = %t;\ntimeout = %dmin;\nexpire = %dh;\nwhitelisted_ip = \"%s/xpanel/grey_ok.map\";\nwhitelist_symbols = [%s];\n", c.GreyOn, c.GreyDelay, c.GreyExpire, p.Rspamd, map[bool]string{true: `"R_SPF_ALLOW"`}[c.GreySPF]))
	add(p.Rspamd+"/xpanel/grey_ok.map", strings.Join(append(slices.Concat(c.GreyTrusted, c.GreyKnown), ""), "\n"))
	add(loc+"dkim.conf", fmt.Sprintf("enabled = %t;\n", c.DKIMVerify))
	add(loc+"arc.conf", fmt.Sprintf("enabled = %t;\npath = \"%s/$domain.$selector.key\";\nselector = \"%s\";\nallow_username_mismatch = true;\nuse_domain = \"recipient\";\nsign_inbound = true;\n", c.ARC, p.DKIMDir, p.DKIMSel))
	if c.Virus && c.ClamSocket != "" {
		add(loc+"antivirus.conf", fmt.Sprintf("clamav {\n  type = \"clamav\";\n  action = \"reject\";\n  symbol = \"CLAM_VIRUS\";\n  message = \"A virus was found: ${VIRUS}\";\n  scan_mime_parts = false;\n  max_size = 26214400;\n  servers = \"%s\";\n}\n", c.ClamSocket))
	} else {
		add(loc+"antivirus.conf", "enabled = false;\n")
	}
	rule := ""
	if l := slices.Concat(c.TrustIPs, c.NoSpamCheck); len(l) > 0 {
		q := each(l, strconv.Quote)
		rule = "xpanel_server_trusted {\n  priority = high;\n  ip = [" + strings.Join(q, ", ") + "];\n  want_spam = yes;\n}\n"
	}
	add(p.Rules+"/0-server.conf", rule)
	data := map[string]any{"out_score": c.OutScore, "dkim_reject": c.DKIMReject && c.DKIMVerify, "countries": append([]string{}, c.BlockCountries...), "trusted": append([]string{}, slices.Concat(c.TrustIPs, c.NoSpamCheck)...),
		"own_ips": append([]string{}, c.OwnIPs...), "hourly": c.HourlyDefault, "percent": c.HourlyPercent, "domains": c.Hourly, "prefix": c.SpamPrefix,
		"stop": senders(c.OutStop, c.Hostname), "hold": senders(c.OutHold, c.Hostname)}
	if c.Hourly == nil {
		data["domains"] = map[string]int{}
	}
	b, _ := json.MarshalIndent(data, "", "  ")
	o.Files = append(o.Files, File{Path: p.Rspamd + "/xpanel/mail.json", Body: string(b) + "\n"}, File{Path: p.Rspamd + "/lua.local.d/xpanel.lua", Body: strings.ReplaceAll(lua, "@CONF@", p.Rspamd+"/xpanel/mail.json")})
}
