package api

// More functions of an account: mail, FTP, subdomains, certificates, records.

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/store"
)

func init() { // runs after the init of compat_uapi.go: the files go by name
	maps.Copy(uapiFuncs, map[string]func(*compatCall) (any, error){
		"Email::list_pops": uapiListPops, "Email::list_pops_with_disk": uapiListPops, "Email::count_pops": func(c *compatCall) (any, error) {
			l, err := c.boxes()
			return len(l), err
		},
		"Email::add_pop": uapiAddPop,
		"Email::delete_pop": func(c *compatCall) (any, error) {
			b, err := c.box()
			if err != nil {
				return nil, err
			}
			return nil, c.own("DELETE", fmt.Sprintf("/email/accounts/%d", b.ID), nil, nil)
		},
		"Email::passwd_pop": func(c *compatCall) (any, error) {
			b, err := c.box()
			if err != nil {
				return nil, err
			}
			if c.arg("password") == "" {
				return nil, needArg("password")
			}
			return nil, c.own("PUT", fmt.Sprintf("/email/accounts/%d/password", b.ID), map[string]string{"password": c.arg("password")}, nil)
		},
		"Email::edit_pop_quota": func(c *compatCall) (any, error) {
			b, err := c.box()
			if err != nil {
				return nil, err
			}
			n, err := c.quotaArg()
			if err != nil {
				return nil, err
			}
			if n == nil {
				return nil, needArg("quota")
			}
			return nil, c.own("PUT", fmt.Sprintf("/email/accounts/%d/quota", b.ID), map[string]any{"quota_mb": *n}, nil)
		},
		"Email::list_forwarders": uapiForwarders, "Email::add_forwarder": uapiAddForwarder, "Email::delete_forwarder": uapiDelForwarder,
		"Email::list_mail_domains": func(c *compatCall) (any, error) {
			l, err := c.domains()
			out := []map[string]any{}
			for _, d := range l {
				if d.Kind != "sub" {
					out = append(out, map[string]any{"domain": d.Name})
				}
			}
			return out, err
		},
		"Ftp::list_ftp": uapiListFTP, "Ftp::list_ftp_with_disk": uapiListFTP, "Ftp::add_ftp": uapiAddFTP,
		"Ftp::delete_ftp": func(c *compatCall) (any, error) {
			a, err := c.ftp()
			if err != nil {
				return nil, err
			}
			q := ""
			if c.on("destroy") {
				q = "?files=1"
			}
			return nil, c.own("DELETE", fmt.Sprintf("/ftp/%d%s", a.ID, q), nil, nil)
		},
		"Ftp::passwd": func(c *compatCall) (any, error) {
			a, err := c.ftp()
			if err != nil {
				return nil, err
			}
			if c.arg("pass") == "" {
				return nil, needArg("pass")
			}
			return nil, c.own("PUT", fmt.Sprintf("/ftp/%d/password", a.ID), map[string]string{"password": c.arg("pass")}, nil)
		},
		"SubDomain::addsubdomain": uapiAddSub,
		"SSL::installed_hosts":    uapiSSLHosts,
		"SSL::install_ssl": func(c *compatCall) (any, error) {
			d, err := c.ownSite()
			if err != nil {
				return nil, err
			}
			if c.arg("cert") == "" {
				return nil, needArg("cert")
			}
			return map[string]any{"domain": d.Name}, c.own("POST", "/ssl/install", SSLInstallReq{DomainID: d.ID, Cert: c.arg("cert"), Key: c.arg("key"), Bundle: c.arg("cabundle")}, nil)
		},
		"SSL::list_certs": uapiListCerts,
	})
}

func (c *compatCall) quotaArg() (*int64, error) {
	v := strings.ToLower(c.arg("quota"))
	if v == "" {
		return nil, nil
	}
	n := int64(-1)
	if v != "0" && v != "unlimited" {
		var err error
		if n, err = strconv.ParseInt(v, 10, 64); err != nil || n < 0 {
			return nil, compatErr("The parameter “quota” is not a number.")
		}
	}
	return &n, nil
}

func (c *compatCall) boxes() ([]store.Mailbox, error) {
	var d struct {
		Accounts []store.Mailbox `json:"accounts"`
	}
	return d.Accounts, c.own("GET", "/email/accounts", nil, &d)
}

// address joins “email” and “domain”; the first may be a complete address.
func (c *compatCall) address(arg string) string {
	a := strings.ToLower(c.arg(arg))
	if a != "" && !strings.Contains(a, "@") {
		a += "@" + strings.ToLower(cmpOr(c.arg("domain"), c.user.PrimaryDomain))
	}
	return a
}

