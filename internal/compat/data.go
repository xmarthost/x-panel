// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Files about accounts that other software reads. xPanel writes them from its
// own database and never reads them back.

// Header is the first line of the domain lists.
const Header = "#userdomains v1\n"

type Domain struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"` // main | addon | sub | alias
	Parent  string `json:"parent"`
	DocRoot string `json:"docroot"` // absolute
	PHP     string `json:"php"`     // ea-php83
}

type Account struct {
	User    string            `json:"user"`
	Owner   string            `json:"owner"`
	Domain  string            `json:"domain"`
	IP      string            `json:"ip"`
	Home    string            `json:"home"`
	Email   string            `json:"email"`
	Plan    string            `json:"plan"`
	Lang    string            `json:"lang"`
	Created int64             `json:"created"`
	Status  string            `json:"status"`
	Limits  map[string]string `json:"limits"` // MAXPOP and so on
	Domains []Domain          `json:"domains"`
	Resells bool              `json:"resells,omitempty"`  // may have accounts of its own
	OutStop []string          `json:"out_stop,omitempty"` // mailboxes that may not send, or the account
	OutHold []string          `json:"out_hold,omitempty"` // mailboxes whose mail waits, or the account
	DBs     []string          `json:"dbs,omitempty"`
	// DBUsers: the databases each database user may open
	DBUsers map[string][]string `json:"db_users,omitempty"`
}

var (
	reUser   = regexp.MustCompile(`^[a-z][a-z0-9]{0,31}$`)
	reDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	reLimit  = regexp.MustCompile(`^[A-Z_]{2,40}$`)
)

func clean1(v string) string { return strings.NewReplacer("\n", " ", "\r", " ", "\x00", "").Replace(v) }
func yaml(v string) string   { return "'" + strings.ReplaceAll(clean1(v), "'", "''") + "'" }

// Write renews all files; accounts that are gone lose theirs.
func Write(l []Account) error {
	for _, a := range l {
		if !reUser.MatchString(a.User) || a.Domain != "" && !reDomain.MatchString(a.Domain) {
			return fmt.Errorf("account %q is not valid", a.User)
		}
		for _, d := range a.Domains {
			if !reDomain.MatchString(d.Name) || !strings.HasPrefix(d.DocRoot, "/") {
				return fmt.Errorf("domain %q is not valid", d.Name)
			}
		}
	}
	all, main, owners, plans, data, res := []string{}, []string{}, []string{}, []string{}, []string{}, []string{}
	keep, off, stop, hold, maps := []string{}, []string{}, []string{}, []string{}, []string{}
	for _, a := range l {
		keep = append(keep, a.User)
		stop, hold = append(stop, a.OutStop...), append(hold, a.OutHold...)
		if a.Status == "suspended" { // jobs of plugins wait
			off = append(off, a.User)
			if err := write(Var+"/suspended/"+a.User, []byte("# Written by xPanel.\n"), 0o644); err != nil {
				return err
			}
		}
		main = append(main, a.Domain+": "+a.User)
		owners = append(owners, a.User+": "+orS(a.Owner, "root"))
		plans = append(plans, a.User+": "+strings.ReplaceAll(clean1(orS(a.Plan, "undefined")), ":", " "))
		data = append(data, domainLines(a)...)
		if a.Resells {
			res = append(res, a.User+":")
		}
		for _, d := range a.Domains {
			all = append(all, d.Name+": "+a.User)
		}
		if err := writeAccount(a); err != nil {
			return err
		}
		if len(a.DBs)+len(a.DBUsers) > 0 {
			maps = append(maps, a.User+".json")
			if err := writeMap(a); err != nil {
				return err
			}
		}
	}
	for f, x := range map[string][]string{"/etc/userdomains": append(all, "*: nobody"), "/etc/trueuserdomains": main, "/etc/trueuserowners": owners, outSuspended: stop, outHold: hold} {
		sort.Strings(x)
		if err := writeFor(f, []byte(Header+strings.Join(x, "\n")+"\n"), "mail"); err != nil {
			return err
		}
	}
	for f, x := range map[string][]string{userPlans: plans, userData: data, resellers: res} {
		sort.Strings(x)
		if err := writeFor(f, []byte(oursLine+strings.Join(append(x, ""), "\n")), "mail"); err != nil {
			return err
		}
	}
	clean(Var+"/users", keep)
	clean(Var+"/suspended", off)
	clean(Var+"/userdata", keep)
	cleanMaps(maps)
	return linkDomlogs(l)
}

// More lists: the package of every account, where every domain is, and who
// has accounts of its own.
const (
	userPlans = "/etc/userplans"
	userData  = "/etc/userdatadomains"
	resellers = Var + "/resellers"
	oursLine  = "# Written by xPanel. Changes have no effect.\n"
)

