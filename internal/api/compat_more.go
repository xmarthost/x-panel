package api

// More functions for administrators: zones, packages, resellers, services,
// certificates, tokens. Each of them is a request of the panel's own API.

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/svcctl"
	"github.com/xmarthost/x-panel/internal/validate"
)

var compatMore = map[string]func(*compatCall) (any, error){
	"listzones": whmListZones, "dumpzone": whmDumpZone, "addzonerecord": whmZoneAdd, "editzonerecord": whmZoneEdit, "removezonerecord": whmZoneRemove,
	"resetzone": func(c *compatCall) (any, error) {
		d, err := c.zone()
		if err != nil {
			return nil, err
		}
		return nil, c.call("POST", fmt.Sprintf("/admin/as/%d/user/dns/%s/reset", d.UserID, d.Name), nil, nil)
	},
	"adddns": func(c *compatCall) (any, error) {
		if c.arg("domain") == "" {
			return nil, needArg("domain")
		}
		in := ServerZoneReq{Domain: c.arg("domain"), IP: c.arg("ip")}
		if u := c.arg("trueowner"); u != "" {
			c.args.Set("user", u)
			a, err := c.acct()
			if err != nil {
				return nil, err
			}
			in.AccountID = a.ID
		}
		return nil, c.call("POST", "/admin/dns-zones", in, nil)
	},
	"killdns": func(c *compatCall) (any, error) {
		if c.arg("domain") == "" {
			return nil, needArg("domain")
		}
		return nil, c.call("DELETE", "/admin/dns-zones/"+strings.ToLower(c.arg("domain")), nil, nil)
	},
	"editquota":  func(c *compatCall) (any, error) { return whmLimit(c, "quota", "disk_mb") },
	"limitbw":    func(c *compatCall) (any, error) { return whmLimit(c, "bwlimit", "bandwidth_mb") },
	"modifyacct": whmModify,
	"setsiteip": func(c *compatCall) (any, error) {
		if net.ParseIP(c.arg("ip")) == nil {
			return nil, needArg("ip")
		}
		return nil, c.onAcct("PUT", "/ip", map[string]string{"ip": c.arg("ip")})
	},
	"addpkg": whmAddPkg, "editpkg": whmEditPkg, "killpkg": whmKillPkg,
	"setupreseller": func(c *compatCall) (any, error) {
		return nil, c.onAcct("POST", "/reseller", MakeResellerReq{OwnSelf: c.on("makeowner")})
	},
	"unsetupreseller": func(c *compatCall) (any, error) { return nil, c.onAcct("DELETE", "/reseller", nil) },
	"acctcounts":      whmAcctCounts,
	"showbw":          whmShowBW,
	"get_disk_usage":  whmDiskUsage,
	"verify_new_username": func(c *compatCall) (any, error) {
		name := c.arg("user")
		if name == "" {
			return nil, needArg("user")
		}
		if validate.Username(name) != nil {
			return nil, compatErr("The username “" + name + "” is not valid.")
		}
		l, err := c.accts()
		if err == nil && slices.ContainsFunc(l, func(a compatAcct) bool { return a.Username == name }) {
			err = compatErr("The username “" + name + "” is taken.")
		}
		return nil, err
	},
	"restartservice": whmRestartService, "servicestatus": whmServiceStatus,
	"start_autossl_check_for_all_users": func(c *compatCall) (any, error) { return whmAutoSSL(c, 0) },
	"start_autossl_check_for_one_user": func(c *compatCall) (any, error) {
		a, err := c.acct()
		if err != nil {
			return nil, err
		}
		return whmAutoSSL(c, a.ID)
	},
	"installssl": whmInstallSSL, "fetchsslinfo": whmFetchSSL, "fetch_ssl_vhosts": whmSSLVhosts,
	"api_token_create": whmTokenCreate, "api_token_list": whmTokenList, "api_token_revoke": whmTokenRevoke,
	"myprivs":           func(*compatCall) (any, error) { return map[string]any{"privileges": []map[string]any{{"all": 1}}}, nil },
	"get_maximum_users": func(*compatCall) (any, error) { return map[string]any{"maximum_users": 0}, nil },
	"list_databases":    whmListDatabases,
	// accounts are never spread over several servers here
	"list_user_child_nodes":    func(*compatCall) (any, error) { return map[string]any{"payload": []any{}}, nil },
	"list_linked_server_nodes": func(*compatCall) (any, error) { return map[string]any{"payload": []any{}}, nil },
	"reboot": func(c *compatCall) (any, error) {
		return map[string]any{"reboot": "reboot"}, c.call("POST", "/admin/reboot", map[string]bool{"force": c.on("force")}, nil)
	},
}

