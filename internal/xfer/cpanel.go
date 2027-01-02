// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"bufio"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

// cPanel account backups (cpmove-USER.tar.gz, backup-DATE_USER.tar.gz) are
// parsed from their publicly documented layout only:
//   cp/USER                 KEY=VALUE account file (DNS=, DNSn=, PLAN=, CONTACTEMAIL=)
//   userdata/main           YAML: main_domain, addon_domains, parked_domains, sub_domains
//   userdata/<domain>       YAML: documentroot
//   homedir/                the home directory
//   mysql/<db>.sql          per-database dumps
//   mysql.sql               grants and password hashes of the database users
//   mysql.sql-auth.json     the same hashes in newer versions
//   shadow, quota           password hash of the account, disk quota in MB
//   proftpdpasswd           FTP accounts
//   cron/USER               crontab
//   apache_tls/<domain>     key, certificate and chain of a website
//   dnszones/<domain>.db    BIND zone files
//   va/<domain>             mail forwarders "local@domain: target, target"
//   etc/<domain>/passwd|shadow|quota   mailboxes, their crypt hashes and quotas
// Nothing is executed; every other part is listed in Unsupported.

var cpTop = regexp.MustCompile(`^(cpmove-[a-z0-9_]+|backup-[0-9._-]+_[a-z0-9_]+)$`)

func isCPanel(s *scan) bool {
	top := ""
	for _, n := range s.names {
		first := n
		if i := strings.IndexByte(n, '/'); i >= 0 {
			first = n[:i]
		}
		if cpTop.MatchString(first) {
			top = first
			break
		}
	}
	s.topDir = top
	pre := ""
	if top != "" {
		pre = top + "/"
	}
	for n := range s.meta {
		if strings.HasPrefix(n, pre+"cp/") || n == pre+"userdata/main" {
			return true
		}
	}
	return false
}

func parseKV(b []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// parseYAMLish reads the flat YAML of cPanel userdata files: top-level
// scalars, lists ("  - x") and one-level maps ("  k: v").
func parseYAMLish(b []byte) (scalars map[string]string, lists map[string][]string, maps map[string]map[string]string) {
	scalars, lists, maps = map[string]string{}, map[string][]string{}, map[string]map[string]string{}
	cur := ""
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \r")
		if line == "" || line == "---" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		unq := func(s string) string { return strings.Trim(strings.TrimSpace(s), `'"`) }
		if line[0] != ' ' && line[0] != '-' {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			cur = strings.TrimSpace(k)
			if v = strings.TrimSpace(v); v != "" && v != "{}" && v != "[]" {
				scalars[cur] = unq(v)
			}
			continue
		}
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "- ") {
			lists[cur] = append(lists[cur], unq(t[2:]))
		} else if k, v, ok := strings.Cut(t, ":"); ok && cur != "" {
			if maps[cur] == nil {
				maps[cur] = map[string]string{}
			}
			maps[cur][unq(k)] = unq(v)
		}
	}
	return
}

var domainRe = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func okDomain(d string) bool { return len(d) <= 253 && domainRe.MatchString(d) }