// domainLines: "domain: account==owner==kind==main domain==folder==IP:port==IP:port (SSL)==IPv6==0==PHP".
func domainLines(a Account) []string {
	out := []string{}
	for _, d := range a.Domains {
		kind := d.Kind
		if kind == "alias" {
			kind = "parked"
		}
		out = append(out, fmt.Sprintf("%s: %s==%s==%s==%s==%s==%s:80==%s:443====0==%s", d.Name, a.User, orS(a.Owner, "root"), kind, orS(d.Parent, a.Domain), strings.ReplaceAll(clean1(d.DocRoot), "==", ""), a.IP, a.IP, d.PHP))
	}
	return out
}

// writeFor gives root and one group access: the lists name every customer.
func writeFor(name string, b []byte, group string) error {
	if old, err := os.ReadFile(p(name)); err == nil && string(old) == string(b) {
		return nil
	}
	if err := write(name, b, 0o640); err != nil {
		return err
	}
	if g, err := user.LookupGroup(group); err == nil && os.Geteuid() == 0 {
		gid, _ := strconv.Atoi(g.Gid)
		return os.Chown(p(name), 0, gid)
	}
	return nil
}

// mailboxes whose outgoing mail is stopped or held
const (
	outSuspended = "/etc/outgoing_mail_suspended_users"
	outHold      = "/etc/outgoing_mail_hold_users"
)

func writeAccount(a Account) error {
	kv := map[string]string{"USER": a.User, "OWNER": orS(a.Owner, "root"), "DNS": a.Domain, "IP": a.IP, "CONTACTEMAIL": a.Email, "PLAN": orS(a.Plan, "undefined"), "LOCALE": orS(a.Lang, "en"), "RS": "jupiter", "STARTDATE": strconv.FormatInt(a.Created, 10), "HASCGI": "0"}
	if a.Status == "suspended" {
		kv["SUSPENDED"] = "1"
	}
	for k, v := range a.Limits {
		if reLimit.MatchString(k) {
			kv[k] = v
		}
	}
	n := 0
	for _, d := range a.Domains {
		if d.Name != a.Domain {
			n++
			kv["DNS"+strconv.Itoa(n)] = d.Name
		}
	}
	keys := []string{}
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b := &strings.Builder{}
	b.WriteString("# Written by xPanel. Changes here have no effect.\n")
	for _, k := range keys {
		fmt.Fprintf(b, "%s=%s\n", k, clean1(kv[k]))
	}
	for _, d := range []string{Var + "/users", Var + "/userdata/" + a.User} {
		if err := os.MkdirAll(p(d), 0o755); err != nil {
			return err
		}
	}
	if err := writeFor(Var+"/users/"+a.User, []byte(b.String()), a.User); err != nil {
		return err
	}

	dir := Var + "/userdata/" + a.User
	keep := []string{"main", "cache"}
	if err := writeFor(dir+"/cache", []byte(oursLine+strings.Join(append(domainLines(a), ""), "\n")), a.User); err != nil {
		return err
	}
	lists := map[string][]string{}
	b.Reset()
	b.WriteString("---\naddon_domains:")
	for _, d := range a.Domains {
		lists[d.Kind] = append(lists[d.Kind], d.Name)
	}
	if len(lists["addon"]) == 0 {
		b.WriteString(" {}")
	}
	for _, d := range lists["addon"] {
		fmt.Fprintf(b, "\n  %s: %s", d, d)
	}
	fmt.Fprintf(b, "\nmain_domain: %s\n", a.Domain)
	for _, k := range [][2]string{{"parked_domains", "alias"}, {"sub_domains", "sub"}} {
		b.WriteString(k[0] + ":")
		if len(lists[k[1]]) == 0 {
			b.WriteString(" []")
		}
		for _, d := range lists[k[1]] {
			b.WriteString("\n  - " + d)
		}
		b.WriteString("\n")
	}
	if err := writeFor(dir+"/main", []byte(b.String()), a.User); err != nil {
		return err
	}
	for _, d := range a.Domains {
		if d.Kind == "alias" {
			continue
		}
		t := fmt.Sprintf("---\ndocumentroot: %s\ngroup: %s\nhascgi: 0\nhomedir: %s\nip: %s\nowner: %s\nphpversion: %s\nport: 80\nserveradmin: webmaster@%s\nserveralias: www.%s\nservername: %s\nusecanonicalname: 'Off'\nuser: %s\n",
			yaml(d.DocRoot), a.User, yaml(a.Home), yaml(a.IP), orS(a.Owner, "root"), orS(d.PHP, "inherit"), d.Name, d.Name, d.Name, a.User)
		keep = append(keep, d.Name)
		if err := writeFor(dir+"/"+d.Name, []byte(t), a.User); err != nil {
			return err
		}
	}
	clean(dir, keep)
	return nil
}

