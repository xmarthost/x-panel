// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Writing an account in the layout of a cPanel account archive
// (cpmove-USER.tar.gz), so that a WHM server can restore it. The layout is the
// one the reader in cpanel.go understands.

// CPEnv is what only the server knows about the account.
type CPEnv struct {
	UID, GID int
	Hostname string
	Now      time.Time
}

// CPFile is a generated member; the name is relative to the archive folder.
type CPFile struct {
	Name string
	Mode int64
	Body string
}

// CPDirs exist in every archive, also when they are empty.
var CPDirs = []string{"apache_tls", "bandwidth", "counters", "cp", "cron", "dnszones", "domainkeys", "domainkeys/private", "domainkeys/public", "httpfiles", "ips", "locale",
	"logs", "meta", "mm", "mma", "mma/priv", "mma/pub", "mms", "mysql", "mysql-timestamps", "psql", "resellerconfig", "resellerfeatures", "resellerpackages", "ssl", "sslcerts",
	"sslkeys", "suspended", "suspendinfo", "team", "userdata", "va", "vad", "vf"}

func yq(s string) string { // a quoted YAML scalar; JSON strings are valid YAML
	b, _ := json.Marshal(s)
	return strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(b))
}

func sq(s string) string { return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) }

// CPHelpers gives every addon domain the subdomain it needs there.
func CPHelpers(m *Manifest) map[string]string {
	used, out := map[string]bool{}, map[string]string{}
	for _, d := range m.Domains {
		used[d.Name] = true
	}
	for _, d := range m.Domains {
		if d.Kind != "addon" {
			continue
		}
		label, _, _ := strings.Cut(d.Name, ".")
		h := label + "." + m.Account.MainDomain
		for i := 2; used[h]; i++ {
			h = label + strconv.Itoa(i) + "." + m.Account.MainDomain
		}
		used[h] = true
		out[d.Name] = h
	}
	return out
}

