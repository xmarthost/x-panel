package main

// The other commands people know from hosting servers (/scripts/...). Every
// one does its work, mostly through the panel's own API, or says what stands
// in the way; none only pretends.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/compat"
)

// script is one command. values are its options that take a value.
type script struct {
	usage  string
	values string
	run    func(o scriptArgs) error
}

type scriptArgs struct {
	words []string
	opt   map[string][]string
	raw   []string
}

func (o scriptArgs) has(name string) bool { return len(o.opt[name]) > 0 }
func (o scriptArgs) get(name string) string {
	if l := o.opt[name]; len(l) > 0 {
		return l[len(l)-1]
	}
	return ""
}

// errUsage asks for the usage text.
var errUsage = errors.New("usage")

// scriptOK are commands every account may run.
var scriptOK = []string{"cpdig", "dumpcdb", "comparecdb"}

func parseScript(args []string, values string) scriptArgs {
	o, with := scriptArgs{opt: map[string][]string{}, raw: args}, strings.Fields(values)
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			o.words = append(o.words, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			o.words = append(o.words, a)
			continue
		}
		k, v, ok := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !ok && slices.Contains(with, k) && i+1 < len(args) {
			i++
			v = args[i]
		}
		o.opt[k] = append(o.opt[k], v)
	}
	return o
}

func runScript(name string, s script, args []string) int {
	o := parseScript(args, s.values)
	usage := func(w io.Writer) { fmt.Fprintln(w, "Usage: "+name+" "+s.usage) }
	if o.has("help") || o.has("h") {
		usage(os.Stdout)
		return 0
	}
	if os.Geteuid() != 0 && !slices.Contains(scriptOK, name) {
		fmt.Fprintln(os.Stderr, name+": only root can do this")
		return 1
	}
	switch err := s.run(o); {
	case errors.Is(err, errUsage):
		usage(os.Stderr)
		return 2
	case err != nil:
		var x exitCode
		if errors.As(err, &x) {
			return int(x)
		}
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	return 0
}

// exitCode ends a command without a message.
type exitCode int

func (e exitCode) Error() string { return "exit " + strconv.Itoa(int(e)) }

func sh(argv ...string) error {
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// ---- the panel -----------------------------------------------------------------

// panel sends a request of the panel's own API as root.
func panel(method, path string, in, out any) error {
	args := url.Values{}
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		args.Set("body", string(b))
	}
	m, err := compatAsk("panel", method, path, "", args)
	if err != nil {
		return err
	}
	if e, _ := m["error"].(string); e != "" {
		return errors.New(e)
	}
	if out == nil {
		return nil
	}
	b, err := json.Marshal(m["data"])
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// panelJob starts a background job and waits for its end.
func panelJob(method, path string, in any) (json.RawMessage, error) {
	var d map[string]any
	if err := panel(method, path, in, &d); err != nil {
		return nil, err
	}
	id := ""
	for _, k := range []string{"job", "job_id", "id"} {
		if v, ok := d[k].(string); ok && id == "" {
			id = v
		}
	}
	if id == "" {
		return nil, nil // done at once
	}
	return waitPanelJob(id)
}

func waitPanelJob(id string) (json.RawMessage, error) {
	for bad := 0; ; time.Sleep(time.Second) {
		var j struct {
			Status, Error string
			Result        json.RawMessage
		}
		if err := panel("GET", "/jobs/"+id, nil, &j); err != nil {
			if bad++; bad > 30 { // the panel may start again meanwhile
				return nil, err
			}
			continue
		}
		switch j.Status {
		case "queued", "running", "pending":
			continue
		case "succeeded", "done", "ok":
			return j.Result, nil
		}
		return j.Result, errors.New(strOr(j.Error, "the job ended as "+j.Status))
	}
}

func strOr(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

type scriptAcct struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	System    bool   `json:"system_user"`
	Status    string `json:"status"`
	Domain    string `json:"primary_domain"`
	OwnerName string `json:"owner_name"`
	IP        string `json:"ip"`
}

func scriptAccts() ([]scriptAcct, error) {
	var l []scriptAcct
	err := panel("GET", "/admin/accounts?limit=100000", nil, &l)
	return slices.DeleteFunc(l, func(a scriptAcct) bool { return a.Domain == "" }), err
}

func acctNamed(name string) (scriptAcct, error) {
	l, err := scriptAccts()
	if err != nil {
		return scriptAcct{}, err
	}
	for _, a := range l {
		if a.Username == name {
			return a, nil
		}
	}
	return scriptAcct{}, fmt.Errorf("the account “%s” does not exist", name)
}

// chosen are the accounts of --user (also several) or, with all, every one.
func chosen(users []string, all bool) ([]scriptAcct, error) {
	l, err := scriptAccts()
	if err != nil || all {
		return l, err
	}
	var want, out []scriptAcct
	for _, u := range users {
		for _, n := range strings.Split(u, ",") {
			if n = strings.TrimSpace(n); n != "" {
				i := slices.IndexFunc(l, func(a scriptAcct) bool { return a.Username == n })
				if i < 0 {
					return nil, fmt.Errorf("the account “%s” does not exist", n)
				}
				want = append(want, l[i])
			}
		}
	}
	if len(want) == 0 {
		return nil, errUsage
	}
	return append(out, want...), nil
}

func (a scriptAcct) path(p string) string { return fmt.Sprintf("/admin/as/%d/user%s", a.ID, p) }

type scriptBox struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Quota int64  `json:"quota_mb"`
}

func (a scriptAcct) boxes() ([]scriptBox, error) {
	var d struct{ Accounts []scriptBox }
	err := panel("GET", a.path("/email/accounts"), nil, &d)
	return d.Accounts, err
}

type scriptDomain struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Username string `json:"username"`
}

func scriptDomains() ([]scriptDomain, error) {
	var l []scriptDomain
	return l, panel("GET", "/admin/domains", nil, &l)
}

// owner finds the account a domain belongs to.
func domainOwner(name string) (scriptAcct, error) {
	l, err := scriptDomains()
	if err != nil {
		return scriptAcct{}, err
	}
	for _, d := range l {
		if strings.EqualFold(d.Name, name) {
			return acctNamed(d.Username)
		}
	}
	return scriptAcct{}, fmt.Errorf("no account owns the domain “%s”", name)
}