// ---- zones -----------------------------------------------------------------------------

func (c *compatCall) zone() (compatDom, error) {
	name := strings.ToLower(strings.TrimSuffix(c.arg("domain", "zone"), "."))
	if name == "" {
		return compatDom{}, needArg("domain")
	}
	l, err := c.allDomains()
	if err != nil {
		return compatDom{}, err
	}
	for _, d := range l {
		if d.Name == name && d.Kind != "sub" {
			return d, nil
		}
	}
	return compatDom{}, compatErr("There is no zone “" + name + "”.")
}

func whmListZones(c *compatCall) (any, error) {
	l, err := c.allDomains()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, d := range l {
		if d.Kind != "sub" {
			out = append(out, map[string]any{"domain": d.Name, "zonefile": d.Name + ".db"})
		}
	}
	return map[string]any{"zone": out}, nil
}

type zoneLine struct {
	rpc.DNSRecord
	line int
}

// zoneLines numbers the records the same way every time, so that a number of
// dumpzone names a record in the other functions.
func (c *compatCall) zoneLines(d compatDom) ([]zoneLine, error) {
	var z struct {
		Records []rpc.DNSRecord `json:"records"`
	}
	if err := c.call("GET", fmt.Sprintf("/admin/as/%d/user/dns/%s?limit=100000", d.UserID, d.Name), nil, &z); err != nil {
		return nil, err
	}
	rank := func(t string) int { return slices.Index([]string{"NS", "SOA"}, t) }
	sort.SliceStable(z.Records, func(i, j int) bool {
		a, b := z.Records[i], z.Records[j]
		if x, y := rank(a.Type), rank(b.Type); x != y {
			return x > y
		}
		return a.Name+"\x00"+a.Type+"\x00"+a.Content < b.Name+"\x00"+b.Type+"\x00"+b.Content
	})
	out := make([]zoneLine, 0, len(z.Records))
	for i, r := range z.Records {
		out = append(out, zoneLine{r, i + 2}) // line 1 is the default TTL
	}
	return out, nil
}

func fqdn(n string) string { return strings.TrimSuffix(n, ".") + "." }

func zoneRow(r zoneLine) map[string]any {
	m := map[string]any{"Line": r.line, "Lines": 1, "name": fqdn(r.Name), "type": r.Type, "ttl": strconv.Itoa(r.TTL), "class": "IN"}
	f := strings.Fields(r.Content)
	at := func(i int) string {
		if i < len(f) {
			return f[i]
		}
		return ""
	}
	switch r.Type {
	case "A", "AAAA":
		m["address"] = r.Content
	case "CNAME":
		m["cname"] = strings.TrimSuffix(r.Content, ".")
	case "NS":
		m["nsdname"] = strings.TrimSuffix(r.Content, ".")
	case "PTR":
		m["ptrdname"] = strings.TrimSuffix(r.Content, ".")
	case "MX":
		m["preference"], m["exchange"] = at(0), strings.TrimSuffix(at(1), ".")
	case "SRV":
		m["priority"], m["weight"], m["port"], m["target"] = at(0), at(1), at(2), strings.TrimSuffix(at(3), ".")
	case "CAA":
		m["flag"], m["tag"], m["value"] = at(0), at(1), strings.Trim(strings.Join(f[min(2, len(f)):], " "), `"`)
	case "TXT":
		m["txtdata"] = strings.ReplaceAll(strings.Trim(r.Content, `"`), `" "`, "")
		m["unencoded"] = 1
	case "SOA":
		m["mname"], m["rname"], m["serial"], m["refresh"], m["retry"], m["expire"], m["minimum"] = strings.TrimSuffix(at(0), "."), strings.TrimSuffix(at(1), "."), at(2), at(3), at(4), at(5), at(6)
	default:
		m["record"] = r.Content
	}
	return m
}

