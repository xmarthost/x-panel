// SPDX-License-Identifier: Apache-2.0

package distro

import (
	"os"
	"path/filepath"
	"strings"
)

// Which web server visitors reach. With EasyApache 4 that is Apache itself;
// NGINX is an addition that stands before it when the administrator installs
// it (NGINX Manager). Other layouts always have nginx in front.
const (
	FrontFile = "/etc/xpanel/web-front" // "apache" | "nginx"
	nginxConf = "/etc/nginx/conf.d/xpanel.conf"
)

var frontRoot = "" // tests

// SetFrontRoot is for tests.
func SetFrontRoot(dir string) { frontRoot = dir }

// NginxFront reports whether nginx answers on the public ports.
func (l *Layout) NginxFront() bool {
	if !l.EA4 {
		return true
	}
	if b, err := os.ReadFile(filepath.Join("/", frontRoot, FrontFile)); err == nil {
		return strings.TrimSpace(string(b)) != "apache"
	}
	_, err := os.Stat(filepath.Join("/", frontRoot, nginxConf)) // a server from before this choice
	return err == nil
}

// SetNginxFront writes the choice down.
func SetNginxFront(on bool) error {
	f := filepath.Join("/", frontRoot, FrontFile)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil { // #nosec G301 -- /etc/xpanel
		return err
	}
	return os.WriteFile(f, []byte(map[bool]string{true: "nginx\n", false: "apache\n"}[on]), 0o644) // #nosec G306 -- no secret
}

// DirectVhosts is the folder of the site files for Apache on the public ports.
// They are always kept next to the ones for Apache behind nginx, so changing
// between the two is only another include line.
func (l *Layout) DirectVhosts() string {
	if !l.EA4 {
		return ""
	}
	return filepath.Join(l.ApacheDir, "xpanel-direct.d")
}
