// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Webmail programs of others. They put their pages into a folder below
// base/3rdparty and a small file into /var/cpanel/webmail that names them. The
// pages run as the account that owns the mailbox and get its address and a
// login for the mail server in REMOTE_USER and REMOTE_PASSWORD.
const (
	WebPath = "/3rdparty"
	Web     = Base + "/base/3rdparty"
	WebReg  = Var + "/webmail"
)

type WebmailApp struct {
	ID   string // name of the folder
	Name string
	Icon string // address without the token, "" = none
	URL  string
}

var (
	reWebReg  = regexp.MustCompile(`^webmail_[a-z0-9_-]{1,40}\.yaml$`)
	reWebURL  = regexp.MustCompile(`^/3rdparty/([a-z0-9][a-z0-9_-]{0,40})/[A-Za-z0-9_./-]{0,200}$`)
	reWebName = regexp.MustCompile(`^[^\x00-\x1f<>"]{1,60}$`)
)

// WebmailApps lists them by name of their files.
func WebmailApps() []WebmailApp {
	out := []WebmailApp{}
	if !Active() {
		return out
	}
	l, _ := filepath.Glob(p(WebReg) + "/webmail_*.yaml")
	sort.Strings(l)
	for _, f := range l {
		b, err := os.ReadFile(f)
		if err != nil || len(b) > 8<<10 || !reWebReg.MatchString(filepath.Base(f)) {
			continue
		}
		m := map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, ":"); ok && k == strings.TrimSpace(k) {
				m[k] = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		u := reWebURL.FindStringSubmatch(m["url"])
		if u == nil || strings.Contains(m["url"], "..") || u[1] == "roundcube" || strings.EqualFold(u[1], "phpmyadmin") || !reWebName.MatchString(m["displayname"]) {
			continue
		}
		if fi, err := os.Stat(p(Web + strings.TrimPrefix(m["url"], WebPath))); err != nil || fi.IsDir() {
			continue // registered, but its files are gone
		}
		a := WebmailApp{ID: u[1], Name: m["displayname"], URL: m["url"]}
		if reWebURL.MatchString(m["icon"]) && !strings.Contains(m["icon"], "..") {
			a.Icon = m["icon"]
		}
		out = append(out, a)
	}
	return out
}

// WebmailFor is the program an address belongs to.
func WebmailFor(path string) (WebmailApp, bool) {
	for _, a := range WebmailApps() {
		if strings.HasPrefix(path, WebPath+"/"+a.ID+"/") {
			return a, true
		}
	}
	return WebmailApp{}, false
}
