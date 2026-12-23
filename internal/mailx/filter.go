// SPDX-License-Identifier: Apache-2.0

package mailx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Filter is one mail filter: when its rules match, its actions run in order.
type Filter struct {
	Name    string `json:"name"`
	Rules   []Cond `json:"rules"`
	Actions []Act  `json:"actions"`
}

// Cond is one rule. Or joins it to the rule before it with "or" instead of
// "and"; as usual "and" binds tighter than "or".
type Cond struct {
	Part  string `json:"part"` // see parts, or "header:Name"
	Op    string `json:"op,omitempty"`
	Value string `json:"value,omitempty"`
	Or    bool   `json:"or,omitempty"`
}

// Act is one action.
type Act struct {
	Do     string `json:"do"` // discard | redirect | fail | stop | folder | pipe
	Target string `json:"target,omitempty"`
}

const (
	MaxFilters     = 100 // per script, global ones included
	maxConds       = 30
	maxActs        = 10
	MaxValueLen    = 200
	MaxFolderLen   = 100
	MaxRuleNameLen = 80
)

// parts maps the message part to the headers it reads.
var parts = map[string][]string{
	"from": {"from"}, "subject": {"subject"}, "to": {"to"}, "reply": {"reply-to"}, "body": nil,
	"any_recipient": {"to", "cc", "bcc", "resent-to", "resent-cc", "delivered-to", "x-original-to", "envelope-to"},
	// Sieve can only read headers by name: the ones mail programs and lists use
	"any_header": {"from", "to", "cc", "bcc", "subject", "date", "message-id", "reply-to", "sender", "return-path", "received", "in-reply-to",
		"references", "list-id", "list-unsubscribe", "list-post", "precedence", "auto-submitted", "delivered-to", "x-original-to", "mime-version",
		"content-type", "content-transfer-encoding", "content-language", "user-agent", "x-mailer", "x-priority", "importance", "organization",
		"x-originating-ip", "received-spf", "dkim-signature", "authentication-results", "x-spam", "x-spam-level", "x-spamd-bar",
		"feedback-id", "x-php-originating-script", "x-forwarded-to", "x-loop"},
	"list_id": {"list-id"}, "spam_status": {"x-spam", "x-spam-flag", "x-spam-status"}, "spam_bar": {"x-spamd-bar"}, "spam_score": {"x-spam-level"},
	"not_delivered": nil, "error": nil,
}

var addressParts = map[string]bool{"from": true, "to": true, "reply": true, "any_recipient": true}

var filterOps = map[string]bool{"contains": true, "matches": true, "is": true, "begins": true, "ends": true, "above": true, "below": true}

// splitOp takes "not_begins" apart.
func splitOp(op string) (string, bool) {
	b := strings.TrimPrefix(op, "not_")
	return b, b != op
}

// posixClass writes the common shorthands the way POSIX expressions know them.
var posixClass = strings.NewReplacer(`\\`, `\\`, `\d`, `[0-9]`, `\w`, `[[:alnum:]_]`, `\s`, `[[:space:]]`)

func (c Cond) normalize() (Cond, error) {
	c.Part = strings.TrimSpace(c.Part)
	if h, ok := strings.CutPrefix(c.Part, "header:"); ok {
		if !reHeader.MatchString(h) {
			return c, bad("invalid_filter_header", "part")
		}
	} else if _, ok := parts[c.Part]; !ok {
		return c, bad("invalid_filter_field", "part")
	}
	if c.Part == "not_delivered" || c.Part == "error" {
		c.Op, c.Value = "", ""
		return c, nil
	}
	op, _ := splitOp(c.Op)
	if !filterOps[op] {
		return c, bad("invalid_filter_op", "op")
	}
	if c.Value == "" || utf8.RuneCountInString(c.Value) > MaxValueLen || hasCtl(c.Value) || !utf8.ValidString(c.Value) {
		return c, bad("invalid_filter_value", "value")
	}
	if c.Part == "spam_score" && op != "above" && op != "below" && op != "is" {
		return c, bad("invalid_filter_op", "op")
	}
	if op == "above" || op == "below" || c.Part == "spam_score" {
		n, err := strconv.Atoi(strings.TrimSpace(c.Value))
		if err != nil || n < 0 || n > 1e9 || c.Part == "spam_score" && n > 100 {
			return c, bad("invalid_filter_number", "value")
		}
		c.Value = strconv.Itoa(n)
	}
	if op == "matches" {
		if _, err := regexp.CompilePOSIX(posixClass.Replace(c.Value)); err != nil {
			return c, bad("invalid_filter_regex", "value")
		}
	}
	return c, nil
}