func whmDumpZone(c *compatCall) (any, error) {
	d, err := c.zone()
	if err != nil {
		return nil, err
	}
	l, err := c.zoneLines(d)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{{"Line": 1, "type": "$TTL", "ttl": "14400"}}
	for _, r := range l {
		rows = append(rows, zoneRow(r))
	}
	return map[string]any{"zone": []any{map[string]any{"record": rows}}}, nil
}

// zoneContent makes the content of a record from the parameters; old are the
// ones of the record that is edited.
func (c *compatCall) zoneContent(typ string, old map[string]any) (string, error) {
	get := func(name string) string {
		if v := c.arg(name); v != "" {
			return v
		}
		v, _ := old[name].(string)
		return v
	}
	keys := map[string][]string{"A": {"address"}, "AAAA": {"address"}, "CNAME": {"cname"}, "NS": {"nsdname"}, "PTR": {"ptrdname"}, "MX": {"preference", "exchange"},
		"SRV": {"priority", "weight", "port", "target"}, "CAA": {"flag", "tag", "value"}, "TXT": {"txtdata"}}[typ]
	if keys == nil {
		return "", compatErr("Records of the type “" + typ + "” cannot be changed with this function.")
	}
	out := []string{}
	for _, k := range keys {
		v := get(k)
		if v == "" && (k == "preference" || k == "priority" || k == "weight" || k == "flag") {
			v = "0"
		}
		if v == "" {
			return "", needArg(k)
		}
		switch k {
		case "cname", "nsdname", "ptrdname", "exchange", "target":
			v = fqdn(v)
		case "value":
			v = `"` + strings.Trim(v, `"`) + `"`
		}
		out = append(out, v)
	}
	return strings.Join(out, " "), nil
}

func (c *compatCall) putSet(d compatDom, name, typ string, ttl int, recs []string) error {
	return c.call("PUT", fmt.Sprintf("/admin/as/%d/user/dns/%s/rrset", d.UserID, d.Name), RRSetReq{Name: fqdn(name), Type: typ, TTL: ttl, Records: recs}, nil)
}

func (c *compatCall) dropSet(d compatDom, name, typ string) error {
	return c.call("DELETE", fmt.Sprintf("/admin/as/%d/user/dns/%s/rrset/%s/%s", d.UserID, d.Name, strings.TrimSuffix(name, "."), typ), nil, nil)
}

func setOf(l []zoneLine, name, typ string, without int) []string {
	out := []string{}
	for _, r := range l {
		if r.Type == typ && strings.EqualFold(fqdn(r.Name), fqdn(name)) && r.line != without {
			out = append(out, r.Content)
		}
	}
	return out
}

func whmZoneAdd(c *compatCall) (any, error) {
	d, err := c.zone()
	if err != nil {
		return nil, err
	}
	typ, name := strings.ToUpper(c.arg("type")), strings.ToLower(c.arg("name"))
	if typ == "" {
		return nil, needArg("type")
	}
	if name == "" || name == "@" {
		name = d.Name + "."
	} else if !strings.HasSuffix(name, ".") {
		name += "." + d.Name + "."
	}
	rec, err := c.zoneContent(typ, nil)
	if err != nil {
		return nil, err
	}
	l, err := c.zoneLines(d)
	if err != nil {
		return nil, err
	}
	ttl, _ := strconv.Atoi(c.arg("ttl"))
	if ttl <= 0 {
		ttl = 14400
	}
	return nil, c.putSet(d, name, typ, ttl, append(setOf(l, name, typ, 0), rec))
}

