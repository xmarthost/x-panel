// SPDX-License-Identifier: Apache-2.0

package xfer

// Autoresponders, mail filters and mailing lists of an account, as other
// panels keep them in the home directory and in the archive. All of it is
// data: nothing found here is run.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/mailx"
)

type Autoresponder struct {
	Address string `json:"address"`
	mailx.Vacation
	Disabled bool `json:"disabled,omitempty"`
}

type MailFilter struct {
	Mailbox string `json:"mailbox,omitempty"` // empty = all mail of the account
	mailx.Filter
	Note string `json:"note,omitempty"` // what has to be looked at after the import
}

// listsName holds the mailing lists of an account packed by this panel in the
// layout of WHM.
const listsName = "meta/xpanel-lists.json"

type MailList struct {
	Address string   `json:"address"`
	Owner   string   `json:"owner"`
	Private bool     `json:"private,omitempty"`
	Members []string `json:"members"`
}

type PGUser struct {
	Name string   `json:"name"`
	DBs  []string `json:"dbs"`
}

// parseResponder reads .autorespond/<address> and its settings (<address>.conf).
func parseResponder(addr string, b, conf, js []byte) (Autoresponder, bool) {
	a := Autoresponder{Address: strings.ToLower(addr), Vacation: mailx.Vacation{Hours: 8}}
	head, body, ok := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n\n")
	if !ok {
		return a, false
	}
	for _, l := range strings.Split(head, "\n") {
		k, v, _ := strings.Cut(l, ":")
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "subject":
			a.Subject = strings.NewReplacer("%subject%", "", "\t", " ").Replace(v)
			a.Subject = strings.TrimSpace(a.Subject)
		case "from": // "Name" <address>
			n, _, _ := strings.Cut(v, "<")
			a.From = strings.Trim(strings.TrimSpace(n), `"`)
			if strings.Contains(a.From, "@") {
				a.From = ""
			}
		case "content-type":
			a.HTML = strings.Contains(strings.ToLower(v), "text/html")
		}
	}
	a.Body = strings.TrimSpace(body)
	if a.Subject == "" {
		a.Subject = "Re:"
	}
	at := func(v string) string {
		n, err := strconv.ParseInt(strings.Trim(v, `'" `), 10, 64)
		if err != nil || n <= 0 {
			return ""
		}
		return time.Unix(n, 0).UTC().Format("2006-01-02T15:04Z")
	}
	for k, v := range flatYAML(conf) {
		switch k {
		case "interval":
			if n, err := strconv.Atoi(strings.Trim(v, `'" `)); err == nil && n >= 0 {
				a.Hours = min(n, 720)
			}
		case "start":
			a.Start = at(v)
		case "stop":
			a.End = at(v)
		}
	}
	// newer versions keep the times in JSON, the interval in seconds
	var j struct{ Interval, Start, Stop any }
	if json.Unmarshal(js, &j) == nil {
		num := func(v any) string {
			if f, ok := v.(float64); ok {
				return strconv.FormatInt(int64(f), 10)
			}
			s, _ := v.(string)
			return s
		}
		if n, err := strconv.ParseInt(num(j.Interval), 10, 64); err == nil && n >= 0 {
			a.Hours = int(min((n+1800)/3600, 720))
		}
		if v := at(num(j.Start)); v != "" {
			a.Start = v
		}
		if v := at(num(j.Stop)); v != "" {
			a.End = v
		}
	}
	return a, a.Body != ""
}

func flatYAML(b []byte) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.Trim(strings.TrimSpace(l), "{},"), ":"); ok {
			out[strings.Trim(strings.TrimSpace(k), `"'`)] = yamlScalar(v)
		}
	}
	return out
}

func yamlScalar(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "~" || v == "null":
		return ""
	case len(v) > 1 && v[0] == '\'' && v[len(v)-1] == '\'':
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	case len(v) > 1 && v[0] == '"' && v[len(v)-1] == '"':
		if s, err := strconv.Unquote(v); err == nil {
			return s
		}
		return v[1 : len(v)-1]
	}
	return v
}

type rawFilter struct {
	name    string
	off     bool
	rules   []map[string]string
	actions []map[string]string
}

