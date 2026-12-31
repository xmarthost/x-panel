// SPDX-License-Identifier: Apache-2.0

package ea4

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	waysApache = "/etc/apache2/conf.d/xpanel-ways.conf"
	waysNginx  = "/etc/nginx/xpanel-ways.d/ways.conf" // included by every site
)

// panelConf is what the web server needs to know of the panel (api.json).
type panelConf struct {
	Hostname    string `json:"hostname"`
	UserPort    int    `json:"user_port"`
	AdminPort   int    `json:"admin_port"`
	WebmailPort int    `json:"webmail_port"`
	Cert        string `json:"tls_cert"`
	Key         string `json:"tls_key"`
}

// ways are the addresses that lead to the panel on every website:
// /cpanel, /whm and /webmail, also as /securewhm and so on.
func (c panelConf) ways() [][2]string {
	out := [][2]string{}
	for _, w := range []struct {
		names string
		port  int
	}{{"cpanel|controlpanel", c.UserPort}, {"whm", c.AdminPort}, {"webmail", c.WebmailPort}} {
		if w.port > 0 && c.Hostname != "" {
			out = append(out, [2]string{"^/(?:secure)?(?:" + w.names + ")/?$", fmt.Sprintf("https://%s:%d/", c.Hostname, w.port)})
		}
	}
	return out
}

func (c panelConf) apacheWays() string {
	s := "# Managed by xPanel: the way to the panel from every website\n<IfModule alias_module>\n"
	for _, w := range c.ways() {
		s += "    RedirectMatch 302 \"" + w[0] + "\" \"" + w[1] + "\"\n"
	}
	return s + "</IfModule>\n"
}

func (c panelConf) nginxWays() string {
	s := "# Managed by xPanel: the way to the panel from every website\n"
	for _, w := range c.ways() {
		s += "location ~ \"" + w[0] + "\" { return 302 " + w[1] + "; }\n"
	}
	return s
}

// NginxWays writes the same for nginx, where it is installed.
func NginxWays() error {
	if _, err := os.Stat(root + "/etc/nginx"); err != nil {
		return nil
	}
	c, err := readPanel()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root+filepath.Dir(waysNginx), 0o755); err != nil { // #nosec G301 -- like the folders beside it
		return err
	}
	_, err = write(waysNginx, c.nginxWays())
	return err
}

// Hostname brings the files of the web server to the hostname in api.json;
// old is the one before. The caller tests and reloads the web server.
func Hostname(old string, apache bool) error {
	if err := NginxWays(); err != nil {
		return err
	}
	c, err := readPanel()
	if err != nil {
		return err
	}
	const base = "/etc/nginx/conf.d/xpanel.conf"
	if b, err := os.ReadFile(root + base); err == nil && old != "" && old != c.Hostname {
		if _, err := write(base, strings.ReplaceAll(string(b), old, c.Hostname)); err != nil {
			return err
		}
	}
	if !apache {
		return nil
	}
	return writeSites()
}