func (c *compatCall) zoneLine() (compatDom, []zoneLine, zoneLine, error) {
	d, err := c.zone()
	if err != nil {
		return d, nil, zoneLine{}, err
	}
	n, err := strconv.Atoi(c.arg("line", "Line"))
	if err != nil {
		return d, nil, zoneLine{}, needArg("line")
	}
	l, err := c.zoneLines(d)
	if err != nil {
		return d, nil, zoneLine{}, err
	}
	for _, r := range l {
		if r.line == n {
			return d, l, r, nil
		}
	}
	return d, nil, zoneLine{}, compatErr("The zone has no line " + strconv.Itoa(n) + ".")
}

func whmZoneEdit(c *compatCall) (any, error) {
	d, l, r, err := c.zoneLine()
	if err != nil {
		return nil, err
	}
	if t := strings.ToUpper(c.arg("type")); t != "" && t != r.Type {
		return nil, compatErr("The type of a record cannot be changed. Remove it and add another one.")
	}
	if n := strings.ToLower(c.arg("name")); n != "" && !strings.EqualFold(fqdn(n), fqdn(r.Name)) && !strings.EqualFold(n+"."+d.Name+".", fqdn(r.Name)) {
		return nil, compatErr("The name of a record cannot be changed. Remove it and add another one.")
	}
	rec, err := c.zoneContent(r.Type, zoneRow(r))
	if err != nil {
		return nil, err
	}
	ttl := r.TTL
	if n, err := strconv.Atoi(c.arg("ttl")); err == nil && n > 0 {
		ttl = n
	}
	return nil, c.putSet(d, r.Name, r.Type, ttl, append(setOf(l, r.Name, r.Type, r.line), rec))
}

func whmZoneRemove(c *compatCall) (any, error) {
	d, l, r, err := c.zoneLine()
	if err != nil {
		return nil, err
	}
	if r.Type == "SOA" {
		return nil, compatErr("The SOA record belongs to the zone and stays.")
	}
	if rest := setOf(l, r.Name, r.Type, r.line); len(rest) > 0 {
		return nil, c.putSet(d, r.Name, r.Type, r.TTL, rest)
	}
	return nil, c.dropSet(d, r.Name, r.Type)
}

// ---- accounts and packages ---------------------------------------------------------------

func (c *compatCall) limitArg(arg string) (int64, error) {
	v := strings.ToLower(c.arg(arg))
	if v == "unlimited" || v == "0" && (arg == "quota" || arg == "bwlimit") {
		return -1, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, compatErr("The parameter “" + arg + "” is not a number.")
	}
	return n, nil
}

func whmLimit(c *compatCall, arg, key string) (any, error) {
	if c.arg(arg) == "" {
		return nil, needArg(arg)
	}
	n, err := c.limitArg(arg)
	if err != nil {
		return nil, err
	}
	return nil, c.onAcct("PUT", "/modify", map[string]any{"limits": map[string]int64{key: n}})
}