func analyseCPanel(s *scan) (*Model, error) {
	m := &Model{Format: FormatCPanel, Root: s.topDir, Home: HomeInfo{Prefix: "homedir"}}
	get := func(rel string) []byte { return s.meta[m.Member(rel)] }
	user := ""
	if s.topDir != "" {
		user = s.topDir[strings.LastIndexAny(s.topDir, "-_")+1:]
	}
	var kv map[string]string
	for n, b := range s.meta {
		if strings.HasPrefix(n, m.Member("cp/")) {
			kv = parseKV(b)
			if user == "" {
				user = path.Base(n)
			}
			break
		}
	}
	if kv == nil {
		kv = map[string]string{}
	}
	if u := strings.ToLower(kv["USER"]); u != "" {
		user = u
	}
	m.Limits = cpLimits(kv, get("quota"))
	if f := strings.SplitN(strings.TrimSpace(string(get("shadow"))), ":", 3); len(f) > 0 {
		h := f[0]
		if !strings.HasPrefix(h, "$") && len(f) > 1 { // a whole line of /etc/shadow
			h = f[1]
		}
		h = strings.TrimLeft(h, "!*") // a suspended or moved account is locked
		if strings.HasPrefix(h, "$") {
			m.Secrets.Account, m.HasPassword = h, true
		}
	}
	m.Account = Account{Username: user, Email: kv["CONTACTEMAIL"], Plan: kv["PLAN"], IP: kv["IP"], MainDomain: strings.ToLower(kv["DNS"])}

	seen := map[string]bool{}
	helper := map[string]string{} // addon domain → its internal subdomain, which holds the settings
	add := func(name, kind string) {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || seen[name] {
			return
		}
		if !okDomain(name) {
			m.Warnings = append(m.Warnings, "skipped invalid domain "+trunc(name))
			return
		}
		seen[name] = true
		d := Domain{Name: name, Kind: kind}
		conf := name
		if helper[name] != "" {
			conf = helper[name]
		}
		if b := get("userdata/" + conf); b != nil {
			sc, _, _ := parseYAMLish(b)
			d.DocRoot = underHome(sc["documentroot"])
			d.PHP = distro.PHPVersionOf(sc["phpversion"]) // ea-php83, alt-php83
		}
		m.Domains = append(m.Domains, d)
	}
	if b := get("userdata/main"); b != nil {
		sc, ls, mp := parseYAMLish(b)
		if sc["main_domain"] != "" {
			m.Account.MainDomain = strings.ToLower(sc["main_domain"])
		}
		add(m.Account.MainDomain, "main")
		addonSubs := map[string]bool{}
		keys := make([]string, 0, len(mp["addon_domains"]))
		for k, v := range mp["addon_domains"] {
			keys = append(keys, k)
			addonSubs[strings.ToLower(v)] = true
			helper[strings.ToLower(k)] = strings.ToLower(v)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k, "addon")
		}
		for _, p := range ls["parked_domains"] {
			add(p, "parked")
		}
		for _, sd := range ls["sub_domains"] {
			if !addonSubs[strings.ToLower(sd)] { // addon helper subdomains are internal
				add(sd, "sub")
			}
		}
	} else {
		add(m.Account.MainDomain, "main")
		for i := 1; i < 1000; i++ {
			v, ok := kv["DNS"+strconv.Itoa(i)]
			if !ok {
				break
			}
			add(v, "addon")
		}
	}

	pre := m.Member("")
	if m.Root != "" {
		pre = m.Root + "/"
	}
	boxDone := map[string]bool{}
	addBoxes := func(dir, rest, n string) {
		dom, file, _ := strings.Cut(rest, "/")
		if dom = strings.ToLower(dom); file == "passwd" && okDomain(dom) && !boxDone[dom] {
			boxDone[dom] = true
			m.Mailboxes = append(m.Mailboxes, parseMailboxes(dom, s.meta[n], get(dir+dom+"/shadow"), get(dir+dom+"/quota"))...)
		}
	}
	parts := map[string]bool{}
	for _, n := range s.names {
		rel := strings.TrimPrefix(n, pre)
		if s.sizes[n] == 0 { // folders and empty files say nothing
			continue
		}
		top, rest, _ := strings.Cut(rel, "/")
		switch top {
		case "mysql":
			if strings.HasSuffix(rest, ".sql") && !strings.Contains(rest, "/") {
				db := strings.TrimSuffix(rest, ".sql")
				if db == "" {
					continue
				}
				m.Databases = append(m.Databases, Database{Name: db, Dump: "mysql/" + rest, Bytes: s.sizes[n]})
			}
		case "dnszones":
			if strings.HasSuffix(rest, ".db") && !strings.Contains(rest, "/") {
				d := strings.ToLower(strings.TrimSuffix(rest, ".db"))
				if okDomain(d) {
					m.Zones = append(m.Zones, Zone{Domain: d, Member: "dnszones/" + rest, Text: string(s.meta[n])})
				}
			}
		case "va":
			if rest != "" && !strings.Contains(rest, "/") {
				m.Forwarders = append(m.Forwarders, parseVA(user, strings.ToLower(rest), s.meta[n])...)
			}
		case "etc":
			addBoxes("etc/", rest, n)
		case "apache_tls":
			dom, file, _ := strings.Cut(strings.ToLower(rest), "/")
			if pem := s.meta[n]; okDomain(dom) && (file == "" || file == "combined") && len(pem) > 0 {
				if m.Secrets.Certs == nil {
					m.Secrets.Certs = map[string]string{}
				}
				m.Secrets.Certs[dom] = string(pem)
				m.Certs = append(m.Certs, Cert{Domain: dom, HasKey: strings.Contains(string(pem), "PRIVATE KEY-----")})
			}
		case "cron":
			m.Cron, m.CronEmail = parseCron(s.meta[n])
		case "proftpdpasswd":
			parseFTP(m, s.meta[n])
		case "homedir":
			analyseMail(m, s, n, rest)
			if e, ok := strings.CutPrefix(rest, "etc/"); ok {
				addBoxes("homedir/etc/", e, n)
			}
		case "meta":
			if rest == path.Base(listsName) {
				var l []MailList
				if err := json.Unmarshal(s.meta[n], &l); err != nil || len(l) > 1000 {
					m.Warnings = append(m.Warnings, "mailing lists: the file is damaged")
					continue
				}
				m.Lists = append(m.Lists, l...)
				continue
			}
			parts[top] = true
		case "mm":
			if d, f, _ := strings.Cut(rest, "/"); f == "config.pck" && !strings.HasPrefix(d, "mailman") {
				if l, err := parseList(d, s.meta[n]); err == nil {
					m.Lists = append(m.Lists, l)
				} else {
					m.Warnings = append(m.Warnings, "mailing list "+trunc(d)+": "+err.Error())
				}
			}
		case "psql":
			if db := strings.TrimSuffix(rest, ".tar"); db != rest && db != "" && !strings.Contains(db, "/") {
				m.PGDatabases = append(m.PGDatabases, Database{Name: db, Dump: "psql/" + rest, Bytes: s.sizes[n]})
			}
		case "domainkeys":
			if d, ok := strings.CutPrefix(rest, "private/"); ok && okDomain(d) && strings.Contains(string(s.meta[n]), "PRIVATE KEY") {
				if m.Secrets.DKIM == nil {
					m.Secrets.DKIM = map[string]string{}
				}
				m.Secrets.DKIM[d] = string(s.meta[n])
			}
		case "sslcerts", "sslkeys", "ssl":
			parts["ssl"] = true
		case "vf", "vfilters", "fp", "logs", "bandwidth", "mma", "suspended", "suspendinfo", "homedir.tar", "pgsql", "authnames", "ips", "resellerconfig", "resellerfeatures", "resellerpackages", "nobodyfiles", "locale", "sds", "sds2", "shells", "counters", "httpfiles", "interchange", "my.cnf", "ssldomain", "team":
			parts[top] = true
		}
	}
	reasons := map[string]string{
		"ssl":         "stored certificates and keys that no website uses are not imported",
		"vf":          "the generated form of the mail filters; the filters themselves are imported",
		"vfilters":    "the generated form of the mail filters; the filters themselves are imported",
		"fp":          "FTP accounts are not imported; re-create them",
		"pgsql":       "PostgreSQL dumps are not imported automatically",
		"mma":         "Mailman list archives are not imported",
		"homedir.tar": "nested homedir.tar (legacy layout) is not extracted; re-export with a current cPanel",
		"team":        "cPanel team users are not imported",
	}
	for i, c := range m.Certs { // the certificate of an addon domain is filed under its internal subdomain
		for addon, sub := range helper {
			if sub == c.Domain && m.Secrets.Certs[addon] == "" {
				m.Secrets.Certs[addon] = m.Secrets.Certs[sub]
				delete(m.Secrets.Certs, sub)
				m.Certs[i].Domain = addon
			}
		}
	}
	m.PGUsers, m.Secrets.PG = parsePG(m.Account.Username, get("psql_users.sql"), get("psql_grants.sql"), m.PGDatabases)
	parseGrants(m, get("mysql.sql"), get("mysql.sql-auth.json"))
	if len(m.Certs) > 0 {
		delete(parts, "ssl") // the same certificates
	}
	keys := make([]string, 0, len(parts))
	for k := range parts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r, ok := reasons[k]
		if !ok {
			r = "cPanel-specific data, not used by xPanel"
		}
		m.Unsupported = append(m.Unsupported, ReportItem{Part: k, Reason: r})
	}
	if m.Account.Username == "" || m.Account.MainDomain == "" {
		return nil, errf(ErrFormat, "cPanel archive without account user or main domain")
	}
	homeStats(m, s)
	return m.normalise(), nil
}