func (c *compatCall) box() (store.Mailbox, error) {
	want := c.address("email")
	if want == "" {
		return store.Mailbox{}, needArg("email")
	}
	l, err := c.boxes()
	if err != nil {
		return store.Mailbox{}, err
	}
	for _, b := range l {
		if b.Email == want {
			return b, nil
		}
	}
	return store.Mailbox{}, compatErr("You do not have an email account named “" + want + "”.")
}

func uapiListPops(c *compatCall) (any, error) {
	l, err := c.boxes()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, b := range l {
		local, dom, _ := strings.Cut(b.Email, "@")
		if want := strings.ToLower(c.arg("domain")); want != "" && want != dom {
			continue
		}
		limit, quota := "unlimited", any("unlimited")
		if b.QuotaMB > 0 {
			limit, quota = strconv.FormatInt(b.QuotaMB, 10), strconv.FormatInt(b.QuotaMB<<20, 10)
		}
		out = append(out, map[string]any{"email": b.Email, "login": b.Email, "user": local, "domain": dom, "diskused": fmt.Sprintf("%.2f", float64(b.UsedBytes)/(1<<20)), "_diskused": strconv.FormatInt(b.UsedBytes, 10), "diskquota": limit, "_diskquota": quota,
			"suspended_login": boolInt(b.StopLogin), "suspended_incoming": boolInt(b.StopIn), "suspended_outgoing": boolInt(b.OutMode == "suspend"), "hold_outgoing": boolInt(b.OutMode == "hold")})
	}
	return out, nil
}

func uapiAddPop(c *compatCall) (any, error) {
	a := c.address("email")
	if a == "" {
		return nil, needArg("email")
	}
	if c.arg("password") == "" {
		return nil, needArg("password")
	}
	local, dom, _ := strings.Cut(a, "@")
	in := map[string]any{"local": local, "domain": dom, "password": c.arg("password"), "welcome": c.on("send_welcome_email")}
	n, err := c.quotaArg()
	if err != nil {
		return nil, err
	}
	if n != nil {
		in["quota_mb"] = *n
	}
	return local + "+" + dom, c.own("POST", "/email/accounts", in, nil)
}

func (c *compatCall) forwarders() ([]store.Forwarder, error) {
	var l []store.Forwarder
	return l, c.own("GET", "/email/forwarders", nil, &l)
}

func uapiForwarders(c *compatCall) (any, error) {
	l, err := c.forwarders()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, f := range l {
		if d := strings.ToLower(c.arg("domain")); d == "" || strings.HasSuffix(f.Source, "@"+d) {
			out = append(out, map[string]any{"dest": f.Source, "forward": f.Destination, "uri_dest": f.Source, "uri_forward": f.Destination})
		}
	}
	return out, nil
}

func uapiAddForwarder(c *compatCall) (any, error) {
	a := c.address("email")
	if a == "" {
		return nil, needArg("email")
	}
	if o := c.arg("fwdopt"); o != "" && o != "fwd" {
		return nil, compatErr("Only forwarding to an address (fwdopt=fwd) is possible.")
	}
	if c.arg("fwdemail") == "" {
		return nil, needArg("fwdemail")
	}
	local, dom, _ := strings.Cut(a, "@")
	return []map[string]any{{"email": a, "domain": dom, "forward": c.arg("fwdemail")}},
		c.own("POST", "/email/forwarders", map[string]string{"source": local, "domain": dom, "destination": c.arg("fwdemail")}, nil)
}

func uapiDelForwarder(c *compatCall) (any, error) {
	src, dst := strings.ToLower(c.arg("address")), c.arg("forwarder")
	if src == "" || dst == "" {
		return nil, needArg("address and forwarder")
	}
	l, err := c.forwarders()
	if err != nil {
		return nil, err
	}
	for _, f := range l {
		if f.Source == src && strings.EqualFold(f.Destination, dst) {
			return nil, c.own("DELETE", fmt.Sprintf("/email/forwarders/%d", f.ID), nil, nil)
		}
	}
	return nil, compatErr("There is no such forwarder.")
}

func (c *compatCall) ftps() ([]store.FTPAccount, error) {
	var d struct {
		Accounts []store.FTPAccount `json:"accounts"`
	}
	return d.Accounts, c.own("GET", "/ftp", nil, &d)
}