func whmModify(c *compatCall) (any, error) {
	a, err := c.acct()
	if err != nil {
		return nil, err
	}
	if d := strings.ToLower(c.arg("DNS", "domain")); d != "" && d != a.PrimaryDomain {
		return nil, compatErr("The main domain is changed in Modify an Account.")
	}
	in, limits := map[string]any{}, map[string]int64{}
	for arg, key := range map[string]string{"QUOTA": "disk_mb", "BWLIMIT": "bandwidth_mb", "MAXPARK": "max_aliases", "MAXPOP": "max_email", "MAXSQL": "max_db", "MAXFTP": "max_ftp", "MAXADDON": "+max_addon_domains", "MAXSUB": "+max_subdomains"} {
		for _, a := range []string{arg, strings.ToLower(arg)} {
			if c.arg(a) == "" {
				continue
			}
			n, err := c.limitArg(a)
			if err != nil {
				return nil, err
			}
			if k, ok := strings.CutPrefix(key, "+"); ok {
				in[k] = n
			} else {
				limits[key] = n
			}
			break
		}
	}
	if len(limits) > 0 {
		in["limits"] = limits
	}
	if v := c.arg("CONTACTEMAIL", "contactemail"); v != "" {
		in["email"] = v
	}
	if v := c.arg("LANG", "LOCALE", "locale"); v != "" {
		in["lang"] = v
	}
	if v := c.arg("HASSHELL", "shell"); v != "" {
		in["shell_access"] = v == "1" || v == "y"
	}
	if v := c.arg("owner", "OWNER"); v != "" {
		id := int64(0)
		if v != "root" {
			var all []compatAcct
			if err := c.call("GET", "/admin/accounts?limit=100000", nil, &all); err != nil {
				return nil, err
			}
			i := slices.IndexFunc(all, func(a compatAcct) bool { return a.Username == v && a.Role == "reseller" })
			if i < 0 {
				return nil, compatErr("The reseller “" + v + "” does not exist.")
			}
			id = all[i].ID
		}
		in["owner_id"] = id
	}
	if len(in) > 0 {
		if err := c.onAcct("PUT", "/modify", in); err != nil {
			return nil, err
		}
	}
	if n := c.arg("newuser"); n != "" && n != a.Username {
		if err := c.onAcct("POST", "/rename", map[string]string{"username": n}); err != nil {
			return nil, err
		}
	}
	pk, err := c.pkgMap()
	if err != nil {
		return nil, err
	}
	return map[string]any{"cpuser": c.acctRow(a, pk)}, nil
}

// pkgArgs puts the parameters of addpkg and editpkg into a package.
func (c *compatCall) pkgArgs(p *store.Package) error {
	for arg, to := range map[string]*int64{"quota": &p.DiskMB, "bwlimit": &p.BandwidthMB, "maxaddon": &p.MaxDomains, "maxsub": &p.MaxSubdomains, "maxpark": &p.MaxAliases,
		"maxpop": &p.MaxEmail, "maxsql": &p.MaxDB, "maxftp": &p.MaxFTP, "maxlst": &p.MaxLists, "max_emailacct_quota": &p.MailQuotaMB, "max_team_users": &p.MaxTeam} {
		if c.arg(arg) != "" {
			n, err := c.limitArg(arg)
			if err != nil {
				return err
			}
			*to = n
		}
	}
	if c.arg("hasshell") != "" {
		if p.Shell = "none"; c.on("hasshell") || c.arg("hasshell") == "y" {
			p.Shell = "normal"
		}
	}
	if c.arg("ip") != "" {
		p.DedicatedIP = c.on("ip") || c.arg("ip") == "y"
	}
	if v := c.arg("language"); v != "" {
		p.Lang = v
	}
	if v := c.arg("featurelist"); v != "" {
		p.FeatureList = v
	}
	return nil
}

func pkgReq(p store.Package) map[string]any {
	return map[string]any{"name": p.Name, "disk_mb": p.DiskMB, "bandwidth_mb": p.BandwidthMB, "max_domains": p.MaxDomains, "max_subdomains": p.MaxSubdomains, "max_aliases": p.MaxAliases,
		"max_email": p.MaxEmail, "max_db": p.MaxDB, "max_ftp": p.MaxFTP, "max_lists": p.MaxLists, "max_team": p.MaxTeam, "mail_quota_mb": p.MailQuotaMB, "hourly_mail": p.HourlyMail,
		"cpu_percent": p.CPUPercent, "memory_mb": p.MemoryMB, "max_tasks": p.MaxTasks, "php_version": p.PHPVersion, "shell": p.Shell, "dedicated_ip": p.DedicatedIP, "lang": p.Lang, "feature_list": p.FeatureList}
}