var (
	homeRe  = regexp.MustCompile(`^/home[^/]*/[^/]+(?:/(.*))?$`)
	grantRe = regexp.MustCompile("(?i)^GRANT (.+?) ON [`'\"]?([^`'\"]+?)[`'\"]?\\.\\* TO [`'\"]([^`'\"]+)[`'\"]@")
	hashRe  = regexp.MustCompile(`(?i)(?:PASSWORD|AS|USING) '(\*[0-9A-F]{40})'`)
	ownerRe = regexp.MustCompile("(?i)^(?:GRANT USAGE ON \\*\\.\\* TO|CREATE USER(?: IF NOT EXISTS)?|ALTER USER) [`'\"]([^`'\"]+)[`'\"]@")
	nativeH = regexp.MustCompile(`^\*[0-9A-F]{40}$`)
	ftpName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
)

// analyseMail reads what the home directory keeps about mail.
func analyseMail(m *Model, s *scan, n, rest string) {
	if a, ok := strings.CutPrefix(rest, ".autorespond/"); ok {
		if !strings.Contains(a, "@") || strings.Contains(a, "/") || strings.HasSuffix(a, ".conf") || strings.HasSuffix(a, ".json") {
			return
		}
		if r, ok := parseResponder(a, s.meta[n], s.meta[n+".conf"], s.meta[n+".json"]); ok {
			m.Autoresponders = append(m.Autoresponders, r)
		}
		return
	}
	if path.Base(rest) != "filter.yaml" {
		return
	}
	box := ""
	if rest != ".cpanel/filter.yaml" {
		p := strings.Split(rest, "/") // etc/domain/name/filter.yaml
		if len(p) != 4 || p[0] != "etc" || !okDomain(p[1]) {
			return
		}
		box = strings.ToLower(p[2] + "@" + p[1])
	}
	for _, f := range readFilters(s.meta[n]) {
		x, err := convertFilter(box, f)
		if err != nil {
			m.Warnings = append(m.Warnings, "mail filter "+trunc(f.name)+" "+box+": "+err.Error())
			continue
		}
		m.Filters = append(m.Filters, x)
	}
}