func (c *compatCall) ftp() (store.FTPAccount, error) {
	want := c.address("user")
	if want == "" {
		return store.FTPAccount{}, needArg("user")
	}
	l, err := c.ftps()
	if err != nil {
		return store.FTPAccount{}, err
	}
	for _, a := range l {
		if a.Login == want {
			return a, nil
		}
	}
	return store.FTPAccount{}, compatErr("There is no FTP account “" + want + "”.")
}

func uapiListFTP(c *compatCall) (any, error) {
	l, err := c.ftps()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{{"user": c.user.Username, "login": c.user.Username, "serverlogin": c.user.Username, "homedir": c.user.Home, "dir": c.user.Home, "type": "main", "accttype": "main"}}
	for _, a := range l {
		dir := a.Dir
		if !strings.HasPrefix(dir, "/") {
			dir = c.user.Home + "/" + dir
		}
		quota := "unlimited"
		if a.QuotaMB > 0 {
			quota = strconv.FormatInt(a.QuotaMB, 10)
		}
		user, _, _ := strings.Cut(a.Login, "@")
		out = append(out, map[string]any{"user": user, "login": a.Login, "serverlogin": a.Login, "homedir": dir, "dir": dir, "type": "sub", "accttype": "sub", "diskquota": quota})
	}
	return out, nil
}

func uapiAddFTP(c *compatCall) (any, error) {
	a := c.address("user")
	if a == "" {
		return nil, needArg("user")
	}
	if c.arg("pass") == "" {
		return nil, needArg("pass")
	}
	login, dom, _ := strings.Cut(a, "@")
	in := map[string]any{"login": login, "domain": dom, "password": c.arg("pass"), "dir": cmpOr(strings.TrimPrefix(c.arg("homedir"), c.user.Home+"/"), "public_html/"+login)}
	n, err := c.quotaArg()
	if err != nil {
		return nil, err
	}
	if n != nil {
		in["quota_mb"] = *n
	}
	return nil, c.own("POST", "/ftp", in, nil)
}

func uapiAddSub(c *compatCall) (any, error) {
	name := strings.ToLower(c.arg("domain"))
	if name == "" {
		return nil, needArg("domain")
	}
	root := strings.ToLower(cmpOr(c.arg("rootdomain"), c.user.PrimaryDomain))
	name = strings.TrimSuffix(name, "."+root)
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(l, func(d store.Domain) bool { return d.Name == root })
	if i < 0 {
		return nil, compatErr("The domain “" + root + "” does not belong to this account.")
	}
	in := map[string]any{"name": name, "kind": "sub", "parent_id": l[i].ID}
	if v := strings.TrimPrefix(strings.TrimPrefix(c.arg("dir"), c.user.Home), "/"); v != "" {
		in["docroot"] = v
	}
	return nil, c.own("POST", "/domains", in, nil)
}

func (c *compatCall) ownSite() (store.Domain, error) {
	name := strings.ToLower(c.arg("domain"))
	if name == "" {
		return store.Domain{}, needArg("domain")
	}
	l, err := c.domains()
	if err != nil {
		return store.Domain{}, err
	}
	for _, d := range l {
		if d.Name == name && d.Kind != "alias" {
			return d, nil
		}
	}
	return store.Domain{}, compatErr("The domain “" + name + "” does not belong to this account.")
}

func uapiSSLHosts(c *compatCall) (any, error) {
	l, err := c.domains()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, d := range l {
		if d.Kind != "alias" && d.SSLStatus == "active" {
			out = append(out, map[string]any{"servername": d.Name, "domains": append([]string{d.Name}, splitList(d.SSLNames)...), "docroot": c.docroot(d), "certificate": map[string]any{"not_after": rfcUnix(d.SSLExpires), "is_autossl": boolInt(!d.SSLOwn)}})
		}
	}
	return out, nil
}

func uapiListCerts(c *compatCall) (any, error) {
	var d struct {
		Certs []sslItemInfo `json:"certs"`
	}
	if err := c.own("GET", "/ssl/store", nil, &d); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, x := range d.Certs {
		first := ""
		if len(x.Names) > 0 {
			first = x.Names[0]
		}
		out = append(out, map[string]any{"id": x.ID, "friendly_name": cmpOr(x.Description, first), "domains": nonNil(x.Names), "subject.commonName": first, "issuer.organizationName": x.Issuer, "is_self_signed": boolInt(x.SelfSigned),
			"not_before": rfcUnix(x.NotBefore), "not_after": rfcUnix(x.NotAfter), "created": x.Created})
	}
	return out, nil
}
