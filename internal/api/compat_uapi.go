package api

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/store"
)

// Functions of one account (uapi, /execute/ on the user port) and the older
// form that some installers still use.
var (
	uapiFuncs map[string]func(*compatCall) (any, error)
	api2Funcs map[string]func(*compatCall) (any, error)
)

func init() {
	uapiFuncs = map[string]func(*compatCall) (any, error){
		"DomainInfo::list_domains":                uapiListDomains,
		"DomainInfo::domains_data":                uapiDomainsData,
		"DomainInfo::single_domain_data":          uapiSingleDomain,
		"Mysql::create_database":                  uapiCreateDB,
		"Mysql::delete_database":                  uapiDeleteDB,
		"Mysql::create_user":                      uapiCreateDBUser,
		"Mysql::delete_user":                      uapiDeleteDBUser,
		"Mysql::set_password":                     uapiDBPassword,
		"Mysql::set_privileges_on_database":       uapiGrant,
		"Mysql::revoke_access_to_database":        uapiRevoke,
		"Mysql::list_databases":                   uapiListDBs,
		"Mysql::list_users":                       uapiListDBUsers,
		"Mysql::get_restrictions":                 uapiDBLimits,
		"Mysql::locate_server":                    func(*compatCall) (any, error) { return map[string]any{"is_remote": 0, "remote_host": "localhost"}, nil },
		"Quota::get_quota_info":                   uapiQuota,
		"Quota::get_local_quota_info":             uapiQuota,
		"Variables::get_user_information":         uapiUserInfo,
		"Variables::get_server_information":       uapiServerInfo,
		"LangPHP::php_get_installed_versions":     whmPHPInstalled,
		"LangPHP::php_get_system_default_version": whmPHPDefault,
		"LangPHP::php_get_vhost_versions":         uapiPHPVhosts,
	}
	api2Funcs = map[string]func(*compatCall) (any, error){
		"locale::get_user_locale":       api2Locale,
		"fileman::getdiskinfo":          api2Disk,
		"cron::listcron":                api2ListCron,
		"cron::fetchcron":               api2ListCron,
		"cron::add_line":                api2AddCron,
		"cron::remove_line":             api2DelCron,
		"cron::get_email":               api2CronEmail,
		"mysqlfe::listusers":            api2ListDBUsers,
		"mysqlfe::listdbs":              api2ListDBs,
		"mysqlfe::createdb":             api2With("db", "name", uapiCreateDB),
		"mysqlfe::deletedb":             api2With("db", "name", uapiDeleteDB),
		"mysqlfe::createdbuser":         api2With("dbuser", "name", uapiCreateDBUser),
		"mysqlfe::deletedbuser":         api2With("dbuser", "name", uapiDeleteDBUser),
		"mysqlfe::setdbuserprivileges":  api2Grant,
		"domainlookup::getdocroots":     api2DocRoots,
		"domainlookup::getbasedomains":  api2BaseDomains,
		"addondomain::listaddondomains": api2Kind("addon"),
		"subdomain::listsubdomains":     api2Kind("sub"),
		"park::listparkeddomains":       api2Kind("alias"),
	}
}

func api2Locale(c *compatCall) (any, error) {
	return []map[string]any{{"locale": cmpOr(c.user.Lang, "en"), "name": cmpOr(c.user.Lang, "en"), "encoding": "utf-8", "html_lang_attr": cmpOr(c.user.Lang, "en"), "direction": "ltr"}}, nil
}

func readLoadavg() (string, error) { b, err := os.ReadFile("/proc/loadavg"); return string(b), err }

func (c *compatCall) domains() ([]store.Domain, error) {
	var l []store.Domain
	return l, c.own("GET", "/domains", nil, &l)
}

func (c *compatCall) docroot(d store.Domain) string {
	if d.Kind == "alias" {
		return c.user.Home + "/public_html"
	}
	if strings.HasPrefix(d.DocRoot, "/") {
		return d.DocRoot
	}
	return c.user.Home + "/" + cmpOr(d.DocRoot, "public_html")
}

func uapiListDomains(c *compatCall) (any, error) {
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	out := map[string]any{"main_domain": c.user.PrimaryDomain}
	for k, kind := range map[string]string{"addon_domains": "addon", "sub_domains": "sub", "parked_domains": "alias"} {
		n := []string{}
		for _, d := range l {
			if d.Kind == kind {
				n = append(n, d.Name)
			}
		}
		out[k] = n
	}
	return out, nil
}