// readFilters reads a filter.yaml. Only this one shape of YAML is known: a
// list of filters, each with a list of rules and a list of actions.
func readFilters(b []byte) []rawFilter {
	var out []rawFilter
	section, dash := "", -1
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		t := strings.TrimLeft(l, " ")
		in := len(l) - len(t)
		if t == "-" || strings.HasPrefix(t, "- ") {
			if dash < 0 || in <= dash {
				dash, section = in, ""
				out = append(out, rawFilter{})
			} else if f := &out[len(out)-1]; section == "rules" {
				f.rules = append(f.rules, map[string]string{})
			} else if section == "actions" {
				f.actions = append(f.actions, map[string]string{})
			}
			t = strings.TrimLeft(t[1:], " ")
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok || len(out) == 0 {
			continue
		}
		f := &out[len(out)-1]
		v = yamlScalar(v)
		switch k = strings.TrimSpace(k); k {
		case "rules", "actions":
			section = k
		case "filtername":
			f.name = v
		case "enabled":
			f.off = v == "0" || v == "false"
		case "match", "opt", "part", "val":
			if section == "rules" && len(f.rules) > 0 {
				f.rules[len(f.rules)-1][k] = v
			}
		case "action", "dest":
			if section == "actions" && len(f.actions) > 0 {
				f.actions[len(f.actions)-1][k] = v
			}
		}
	}
	return out
}

var filterPart = map[string]string{
	"$header_from:": "from", "$header_subject:": "subject", "$header_to:": "to", "$reply_address:": "reply", "$message_body": "body",
	"$message_headers": "any_header", "not delivered": "not_delivered", "error_message": "error", "$h_list-id:": "list_id",
	"$h_x-spam-status:": "spam_status", "$h_x-spam-bar:": "spam_bar", "$h_x-spam-score:": "spam_score",
}

var filterOp = map[string]string{
	"is": "is", "matches": "matches", "contains": "contains", "does not contain": "not_contains", "begins": "begins", "does not begin": "not_begins",
	"ends": "ends", "does not end": "not_ends", "does not match": "not_matches", "is above": "above", "is not above": "not_above",
	"is below": "below", "is not below": "not_below",
}

var headerPart = regexp.MustCompile(`^\$(?:h|header)_([A-Za-z0-9-]{1,60}):$`)

// convertFilter: a filter that cannot be carried over completely is refused,
// half a rule could throw mail away.
func convertFilter(box string, f rawFilter) (MailFilter, error) {
	out := MailFilter{Mailbox: box, Filter: mailx.Filter{Name: f.name}}
	if f.off {
		return out, errors.New("is switched off")
	}
	opts := map[string]bool{}
	for i, r := range f.rules {
		p := strings.ToLower(strings.TrimSpace(r["part"]))
		c := mailx.Cond{Part: filterPart[p], Op: filterOp[strings.ToLower(r["match"])], Value: r["val"]}
		if m := headerPart.FindStringSubmatch(strings.TrimSpace(r["part"])); c.Part == "" && m != nil {
			c.Part = "header:" + m[1]
		} else if strings.HasPrefix(p, "foranyaddress") {
			c.Part = "any_recipient"
		}
		if c.Part == "" {
			return out, errors.New("unknown part of the message: " + trunc(r["part"]))
		}
		if c.Part != "not_delivered" && c.Part != "error" && c.Op == "" {
			return out, errors.New("unknown comparison: " + trunc(r["match"]))
		}
		if i > 0 { // the word stands after the rule before
			w := strings.ToLower(f.rules[i-1]["opt"])
			c.Or = w != "and"
			opts[w] = true
		}
		out.Rules = append(out.Rules, c)
	}
	if len(opts) > 1 {
		out.Note = "mixes and/or: compare it with the old server"
	}
	for _, a := range f.actions {
		x, dest := mailx.Act{Target: strings.TrimSpace(a["dest"])}, strings.TrimSpace(a["dest"])
		switch strings.ToLower(a["action"]) {
		case "deliver":
			x.Do = "redirect"
		case "fail":
			x.Do = "fail"
		case "finish":
			x.Do = "stop"
		case "pipe":
			x.Do = "pipe"
		case "save":
			if dest == "/dev/null" {
				x = mailx.Act{Do: "discard"}
				break
			}
			d := path.Base(strings.TrimRight(dest, "/")) // $home/mail/domain/box/.Folder.Sub
			if !strings.HasPrefix(d, ".") || len(d) < 2 {
				return out, errors.New("unknown folder: " + trunc(dest))
			}
			x.Do, x.Target = "folder", strings.ReplaceAll(d[1:], ".", "/")
		default:
			return out, errors.New("unknown action: " + trunc(a["action"]))
		}
		out.Actions = append(out.Actions, x)
	}
	n, err := out.Filter.Normalize()
	if err != nil {
		return out, err
	}
	out.Filter = n
	return out, nil
}

