// SPDX-License-Identifier: Apache-2.0

package ea4

import (
	"os"
	"strings"
	"testing"
)

func TestModSecChain(t *testing.T) {
	old := root
	root = t.TempDir()
	defer func() { root = old }()
	put := func(f, s string) {
		t.Helper()
		if _, err := write(root+f, s); err != nil {
			t.Fatal(err)
		}
	}
	read := func(f string) string { b, _ := os.ReadFile(root + f); return string(b) }
	crs := func() bool { return !strings.Contains(read(ModSecConf), CRSOffMark) }
	base := func() {
		t.Helper()
		if err := ModSecBase(); err != nil {
			t.Fatal(err)
		}
	}
	base()
	if read(ModSecChain) != "" {
		t.Error("written without the module")
	}
	put(ModSecModule, "")
	put(oldModSecConf, modSecBase+"# mine\n") // from an older version, with a change
	put(ModSecChain, "# Managed by xPanel: not used here.\n")
	base()
	if !strings.HasSuffix(read(ModSecConf), "# mine\n") || read(oldModSecConf) != "" || !crs() {
		t.Error("the settings were not taken over")
	}
	c := read(ModSecChain)
	if i := strings.Index(c, ModSecConf); i < 0 || strings.Index(c, ModSecUser) < i || strings.Contains(c, "SecRuleEngine") {
		t.Errorf("order of the files:\n%s", c)
	}
	if _, err := os.Stat(root + ModSecUser); err != nil {
		t.Error("no file for own rules")
	}

	// rules of other software: they work alone until a site uses ours
	hook := "Include \"/etc/apache2/conf.d/guard/*.conf\"\n"
	put(ModSecUser, hook)
	put("/etc/apache2/conf.d/guard/rules.conf", "SecRuleEngine On\nSecRule ARGS \"@rx x\" \\\n  \"id:1,deny\"\n")
	base()
	if h := ReadHook(); !h.Rules || h.CRS || h.Engine != "On" {
		t.Errorf("%+v", h)
	}
	if crs() || read(ModSecUser) != hook {
		t.Error("our rules are loaded, or the file of the other software was changed")
	}
	put(siteWAF+"/a.e2e.test.conf", "SecRuleEngine On\n")
	base()
	if !crs() {
		t.Error("a site has no rules")
	}
	// the same rules twice would stop Apache, whatever was chosen here
	put("/etc/apache2/conf.d/guard/crs.conf", "IncludeOptional /etc/apache2/conf.d/guard/crs/*.conf\n")
	put("/etc/apache2/conf.d/guard/crs/REQUEST-901-INITIALIZATION.conf", "SecAction \"id:901001,pass\"\n")
	put(ModSecState, `{"engine":"On","vendors":[{"id":"OWASP_CRS","on":true}]}`)
	base()
	if crs() {
		t.Error("the OWASP rules are loaded twice")
	}
	put(ModSecUser, "")
	base()
	if !crs() {
		t.Error("our rules did not come back")
	}
}

func TestDomlogs(t *testing.T) {
	old := root
	root = t.TempDir()
	defer func() { root = old }()
	if err := link("/var/log/xpanel/domlogs", root+Domlogs); err != nil {
		t.Fatal(err)
	}
	if err := domlogs(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(root + Domlogs); err != nil || !fi.IsDir() {
		t.Error("still a link", err)
	}
}

func TestDefaultSite(t *testing.T) {
	s := DefaultText("srv.e2e.test", "/c", "/k", "2083")
	i, j := strings.Index(s, "/default.shtml [L]"), strings.Index(s, "/default.html [L]")
	if i < 0 || j < i || strings.Count(s, "/default.shtml [L]") != 2 || !strings.Contains(s[:j], "<IfModule LiteSpeed>\n        <Directory") {
		t.Error("the page of LiteSpeed must come first, for both ports")
	}
}