// underHome returns an absolute path of the source relative to its home directory.
func underHome(p string) string {
	if m := homeRe.FindStringSubmatch(strings.TrimRight(p, "/")); m != nil {
		return m[1]
	}
	return ""
}

func cpLimits(kv map[string]string, quota []byte) Limitset {
	out := Limitset{}
	set := func(name, v string, div int64) {
		v = strings.TrimSpace(v)
		if strings.EqualFold(v, "unlimited") {
			out[name] = -1
		} else if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			out[name] = n / div
		}
	}
	for k, n := range map[string]string{"MAXADDON": "addon", "MAXPARK": "parked", "MAXSUB": "sub", "MAXPOP": "email", "MAXSQL": "db", "MAXFTP": "ftp", "MAXLST": "lists", "MAX_EMAILACCT_QUOTA": "mail_quota_mb", "MAX_EMAIL_PER_HOUR": "hourly_mail"} {
		set(n, kv[k], 1)
	}
	set("bandwidth_mb", kv["BWLIMIT"], 1<<20)
	if out["bandwidth_mb"] == 0 { // 0 = no limit there
		out["bandwidth_mb"] = -1
	}
	set("disk_mb", string(quota), 1)
	if out["disk_mb"] == 0 {
		out["disk_mb"] = -1
	}
	return out
}