// CPanelFiles returns everything besides the home directory and the dumps.
// boxes are the mailboxes with their hashes.
func CPanelFiles(m *Manifest, boxes []Mailbox, sec Secrets, env CPEnv) []CPFile {
	var out []CPFile
	add := func(name string, mode int64, body string) { out = append(out, CPFile{name, mode, body}) }
	user, home := m.Account.Username, "/home/"+m.Account.Username
	helpers := CPHelpers(m)

	// the account
	lim := func(k string) string {
		if v, ok := m.Limits[k]; ok && v >= 0 {
			return strconv.FormatInt(v, 10)
		}
		return "unlimited"
	}
	bw := "0"
	if v, ok := m.Limits["bandwidth_mb"]; ok && v > 0 {
		bw = strconv.FormatInt(v<<20, 10)
	}
	plan := m.Account.Plan
	if plan == "" {
		plan = "default"
	}
	cp := []string{"BWLIMIT=" + bw, "CONTACTEMAIL=" + m.Account.Email, "DEMO=0", "DNS=" + m.Account.MainDomain}
	n := 0
	for _, d := range m.Domains {
		if d.Kind != "main" {
			n++
			cp = append(cp, "DNS"+strconv.Itoa(n)+"="+d.Name)
		}
	}
	for _, d := range m.Domains {
		if h := helpers[d.Name]; h != "" {
			n++
			cp = append(cp, "DNS"+strconv.Itoa(n)+"="+h)
		}
	}
	now := strconv.FormatInt(env.Now.Unix(), 10)
	cp = append(cp, "FEATURELIST=default", "HASCGI=1", "HASDKIM=1", "HASSPF=1", "IP="+m.Account.IP, "LOCALE=en", "MAILBOX_FORMAT=maildir",
		"MAXADDON="+lim("addon"), "MAXFTP="+lim("ftp"), "MAXLST="+lim("lists"), "MAXPARK="+lim("parked"), "MAXPOP="+lim("email"), "MAXSQL="+lim("db"), "MAXSUB="+lim("sub"),
		"MAX_EMAILACCT_QUOTA="+lim("mail_quota_mb"), "MTIME="+now, "OWNER=root", "PLAN="+plan, "RS=jupiter", "STARTDATE="+now, "USER="+user, "UTF8MAILBOX=1")
	if v, ok := m.Limits["hourly_mail"]; ok && v > 0 {
		cp = append(cp, "MAX_EMAIL_PER_HOUR="+strconv.FormatInt(v, 10))
	}
	add("cp/"+user, 0o600, strings.Join(cp, "\n")+"\n")
	add("version", 0o644, "pkgacct version: 10\narchive version: 4\n")
	add("homedir_paths", 0o600, home+"\n")
	add("meta/homedir_paths", 0o600, home+"\n")
	add("meta/hostname", 0o644, env.Hostname+"\n")
	add("meta/mailserver", 0o644, "dovecot\n")
	if len(m.Lists) > 0 { // lists are not Mailman's here; a WHM server ignores this file
		if b, err := json.Marshal(m.Lists); err == nil {
			add(listsName, 0o600, string(b)+"\n")
		}
	}
	add("shell", 0o600, "/usr/local/cpanel/bin/noshell\n")
	disk := "0"
	if v := m.Limits["disk_mb"]; v > 0 {
		disk = strconv.FormatInt(v, 10)
	}
	add("quota", 0o600, disk)
	add("shadow", 0o600, sec.Account)
	add("digestshadow", 0o600, "")
	add("nobodyfiles", 0o600, "")

	// domains
	var addons, parked, subs, sub2 []string
	addonMap := []string{}
	doc := func(d Domain) string { return path.Join(home, d.DocRoot) }
	under := func(d Domain) string { // the folder as the list of subdomains names it
		if d.DocRoot == "" {
			return "public_html"
		}
		return d.DocRoot
	}
	split := func(n string) string { // blog.example.com → blog_example.com
		if l, ok := strings.CutSuffix(n, "."+m.Account.MainDomain); ok {
			return l + "_" + m.Account.MainDomain
		}
		l, rest, _ := strings.Cut(n, ".")
		return l + "_" + rest
	}
	var subYAML, parkYAML []string
	aliases := func(names ...string) string {
		var l []string
		for _, n := range names {
			l = append(l, "www."+n, "mail."+n)
		}
		return strings.Join(l, " ")
	}
	site := func(name, alias string, d Domain) {
		b := "---\ncustomlog:\n  -\n    format: combined\n    target: /etc/apache2/logs/domlogs/" + name + "\ndocumentroot: " + yq(doc(d)) + "\ngroup: " + user +
			"\nhascgi: 1\nhomedir: " + home + "\nip: " + m.Account.IP + "\nowner: root\nphpopenbasedirprotect: 1\n"
		if v := strings.ReplaceAll(d.PHP, ".", ""); v != "" {
			b += "phpversion: ea-php" + v + "\n"
		}
		b += "port: 80\nserveradmin: webmaster@" + name + "\nserveralias: " + alias + "\nservername: " + name + "\nusecanonicalname: 'Off'\nuser: " + user + "\n"
		add("userdata/"+name, 0o644, b)
	}
	var mainAliases []string
	for _, d := range m.Domains {
		if d.Kind == "parked" {
			mainAliases = append(mainAliases, d.Name)
		}
	}
	for _, d := range m.Domains {
		switch d.Kind {
		case "main":
			al := aliases(d.Name)
			for _, p := range mainAliases {
				al += " " + p + " " + aliases(p)
			}
			site(d.Name, al, d)
		case "addon":
			h := helpers[d.Name]
			addons = append(addons, d.Name+"="+split(h))
			subs = append(subs, split(h))
			sub2 = append(sub2, split(h)+"="+under(d))
			addonMap = append(addonMap, "  "+d.Name+": "+h)
			subYAML = append(subYAML, "  - "+h)
			site(h, d.Name+" "+aliases(d.Name)+" www."+h, d)
		case "sub":
			subs = append(subs, split(d.Name))
			sub2 = append(sub2, split(d.Name)+"="+under(d))
			subYAML = append(subYAML, "  - "+d.Name)
			site(d.Name, "www."+d.Name, d)
		case "parked":
			parked = append(parked, d.Name)
			parkYAML = append(parkYAML, "  - "+d.Name)
		}
	}
	block := func(key string, l []string, empty string) string {
		if len(l) == 0 {
			return key + ": " + empty + "\n"
		}
		return key + ":\n" + strings.Join(l, "\n") + "\n"
	}
	add("userdata/main", 0o644, "---\n"+block("addon_domains", addonMap, "{}")+"main_domain: "+m.Account.MainDomain+"\n"+block("parked_domains", parkYAML, "[]")+block("sub_domains", subYAML, "[]"))
	lines := func(l []string) string {
		if len(l) == 0 {
			return ""
		}
		return strings.Join(l, "\n") + "\n"
	}
	add("addons", 0o600, lines(addons))
	add("pds", 0o600, lines(parked))
	add("sds", 0o600, lines(subs))
	add("sds2", 0o600, lines(sub2))

	// certificates and signing keys
	for _, d := range sorted(sec.Certs) {
		f := d
		if helpers[d] != "" {
			f = helpers[d]
		}
		add("apache_tls/"+f, 0o600, sec.Certs[d])
	}
	for _, d := range sorted(sec.DKIM) {
		add("domainkeys/private/"+d, 0o640, sec.DKIM[d])
	}

	// cron
	if len(m.Cron) > 0 {
		b := ""
		if m.CronEmail != "" {
			b = "MAILTO=\"" + strings.NewReplacer(`"`, "", "\n", "").Replace(m.CronEmail) + "\"\n"
		}
		for _, c := range m.Cron {
			b += strings.Join(c.Schedule[:], " ") + " " + validate.EscapeCronPercent(strings.ReplaceAll(c.Command, "\n", " ")) + "\n"
		}
		add("cron/"+user, 0o600, b)
	}

	// FTP logins
	acc := sec.Account
	if acc == "" {
		acc = "*"
	}
	ids := ":" + strconv.Itoa(env.UID) + ":" + strconv.Itoa(env.GID) + ":" + user + ":"
	ftp := user + ":" + acc + ids + home + ":/bin/ftpsh\n"
	for _, f := range m.FTP {
		if h := sec.FTP[f.Login]; h != "" {
			ftp += f.Login + ":" + h + ids + path.Join(home, f.Dir) + ":/bin/ftpsh\n"
		}
	}
	add("proftpdpasswd", 0o640, ftp)

	out = append(out, cpMail(m, boxes, sec, env, home)...)
	out = append(out, cpDatabases(m, sec)...)
	return out
}