func whmAddPkg(c *compatCall) (any, error) {
	p := store.Package{Name: c.arg("name"), DiskMB: -1, BandwidthMB: -1, MaxDomains: 0, MaxSubdomains: -1, MaxAliases: 0, MaxEmail: -1, MaxDB: -1, MaxFTP: -1, MaxLists: -1, MaxTeam: 7,
		MailQuotaMB: -1, HourlyMail: -1, CPUPercent: -1, MemoryMB: -1, MaxTasks: -1, Shell: "none"}
	if p.Name == "" {
		return nil, needArg("name")
	}
	if err := c.pkgArgs(&p); err != nil {
		return nil, err
	}
	return map[string]any{"pkg": p.Name}, c.call("POST", "/admin/packages", pkgReq(p), nil)
}

func whmEditPkg(c *compatCall) (any, error) {
	if c.arg("name") == "" {
		return nil, needArg("name")
	}
	p, err := c.packageID(c.arg("name"))
	if err != nil {
		return nil, err
	}
	if err := c.pkgArgs(&p); err != nil {
		return nil, err
	}
	return map[string]any{"pkg": p.Name}, c.call("PUT", fmt.Sprintf("/admin/packages/%d", p.ID), pkgReq(p), nil)
}

func whmKillPkg(c *compatCall) (any, error) {
	name := c.arg("pkgname", "pkg")
	if name == "" {
		return nil, needArg("pkgname")
	}
	p, err := c.packageID(name)
	if err != nil {
		return nil, err
	}
	return nil, c.call("DELETE", fmt.Sprintf("/admin/packages/%d", p.ID), nil, nil)
}

func whmAcctCounts(c *compatCall) (any, error) {
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	who := cmpOr(c.arg("user"), "root")
	on, off := 0, 0
	for _, a := range l {
		if cmpOr(a.OwnerName, "root") != who {
			continue
		}
		if a.Status == "suspended" {
			off++
		} else {
			on++
		}
	}
	return map[string]any{"reseller": map[string]any{"user": who, "active": on, "suspended": off, "limit": ""}}, nil
}

func whmShowBW(c *compatCall) (any, error) {
	now := time.Now()
	y, m := now.Year(), int(now.Month())
	if n, err := strconv.Atoi(c.arg("year")); err == nil {
		y = n
	}
	if n, err := strconv.Atoi(c.arg("month")); err == nil {
		m = n
	}
	var d struct {
		Accounts []bwAccount `json:"accounts"`
		Domains  []bwRow     `json:"domains"`
	}
	if err := c.call("GET", fmt.Sprintf("/admin/bandwidth?month=%04d-%02d", y, m), nil, &d); err != nil {
		return nil, err
	}
	rows, total := []map[string]any{}, int64(0)
	for _, a := range d.Accounts {
		sum, doms := a.FTPBytes, []map[string]any{}
		for _, x := range d.Domains {
			if x.User == a.Username {
				sum += x.Bytes
				doms = append(doms, map[string]any{"domain": x.Domain, "usage": x.Bytes})
			}
		}
		total += sum
		limit := any("unlimited")
		if a.LimitMB >= 0 {
			limit = strconv.FormatInt(a.LimitMB<<20, 10)
		}
		rows = append(rows, map[string]any{"user": a.Username, "maindomain": a.Domain, "owner": cmpOr(a.Owner, "root"), "reseller": yn(a.Reseller), "limit": limit, "totalbytes": sum, "bwusage": doms, "bwlimited": yn(a.Blocked), "deleted": 0})
	}
	return map[string]any{"month": m, "year": y, "reseller": "root", "totalused": total, "acct": rows}, nil
}

func whmDiskUsage(c *compatCall) (any, error) {
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, a := range l {
		used, limit := any(nil), any(nil)
		if a.DiskBytes >= 0 {
			used = a.DiskBytes >> 10
		}
		if a.QuotaMB >= 0 {
			limit = a.QuotaMB << 10
		}
		out = append(out, map[string]any{"user": a.Username, "blocks_used": used, "blocks_limit": limit, "inodes_used": nil, "inodes_limit": nil})
	}
	return map[string]any{"accounts": out}, nil
}

// ---- services --------------------------------------------------------------------------------