// clean removes files we have written for names that are gone.
func clean(dir string, keep []string) {
	l, err := os.ReadDir(p(dir))
	if err != nil {
		return
	}
	for _, e := range l {
		name := filepath.Join(dir, e.Name())
		if slices.Contains(keep, e.Name()) || !reUser.MatchString(e.Name()) && !reDomain.MatchString(e.Name()) {
			continue
		}
		if e.IsDir() {
			if filepath.Dir(name) == Var+"/userdata" {
				clean(name, nil)
				_ = os.Remove(p(name)) // only when empty
			}
			continue
		}
		if b, err := os.ReadFile(p(name)); err == nil && (strings.HasPrefix(string(b), "# Written by xPanel") || strings.HasPrefix(string(b), "---\n")) {
			if err := os.Remove(p(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}

const oursPackage = "_XPANEL=1"

var reKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,40}$`)

// writePackages writes /var/cpanel/packages/NAME. Plugins add lines of their
// own to these files (CloudLinux its limits: lve_cpu=...), which stay.
func writePackages(l map[string]map[string]string) error {
	dir := Var + "/packages"
	for name, kv := range l {
		if name == "" || name == "extensions" || len(name) > 200 || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\x00\r\n") {
			continue
		}
		old, err := os.ReadFile(p(dir + "/" + name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		lines := []string{oursPackage}
		for _, o := range strings.Split(string(old), "\n") {
			k, _, ok := strings.Cut(o, "=")
			if _, mine := kv[k]; ok && !mine && o != oursPackage {
				lines = append(lines, o)
			}
		}
		for k, v := range kv {
			if !reKey.MatchString(k) {
				return fmt.Errorf("package %q: key %q", name, k)
			}
			lines = append(lines, k+"="+clean1(v))
		}
		slices.Sort(lines)
		if t := strings.Join(lines, "\n") + "\n"; t != string(old) { // its time tells plugins that it was changed
			if err := write(dir+"/"+name, []byte(t), 0o644); err != nil {
				return err
			}
		}
	}
	have, _ := os.ReadDir(p(dir)) //nolint:errcheck // not there: nothing to remove
	for _, e := range have {
		if _, ok := l[e.Name()]; ok || !e.Type().IsRegular() {
			continue
		}
		f := p(dir + "/" + e.Name())
		if b, err := os.ReadFile(f); err == nil && slices.Contains(strings.Split(string(b), "\n"), oursPackage) {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	return nil
}

// Server is what /etc/wwwacct.conf says.
type Server struct {
	Hostname    string   `json:"hostname"`
	IP          string   `json:"ip"`
	Email       string   `json:"email"`
	Nameservers []string `json:"nameservers"`
	BruteForce  bool     `json:"brute_force"` // the protection is on

	Packages map[string]map[string]string `json:"packages"` // name: QUOTA, MAXPOP ...
	DB       string                       `json:"-"`        // version of the database server, e.g. 10.11; filled in by the agent
}

const (
	wwwacct  = "/etc/wwwacct.conf"
	oursHead = "# Written by xPanel. Changes here have no effect.\n"
)

const (
	domainIPs = "/etc/domainips"
	ipsHeader = "#domainips v1\n"
)

// WriteIPs lists the addresses that belong to one account only.
func WriteIPs(l []Account, main string) error {
	var out []string
	for _, a := range l {
		if a.IP != "" && a.IP != main && a.Domain != "" {
			out = append(out, clean1(a.IP)+": "+a.Domain+"\n")
		}
	}
	slices.SortFunc(out, strings.Compare)
	for i := 0; i+1 < len(out); i++ { // an address several accounts share is none
		ip, _, _ := strings.Cut(out[i], ":")
		if strings.HasPrefix(out[i+1], ip+": ") {
			out = slices.DeleteFunc(out, func(s string) bool { return strings.HasPrefix(s, ip+": ") })
			i--
		}
	}
	return writeFor(domainIPs, []byte(ipsHeader+strings.Join(out, "")), "mail")
}

// WriteServer renews /etc/wwwacct.conf unless somebody else wrote it.
func WriteServer(v Server) error {
	if err := writePackages(v.Packages); err != nil {
		return err
	}
	if err := errors.Join(writeHulk(v.BruteForce), CopyApps()); err != nil {
		return err
	}
	if err := writeConfig(v.DB); err != nil {
		return err
	}
	if b, err := os.ReadFile(p(wwwacct)); err == nil && !strings.HasPrefix(string(b), oursHead) {
		return nil
	}
	t := oursHead + "ADDR " + clean1(v.IP) + "\nCONTACTEMAIL " + clean1(v.Email) + "\nDEFMOD jupiter\nHOMEDIR /home\nHOMEMATCH home\nHOST " + clean1(v.Hostname) + "\nLOGSTYLE combined\n"
	for i, n := range v.Nameservers {
		if t += "NS"; i > 0 {
			t += strconv.Itoa(i + 1)
		}
		t += " " + clean1(n) + "\n"
	}
	if err := write(Var+"/mainip", []byte(clean1(v.IP)), 0o644); err != nil {
		return err
	}
	return writeFor(wwwacct, []byte(t+"NSTTL 86400\nTTL 14400\n"), "root")
}