// parseList reads the settings of a Mailman 2 list (config.pck).
func parseList(dir string, b []byte) (MailList, error) {
	v, err := unpickle(b)
	if err != nil {
		return MailList{}, err
	}
	d, ok := v.(map[string]any)
	if !ok {
		return MailList{}, errPickle
	}
	str := func(k string) string { s, _ := d[k].(string); return strings.ToLower(strings.TrimSpace(s)) }
	name, host := str("real_name"), str("host_name")
	if i := strings.LastIndexByte(dir, '_'); i > 0 { // name_domain
		if n, h := strings.ToLower(dir[:i]), strings.ToLower(dir[i+1:]); okDomain(h) {
			name, host = n, h
		}
	}
	l := MailList{Address: name + "@" + host, Members: []string{}}
	if os, ok := d["owner"].([]any); ok && len(os) > 0 {
		l.Owner, _ = os[0].(string)
	}
	num := func(k string) int64 { n, _ := d[k].(int64); return n }
	l.Private = num("archive_private") != 0 && num("subscribe_policy") >= 2
	seen := map[string]bool{}
	for _, k := range []string{"members", "digest_members"} {
		m, _ := d[k].(map[string]any)
		for a := range m {
			if a = strings.ToLower(a); mailx.IsEmail(a) && !seen[a] {
				seen[a] = true
				l.Members = append(l.Members, a)
			}
		}
	}
	sort.Strings(l.Members)
	if name == "" || !okDomain(host) {
		return l, errPickle
	}
	return l, nil
}

// ---- pickle ------------------------------------------------------------------

var errPickle = errors.New("the settings of the list cannot be read")

type pklMark struct{}

// unpickle reads the values of a Python 2 pickle (protocols 0 to 2). Objects
// of classes become nil; no code of the file is run.
func unpickle(b []byte) (v any, err error) {
	defer func() {
		if recover() != nil { // cut off or damaged: every read below is checked by the language
			v, err = nil, errPickle
		}
	}()
	var st []any
	memo := map[int64]any{}
	p := 0
	line := func() string {
		i := slices.Index(b[p:], '\n')
		s := string(b[p : p+i])
		p += i + 1
		return s
	}
	take := func(n int) []byte { s := b[p : p+n]; p += n; return s }
	push := func(x any) { st = append(st, x) }
	pop := func() any { x := st[len(st)-1]; st = st[:len(st)-1]; return x }
	mark := func() []any {
		for i := len(st) - 1; ; i-- {
			if _, ok := st[i].(pklMark); ok {
				x := slices.Clone(st[i+1:])
				st = st[:i]
				return x
			}
		}
	}
	set := func(d any, kv []any) {
		if m, ok := d.(map[string]any); ok {
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
		}
	}
	add := func(at int, xs []any) {
		if l, ok := st[at].(*[]any); ok {
			*l = append(*l, xs...)
		}
	}
	i32 := func() int64 { return int64(int32(binary.LittleEndian.Uint32(take(4)))) }
	for {
		if len(st) > 5_000_000 {
			return nil, errPickle
		}
		op := b[p]
		p++
		switch op {
		case '.':
			return plain(pop(), 0), nil
		case '(':
			push(pklMark{})
		case '0':
			pop()
		case '1':
			mark()
		case '2':
			push(st[len(st)-1])
		case 'N':
			push(nil)
		case 'I', 'L':
			s := strings.TrimSuffix(line(), "L")
			n, _ := strconv.ParseInt(s, 10, 64)
			push(n)
		case 'J':
			push(i32())
		case 'K':
			push(int64(take(1)[0]))
		case 'M':
			push(int64(binary.LittleEndian.Uint16(take(2))))
		case 0x8a: // LONG1
			var n int64
			for i, x := range take(int(take(1)[0])) {
				if i < 8 {
					n |= int64(x) << (8 * i)
				}
			}
			push(n)
		case 0x88:
			push(int64(1))
		case 0x89:
			push(int64(0))
		case 'F':
			f, _ := strconv.ParseFloat(line(), 64)
			push(f)
		case 'G':
			push(math.Float64frombits(binary.BigEndian.Uint64(take(8))))
		case 'S':
			push(pyString(line()))
		case 'T':
			push(string(take(int(i32()))))
		case 'U':
			push(string(take(int(take(1)[0]))))
		case 'V':
			push(line())
		case 'X':
			push(string(take(int(i32()))))
		case ')':
			push([]any{})
		case ']':
			push(&[]any{})
		case '}':
			push(map[string]any{})
		case 't':
			push(mark())
		case 'l':
			x := mark()
			push(&x)
		case 'd':
			x := mark()
			m := map[string]any{}
			set(m, x)
			push(m)
		case 0x85, 0x86, 0x87: // TUPLE1-3
			n := int(op) - 0x84
			x := slices.Clone(st[len(st)-n:])
			st = st[:len(st)-n]
			push(x)
		case 's':
			v, k := pop(), pop()
			set(st[len(st)-1], []any{k, v})
		case 'u':
			x := mark()
			set(st[len(st)-1], x)
		case 'a':
			x := pop()
			add(len(st)-1, []any{x})
		case 'e':
			x := mark()
			add(len(st)-1, x)
		case 'p':
			n, _ := strconv.ParseInt(line(), 10, 64)
			memo[n] = st[len(st)-1]
		case 'q':
			memo[int64(take(1)[0])] = st[len(st)-1]
		case 'r':
			memo[i32()] = st[len(st)-1]
		case 'g':
			n, _ := strconv.ParseInt(line(), 10, 64)
			push(memo[n])
		case 'h':
			push(memo[int64(take(1)[0])])
		case 'j':
			push(memo[i32()])
		case 'c':
			line()
			line()
			push(nil)
		case 'i':
			line()
			line()
			mark()
			push(nil)
		case 'o':
			mark()
			push(nil)
		case 'R', 0x81: // REDUCE, NEWOBJ
			pop()
			pop()
			push(nil)
		case 'b':
			pop()
		case 0x80:
			take(1)
		default:
			return nil, errPickle
		}
	}
}