func sorted(m map[string]string) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

// ZoneWithSOA makes the SOA record, a comment in the zone files of this panel,
// the first record: WHM refuses a zone without one.
func ZoneWithSOA(text string) string {
	lines := strings.SplitAfter(text, "\n")
	at, soa := -1, -1
	for i, l := range lines {
		f := strings.Fields(l)
		if soa < 0 && len(f) > 5 && f[0] == ";" && f[1] == "@" && f[3] == "IN" && f[4] == "SOA" {
			soa = i
		} else if at < 0 && len(f) > 0 && f[0][0] != ';' && f[0][0] != '$' {
			at = i
		}
	}
	if at < 0 || soa < 0 {
		return text
	}
	rec := strings.TrimPrefix(lines[soa], "; ")
	lines = append(lines[:soa:soa], lines[soa+1:]...)
	if soa < at {
		at--
	}
	return strings.Join(lines[:at], "") + rec + strings.Join(lines[at:], "")
}

func cpMail(m *Manifest, boxes []Mailbox, sec Secrets, env CPEnv, home string) []CPFile {
	var out []CPFile
	add := func(name string, mode int64, body string) { out = append(out, CPFile{name, mode, body}) }
	passwd, shadow, quota := map[string]string{}, map[string]string{}, map[string]string{}
	for _, b := range boxes {
		l, d, ok := strings.Cut(b.Address, "@")
		if !ok {
			continue
		}
		h := b.Hash
		if h == "" {
			h = "*LOCKED*" // nobody signs in until a password is set
		}
		passwd[d] += fmt.Sprintf("%s:x:%d:%d::%s/mail/%s/%s:%s\n", l, env.UID, env.GID, home, d, l, home)
		shadow[d] += l + ":" + h + ":" + strconv.FormatInt(env.Now.Unix()/86400, 10) + "::::::\n"
		if b.QuotaMB > 0 {
			quota[d] += l + ":" + strconv.FormatInt(b.QuotaMB<<20, 10) + "\n"
		}
	}
	for _, d := range sorted(passwd) {
		add("homedir/etc/"+d+"/passwd", 0o644, passwd[d])
		add("homedir/etc/"+d+"/shadow", 0o640, shadow[d])
		add("homedir/etc/"+d+"/quota", 0o644, quota[d])
	}

	va, def := map[string]map[string][]string{}, map[string]string{}
	for _, d := range m.Domains {
		if d.Kind != "sub" {
			va[d.Name] = map[string][]string{}
			def[d.Name] = `":fail: No Such User Here"`
		}
	}
	dest := func(t string) string {
		if strings.ContainsAny(t, " :|") {
			return `"` + strings.ReplaceAll(t, `"`, "'") + `"`
		}
		return t
	}
	for _, f := range m.Forwarders {
		l, d, _ := strings.Cut(f.From, "@")
		if va[d] == nil {
			continue
		}
		for _, t := range f.To {
			switch {
			case strings.HasPrefix(t, "@"): // a whole domain sent on; there it is a list of its own
				if l == "" {
					add("vad/"+d, 0o640, d+": "+t[1:]+"\n")
				}
				continue
			case strings.HasPrefix(t, "|"): // relative to the home directory here
				t = "|" + home + "/" + strings.TrimPrefix(t[1:], "/")
			case t == ":system:":
				t = m.Account.Username
			}
			if l == "" {
				def[d] = dest(t)
			} else {
				va[d][f.From] = append(va[d][f.From], dest(t))
			}
		}
	}
	for _, a := range m.Autoresponders {
		_, d, _ := strings.Cut(a.Address, "@")
		if va[d] == nil || a.Disabled {
			continue
		}
		va[d][a.Address] = append(va[d][a.Address], `"|/usr/local/cpanel/bin/autorespond `+a.Address+" "+home+`/.autorespond"`)
		kind, from := "text/plain", a.Address
		if a.HTML {
			kind = "text/html"
		}
		if a.From != "" {
			from = `"` + strings.NewReplacer(`"`, "", "\n", " ").Replace(a.From) + `" <` + a.Address + ">"
		}
		subject := a.Subject
		if subject == "Re:" {
			subject = "Re: %subject%"
		}
		add("homedir/.autorespond/"+a.Address, 0o644, "From: "+from+"\nContent-type: "+kind+"; charset=utf-8\nSubject: "+strings.ReplaceAll(subject, "\n", " ")+"\n\n"+a.Body+"\n")
		at := func(v string) any {
			for _, f := range []string{"2006-01-02T15:04Z", time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
				if t, err := time.Parse(f, v); err == nil {
					return t.Unix()
				}
			}
			return nil
		}
		j, _ := json.Marshal(map[string]any{"interval": a.Hours * 3600, "start": at(a.Start), "stop": at(a.End)})
		add("homedir/.autorespond/"+a.Address+".json", 0o644, string(j))
	}
	groups := map[string][]mailx.Filter{}
	for _, f := range m.Filters {
		groups[f.Mailbox] = append(groups[f.Mailbox], f.Filter)
	}
	exim := cpExim(groups[""], home+"/mail")
	for _, d := range sortedMap(va) {
		b := ""
		for _, a := range sortedLists(va[d]) {
			b += a + ": " + strings.Join(va[d][a], ",") + "\n"
		}
		add("va/"+d, 0o640, b+"*: "+def[d]+"\n")
		if !slices.ContainsFunc(out, func(f CPFile) bool { return f.Name == "vad/"+d }) {
			add("vad/"+d, 0o640, "")
		}
		add("vf/"+d, 0o640, exim)
	}
	for box, fs := range groups {
		y, j := cpFilterYAML(fs, home+"/mail"+boxDir(box)), "homedir/.cpanel/filter.yaml"
		if box != "" {
			l, d, _ := strings.Cut(box, "@")
			j = "homedir/etc/" + d + "/" + l + "/filter.yaml"
			add("homedir/etc/"+d+"/"+l+"/filter", 0o640, cpExim(fs, home+"/mail"+boxDir(box)))
		}
		add(j, 0o644, y)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

func boxDir(box string) string {
	l, d, ok := strings.Cut(box, "@")
	if !ok {
		return ""
	}
	return "/" + d + "/" + l
}

func sortedMap(m map[string]map[string][]string) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

func sortedLists(m map[string][]string) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

func cpPart(p string) string {
	if p == "any_recipient" {
		return "foranyaddress $h_to:,$h_cc:"
	}
	if h, ok := strings.CutPrefix(p, "header:"); ok {
		return "$h_" + h + ":"
	}
	for k, v := range filterPart {
		if v == p {
			if n, ok := cpPartCase[k]; ok {
				return n
			}
			return k
		}
	}
	return ""
}

var cpPartCase = map[string]string{"$h_list-id:": "$h_List-Id:", "$h_x-spam-status:": "$h_X-Spam-Status:", "$h_x-spam-bar:": "$h_X-Spam-Bar:", "$h_x-spam-score:": "$h_X-Spam-Score:"}

func cpOp(o string) string {
	for k, v := range filterOp {
		if v == o {
			return k
		}
	}
	return ""
}

func cpAct(a mailx.Act, base string) (action, dest string) {
	switch a.Do {
	case "redirect":
		return "deliver", a.Target
	case "stop":
		return "finish", ""
	case "folder":
		return "save", base + "/." + strings.ReplaceAll(a.Target, "/", ".")
	case "discard":
		return "save", "/dev/null"
	}
	return a.Do, a.Target // fail, pipe
}

func cpOr(rules []mailx.Cond, i int) string { // the word stands before the next rule
	if i+1 < len(rules) && !rules[i+1].Or {
		return "and"
	}
	return "or"
}

func cpFilterYAML(fs []mailx.Filter, base string) string {
	b := "---\nfilter:\n"
	for _, f := range fs {
		b += "  -\n    actions:\n"
		for _, a := range f.Actions {
			x, d := cpAct(a, base)
			b += "      -\n        action: " + x + "\n        dest: " + yq(d) + "\n"
		}
		b += "    enabled: 1\n    filtername: " + yq(f.Name) + "\n    rules:\n"
		for i, r := range f.Rules {
			b += "      -\n        match: " + yq(cpOp(r.Op)) + "\n        opt: " + cpOr(f.Rules, i) + "\n        part: " + yq(cpPart(r.Part)) + "\n        val: " + yq(r.Value) + "\n"
		}
		b += "    unescaped: 1\n"
	}
	return b + "version: '2.2'\n"
}

// cpExim is the same in the language of the mail server.
func cpExim(fs []mailx.Filter, base string) string {
	q := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "\n", " ").Replace(s) + `"`
	}
	b := "# Exim filter\n\nheaders charset \"UTF-8\"\n\nif not first_delivery and error_message then finish endif\n\n"
	for _, f := range fs {
		b += "#" + strings.ReplaceAll(f.Name, "\n", " ") + "\nif\n"
		for i, r := range f.Rules {
			p := cpPart(r.Part)
			switch {
			case p == "not delivered" || p == "error_message":
				b += " " + p
			case r.Part == "any_recipient":
				b += " " + p + " ($thisaddress " + cpOp(r.Op) + " " + q(r.Value) + ")"
			case strings.HasSuffix(r.Op, "above") || strings.HasSuffix(r.Op, "below"):
				b += ` "${if def:` + strings.TrimSuffix(strings.TrimPrefix(p, "$"), ":") + ` {` + p + `}{0}}" ` + cpOp(r.Op) + " " + q(r.Value)
			default:
				b += " " + p + " " + cpOp(r.Op) + " " + q(r.Value)
			}
			if i+1 < len(f.Rules) {
				b += "\n " + cpOr(f.Rules, i)
			}
			b += "\n"
		}
		b += "then\n"
		for _, a := range f.Actions {
			x, d := cpAct(a, base)
			switch x {
			case "save":
				if d != "/dev/null" {
					d += "/"
				}
				b += " save " + q(d) + " 660\n"
			case "finish":
				b += " finish\n"
			case "fail":
				b += " fail text " + q(d) + "\n"
			default:
				b += " " + x + " " + q(d) + "\n"
			}
		}
		b += "endif\n\n"
	}
	return b
}

