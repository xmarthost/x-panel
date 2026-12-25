// SPDX-License-Identifier: Apache-2.0

package agent

// Addresses of the form http://example.com/~user (Apache's mod_userdir), as
// one generated file: an alias per account, PHP always in the pool of that
// account, and a check of the host name.

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/validate"
)

var (
	nginxDefaultDir  = "/etc/nginx/xpanel-default.d"
	nginxDefaultConf = "/etc/nginx/conf.d/xpanel.conf"
	reUserdirHost    = regexp.MustCompile(`^[a-z0-9:][a-z0-9.:-]{0,252}$`)
	reUserdirUser    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// userdirNginx sends /~user at the server's own address to Apache.
const userdirNginx = `# Managed by xPanel
location ~ ^/~[a-z] {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
`

// userdirLSFile is read by the site for the server's own address when LiteSpeed
// runs. LiteSpeed takes the account for PHP from UserDir; behind an Alias it
// would run PHP as the web server.
const userdirLSFile = "/etc/apache2/xpanel-userdir.conf"

func userdirLiteSpeed(sites []userdirSite) string {
	users := []string{}
	for _, s := range sites {
		if s.ls != "" && (s.any || s.own) && filepath.Base(s.dir) == "public_html" && filepath.Base(filepath.Dir(s.dir)) == s.user {
			users = append(users, s.user)
		}
	}
	t := "# Managed by xPanel: accounts reachable as /~user with LiteSpeed\nUserDir public_html\nUserDir disabled\n"
	if len(users) > 0 {
		t += "UserDir enabled " + strings.Join(users, " ") + "\n"
	}
	return t
}

func userdirApache(sites []userdirSite) string {
	var b strings.Builder
	b.WriteString("# Managed by xPanel: accounts reachable as /~user\n")
	for _, s := range sites {
		who := "Require all granted"
		if !s.any {
			q := make([]string, len(s.hosts))
			for i, h := range s.hosts {
				q[i] = regexp.QuoteMeta(h)
			}
			who = `Require expr "tolower(%{HTTP_HOST}) =~ m#^\[?(?:` + strings.Join(q, "|") + `)\]?(?::[0-9]+)?$#"`
		}
		b.WriteString(`
<Directory "` + s.dir + `">
    Options +Indexes +SymLinksIfOwnerMatch
    AllowOverride AuthConfig FileInfo Indexes Limit Options=Indexes,MultiViews,SymLinksIfOwnerMatch
    Require all granted` + s.ls + `
</Directory>
<IfModule !LiteSpeed>
Alias "/~` + s.user + `" "` + s.dir + `"
<LocationMatch "^/~` + s.user + `(/|$)">
    <RequireAll>
        ` + who + `
    </RequireAll>
    # a location counts after the PHP setting of the site that is asked
    <If "%{REQUEST_FILENAME} =~ /\.php$/ && -f %{REQUEST_FILENAME}">
        SetHandler "proxy:unix:` + s.sock + `|fcgi://localhost"
    </If>
</LocationMatch>
</IfModule>
`)
	}
	return b.String()
}

type userdirSite struct {
	user, dir, sock string
	ls              string // LiteSpeed: which PHP
	any, own        bool   // own: on the addresses of the server
	hosts           []string
}

func (a *Agent) userdirLS(user, version string) string {
	if !a.L.EA4 {
		return ""
	}
	return "\n    <IfModule LiteSpeed>\n        AddHandler application/x-httpd-" + distro.EAName(version) + " .php .phtml\n        IncludeOptional \"" + a.phpValuesFile(user, version) + "\"\n    </IfModule>"
}

func okDocRoot(p string) bool { _, err := validate.DocRoot(p); return err == nil }

func (a *Agent) userdirSet(ctx context.Context, p rpc.UserdirSetParams) (rpc.UserdirSetResult, error) {
	var r rpc.UserdirSetResult
	if !a.apacheEnabled() {
		if len(p.Sites) == 0 {
			return r, nil
		}
		return r, errf("not_installed", "apache is not installed")
	}
	if len(p.Sites) > 20000 {
		return r, errf("bad_params", "too many accounts")
	}
	var sites []userdirSite
	var own []string
	for _, x := range p.Sites {
		if !reUserdirUser.MatchString(x.User) || !okDocRoot(x.DocRoot) {
			return r, errf("bad_params", "account")
		}
		e, err := a.home(x.User)
		if err != nil {
			continue // removed a moment ago
		}
		if !slices.Contains(distro.KnownPHP, x.PHPVersion) {
			return r, errf("unknown_php_version", "%s", x.PHPVersion)
		}
		if !x.Any && len(x.Hosts) == 0 {
			continue
		}
		def := false
		if i := slices.Index(x.Hosts, rpc.UserdirDefault); i >= 0 {
			def = true
			x.Hosts = slices.Concat(x.Hosts[:i], x.Hosts[i+1:]) // a copy
			if own == nil {
				own = localIPs()
			}
			x.Hosts = append(x.Hosts, own...)
		}
		for _, h := range x.Hosts {
			if !reUserdirHost.MatchString(h) {
				return r, errf("bad_params", "host name")
			}
		}
		sites = append(sites, userdirSite{user: x.User, dir: filepath.Join(e.home, x.DocRoot), sock: a.L.PHPFor(x.PHPVersion).Socket(x.User), any: x.Any, own: def, hosts: x.Hosts, ls: a.userdirLS(x.User, x.PHPVersion)})
	}
	slices.SortFunc(sites, func(x, y userdirSite) int { return strings.Compare(x.user, y.user) })
	defer a.lock("web")()
	apache := filepath.Join(a.apacheConfDir(), "x-xpanel-userdir.conf")
	nginx := filepath.Join(nginxDefaultDir, "userdir.conf")
	want := map[string]string{apache: "", nginx: ""}
	if a.L.EA4 {
		want[userdirLSFile] = userdirLiteSpeed(sites)
	}
	if len(sites) > 0 {
		want[apache], want[nginx] = userdirApache(sites), userdirNginx
		if b, err := os.ReadFile(wp(nginxDefaultConf)); err == nil && !strings.Contains(string(b), nginxDefaultDir) {
			// installed before this function existed
			want[nginxDefaultConf] = regexp.MustCompile(`(?m)^(\s+server_name [^\n]* _;)$`).ReplaceAllString(string(b), "$1\n    include "+nginxDefaultDir+"/*.conf;")
		}
	}
	var bk []fileBackup
	undo := func() {
		for _, b := range bk {
			b.restore()
		}
	}
	for f, text := range want {
		old := backupFile(wp(f))
		if string(old.old) == text {
			continue
		}
		bk = append(bk, old)
		var err error
		if text == "" {
			err = os.Remove(wp(f))
		} else {
			err = wafWriteAtomic(wp(f), []byte(text))
		}
		if err != nil {
			undo()
			return r, err
		}
	}
	if len(bk) == 0 {
		return r, nil
	}
	if err := a.testAndReloadWeb(ctx); err != nil {
		undo()
		return r, err
	}
	r.Changed = true
	return r, nil
}

// localIPs are the addresses of this server as they appear in a browser.
func localIPs() []string {
	out := []string{}
	l, _ := net.InterfaceAddrs()
	for _, a := range l {
		if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() {
			out = append(out, strings.ToLower(n.IP.String()))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