func (c *compatCall) domainRow(d store.Domain) map[string]any {
	return map[string]any{"domain": d.Name, "servername": d.Name, "serveralias": "www." + d.Name, "serveradmin": "webmaster@" + d.Name, "documentroot": c.docroot(d), "homedir": c.user.Home,
		"ip": c.s.accountIP(c.r.Context(), c.user.ID), "port": "80", "user": c.user.Username, "group": c.user.Username, "owner": cmpOr(c.user.OwnerName, rootUser),
		"type": map[string]string{"main": "main_domain", "addon": "addon_domain", "sub": "sub_domain", "alias": "parked_domain"}[d.Kind], "status": "not redirected", "phpversion": eaPHP(c.s.phpFor(c.user, d))}
}

func uapiDomainsData(c *compatCall) (any, error) {
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	if c.arg("format") == "list" {
		out := []any{}
		for _, d := range l {
			if d.Kind != "alias" {
				out = append(out, c.domainRow(d))
			}
		}
		return out, nil
	}
	out := map[string]any{"main_domain": map[string]any{}}
	addon, sub, parked := []any{}, []any{}, []string{}
	for _, d := range l {
		switch d.Kind {
		case "main":
			out["main_domain"] = c.domainRow(d)
		case "addon":
			addon = append(addon, c.domainRow(d))
		case "sub":
			sub = append(sub, c.domainRow(d))
		case "alias":
			parked = append(parked, d.Name)
		}
	}
	out["addon_domains"], out["sub_domains"], out["parked_domains"] = addon, sub, parked
	return out, nil
}

func uapiSingleDomain(c *compatCall) (any, error) {
	name := strings.ToLower(c.arg("domain"))
	if name == "" {
		return nil, needArg("domain")
	}
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	for _, d := range l {
		if d.Name == name {
			return c.domainRow(d), nil
		}
	}
	return nil, compatErr("The domain “" + name + "” does not belong to this account.")
}

func uapiPHPVhosts(c *compatCall) (any, error) {
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, d := range l {
		if d.Kind != "alias" {
			out = append(out, map[string]any{"account": c.user.Username, "vhost": d.Name, "version": eaPHP(c.s.phpFor(c.user, d)), "documentroot": c.docroot(d), "homedir": c.user.Home, "main_domain": yn(d.Kind == "main"), "php_fpm": phpFPM()})
		}
	}
	return out, nil
}

// ---- databases -------------------------------------------------------------------

type compatDBs struct {
	Databases []store.Database `json:"databases"`
	Users     []store.DBUser   `json:"users"`
	Prefix    string           `json:"prefix"`
}

func (c *compatCall) dbs() (compatDBs, error) {
	var l compatDBs
	return l, c.own("GET", "/databases", nil, &l)
}

// name is the full name of the call without the account's prefix, which the
// panel adds itself.
func (c *compatCall) dbName(arg string) (full, short string, err error) {
	v := c.arg(arg)
	if v == "" {
		return "", "", needArg(arg)
	}
	p := c.user.Username + "_"
	return p + strings.TrimPrefix(v, p), strings.TrimPrefix(v, p), nil
}

func (c *compatCall) dbID(l compatDBs, arg string) (int64, error) {
	full, _, err := c.dbName(arg)
	if err != nil {
		return 0, err
	}
	for _, d := range l.Databases {
		if d.Name == full || d.Name == c.arg(arg) {
			return d.ID, nil
		}
	}
	return 0, compatErr("The database “" + full + "” does not exist.")
}

func (c *compatCall) dbUserID(l compatDBs, arg string) (int64, error) {
	full, _, err := c.dbName(arg)
	if err != nil {
		return 0, err
	}
	for _, d := range l.Users {
		if d.Name == full || d.Name == c.arg(arg) {
			return d.ID, nil
		}
	}
	return 0, compatErr("The database user “" + full + "” does not exist.")
}

func uapiCreateDB(c *compatCall) (any, error) {
	_, short, err := c.dbName("name")
	if err != nil {
		return nil, err
	}
	return nil, c.own("POST", "/databases", map[string]string{"name": short}, nil)
}

func uapiCreateDBUser(c *compatCall) (any, error) {
	_, short, err := c.dbName("name")
	if err != nil {
		return nil, err
	}
	if c.arg("password") == "" {
		return nil, needArg("password")
	}
	return nil, c.own("POST", "/db-users", map[string]string{"name": short, "password": c.arg("password")}, nil)
}