func apiHTTPD() string {
	if ea4.Replaced() {
		return "lshttpd"
	}
	for _, u := range []string{"httpd", "apache2"} {
		if svcctl.Have(u) {
			return u
		}
	}
	return "nginx"
}

func whmRestartService(c *compatCall) (any, error) {
	name := c.arg("service")
	if name == "" {
		return nil, needArg("service")
	}
	us, err := svcctl.Units(name, apiHTTPD())
	if err != nil {
		return nil, err
	}
	if len(us) == 0 {
		return nil, compatErr("The service “" + name + "” is not configured on this server.")
	}
	for _, u := range us {
		if err := c.call("POST", "/admin/services/"+u+"/restart", nil, nil); err != nil {
			return nil, err
		}
	}
	return map[string]any{"service": name}, nil
}

func whmServiceStatus(c *compatCall) (any, error) {
	names := []string{"httpd", "crond", "cpanellogd", "cphulkd", "dnsadmin", "exim", "ftpd", "imap", "lmtp", "mysql", "named", "pop", "postgresql", "queueprocd", "rsyslogd", "spamd", "sshd"}
	if n := c.arg("service"); n != "" {
		names = []string{n}
	}
	out := []map[string]any{}
	for _, n := range names {
		us, err := svcctl.Units(n, apiHTTPD())
		if err != nil {
			return nil, err
		}
		row := map[string]any{"name": n, "display_name": n, "installed": yn(len(us) > 0), "enabled": yn(len(us) > 0), "monitored": yn(len(us) > 0), "running": 0}
		for _, u := range us {
			r := svcctl.Inspect(c.r.Context(), n, u)
			row["running"] = yn(r.Running)
		}
		out = append(out, row)
	}
	return map[string]any{"service": out}, nil
}

// ---- certificates -----------------------------------------------------------------------------

func whmAutoSSL(c *compatCall, id int64) (any, error) {
	var out struct {
		Job string `json:"job"`
	}
	err := c.call("POST", "/admin/autossl/run", AutoSSLRunReq{UserID: id}, &out)
	return map[string]any{"pid": 0, "start_time": time.Now().UTC().Format(time.RFC3339), "job": out.Job}, err
}

func (c *compatCall) site() (compatDom, error) {
	name := strings.ToLower(c.arg("domain"))
	if name == "" {
		return compatDom{}, needArg("domain")
	}
	l, err := c.allDomains()
	if err != nil {
		return compatDom{}, err
	}
	for _, d := range l {
		if d.Name == name && d.Kind != "alias" {
			return d, nil
		}
	}
	return compatDom{}, compatErr("There is no site “" + name + "”.")
}

func whmInstallSSL(c *compatCall) (any, error) {
	d, err := c.site()
	if err != nil {
		return nil, err
	}
	if c.arg("crt") == "" {
		return nil, needArg("crt")
	}
	if err := c.call("POST", fmt.Sprintf("/admin/as/%d/user/ssl/install", d.UserID), SSLInstallReq{DomainID: d.ID, Cert: c.arg("crt"), Key: c.arg("key"), Bundle: c.arg("cab")}, nil); err != nil {
		return nil, err
	}
	return map[string]any{"domain": d.Name, "user": d.acct.Username, "ip": d.acct.IP, "status": 1, "message": "The certificate was installed."}, nil
}

func whmFetchSSL(c *compatCall) (any, error) {
	d, err := c.site()
	if err != nil {
		return nil, err
	}
	var x struct {
		Text   string `json:"text"`
		Bundle string `json:"bundle"`
	}
	if err := c.call("GET", fmt.Sprintf("/admin/as/%d/user/ssl/install/%d", d.UserID, d.ID), nil, &x); err != nil {
		return nil, err
	}
	return map[string]any{"domain": d.Name, "user": d.acct.Username, "ip": d.acct.IP, "crt": x.Text, "cab": x.Bundle}, nil // the private key stays on the server
}

func rfcUnix(s string) int64 {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Unix()
	}
	return 0
}