func ask(q string) bool {
	fmt.Print(q)
	l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	l = strings.ToLower(strings.TrimSpace(l))
	return l == "y" || l == "yes"
}

func mb(v string) (int64, error) {
	switch strings.ToLower(v) {
	case "", "0", "unlimited", "null":
		return -1, nil
	}
	n, err := strconv.ParseInt(strings.TrimSuffix(strings.ToUpper(v), "M"), 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("“%s” is not a number of megabytes", v)
	}
	return n, nil
}

// ---- the commands ----------------------------------------------------------------

var scripts map[string]script

func init() {
	scripts = map[string]script{
		"restartsrv": {"SERVICE [--restart|--hard|--reload|--stop|--start|--status|--check]", "", func(o scriptArgs) error {
			if len(o.words) != 1 {
				return errUsage
			}
			return code(restartService(o.words[0], slices.DeleteFunc(slices.Clone(o.raw), func(a string) bool { return a == o.words[0] })))
		}},
		"whmlogin":   {"", "", func(scriptArgs) error { return sh("/usr/local/bin/xpanel", "login-link") }},
		"removeacct": {"USER [--force] [--keepdns]", "", removeAcct}, "killacct": {"USER [--force] [--keepdns]", "", removeAcct},
		"wwwacct": {"DOMAIN USER PASSWORD [QUOTA THEME IP CGI FRONTPAGE MAXFTP MAXSQL MAXPOP MAXLST MAXSUB BWLIMIT HASSHELL OWNER PLAN MAXPARK MAXADDON FEATURELIST CONTACTEMAIL USE_REGISTERED_NAMESERVERS LANGUAGE]", "", wwwAcct},
		"chpass": {"USER PASSWORD", "", func(o scriptArgs) error {
			if len(o.words) != 2 {
				return errUsage
			}
			_, err := compatWHM("passwd", url.Values{"user": {o.words[0]}, "password": {o.words[1]}})
			if err == nil {
				fmt.Println("Password changed for", o.words[0])
			}
			return err
		}},
		"editquota": {"USER MEGABYTES (0 = unlimited)", "", func(o scriptArgs) error {
			if len(o.words) != 2 {
				return errUsage
			}
			a, err := acctNamed(o.words[0])
			if err != nil {
				return err
			}
			n, err := mb(o.words[1])
			if err != nil {
				return err
			}
			if err := panel("PUT", fmt.Sprintf("/admin/accounts/%d/modify", a.ID), map[string]any{"limits": map[string]int64{"disk_mb": n}}, nil); err != nil {
				return err
			}
			fmt.Println("Quota of", a.Username, "set to", map[bool]string{true: "unlimited", false: fmt.Sprint(n, " MB")}[n < 0])
			return nil
		}},
		"whoowns": {"DOMAIN", "", func(o scriptArgs) error {
			if len(o.words) != 1 {
				return errUsage
			}
			a, err := domainOwner(o.words[0])
			if err == nil {
				fmt.Println(a.Username)
			}
			return err
		}},
		"ipusage": {"", "", func(scriptArgs) error {
			l, err := scriptAccts()
			if err != nil {
				return err
			}
			by := map[string][]string{}
			for _, a := range l {
				by[a.IP] = append(by[a.IP], a.Domain)
			}
			for _, ip := range sortedBy(by) {
				fmt.Printf("%s [%s]\n", ip, strings.Join(by[ip], " "))
			}
			return nil
		}},
		"addpop": {"--email=NAME@DOMAIN --password=PASSWORD [--quota=MEGABYTES]", "email password quota", addPop},
		"delpop": {"--email=NAME@DOMAIN", "email", delPop},
		"mailperm": {"", "", func(scriptArgs) error {
			return jobSay("The mailboxes belong to their accounts again.", "POST", "/admin/mail-permissions", nil)
		}},
		"update_existing_mail_quotas_for_account": {"--user USER|--all --quota MEGABYTES", "user quota", func(o scriptArgs) error {
			if !o.has("quota") {
				return errUsage
			}
			n, err := mb(o.get("quota"))
			if err != nil {
				return err
			}
			l, err := chosen(o.opt["user"], o.has("all") && !o.has("user"))
			return eachBox(l, err, func(a scriptAcct, b scriptBox) error {
				if err := panel("PUT", a.path(fmt.Sprintf("/email/accounts/%d/quota", b.ID)), map[string]int64{"quota_mb": n}, nil); err != nil {
					return err
				}
				fmt.Println(b.Email, "...Done")
				return nil
			})
		}},
		"remove_dovecot_index_files": {"[--user USER] [--reseller RESELLER] [--all] [--verbose]", "user reseller", dovecotIndex},
		"dovecot_maintenance":        {"", "", func(scriptArgs) error { return sh("doveadm", "purge", "-A") }},
		"autossl_check":              {"--user=USER|--all", "user", autoSSL},
		"enable_spf_dkim_globally": {"-x [--user=USER]", "user", func(o scriptArgs) error {
			if !o.has("x") {
				return errUsage
			}
			if !o.has("user") {
				return jobSay("SPF and DKIM are on for every domain.", "POST", "/admin/mail-auth", nil)
			}
			return repairDNS(o.get("user"), []string{"dkim", "spf"}, "")
		}},
		"spf_installer": {"USER [POLICY] [IS_COMPLETE] [OVERWRITE] [PRESERVE]", "", func(o scriptArgs) error {
			if len(o.words) == 0 {
				return errUsage
			}
			spf := ""
			if len(o.words) > 1 && o.words[1] != "" {
				end := "~all"
				if len(o.words) > 2 && o.words[2] == "1" {
					end = ""
				}
				spf = strings.Join(strings.Fields("v=spf1 +a +mx "+strings.ReplaceAll(o.words[1], ",", " ")+" "+end), " ")
			}
			return repairDNS(o.words[0], []string{"spf"}, spf)
		}},
		"adddns": {"--domain=DOMAIN [--ip=ADDRESS]", "domain ip reseller", func(o scriptArgs) error {
			if !o.has("domain") {
				return errUsage
			}
			if err := panel("POST", "/admin/dns-zones", map[string]any{"domain": o.get("domain"), "ip": o.get("ip")}, nil); err != nil {
				return err
			}
			fmt.Println("Zone", o.get("domain"), "has been successfully added")
			return nil
		}},
		"killdns": {"DOMAIN ...", "", func(o scriptArgs) error {
			if len(o.words) == 0 {
				return errUsage
			}
			for _, d := range o.words {
				if err := panel("DELETE", "/admin/dns-zones/"+url.PathEscape(d), nil, nil); err != nil {
					return fmt.Errorf("%s: %w", d, err)
				}
				fmt.Println(d, "=> deleted from", hostName())
			}
			return nil
		}},
		"rebuilddnsconfig": {"", "", func(scriptArgs) error {
			return jobSay("The name server has its configuration and zones again.", "POST", "/admin/dns-cluster/apply", nil)
		}},
		"buildeximconf": {"", "", mailRebuild}, "builddovecotconf": {"", "", mailRebuild},
		"cleandns":          {"[--run] (without --run the zones are only listed)", "", cleanDNS},
		"fix_dns_zone_ttls": {"[--fix]", "", fixTTL},
		"cpdig":             {"NAME [TYPE]", "", cpDig},
		"dumpcdb":           {"FILE", "", func(o scriptArgs) error { return withCDB(o.words, 1, dumpCDB) }},
		"comparecdb":        {"FILE1 FILE2", "", func(o scriptArgs) error { return withCDB(o.words, 2, compareCDB) }},

		"backup": {"[--force] [--debug]", "", runBackups}, "cpbackup": {"[--force]", "", runBackups},
		"view_transfer": {"[ID] [--overview]", "", viewTransfer},
		"dbmaptool":     {"USER --type mysql --dbs 'a,b' --dbusers 'c,d'", "type dbs dbusers", dbMapTool},
		"dbstoregrants": {"USER", "", func(scriptArgs) error { return syncFiles() }}, "updateuserdomains": {"", "", func(scriptArgs) error { return syncFiles() }},
		"securemysql":     {"[-a removeanon,removeremoteroot,removetestdb,removelockntmp,removepublicgrants,chowndatadir] [-q]", "a", secureMySQL},
		"installpostgres": {"", "", installPostgres},
		"runweblogs": {"USER", "", func(o scriptArgs) error {
			if len(o.words) != 1 {
				return errUsage
			}
			a, err := acctNamed(o.words[0])
			if err != nil {
				return err
			}
			return jobSay("Statistics of "+a.Username+" are up to date.", "POST", fmt.Sprintf("/admin/stats-config/run/%d", a.ID), nil)
		}},
		"runstatsonce": {"", "", func(scriptArgs) error {
			l, err := scriptAccts()
			return each(l, err, func(a scriptAcct) error {
				if a.Status != "active" {
					return nil
				}
				return jobSay("Statistics of "+a.Username+" are up to date.", "POST", fmt.Sprintf("/admin/stats-config/run/%d", a.ID), nil)
			})
		}},

		"show_php_settings":       {"", "", showPHP},
		"mass_change_php_setting": {"FROM TO [--dryrun] [--verbose]", "", massPHP},
		"php_fpm_config": {"--rebuild|--check", "", func(o scriptArgs) error {
			switch {
			case o.has("rebuild"):
				return jobSay("The web server and PHP files of all accounts are written again.", "POST", "/admin/nginx/rebuild", map[string]any{})
			case o.has("check"):
				return checkFPM()
			}
			return errUsage
		}},
		"modify_accounts": {"--theme=jupiter --users=a,b|--all-users", "theme users all-users-from-reseller", func(o scriptArgs) error {
			if err := onlyTheme(o.get("theme")); err != nil {
				return err
			}
			l, err := chosen(o.opt["users"], o.has("all-users"))
			return each(l, err, func(a scriptAcct) error { fmt.Println(a.Username, "uses the theme jupiter"); return nil })
		}},
		"modify_packages": {"--theme=jupiter --packages=a,b|--all-packages", "theme packages", func(o scriptArgs) error {
			if err := onlyTheme(o.get("theme")); err != nil {
				return err
			}
			var l []struct{ Name string }
			if err := panel("GET", "/admin/packages", nil, &l); err != nil {
				return err
			}
			want := strings.Split(o.get("packages"), ",")
			if !o.has("packages") && !o.has("all-packages") {
				return errUsage
			}
			for _, p := range l {
				if o.has("all-packages") || slices.Contains(want, p.Name) {
					fmt.Println(p.Name, "uses the theme jupiter")
				}
			}
			return nil
		}},
		"modsec_vendor":   {"list|add URL|remove ID|update ID|enable ID|disable ID|enable-updates ID|disable-updates ID|enable-configs ID|disable-configs ID", "", modsecVendor},
		"setupftpserver":  {"[--current] [--force] pure-ftpd|disabled", "", func(o scriptArgs) error { return choice(o, "ftp", "pure-ftpd") }},
		"setupnameserver": {"[--current] [--force] powerdns|disabled", "", func(o scriptArgs) error { return choice(o, "dns", "powerdns") }},
		"setupmailserver": {"[--current] dovecot", "", func(o scriptArgs) error {
			if len(o.words) > 0 && o.words[0] != "dovecot" {
				return errors.New("only dovecot is available")
			}
			fmt.Println("Current mail server: dovecot")
			return nil
		}},

		"upcp": {"[--force] [--bg] [--cron] [--sync]", "log", upCP},
		"upcp-running": {"[--invert-exit]", "", func(o scriptArgs) error {
			on := exec.Command("systemctl", "is-active", "--quiet", "xpanel-upgrade").Run() == nil
			fmt.Println(map[bool]string{true: "upcp is running", false: "upcp is not running"}[on])
			if on == o.has("invert-exit") {
				return exitCode(1)
			}
			return nil
		}},
		"update-packages": {"", "", updatePackages}, "rpmup": {"", "", updatePackages},
		"check_cpanel_pkgs": {"", "", checkPkgs}, "check_cpanel_rpms": {"", "", checkPkgs},
		"find_and_fix_rpm_issues":       {"[--findonly|--rebuildonly]", "", rpmIssues},
		"find_outdated_services":        {"[--auto|--never-restart|--always-restart]", "", outdated},
		"realperlinstaller":             {"MODULE ...", "", perlModules},
		"fixquotas":                     {"", "", func(scriptArgs) error { return sh("/usr/local/bin/xpanel", "quota-setup") }},
		"cpanel-onboot":                 {"", "", onBoot},
		"dumpquotas":                    {"", "", dumpUse("dumpquotas")},
		"dumpinodes":                    {"", "", dumpUse("dumpinodes")},
		"analyze_config":                {"[--version]", "", analyzeConfig},
		"dump_databases_and_users":      {"[--version]", "", dumpDatabases},
		"cpconftool":                    {"--query-module-info [--modules=NAME,...]", "modules", confTool},
		"hook":                          {"--category=C --event=E --stage=pre|post", "category event stage", runHook},
		"check_security_advice_changes": {"[--notify] [--quiet]", "", adviceChanges},
		"check_users_my_cnf":            {"[--user=USER] [--dryrun] [--perm-only] [--verbose]", "user", usersMyCnf},
		"clean_user_php_sessions":       {"[PATTERN]", "", cleanPHPSessions},
		"empty_user_trash":              {"--days=N", "days", emptyTrash},
		"is_script_stuck":               {"--script=/PATH --time=N[smhd] [--kill] [--notify=USER]", "script time notify", stuck},
		"try-later":                     {"--action COMMAND --check COMMAND [--act-finally 0|1] [--delay MINUTES] [--max-retries N] [--skip-first]", "action check act-finally at delay max-retries", tryLater},
		"technical_report":              {"[--user=USER] [--lines=N]", "user lines", techReport},
		"convert_maildir_to_mdbox":      {"--user=USER|--email=NAME@DOMAIN [--delete-old-format]", "user email", func(o scriptArgs) error { return convertBoxes(o, "mdbox") }},
		"convert_mdbox_to_maildir":      {"--user=USER|--email=NAME@DOMAIN [--delete-old-format]", "user email", func(o scriptArgs) error { return convertBoxes(o, "maildir") }},
	}
}