func cpDatabases(m *Manifest, sec Secrets) []CPFile {
	var out []CPFile
	b := "-- mysql users and rights\n"
	auth := map[string]map[string]map[string]string{}
	for _, u := range m.DBUsers {
		h := sec.DB[u.Name]
		if h == "" {
			continue
		}
		b += "GRANT USAGE ON *.* TO '" + sq(u.Name) + "'@'localhost' IDENTIFIED BY PASSWORD '" + h + "';\n"
		for _, g := range u.Grants {
			p := strings.Join(g.Privileges, ", ")
			if slices.Contains(g.Privileges, "ALL") {
				p = "ALL PRIVILEGES"
			}
			b += "GRANT " + p + " ON `" + strings.ReplaceAll(g.DB, "_", `\_`) + "`.* TO '" + sq(u.Name) + "'@'localhost';\n"
		}
		auth[u.Name] = map[string]map[string]string{"localhost": {"auth_plugin": "mysql_native_password", "pass_hash": h}}
	}
	j, _ := json.Marshal(auth)
	out = append(out, CPFile{"mysql.sql", 0o600, b}, CPFile{"mysql.sql-auth.json", 0o600, string(j)})
	for _, d := range m.Databases {
		out = append(out, CPFile{"mysql/" + d.Name + ".create", 0o600, "CREATE DATABASE /*!32312 IF NOT EXISTS*/ `" + d.Name + "` /*!40100 DEFAULT CHARACTER SET utf8mb4 */;\n\nUSE `" + d.Name + "`;\n"})
	}
	us, gs := "", ""
	for _, u := range m.PGUsers {
		h := sec.PG[u.Name]
		if h == "" {
			continue
		}
		us += `CREATE USER "` + u.Name + `" WITH PASSWORD E'` + h + "';\n"
		for _, d := range u.DBs {
			gs += `GRANT "` + d + `" TO "` + u.Name + "\";\n"
		}
	}
	return append(out, CPFile{"psql_users.sql", 0o600, us}, CPFile{"psql_grants.sql", 0o600, gs})
}