func (c *compatCall) delDB(what, arg string, id func(compatDBs, string) (int64, error)) error {
	l, err := c.dbs()
	if err != nil {
		return err
	}
	n, err := id(l, arg)
	if err != nil {
		return err
	}
	return c.own("DELETE", fmt.Sprintf("/%s/%d", what, n), nil, nil)
}

func uapiDeleteDB(c *compatCall) (any, error) { return nil, c.delDB("databases", "name", c.dbID) }
func uapiDeleteDBUser(c *compatCall) (any, error) {
	return nil, c.delDB("db-users", "name", c.dbUserID)
}

func uapiDBPassword(c *compatCall) (any, error) {
	l, err := c.dbs()
	if err != nil {
		return nil, err
	}
	id, err := c.dbUserID(l, "user")
	if err != nil {
		return nil, err
	}
	if c.arg("password") == "" {
		return nil, needArg("password")
	}
	return nil, c.own("PUT", fmt.Sprintf("/db-users/%d/password", id), map[string]string{"password": c.arg("password")}, nil)
}

func (c *compatCall) grant(db, user, privs string) error {
	l, err := c.dbs()
	if err != nil {
		return err
	}
	d, err := c.dbID(l, db)
	if err != nil {
		return err
	}
	u, err := c.dbUserID(l, user)
	if err != nil {
		return err
	}
	list := []string{}
	for _, p := range strings.Split(privs, ",") {
		if p = strings.ToUpper(strings.TrimSpace(p)); p == "ALL" || p == "ALL PRIVILEGES" {
			list = []string{"ALL"}
			break
		} else if p != "" {
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		return needArg("privileges")
	}
	return c.own("POST", "/db-grants", map[string]any{"db_id": d, "user_id": u, "privileges": list}, nil)
}

func uapiGrant(c *compatCall) (any, error) {
	return nil, c.grant("database", "user", strings.Join(c.list("privileges"), ","))
}

func uapiRevoke(c *compatCall) (any, error) {
	l, err := c.dbs()
	if err != nil {
		return nil, err
	}
	d, err := c.dbID(l, "database")
	if err != nil {
		return nil, err
	}
	u, err := c.dbUserID(l, "user")
	if err != nil {
		return nil, err
	}
	return nil, c.own("DELETE", fmt.Sprintf("/db-grants/%d/%d", d, u), nil, nil)
}

func names(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

func uapiListDBs(c *compatCall) (any, error) {
	l, err := c.dbs()
	out := []any{}
	for _, d := range l.Databases {
		out = append(out, map[string]any{"database": d.Name, "disk_usage": d.SizeBytes, "users": names(d.Users)})
	}
	return out, err
}

func uapiListDBUsers(c *compatCall) (any, error) {
	l, err := c.dbs()
	out := []any{}
	for _, u := range l.Users {
		out = append(out, map[string]any{"user": u.Name, "shortuser": strings.TrimPrefix(u.Name, c.user.Username+"_"), "databases": names(u.DBs)})
	}
	return out, err
}

func uapiDBLimits(c *compatCall) (any, error) {
	return map[string]any{"prefix": c.user.Username + "_", "max_database_name_length": 64, "max_username_length": 32}, nil
}

// ---- figures ------------------------------------------------------------------------

type compatSummary struct {
	Home     string `json:"home"`
	Package  string `json:"package"`
	PHP      string `json:"php_version"`
	SharedIP string `json:"shared_ip"`
	Stats    []struct {
		Key   string `json:"key"`
		Limit int64  `json:"limit"`
		Used  int64  `json:"used"`
	} `json:"stats"`
}

func (c *compatCall) summary() (compatSummary, map[string][2]int64, error) {
	var v compatSummary
	err := c.own("GET", "/summary", nil, &v)
	m := map[string][2]int64{}
	for _, s := range v.Stats {
		m[s.Key] = [2]int64{s.Used, s.Limit}
	}
	return v, m, err
}

func uapiQuota(c *compatCall) (any, error) {
	_, m, err := c.summary()
	if err != nil {
		return nil, err
	}
	d, i := m["disk"], m["inodes"]
	mb := func(n int64) string { return strconv.FormatFloat(float64(n)/(1<<20), 'f', 2, 64) }
	out := map[string]any{"bytes_used": strconv.FormatInt(d[0], 10), "megabytes_used": mb(d[0]), "inodes_used": strconv.FormatInt(i[0], 10), "byte_limit": "0", "megabyte_limit": "0", "bytes_remain": "0", "megabytes_remain": "0",
		"inode_limit": "0", "inodes_remain": "0", "under_quota_overall": 1, "under_megabyte_limit": 1, "under_inode_limit": 1}
	if d[1] >= 0 {
		left := max(0, d[1]-d[0])
		out["byte_limit"], out["megabyte_limit"], out["bytes_remain"], out["megabytes_remain"] = strconv.FormatInt(d[1], 10), mb(d[1]), strconv.FormatInt(left, 10), mb(left)
		out["under_megabyte_limit"], out["under_quota_overall"] = yn(left > 0), yn(left > 0)
	}
	return out, nil
}

// api2Disk tells how much room the account has left, in bytes.
func api2Disk(c *compatCall) (any, error) {
	_, m, err := c.summary()
	if err != nil {
		return nil, err
	}
	d, i := m["disk"], m["inodes"]
	left := func(v [2]int64) string {
		if v[1] < 0 {
			return "unlimited"
		}
		return strconv.FormatInt(max(0, v[1]-v[0]), 10)
	}
	out := map[string]any{"spaceused": strconv.FormatInt(d[0], 10), "spaceremain": left([2]int64{d[0], d[1]}), "filesused": strconv.FormatInt(i[0], 10), "filesremain": left([2]int64{i[0], i[1]})}
	if out["spacelimit"] = "unlimited"; d[1] >= 0 {
		out["spacelimit"] = strconv.FormatInt(d[1], 10)
	}
	return []any{out}, nil
}

func uapiUserInfo(c *compatCall) (any, error) {
	v, m, err := c.summary()
	if err != nil {
		return nil, err
	}
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	doms := []string{}
	for _, d := range l {
		doms = append(doms, d.Name)
	}
	u := c.user
	out := map[string]any{"user": u.Username, "home": u.Home, "uid": u.UID, "domain": u.PrimaryDomain, "domains": doms, "dead_domains": []string{}, "theme": "jupiter", "plan": v.Package, "owner": cmpOr(u.OwnerName, rootUser), "ip": c.s.accountIP(c.r.Context(), u.ID),
		"contact_email": u.Email, "contact_email_2": "", "created": u.CreatedAt, "locale": cmpOr(u.Lang, "en"), "shell": cmpOr(u.Shell, "none"), "cgi_enabled": 0, "notification_preferences": map[string]any{}}
	for k, s := range map[string]string{"maximum_databases": "databases", "maximum_mail_accounts": "email_accounts", "maximum_ftp_accounts": "ftp_accounts", "maximum_subdomains": "subdomains", "maximum_addon_domains": "addon_domains", "maximum_parked_domains": "aliases", "maximum_mailing_lists": "mailing_lists", "bandwidth_limit": "bandwidth"} {
		out[k] = lim(m[s][1], "")
	}
	if n := c.arg("name"); n != "" { // name, name-1 ...: only these
		w := map[string]any{}
		for _, k := range c.list("name") {
			if x, ok := out[k]; ok {
				w[k] = x
			}
		}
		return w, nil
	}
	return out, nil
}

func uapiServerInfo(c *compatCall) (any, error) {
	return map[string]any{"version": strings.TrimPrefix(CompatVersion, "11."), "hostname": c.s.Cfg.Hostname, "theme": "jupiter", "is_nat": 0, "proxy_subdomains": 0}, nil
}

// ---- the older form ----------------------------------------------------------------------

type compatCron struct {
	Email string `json:"email"`
	Jobs  []struct {
		ID      int64  `json:"id"`
		Minute  string `json:"minute"`
		Hour    string `json:"hour"`
		Dom     string `json:"dom"`
		Month   string `json:"month"`
		Dow     string `json:"dow"`
		Command string `json:"command"`
	} `json:"jobs"`
}

func api2ListCron(c *compatCall) (any, error) {
	var v compatCron
	if err := c.own("GET", "/cron", nil, &v); err != nil {
		return nil, err
	}
	out := []any{}
	for i, j := range v.Jobs {
		out = append(out, map[string]any{"count": i + 1, "commandnumber": i + 1, "linekey": strconv.FormatInt(j.ID, 10), "type": "command", "minute": j.Minute, "hour": j.Hour, "day": j.Dom, "month": j.Month, "weekday": j.Dow, "command": j.Command, "command_htmlsafe": j.Command})
	}
	return out, nil
}

func api2AddCron(c *compatCall) (any, error) {
	in := map[string]string{"command": c.arg("command")}
	if in["command"] == "" {
		return nil, needArg("command")
	}
	for from, to := range map[string]string{"minute": "minute", "hour": "hour", "day": "dom", "month": "month", "weekday": "dow"} {
		if in[to] = c.arg(from); in[to] == "" {
			return nil, needArg(from)
		}
	}
	var v struct {
		ID int64 `json:"id"`
	}
	if err := c.own("POST", "/cron", in, &v); err != nil {
		return nil, err
	}
	return []any{map[string]any{"status": 1, "statusmsg": "The cron job was added.", "linekey": strconv.FormatInt(v.ID, 10)}}, nil
}

func api2DelCron(c *compatCall) (any, error) {
	var v compatCron
	if err := c.own("GET", "/cron", nil, &v); err != nil {
		return nil, err
	}
	key := c.arg("linekey")
	n, _ := strconv.Atoi(c.arg("line", "commandnumber"))
	for i, j := range v.Jobs {
		if key == strconv.FormatInt(j.ID, 10) || key == "" && n == i+1 {
			if err := c.own("DELETE", fmt.Sprintf("/cron/%d", j.ID), nil, nil); err != nil {
				return nil, err
			}
			return []any{map[string]any{"status": 1, "statusmsg": "The cron job was removed."}}, nil
		}
	}
	return nil, compatErr("The cron job does not exist.")
}

func api2CronEmail(c *compatCall) (any, error) {
	var v compatCron
	err := c.own("GET", "/cron", nil, &v)
	return []any{map[string]any{"email": v.Email}}, err
}

// api2With runs a newer function whose parameter has another name.
func api2With(from, to string, f func(*compatCall) (any, error)) func(*compatCall) (any, error) {
	return func(c *compatCall) (any, error) {
		if c.arg(from) == "" {
			return nil, needArg(from)
		}
		c.args.Set(to, c.arg(from))
		_, err := f(c)
		return []any{}, err
	}
}

func api2Grant(c *compatCall) (any, error) {
	return []any{}, c.grant("db", "dbuser", c.arg("privileges"))
}

func api2ListDBs(c *compatCall) (any, error) {
	l, err := c.dbs()
	out := []any{}
	for _, d := range l.Databases {
		ul := []any{}
		for _, u := range names(d.Users) {
			ul = append(ul, map[string]string{"db": d.Name, "user": u})
		}
		out = append(out, map[string]any{"db": d.Name, "userlist": ul, "usercount": len(ul), "size": d.SizeBytes, "sizemeg": strconv.FormatFloat(float64(d.SizeBytes)/(1<<20), 'f', 2, 64)})
	}
	return out, err
}

func api2ListDBUsers(c *compatCall) (any, error) {
	l, err := c.dbs()
	out := []any{}
	for _, u := range l.Users {
		dl := []any{}
		for _, d := range names(u.DBs) {
			dl = append(dl, map[string]string{"db": d})
		}
		out = append(out, map[string]any{"user": u.Name, "shortuser": strings.TrimPrefix(u.Name, c.user.Username+"_"), "dblist": dl})
	}
	return out, err
}

func api2DocRoots(c *compatCall) (any, error) {
	l, err := c.domains()
	out := []any{}
	for _, d := range l {
		root := c.docroot(d)
		out = append(out, map[string]string{"domain": d.Name, "docroot": root, "reldocroot": strings.TrimPrefix(root, c.user.Home+"/")})
	}
	return out, err
}

func api2BaseDomains(c *compatCall) (any, error) {
	l, err := c.domains()
	out := []any{}
	for _, d := range l {
		if d.Kind != "sub" {
			out = append(out, map[string]string{"domain": d.Name})
		}
	}
	return out, err
}

func api2Kind(kind string) func(*compatCall) (any, error) {
	return func(c *compatCall) (any, error) {
		l, err := c.domains()
		l = slices.DeleteFunc(l, func(d store.Domain) bool { return d.Kind != kind })
		out := []any{}
		for _, d := range l {
			root := c.docroot(d)
			sub, _, _ := strings.Cut(d.Name, ".")
			out = append(out, map[string]string{"domain": d.Name, "rootdomain": cmpOr(d.ParentName, c.user.PrimaryDomain), "subdomain": sub, "dir": root, "basedir": strings.TrimPrefix(root, c.user.Home+"/"), "reldir": "home:" + strings.TrimPrefix(root, c.user.Home+"/"), "status": "not redirected"})
		}
		return out, err
	}
}