func code(n int) error {
	if n == 0 {
		return nil
	}
	return exitCode(n)
}

func sortedBy[V any](m map[string]V) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

func hostName() string { h, _ := os.Hostname(); return h }

// mailRebuild: one settings page writes the files of both mail services.
func mailRebuild(scriptArgs) error {
	return jobSay("The configuration of the mail services was written again.", "POST", "/admin/mail-config/refresh", nil)
}

func jobSay(done, method, path string, in any) error {
	_, err := panelJob(method, path, in)
	if err == nil {
		fmt.Println(done)
	}
	return err
}

// each goes on after an error and ends with it.
func each(l []scriptAcct, err error, f func(scriptAcct) error) error {
	if err != nil {
		return err
	}
	var all []error
	for _, a := range l {
		if err := f(a); err != nil {
			all = append(all, fmt.Errorf("%s: %w", a.Username, err))
		}
	}
	return errors.Join(all...)
}

func eachBox(l []scriptAcct, err error, f func(scriptAcct, scriptBox) error) error {
	return each(l, err, func(a scriptAcct) error {
		bs, err := a.boxes()
		if err != nil {
			return err
		}
		var all []error
		for _, b := range bs {
			if err := f(a, b); err != nil {
				all = append(all, fmt.Errorf("%s: %w", b.Email, err))
			}
		}
		return errors.Join(all...)
	})
}

