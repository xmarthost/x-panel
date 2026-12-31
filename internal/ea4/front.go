// SPDX-License-Identifier: Apache-2.0

package ea4

import (
	"encoding/json"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

const (
	SiteConf    = "/etc/apache2/conf.d/xpanel.conf"
	DefaultSite = "/etc/apache2/xpanel-direct.d/000-xpanel-default.conf"
	ListenFile  = "/var/lib/xpanel/svc-listen.json" // written by the agent (Apache Configuration)
	pagesDir    = "/var/lib/xpanel/webtemplates"
	acmeDir     = "/var/lib/xpanel/acme/.well-known/acme-challenge/"
)

func nginxFront() bool { return (&distro.Layout{EA4: true}).NginxFront() }

// listenLines are the addresses Apache answers on.
func listenLines(nginx bool, ips []string, v6 bool) string {
	if nginx {
		return "Listen 127.0.0.1:8080\n"
	}
	if len(ips) == 0 {
		ips = []string{"0.0.0.0"}
		if v6 {
			ips = append(ips, "::")
		}
	}
	var b strings.Builder
	for _, port := range []string{"80", "443"} {
		for _, s := range ips {
			ip, err := netip.ParseAddr(s)
			if err != nil {
				continue
			}
			if a := ip.String(); ip.Is6() {
				b.WriteString("Listen [" + a + "]:" + port)
			} else {
				b.WriteString("Listen " + a + ":" + port)
			}
			if port == "443" {
				b.WriteString(" https")
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// httpdText is httpd.conf for the current choice.
func httpdText() string {
	var ips []string
	if b, err := os.ReadFile(root + ListenFile); err == nil {
		_ = json.Unmarshal(b, &ips)
	}
	_, err := os.Stat("/proc/net/if_inet6")
	return strings.Replace(HTTPD, "Listen 127.0.0.1:8080\n", listenLines(nginxFront(), ips, err == nil), 1)
}

// SiteText is conf.d/xpanel.conf: what all sites share, and their files.
func SiteText(nginx bool) string {
	s := `# Managed by xPanel
ServerTokens Prod
ServerSignature Off
`
	if nginx {
		return s + `<IfModule remoteip_module>
    RemoteIPHeader X-Real-IP
    RemoteIPInternalProxy 127.0.0.1
</IfModule>
` + indexText + `IncludeOptional /etc/apache2/xpanel.d/*.conf
`
	}
	return s + `# requests for certificates, and the pages shown instead of a website
Alias /.well-known/acme-challenge/ "` + acmeDir + `"
<Directory "` + acmeDir + `">
    Options None
    AllowOverride None
    Require all granted
</Directory>
<IfModule http2_module>
    Protocols h2 http/1.1
</IfModule>
<IfModule ssl_module>
    SSLSessionCache "shmcb:/run/apache2/ssl_scache(512000)"
    SSLSessionCacheTimeout 300
</IfModule>
<IfModule deflate_module>
    AddOutputFilterByType DEFLATE text/html text/css text/plain text/xml application/javascript application/json application/xml image/svg+xml
</IfModule>
` + indexText + `IncludeOptional /etc/apache2/xpanel-direct.d/*.conf
`
}

// indexText is the look of the list of files of a folder without a start page.
const indexText = `<Directory "` + pagesDir + `">
    Options None
    AllowOverride None
    Require all granted
</Directory>
<IfModule autoindex_module>
    Alias /.xpanel-index.css "` + pagesDir + `/index.css"
    IndexOptions FancyIndexing HTMLTable FoldersFirst VersionSort SuppressDescription SuppressRules SuppressIcon NameWidth=* Charset=UTF-8
    IndexStyleSheet "/.xpanel-index.css"
    IndexIgnore .ht* .well-known .user.ini .xpanel* error_log *~ *#
</IfModule>
`

// writeSites writes the shared part and, for Apache on the public ports, the
// sites of the server itself.
func writeSites() error {
	nginx := nginxFront()
	if _, err := write(SiteConf, SiteText(nginx)); err != nil {
		return err
	}
	c, err := readPanel()
	if err != nil {
		return err
	}
	if _, err := write(waysApache, c.apacheWays()); err != nil {
		return err
	}
	_, err = write(DefaultSite, DefaultText(c.Hostname, c.Cert, c.Key, strconv.Itoa(c.UserPort)))
	return err
}

func readPanel() (panelConf, error) {
	c := panelConf{UserPort: 2083, AdminPort: 2087, WebmailPort: 2096, Cert: "/etc/xpanel/ssl/panel/fullchain.pem", Key: "/etc/xpanel/ssl/panel/privkey.pem"}
	if b, err := os.ReadFile(root + "/etc/xpanel/api.json"); err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			return c, err
		}
	}
	if c.Hostname == "" {
		h, err := os.Hostname()
		if err != nil {
			return c, err
		}
		c.Hostname = h
	}
	return c, nil
}

// panelWays keeps the rules of the default site away from the addresses of
// xpanel-ways.conf, which come after them.
const panelWays = `(?:secure)?(?:cpanel|controlpanel|whm|webmail)/?$`

// DefaultText are the sites for names that belong to no account. LiteSpeed
// sends a static file it has in memory without asking ModSecurity, so there the
// page goes out as .shtml: security software tests its rules on this site.
func DefaultText(host, cert, key string, userPort string) string {
	body := `    ServerName ` + host + `
    DocumentRoot "` + pagesDir + `"
    <IfModule LiteSpeed>
        IncludeOptional /etc/apache2/xpanel-userdir.conf
    </IfModule>
    RewriteEngine On
    RewriteCond %{HTTP_HOST} ^` + strings.ReplaceAll(host, ".", `\.`) + `(:[0-9]+)?$ [NC]
    RewriteCond %{REQUEST_URI} !^/(~|_autoindex/|\.well-known/|` + panelWays + `)
    RewriteRule ^ https://` + host + `:` + userPort + `/ [R=302,L]
    <IfModule LiteSpeed>
        <Directory "` + pagesDir + `">
            Options IncludesNOEXEC
        </Directory>
        RewriteCond %{REQUEST_URI} !^/(~|_autoindex/|\.well-known/|` + panelWays + `|default\.shtml$)
        RewriteRule ^ /default.shtml [L]
    </IfModule>
    RewriteCond %{REQUEST_URI} !^/(~|_autoindex/|\.well-known/|` + panelWays + `|default\.s?html$)
    RewriteRule ^ /default.html [L]
`
	return `# Managed by xPanel: the first site answers for every name no account has
<VirtualHost *:80>
` + body + `</VirtualHost>
<IfModule ssl_module>
<VirtualHost *:443>
` + body + `    SSLEngine on
    SSLCertificateFile "` + cert + `"
    SSLCertificateKeyFile "` + key + `"
</VirtualHost>
</IfModule>
`
}