var cronMacro = map[string]string{"@hourly": "0 * * * *", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@weekly": "0 0 * * 0", "@monthly": "0 0 1 * *", "@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *"}

var cronVar = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\s*=`)

func parseCron(b []byte) (jobs []CronJob, mail string) {
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' {
			continue
		}
		if cronVar.MatchString(l) {
			if k, v, _ := strings.Cut(l, "="); strings.TrimSpace(k) == "MAILTO" {
				mail = strings.Trim(strings.TrimSpace(v), `"'`)
			}
			continue
		}
		if m, rest, ok := strings.Cut(l, " "); ok && cronMacro[m] != "" {
			l = cronMacro[m] + " " + rest
		}
		var j CronJob
		ok := true
		for i := range j.Schedule {
			f, rest, more := strings.Cut(strings.TrimLeft(strings.ReplaceAll(l, "\t", " "), " "), " ")
			j.Schedule[i], l = f, rest
			ok = ok && more
		}
		if j.Command = strings.TrimSpace(l); ok && j.Command != "" {
			jobs = append(jobs, j)
		}
	}
	return jobs, mail
}

// parseFTP reads login:hash:uid:gid:user:directory:shell lines.
func parseFTP(m *Model, b []byte) {
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(strings.TrimSpace(l), ":")
		if len(f) < 6 {
			continue
		}
		name, dom, ok := strings.Cut(strings.ToLower(f[0]), "@")
		if !ok {
			dom = m.Account.MainDomain
		}
		if name == m.Account.Username || name == m.Account.Username+"_logs" || name == "ftp" || name == "anonymous" || !ftpName.MatchString(name) || !okDomain(dom) {
			continue // the account itself and the built-in logins
		}
		a := FTPAccount{Login: name + "@" + dom, Dir: underHome(f[5])}
		if strings.HasPrefix(f[1], "$") {
			if m.Secrets.FTP == nil {
				m.Secrets.FTP = map[string]string{}
			}
			m.Secrets.FTP[a.Login], a.HasHash = f[1], true
		}
		m.FTP = append(m.FTP, a)
	}
}

func parseGrants(m *Model, sql, auth []byte) {
	dbs := map[string]bool{}
	for _, d := range m.Databases {
		dbs[d.Name] = true
	}
	users, order := map[string]map[string][]string{}, []string{}
	know := func(u string) bool {
		if u == m.Account.Username { // the panel's own login
			return false
		}
		if users[u] == nil {
			users[u] = map[string][]string{}
			order = append(order, u)
		}
		return true
	}
	hash := map[string]string{}
	for _, l := range strings.Split(string(sql), "\n") {
		l = strings.TrimSpace(l)
		if o := ownerRe.FindStringSubmatch(l); o != nil && know(o[1]) {
			if h := hashRe.FindStringSubmatch(l); h != nil {
				hash[o[1]] = strings.ToUpper(h[1])
			}
			continue
		}
		g := grantRe.FindStringSubmatch(l)
		if g == nil {
			continue
		}
		db := strings.NewReplacer(`\_`, "_", `\%`, "%").Replace(g[2])
		if !dbs[db] || !know(g[3]) {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(g[1]), "ALL") {
			users[g[3]][db] = []string{"ALL"}
			continue
		}
		for _, p := range strings.Split(g[1], ",") {
			users[g[3]][db] = append(users[g[3]][db], strings.ToUpper(strings.TrimSpace(p)))
		}
	}
	var js map[string]map[string]struct {
		Hash string `json:"pass_hash"`
	}
	if json.Unmarshal(auth, &js) == nil {
		for u, hosts := range js {
			for _, h := range hosts {
				if x := strings.ToUpper(h.Hash); nativeH.MatchString(x) && users[u] != nil {
					hash[u] = x
				}
			}
		}
	}
	sort.Strings(order)
	for _, u := range order {
		x := DBUser{Name: u, Grants: []DBGrant{}, HasHash: hash[u] != ""}
		names := make([]string, 0, len(users[u]))
		for d := range users[u] {
			names = append(names, d)
		}
		sort.Strings(names)
		for _, d := range names {
			slices.Sort(users[u][d])
			x.Grants = append(x.Grants, DBGrant{DB: d, Privileges: slices.Compact(users[u][d])})
		}
		m.DBUsers = append(m.DBUsers, x)
	}
	if len(hash) > 0 {
		m.Secrets.DB = hash
	}
}