func removeAcct(o scriptArgs) error {
	if len(o.words) != 1 {
		return errUsage
	}
	a, err := acctNamed(o.words[0])
	if err != nil {
		return err
	}
	if !o.has("force") && !ask(fmt.Sprintf("Are you sure you want to remove the account “%s” (%s) with all of its files, databases and mail? [y/N]: ", a.Username, a.Domain)) {
		return errors.New("nothing was removed")
	}
	fmt.Printf("Removing the account %s ...", a.Username)
	in := url.Values{"user": {a.Username}}
	if o.has("keepdns") {
		in.Set("keepdns", "1")
	}
	if _, err := compatWHM("removeacct", in); err != nil {
		fmt.Println()
		return err
	}
	fmt.Println("Done")
	fmt.Println("Account Removal Complete!!!")
	return nil
}

func wwwAcct(o scriptArgs) error {
	w := o.words
	if len(w) < 3 {
		return errUsage
	}
	at := func(i int) string {
		if i < len(w) {
			return w[i]
		}
		return ""
	}
	yes := func(i int) bool { return strings.EqualFold(at(i), "y") }
	in := url.Values{"domain": {w[0]}, "username": {w[1]}, "password": {w[2]}}
	for i, k := range map[int]string{3: "quota", 8: "maxftp", 9: "maxsql", 10: "maxpop", 11: "maxlst", 12: "maxsub", 13: "bwlimit", 16: "plan", 17: "maxpark", 18: "maxaddon", 20: "contactemail"} {
		if v := at(i); v != "" && v != "null" {
			in.Set(k, v)
		}
	}
	for i, k := range map[int]string{5: "ip", 14: "hasshell", 21: "useregns"} {
		if yes(i) {
			in.Set(k, "1")
		}
	}
	if s := at(15); s != "" && s != "root" {
		in.Set("owner", s)
	}
	if _, err := compatWHM("createacct", in); err != nil {
		return err
	}
	a, err := acctNamed(w[1])
	if err != nil {
		return err
	}
	line := "+===================================+"
	fmt.Println(line + "\n| New Account Info                  |\n" + line)
	yn := map[bool]string{true: "y", false: "n"}
	fmt.Printf("| Domain: %s\n| Ip: %s (%s)\n| HasCgi: y\n| UserName: %s\n| CpanelMod: jupiter\n| HomeRoot: /home\n| Quota: %s\n| HasShell: %s\n| Plan: %s\n| Contact Email: %s\n", a.Domain, a.IP, yn[yes(5)], a.Username, strOr(at(3), "of the package"), yn[yes(14)], strOr(at(16), "default"), at(20))
	fmt.Println(line + "\nwwwacct creation finished")
	return nil
}