// plain takes the pointers off lists.
func plain(v any, depth int) any {
	if depth > 20 { // a list can hold itself
		return nil
	}
	switch x := v.(type) {
	case *[]any:
		out := make([]any, len(*x))
		for i, y := range *x {
			out[i] = plain(y, depth+1)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, y := range x {
			out[k] = plain(y, depth+1)
		}
		return out
	}
	return v
}

func pyString(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return ""
	}
	var b strings.Builder
	for s = s[1 : len(s)-1]; s != ""; {
		if strings.HasPrefix(s, `\'`) {
			b.WriteByte('\'')
			s = s[2:]
			continue
		}
		c, multi, rest, err := strconv.UnquoteChar(s, 0)
		if err != nil {
			b.WriteByte(s[0])
			s = s[1:]
			continue
		}
		if multi {
			b.WriteRune(c)
		} else {
			b.WriteByte(byte(c))
		}
		s = rest
	}
	return b.String()
}

// ---- PostgreSQL ----------------------------------------------------------------

var (
	pgUserRe  = regexp.MustCompile(`(?im)^\s*CREATE (?:USER|ROLE) "?([a-z0-9_]{1,63})"?`)
	pgGrantRe = regexp.MustCompile(`(?im)^\s*GRANT\s+(?:(?:ALL(?: PRIVILEGES)?|[A-Z, ]+)\s+ON DATABASE\s+)?"?([a-z0-9_]{1,63})"?\s+TO "?([a-z0-9_]{1,63})"?`)
)

// parsePG reads who may use which database.
// PGHash is what PostgreSQL stores for a password.
const PGHash = `md5[0-9a-f]{32}|SCRAM-SHA-256\$[0-9]{1,8}:[A-Za-z0-9+/=]{8,100}\$[A-Za-z0-9+/=]{44}:[A-Za-z0-9+/=]{44}`

var pgHashRe = regexp.MustCompile(`(?i:CREATE|ALTER)\s+(?i:USER|ROLE)\s+"([^"]+)"[^;\n]*(?i:PASSWORD)\s+E?'(` + PGHash + `)'`)

func parsePG(account string, users, grants []byte, dbs []Database) ([]PGUser, map[string]string) {
	hash := map[string]string{}
	have := map[string]bool{}
	for _, d := range dbs {
		have[d.Name] = true
	}
	out := []PGUser{}
	at := map[string]int{}
	get := func(n string) *PGUser {
		i, ok := at[n]
		if !ok {
			i = len(out)
			at[n] = i
			out = append(out, PGUser{Name: n, DBs: []string{}})
		}
		return &out[i]
	}
	for _, m := range pgUserRe.FindAllStringSubmatch(string(users), -1) {
		if m[1] != "postgres" && m[1] != account { // the panel's own login
			get(m[1])
		}
	}
	for _, m := range pgGrantRe.FindAllStringSubmatch(string(grants), -1) {
		if have[m[1]] && m[2] != "postgres" && m[2] != account && !strings.EqualFold(m[2], "public") {
			if u := get(m[2]); !slices.Contains(u.DBs, m[1]) {
				u.DBs = append(u.DBs, m[1])
			}
		}
	}
	for _, m := range pgHashRe.FindAllStringSubmatch(string(users), -1) {
		if _, ok := at[m[1]]; ok {
			hash[m[1]] = m[2]
		}
	}
	return out, hash
}