func parseVA(account, domain string, b []byte) []Forwarder {
	var out []Forwarder
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		from, to, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		from = strings.ToLower(strings.TrimSpace(from))
		to = strings.Trim(strings.TrimSpace(to), `"`)
		if from == "*" && (to == account || strings.EqualFold(to, ":fail: No Such User Here")) {
			continue // what happens here without a default address
		}
		if !strings.Contains(from, "@") {
			from += "@" + domain
		}
		if l := strings.ToLower(to); strings.HasPrefix(l, ":fail:") || l == ":blackhole:" {
			out = append(out, Forwarder{From: from, To: []string{to}})
			continue
		}
		var tos []string
		for _, t := range strings.Split(to, ",") {
			t = strings.Trim(strings.TrimSpace(t), `"`)
			// only plain addresses; pipes (|cmd), files (/path) and :fail: are never imported
			if t != "" && strings.Contains(t, "@") && !strings.ContainsAny(t, "|/: \t") {
				tos = append(tos, strings.ToLower(t))
			}
		}
		if len(tos) > 0 {
			out = append(out, Forwarder{From: from, To: tos})
		}
	}
	return out
}

func parseMailboxes(domain string, passwd, shadow, quota []byte) []Mailbox {
	hashes := map[string]string{}
	for _, l := range strings.Split(string(shadow), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 2 {
			continue
		}
		if h := strings.TrimLeft(f[1], "!*"); strings.HasPrefix(h, "$") {
			hashes[f[0]] = h
		}
	}
	quotas := map[string]int64{}
	for _, l := range strings.Split(string(quota), "\n") {
		k, v, ok := strings.Cut(l, ":")
		if ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				quotas[k] = n / (1 << 20)
			}
		}
	}
	var out []Mailbox
	for _, l := range strings.Split(string(passwd), "\n") {
		local, _, ok := strings.Cut(l, ":")
		local = strings.ToLower(strings.TrimSpace(local))
		if !ok || local == "" || strings.ContainsAny(local, "@/ ") {
			continue
		}
		h := hashes[local]
		out = append(out, Mailbox{Address: local + "@" + domain, QuotaMB: quotas[local], Hash: h, HasHash: h != ""})
	}
	return out
}

// ---- HestiaCP -----------------------------------------------------------------

func isHestia(s *scan) bool {
	if s.meta["hestia/user.conf"] != nil {
		return true
	}
	for _, n := range s.names {
		if n == "pam/passwd" || strings.HasPrefix(n, "hestia/") || strings.HasPrefix(n, "vesta/") {
			return true
		}
	}
	return false
}

// analyseHestia recognises a HestiaCP backup but does not import it yet:
// its per-domain payloads are nested tar.zst archives (follow-up).
func analyseHestia(s *scan) (*Model, error) {
	return nil, errf(ErrUnsupported, "HestiaCP backups are recognised but not importable yet (planned follow-up)")
}