func addPop(o scriptArgs) error {
	mail, pass, quota := o.get("email"), o.get("password"), o.get("quota")
	if mail == "" && len(o.words) >= 2 { // NAME@DOMAIN PASSWORD [QUOTA]
		mail, pass = o.words[0], o.words[1]
		if len(o.words) > 2 {
			quota = o.words[2]
		}
	}
	local, dom, ok := strings.Cut(mail, "@")
	if !ok || pass == "" {
		return errUsage
	}
	a, err := domainOwner(dom)
	if err != nil {
		return err
	}
	in := map[string]any{"local": local, "domain": dom, "password": pass}
	if quota != "" {
		n, err := mb(quota)
		if err != nil {
			return err
		}
		in["quota_mb"] = n
	}
	if err := panel("POST", a.path("/email/accounts"), in, nil); err != nil {
		return err
	}
	fmt.Println("Account", mail, "created")
	return nil
}

func delPop(o scriptArgs) error {
	mail := o.get("email")
	if mail == "" && len(o.words) == 1 {
		mail = o.words[0]
	}
	a, b, err := boxNamed(mail)
	if err != nil {
		return err
	}
	if err := panel("DELETE", a.path(fmt.Sprintf("/email/accounts/%d", b.ID)), nil, nil); err != nil {
		return err
	}
	fmt.Println("Account", b.Email, "removed")
	return nil
}

func boxNamed(mail string) (scriptAcct, scriptBox, error) {
	_, dom, ok := strings.Cut(mail, "@")
	if !ok {
		return scriptAcct{}, scriptBox{}, errUsage
	}
	a, err := domainOwner(dom)
	if err != nil {
		return a, scriptBox{}, err
	}
	l, err := a.boxes()
	for _, b := range l {
		if strings.EqualFold(b.Email, mail) {
			return a, b, nil
		}
	}
	if err == nil {
		err = fmt.Errorf("the mailbox “%s” does not exist", mail)
	}
	return a, scriptBox{}, err
}

var reIndex = regexp.MustCompile(`^dovecot\.(index(\.log(\.2)?|\.cache|\.thread|\.backup|\.pvt.*)?|list\.index(\.log)?)$|^dovecot-uidlist\.lock$`)

// The index files of an mdbox are no copy: they hold the folders and flags.
var reMdbox = regexp.MustCompile(`/(mdbox(\.(new|old))?|mailboxes|storage)/`)

// dovecotIndex removes files Dovecot makes again by itself; its lists of
// message numbers stay, or mail programs would load everything again.
func dovecotIndex(o scriptArgs) error {
	l, err := scriptAccts()
	if err != nil {
		return err
	}
	if !o.has("all") {
		who, res := o.opt["user"], o.opt["reseller"]
		if len(who)+len(res) == 0 {
			return errUsage
		}
		l = slices.DeleteFunc(l, func(a scriptAcct) bool {
			return !slices.Contains(who, a.Username) && !slices.Contains(res, a.OwnerName)
		})
		if len(l) == 0 {
			return errors.New("no account has this name")
		}
	}
	return each(l, nil, func(a scriptAcct) error {
		root, uid, err := homeRoot(a.Username)
		if err != nil {
			return err
		}
		defer root.Close()
		n := 0
		err = walkRoot(root, "mail", uid, func(p string, fi os.FileInfo) error {
			if fi.Mode().IsRegular() && reIndex.MatchString(filepath.Base(p)) && !reMdbox.MatchString(p) {
				if o.has("verbose") {
					fmt.Printf("Unlinking '%s' …\n", filepath.Join(root.Name(), p))
				}
				n++
				return root.Remove(p)
			}
			return nil
		})
		fmt.Printf("%s: %d index files removed\n", a.Username, n)
		return err
	})
}

// homeRoot opens a home folder; nothing behind a link out of it is reached.
func homeRoot(name string) (*os.Root, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return nil, 0, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil || uid < 500 {
		return nil, 0, fmt.Errorf("%s is not a hosting account", name)
	}
	r, err := os.OpenRoot(u.HomeDir)
	return r, uid, err
}