func whmSSLVhosts(c *compatCall) (any, error) {
	l, err := c.allDomains()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, d := range l {
		if d.Kind == "alias" || d.SSLStatus != "active" && d.SSLExpires == "" {
			continue
		}
		out = append(out, map[string]any{"servername": d.Name, "user": d.acct.Username, "owner": cmpOr(d.acct.OwnerName, "root"), "type": d.Kind, "docroot": d.root(), "ip": d.acct.IP, "domains": []string{d.Name}, "crt": map[string]any{"not_after": rfcUnix(d.SSLExpires), "domains": []string{d.Name}}})
	}
	return map[string]any{"vhosts": out}, nil
}

// ---- tokens ------------------------------------------------------------------------------------

type compatToken struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Status    string   `json:"status"`
	Privs     []string `json:"privs"`
	IPAllow   []string `json:"ip_allow"`
	CreatedAt int64    `json:"created_at"`
	ExpiresAt int64    `json:"expires_at"`
}

func (c *compatCall) tokens() ([]compatToken, error) {
	var d struct {
		Tokens []compatToken `json:"tokens"`
	}
	return d.Tokens, c.call("GET", "/account/tokens", nil, &d)
}

func whmTokenCreate(c *compatCall) (any, error) {
	in := TokenCreateReq{Name: c.arg("token_name"), IPAllow: c.list("whitelist_ip")}
	if in.Name == "" {
		return nil, needArg("token_name")
	}
	if v := c.arg("expires_at"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, compatErr("The parameter “expires_at” is not a number.")
		}
		in.ExpiresAt = n
	}
	if in.Privs = c.list("acl"); len(in.Privs) == 0 {
		in.Privs = []string{privAll}
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := c.call("POST", "/account/tokens", in, &out); err != nil {
		return nil, err
	}
	return map[string]any{"name": in.Name, "token": out.Token, "create_time": time.Now().Unix(), "expires_at": in.ExpiresAt, "acls": in.Privs}, nil
}

func whmTokenList(c *compatCall) (any, error) {
	l, err := c.tokens()
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, t := range l {
		if t.Status != "revoked" {
			out[t.Name] = map[string]any{"name": t.Name, "create_time": t.CreatedAt, "expires_at": t.ExpiresAt, "whitelist_ips": nonNil(t.IPAllow), "acls": nonNil(t.Privs)}
		}
	}
	return map[string]any{"tokens": out}, nil
}

func whmTokenRevoke(c *compatCall) (any, error) {
	want := c.list("token_name")
	if len(want) == 0 {
		return nil, needArg("token_name")
	}
	l, err := c.tokens()
	if err != nil {
		return nil, err
	}
	for _, t := range l {
		if t.Status != "revoked" && slices.Contains(want, t.Name) {
			if err := c.call("DELETE", fmt.Sprintf("/account/tokens/%d", t.ID), nil, nil); err != nil {
				return nil, err
			}
			want = slices.DeleteFunc(want, func(s string) bool { return s == t.Name })
		}
	}
	if len(want) > 0 {
		return nil, compatErr("There is no token “" + want[0] + "”.")
	}
	return nil, nil
}

func whmListDatabases(c *compatCall) (any, error) {
	rows, err := store.Select[struct {
		Name string `db:"name"`
		User string `db:"username"`
		Kind string `db:"kind"`
	}](c.r.Context(), c.s.Store.R, `SELECT d.name, u.username, 'mysql' AS kind FROM databases d JOIN users u ON u.id=d.user_id
		UNION ALL SELECT d.name, u.username, 'postgresql' FROM pg_databases d JOIN users u ON u.id=d.user_id ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	all := map[string]bool{}
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	for _, a := range l { // only what the caller may see
		all[a.Username] = true
	}
	out := []map[string]any{}
	for _, r := range rows {
		if all[r.User] {
			out = append(out, map[string]any{"cpuser": r.User, "engine": r.Kind, "name": r.Name})
		}
	}
	return map[string]any{"payload": out}, nil
}