func (x Act) normalize() (Act, error) {
	x.Target = strings.TrimSpace(x.Target)
	switch x.Do {
	case "discard", "stop":
		x.Target = ""
	case "folder":
		x.Target = strings.TrimPrefix(x.Target, "/")
		if x.Target == "" || utf8.RuneCountInString(x.Target) > MaxFolderLen || !reFolder.MatchString(x.Target) ||
			strings.HasSuffix(x.Target, "/") || strings.Contains(x.Target, "..") || strings.Contains(x.Target, "//") {
			return x, bad("invalid_filter_folder", "target")
		}
	case "redirect":
		x.Target = strings.ToLower(x.Target)
		if !IsEmail(x.Target) {
			return x, bad("invalid_email", "target")
		}
	case "fail":
		d, err := ParseDestination(":fail: " + x.Target)
		if err != nil {
			return x, err
		}
		x.Target = d.Value
	case "pipe":
		d, err := ParseDestination("|" + strings.TrimPrefix(x.Target, "|"))
		if err != nil {
			return x, err
		}
		x.Target = d.Value
	default:
		return x, bad("invalid_filter_action", "do")
	}
	return x, nil
}

// Normalize trims and validates a filter; it returns a copy.
func (f Filter) Normalize() (Filter, error) {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" || utf8.RuneCountInString(f.Name) > MaxRuleNameLen || hasCtl(f.Name) || !utf8.ValidString(f.Name) {
		return f, bad("invalid_filter_name", "name")
	}
	if len(f.Rules) == 0 || len(f.Rules) > maxConds {
		return f, bad("invalid_filter_value", "rules")
	}
	if len(f.Actions) == 0 || len(f.Actions) > maxActs {
		return f, bad("invalid_filter_action", "actions")
	}
	conds, acts := make([]Cond, len(f.Rules)), make([]Act, len(f.Actions))
	var err error
	for i, c := range f.Rules {
		if conds[i], err = c.normalize(); err != nil {
			return f, err
		}
	}
	conds[0].Or = false
	for i, x := range f.Actions {
		if acts[i], err = x.normalize(); err != nil {
			return f, err
		}
	}
	f.Rules, f.Actions = conds, acts
	return f, nil
}

// PipeAddress is the local address that hands mail to a program of the
// account (the agent writes the forward file with the same name).
func PipeAddress(user, cmd string) string {
	sum := sha256.Sum256([]byte(cmd))
	return user + "+f" + hex.EncodeToString(sum[:5]) + "@localhost"
}

// qv is Quote for scripts that use variables: a typed "${" stays as it is.
func qv(s string) string { return Quote(strings.ReplaceAll(s, "${", "${dl}{")) }