func walkRoot(root *os.Root, dir string, uid int, f func(string, os.FileInfo) error) error {
	d, err := root.Open(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	l, err := d.Readdir(-1)
	d.Close()
	if err != nil {
		return err
	}
	for _, fi := range l {
		p := filepath.Join(dir, fi.Name())
		if fi.IsDir() {
			if err := walkRoot(root, p, uid, f); err != nil {
				return err
			}
		}
		if err := f(p, fi); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func autoSSL(o scriptArgs) error {
	in := map[string]int64{"user_id": 0}
	if !o.has("all") {
		if o.get("user") == "" {
			return errUsage
		}
		a, err := acctNamed(o.get("user"))
		if err != nil {
			return err
		}
		in["user_id"] = a.ID
	}
	if _, err := panelJob("POST", "/admin/autossl/run", in); err != nil {
		return err
	}
	var l struct{ Runs []struct{ ID int64 } }
	if err := panel("GET", "/admin/autossl/logs", nil, &l); err != nil || len(l.Runs) == 0 {
		return err
	}
	var d struct {
		Lines []struct {
			At                   int64
			Level, Account, Text string
		}
	}
	if err := panel("GET", fmt.Sprintf("/admin/autossl/logs/%d", l.Runs[0].ID), nil, &d); err != nil {
		return err
	}
	for _, x := range d.Lines {
		fmt.Printf("[%s] %s %s %s\n", time.Unix(x.At, 0).Format("2006-01-02 15:04:05 -0700"), strings.ToUpper(x.Level), x.Account, x.Text)
	}
	fmt.Println("The system has completed the AutoSSL check.")
	return nil
}

func repairDNS(name string, records []string, spf string) error {
	if _, err := acctNamed(name); err != nil {
		return err
	}
	l, err := scriptDomains()
	if err != nil {
		return err
	}
	a, err := acctNamed(name)
	if err != nil {
		return err
	}
	var all []error
	for _, d := range l {
		if d.Username != name || d.Kind == "sub" {
			continue
		}
		in := map[string]any{"records": records}
		if spf != "" {
			in["spf"] = spf
		}
		if err := panel("POST", a.path("/email/deliverability/"+d.Name+"/repair"), in, nil); err != nil {
			all = append(all, fmt.Errorf("%s: %w", d.Name, err))
			continue
		}
		fmt.Println(strings.ToUpper(strings.Join(records, " and ")), "records written for", d.Name)
	}
	return errors.Join(all...)
}

func cleanDNS(o scriptArgs) error {
	var d struct{ Zones []any }
	if err := panel("GET", "/admin/dns-cleanup", nil, &d); err != nil {
		return err
	}
	names := []string{}
	for _, z := range d.Zones {
		n, _ := z.(string)
		if m, ok := z.(map[string]any); ok {
			n, _ = m["name"].(string)
			if n == "" {
				n, _ = m["zone"].(string)
			}
		}
		if n != "" {
			names = append(names, n)
			fmt.Println("no domain of this server:", n)
		}
	}
	if len(names) == 0 {
		fmt.Println("Nothing to clean: every zone belongs to a domain.")
		return nil
	}
	if !o.has("run") {
		fmt.Println("Run cleandns --run to delete these zones.")
		return nil
	}
	if err := panel("POST", "/admin/dns-cleanup", map[string]any{"zones": names}, nil); err != nil {
		return err
	}
	fmt.Println(len(names), "zones deleted")
	return nil
}

func fixTTL(o scriptArgs) error {
	l, err := scriptDomains()
	if err != nil {
		return err
	}
	const least, most, good = 60, 604800, 14400
	bad := []string{}
	for _, d := range l {
		if d.Kind != "main" && d.Kind != "addon" && d.Kind != "alias" {
			continue
		}
		a := scriptAcct{}
		if a, err = acctNamed(d.Username); err != nil {
			continue
		}
		var z struct {
			Records []struct {
				TTL int64 `json:"ttl"`
			} `json:"records"`
		}
		if err := panel("GET", a.path("/dns/"+d.Name+"?limit=100000"), nil, &z); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", d.Name, err)
			continue
		}
		n := 0
		for _, s := range z.Records {
			if s.TTL < least || s.TTL > most {
				n++
			}
		}
		if n > 0 {
			fmt.Printf("%s: %d records with a wrong TTL\n", d.Name, n)
			bad = append(bad, d.Name)
		}
	}
	if len(bad) == 0 {
		fmt.Println("All TTL values are valid.")
		return nil
	}
	if !o.has("fix") {
		fmt.Println("Run fix_dns_zone_ttls --fix to correct them.")
		return nil
	}
	for len(bad) > 0 {
		n := min(100, len(bad))
		if err := panel("POST", "/admin/dns-ttl", map[string]any{"domains": bad[:n], "ttl": good}, nil); err != nil {
			return err
		}
		bad = bad[n:]
	}
	fmt.Println("Fixed.")
	return nil
}

func runBackups(o scriptArgs) error {
	l, err := scriptAccts()
	if err != nil {
		return err
	}
	fmt.Printf("[%s] info [backup] Backup of %d accounts starts\n", now(), len(l))
	n := 0
	err = each(l, nil, func(a scriptAcct) error {
		fmt.Printf("[%s] info [backup] %s ...\n", now(), a.Username)
		_, err := panelJob("POST", a.path("/backups"), map[string]bool{"databases": true})
		if err == nil {
			n++
		}
		return err
	})
	fmt.Printf("[%s] info [backup] %d of %d accounts saved\n", now(), n, len(l))
	return err
}

func now() string { return time.Now().Format("2006-01-02 15:04:05 -0700") }

// followTransfer prints the logs of a Transfer Tool session until it has ended.
func followTransfer(id string, brief bool) error {
	type item struct {
		ID                            int64
		Kind, Name, Transfer, Restore string
	}
	after, said := map[string]int64{}, map[string]string{}
	for {
		var d struct {
			Host, State string
			Items       []item
		}
		if err := panel("GET", "/admin/xfer/sessions/"+id, nil, &d); err != nil {
			return err
		}
		for _, i := range d.Items {
			for _, p := range [][2]string{{"transfer", i.Transfer}, {"restore", i.Restore}} {
				key := fmt.Sprintf("item=%d&phase=%s", i.ID, p[0])
				if p[1] == "pending" || p[1] == "none" || said[key] == "over" {
					continue
				}
				for more := !brief; more; {
					var l struct {
						Lines []struct {
							ID, Indent int64
							Text       string
						}
					}
					if err := panel("GET", fmt.Sprintf("/admin/xfer/sessions/%s/log?%s&after=%d", id, key, after[key]), nil, &l); err != nil {
						return err
					}
					for _, x := range l.Lines {
						after[key] = x.ID
						fmt.Printf("[%d][%s][%s]: %s%s\n", i.ID, strings.ToUpper(p[0]), i.Name, strings.Repeat("  ", int(x.Indent)), x.Text)
					}
					more = len(l.Lines) >= 5000
				}
				if p[1] != "running" {
					said[key] = "over"
					fmt.Printf("[%d][%s][%s]: %s\n", i.ID, strings.ToUpper(p[0]), i.Name, p[1])
				}
			}
		}
		if d.State != "running" && d.State != "paused" && d.State != "aborting" {
			fmt.Printf("The transfer from “%s” is %s.\n", d.Host, d.State)
			return nil
		}
		time.Sleep(time.Second)
	}
}

func viewTransfer(o scriptArgs) error {
	if len(o.words) == 1 && regexp.MustCompile(`^[a-z0-9]{1,15}20\d{12}[a-z0-9]{3}$`).MatchString(o.words[0]) {
		return followTransfer(o.words[0], o.has("overview"))
	}
	var d struct {
		Runs []struct {
			ID                              int64
			Kind, Archive, Username, Status string
			JobID                           string `json:"job_id"`
			CreatedAt                       int64  `json:"created_at"`
			Report                          map[string]any
		}
	}
	if err := panel("GET", "/admin/xfer/imports", nil, &d); err != nil {
		return err
	}
	if len(o.words) == 0 {
		var l struct {
			Sessions []struct {
				ID, Host, State, Names string
				CreatedAt              int64 `json:"created_at"`
			}
		}
		if err := panel("GET", "/admin/xfer/sessions", nil, &l); err != nil {
			return err
		}
		for _, x := range l.Sessions {
			fmt.Printf("%s  %s  %s  %s  %s\n", x.ID, time.Unix(x.CreatedAt, 0).Format("2006-01-02 15:04"), x.Host, x.State, x.Names)
		}
		for _, r := range d.Runs {
			fmt.Printf("%d  %s  %-8s %-16s %s\n", r.ID, time.Unix(r.CreatedAt, 0).Format("2006-01-02 15:04"), r.Kind, r.Username, r.Status)
		}
		fmt.Println("view_transfer ID shows one of them.")
		return nil
	}
	for _, r := range d.Runs {
		if strconv.FormatInt(r.ID, 10) != o.words[0] && r.JobID != o.words[0] {
			continue
		}
		fmt.Printf("The %s of “%s” is %s.\n", r.Kind, r.Username, r.Status)
		if steps, _ := r.Report["steps"].([]any); !o.has("overview") {
			printSteps(steps)
		}
		return nil
	}
	return errors.New("there is no transfer with this number")
}

func dbMapTool(o scriptArgs) error {
	if len(o.words) != 1 || !o.has("dbs") && !o.has("dbusers") {
		return errUsage
	}
	if t := o.get("type"); t != "" && t != "mysql" {
		return errors.New("only databases of the type mysql can be given to an account here")
	}
	a, err := acctNamed(o.words[0])
	if err != nil {
		return err
	}
	var all []error
	give := func(list string, login bool) {
		for _, n := range strings.Split(list, ",") {
			if n = strings.TrimSpace(n); n == "" {
				continue
			}
			short := strings.TrimPrefix(n, a.Username+"_")
			if err := panel("POST", "/admin/databases/adopt", map[string]any{"account_id": a.ID, "name": n, "new_name": short, "user": login}, nil); err != nil {
				all = append(all, fmt.Errorf("%s: %w", n, err))
			} else {
				fmt.Println(n, "belongs to", a.Username, "now")
			}
		}
	}
	give(o.get("dbs"), false)
	give(o.get("dbusers"), true)
	return errors.Join(all...)
}

func syncFiles() error {
	_, err := compatWHM("sync_files", nil)
	if err == nil {
		fmt.Println("The files of the accounts are up to date.")
	}
	return err
}

type vhostVersion struct{ account, vhost, version, root string }

func vhostVersions() ([]vhostVersion, error) {
	d, err := compatWHM("php_get_vhost_versions", nil)
	if err != nil {
		return nil, err
	}
	l, _ := d["versions"].([]any)
	out := []vhostVersion{}
	for _, x := range l {
		m, _ := x.(map[string]any)
		out = append(out, vhostVersion{fmt.Sprint(m["account"]), fmt.Sprint(m["vhost"]), fmt.Sprint(m["version"]), fmt.Sprint(m["documentroot"])})
	}
	return out, nil
}

func showPHP(scriptArgs) error {
	l, err := vhostVersions()
	if err != nil {
		return err
	}
	d, err := compatWHM("php_get_handlers", nil)
	if err != nil {
		return err
	}
	by := map[string]string{}
	hs, _ := d["version_handlers"].([]any)
	for _, x := range hs {
		m, _ := x.(map[string]any)
		by[fmt.Sprint(m["version"])] = fmt.Sprint(m["current_handler"])
	}
	fmt.Printf("%-40s %-16s %-12s %-10s %s\n", "DOMAIN", "ACCOUNT", "PHP", "HANDLER", "DOCUMENT ROOT")
	for _, x := range l {
		fmt.Printf("%-40s %-16s %-12s %-10s %s\n", x.vhost, x.account, x.version, strOr(by[x.version], "-"), x.root)
	}
	return nil
}

func massPHP(o scriptArgs) error {
	if len(o.words) != 2 {
		return errUsage
	}
	d, err := compatWHM("php_get_installed_versions", nil)
	if err != nil {
		return err
	}
	if vs, _ := d["versions"].([]any); !slices.ContainsFunc(vs, func(v any) bool { return v == o.words[1] }) {
		return fmt.Errorf("the PHP version “%s” is not installed", o.words[1])
	}
	l, err := vhostVersions()
	if err != nil {
		return err
	}
	n := 0
	var all []error
	for _, x := range l {
		if x.version != o.words[0] {
			continue
		}
		n++
		if o.has("dryrun") || o.has("verbose") {
			fmt.Printf("%s (%s): %s -> %s\n", x.vhost, x.account, x.version, o.words[1])
		}
		if !o.has("dryrun") {
			if _, err := compatWHM("php_set_vhost_versions", url.Values{"version": {o.words[1]}, "vhost": {x.vhost}}); err != nil {
				all = append(all, fmt.Errorf("%s: %w", x.vhost, err))
			}
		}
	}
	fmt.Println(n-len(all), "domains", map[bool]string{true: "would change", false: "changed"}[o.has("dryrun")])
	return errors.Join(all...)
}

func checkFPM() error {
	l, _ := filepath.Glob("/opt/cpanel/ea-php*/root/usr/sbin/php-fpm")
	l2, _ := filepath.Glob("/opt/alt/php*/usr/sbin/php-fpm")
	var all []error
	for _, f := range append(l, l2...) {
		out, err := exec.Command(f, "-t").CombinedOutput()
		if strings.Contains(string(out), "No pool defined") {
			fmt.Println(f, "no site uses it")
			continue
		}
		fmt.Println(f, map[bool]string{true: "OK", false: strings.TrimSpace(string(out))}[err == nil])
		if err != nil {
			all = append(all, errors.New(f))
		}
	}
	return errors.Join(all...)
}

func onlyTheme(t string) error {
	if t == "" {
		return errUsage
	}
	if t != "jupiter" {
		return fmt.Errorf("the theme “%s” is not installed; jupiter is", t)
	}
	return nil
}

func modsecVendor(o scriptArgs) error {
	if len(o.words) == 0 {
		return errUsage
	}
	do := o.words[0]
	if do == "list" {
		d, err := compatWHM("modsec_get_vendors", nil)
		if err != nil {
			return err
		}
		l, _ := d["vendors"].([]any)
		for _, x := range l {
			m, _ := x.(map[string]any)
			fmt.Printf("%v\n\tname: %v\n\tenabled: %v\n\tupdates: %v\n", m["vendor_id"], m["name"], m["enabled"], m["update"])
		}
		return nil
	}
	if len(o.words) < 2 {
		return errUsage
	}
	in, fn := url.Values{"vendor_id": {o.words[1]}}, ""
	switch do {
	case "add":
		in, fn = url.Values{"url": {o.words[len(o.words)-1]}}, "modsec_add_vendor"
	case "remove", "update", "enable", "disable":
		fn = "modsec_" + do + "_vendor"
		if do == "update" && strings.Contains(o.words[1], "://") {
			in = url.Values{"url": {o.words[1]}}
		}
	case "enable-updates", "disable-updates", "enable-configs", "disable-configs":
		a, b, _ := strings.Cut(do, "-")
		fn = "modsec_" + a + "_vendor_" + b
	default:
		return errUsage
	}
	if _, err := compatWHM(fn, in); err != nil {
		return err
	}
	fmt.Println(do, o.words[1], "...Done")
	return nil
}

func choice(o scriptArgs, service, name string) error {
	var d struct{ On bool }
	path := "/admin/service-choice/" + service
	if err := panel("GET", path, nil, &d); err != nil {
		return err
	}
	cur := map[bool]string{true: name, false: "disabled"}
	if o.has("current") || len(o.words) == 0 {
		fmt.Printf("Current %s server: %s\n", service, cur[d.On])
		if len(o.words) == 0 && !o.has("current") {
			return errUsage
		}
		return nil
	}
	on := o.words[0] == name || service == "dns" && o.words[0] == "pdns"
	if !on && o.words[0] != "disabled" {
		return fmt.Errorf("“%s” is not available; %s or disabled", o.words[0], name)
	}
	if err := panel("PUT", path, map[string]bool{"on": on}, nil); err != nil {
		return err
	}
	fmt.Printf("The %s server is %s now\n", service, cur[on])
	return nil
}

func upCP(o scriptArgs) error {
	if o.has("sync") {
		return syncFiles()
	}
	type info struct {
		Version, Latest, Result, Log string
		Newer, Running, Auto         bool
	}
	var d info
	if err := panel("POST", "/admin/panel-upgrade/check", nil, nil); err != nil {
		return err
	}
	if err := panel("GET", "/admin/panel-upgrade", nil, &d); err != nil {
		return err
	}
	fmt.Printf("[%s]   Running version '%s' of xPanel; the newest is '%s'.\n", now(), d.Version, d.Latest)
	if o.has("cron") && !d.Auto {
		fmt.Printf("[%s]   Automatic upgrades are switched off in the panel.\n", now())
		return nil
	}
	if !d.Newer && !o.has("force") {
		fmt.Printf("[%s]   Up to date.\n", now())
		return nil
	}
	if err := panel("POST", "/admin/panel-upgrade", map[string]bool{"force": o.has("force")}, nil); err != nil {
		return err
	}
	fmt.Printf("[%s]   The upgrade has started.\n", now())
	if o.has("bg") {
		return nil
	}
	shown := 0
	for i := 0; i < 1800; i++ {
		time.Sleep(time.Second)
		var s info
		if panel("GET", "/admin/panel-upgrade", nil, &s) != nil {
			continue // the panel starts again
		}
		if len(s.Log) > shown {
			fmt.Print(s.Log[shown:])
			shown = len(s.Log)
		}
		if !s.Running {
			fmt.Printf("\n[%s]   Ended with '%s', version %s.\n", now(), s.Result, s.Version)
			if s.Result != "success" && s.Result != "ok" && s.Result != "" {
				return exitCode(1)
			}
			return nil
		}
	}
	return errors.New("the upgrade takes longer than expected; look at it in the panel")
}

func adviceChanges(o scriptArgs) error {
	type item struct {
		ID    string `json:"id"`
		Level string `json:"level"`
	}
	var w struct{ Items []item }
	if err := panel("GET", "/admin/security-advisor", nil, &w); err != nil {
		return err
	}
	l := w.Items
	const file = "/var/lib/xpanel/advice.json"
	cur, old := map[string]string{}, map[string]string{}
	for _, x := range l {
		cur[x.ID] = x.Level
	}
	b, err := os.ReadFile(file)
	first := err != nil
	_ = json.Unmarshal(b, &old)
	var text []string
	for _, id := range sortedBy(cur) {
		if !first && old[id] != cur[id] {
			text = append(text, fmt.Sprintf("%s: %s -> %s", id, strOr(old[id], "-"), cur[id]))
		}
	}
	nb, _ := json.Marshal(cur)
	if err := os.WriteFile(file, nb, 0o600); err != nil {
		return err
	}
	if !o.has("quiet") {
		if len(text) == 0 {
			fmt.Println("The state of the Security Advisor has not changed.")
		}
		for _, t := range text {
			fmt.Println(t)
		}
	}
	if len(text) > 0 && o.has("notify") {
		c := exec.Command("/usr/sbin/sendmail", "-t")
		c.Stdin = strings.NewReader("To: root\nSubject: [" + hostName() + "] Security Advisor: changes\n\n" + strings.Join(text, "\n") + "\n")
		if err := c.Run(); err != nil {
			return err
		}
	}
	return nil
}

func cpDig(o scriptArgs) error {
	if len(o.words) == 0 || len(o.words) > 2 {
		return errUsage
	}
	name, typ := o.words[0], "A"
	if len(o.words) == 2 {
		typ = strings.ToUpper(o.words[1])
	}
	l, err := traceDNS(name, typ)
	for _, x := range l {
		fmt.Println(x)
	}
	var de *net.DNSError
	if errors.As(err, &de) && de.IsNotFound {
		return errors.New("no answer")
	}
	return err
}

func runHook(o scriptArgs) error {
	cat, ev, st := o.get("category"), o.get("event"), strOr(o.get("stage"), "post")
	if cat == "" || ev == "" {
		return errUsage
	}
	l := compat.HooksFor(cat, ev, st)
	if len(l) == 0 {
		fmt.Println("No hook is registered for this event.")
		return nil
	}
	in, err := io.ReadAll(io.LimitReader(stdinIfPiped(), 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(in))) == 0 {
		in, _ = json.Marshal(map[string]any{"context": map[string]string{"category": cat, "event": ev, "stage": st}, "data": map[string]any{}, "hook": map[string]string{"stage": st}})
	}
	var all []error
	for _, h := range l {
		c := exec.Command("/bin/sh", "-c", h)
		c.Stdin, c.Stdout, c.Stderr = strings.NewReader(string(in)), os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			all = append(all, fmt.Errorf("%s: %w", h, err))
		}
	}
	return errors.Join(all...)
}

func stdinIfPiped() io.Reader {
	if fi, err := os.Stdin.Stat(); err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return strings.NewReader("")
	}
	return os.Stdin
}