func qlist(l []string) string {
	if len(l) == 1 {
		return Quote(l[0])
	}
	q := make([]string, len(l))
	for i, s := range l {
		q[i] = Quote(s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

var globEscape = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`)

// sieve renders one rule as a Sieve test.
func (c Cond) sieve(req map[string]bool) string {
	switch c.Part {
	case "not_delivered":
		return `string :is "${done}" ""`
	case "error":
		req["envelope"] = true
		return `envelope :is "from" ""`
	}
	op, neg := splitOp(c.Op)
	var test string
	if c.Part == "spam_score" { // one star for each full point
		n, _ := strconv.Atoi(c.Value)
		stars := func(k int) string {
			return `header :contains "x-spam-level" ` + Quote(strings.Repeat("*", k))
		}
		switch op {
		case "above":
			test = stars(n + 1)
		case "below":
			if test = "false"; n > 0 {
				test = "not " + stars(n)
			}
		default:
			if test = "not " + stars(n+1); n > 0 {
				test = "allof(" + stars(n) + ", " + test + ")"
			}
		}
		if neg {
			test = "not anyof(" + test + ")"
		}
		return test
	}
	match, val := ":contains", c.Value
	switch op {
	case "is":
		match = ":is"
	case "begins":
		match, val = ":matches", globEscape.Replace(val)+"*"
	case "ends":
		match, val = ":matches", "*"+globEscape.Replace(val)
	case "matches":
		req["regex"] = true
		match, val = ":regex", posixClass.Replace(val)
	case "above", "below":
		req["relational"], req["comparator-i;ascii-numeric"] = true, true
		match = `:value "` + map[string]string{"above": "gt", "below": "lt"}[op] + `" :comparator "i;ascii-numeric"`
	}
	if h, ok := strings.CutPrefix(c.Part, "header:"); ok {
		test = "header " + match + " " + Quote(h) + " " + qv(val)
	} else if c.Part == "body" {
		req["body"] = true
		test = "body :text " + match + " " + qv(val)
	} else {
		test = "header " + match + " " + qlist(parts[c.Part]) + " " + qv(val)
		if addressParts[c.Part] && (op == "is" || op == "begins" || op == "ends") { // with and without the name before the address
			test = "anyof(" + test + ", address " + match + " :all " + qlist(parts[c.Part]) + " " + qv(val) + ")"
		}
	}
	if neg {
		test = "not " + test
	}
	return test
}

// sieve renders the filter. fin is set when nothing more may run, done when
// the message has been delivered somewhere, lost when it must not be answered.
func (f Filter) sieve(n int, user string, req map[string]bool) string {
	var groups [][]string
	for i, c := range f.Rules {
		t := c.sieve(req)
		if i == 0 || c.Or {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], t)
	}
	any := make([]string, len(groups))
	for i, g := range groups {
		if any[i] = g[0]; len(g) > 1 {
			any[i] = "allof(" + strings.Join(g, ", ") + ")"
		}
	}
	test := any[0]
	if len(any) > 1 {
		test = "anyof(" + strings.Join(any, ",\n  ") + ")"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# filter %d: %s\nif allof(string :is \"${fin}\" \"\", %s) {\n", n, comment(f.Name), test)
	done := "  set \"done\" \"1\";\n"
	for _, x := range f.Actions {
		switch x.Do {
		case "discard":
			b.WriteString("  discard;\n" + done)
		case "folder":
			req["fileinto"], req["mailbox"] = true, true
			b.WriteString("  fileinto :create " + qv(strings.ReplaceAll(x.Target, "/", ".")) + ";\n" + done)
		case "redirect":
			b.WriteString("  redirect " + qv(x.Target) + ";\n" + done)
		case "pipe":
			b.WriteString("  redirect " + Quote(PipeAddress(user, x.Target)) + ";\n" + done)
		case "fail": // cannot be combined with a delivery
			req["reject"] = true
			b.WriteString("  if string :is \"${done}\" \"\" {\n    reject " + qv(x.Target) + ";\n    set \"lost\" \"1\";\n  }\n")
			b.WriteString(done + "  set \"fin\" \"1\";\n}\n")
			return b.String()
		case "stop":
			b.WriteString("  set \"fin\" \"1\";\n}\n")
			return b.String()
		}
	}
	b.WriteString("}\n")
	return b.String()
}
