package ea4

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/xmarthost/x-panel/internal/distro"
)

// fakeRoot is a server with ea-php83, alt-php52 and alt-php83 under Apache.
func fakeRoot(t *testing.T, more ...string) {
	t.Helper()
	old := root
	root = t.TempDir()
	t.Cleanup(func() { root = old })
	for _, f := range append([]string{"/opt/alt/php52/usr/bin/lsphp", "/opt/alt/php52/usr/bin/php-cgi", "/opt/alt/php83/usr/bin/lsphp", "/opt/alt/php83/usr/bin/php-cgi",
		"/opt/alt/php83/usr/sbin/php-fpm", "/usr/sbin/suexec", moduleDir + "mod_suexec.so", distro.EA4PHP}, more...) {
		if _, err := write(root+f, ""); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHandlers(t *testing.T) {
	fakeRoot(t)
	if got := Available("alt-php83"); !slices.Equal(got, []string{"none"}) {
		t.Fatalf("without the folder for CGI: %v", got)
	}
	if err := os.MkdirAll(filepath.Dir(root+cgiDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Available("alt-php52"); !slices.Equal(got, []string{"cgi"}) {
		t.Fatalf("5.2 has no PHP-FPM: %v", got)
	}
	for _, f := range []string{moduleDir + "mod_lsapi.so", moduleDir + "mod_suphp.so"} {
		if _, err := write(root+f, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := write(root+suphpConf, "[global]\nx=1\n[handlers]\na=\"php:/b\"\n"); err != nil {
		t.Fatal(err)
	}
	if got := Available("alt-php83"); !slices.Equal(got, []string{"cgi", "lsapi", "none", "suphp"}) {
		t.Fatalf("all: %v", got)
	}
	if use := HandlersInUse(); use["alt-php83"] != "lsapi" || use["alt-php52"] != "lsapi" {
		t.Fatalf("default of the alt versions: %v", use)
	}
	if _, err := SetHandler("alt-php99", "none"); err != ErrHandler {
		t.Fatalf("unknown version: %v", err)
	}
	if _, err := SetHandler("alt-php52", "none"); err != ErrHandler {
		t.Fatalf("handler that does not work: %v", err)
	}
	if _, err := SetHandler("alt-php52", "suphp"); err != nil {
		t.Fatal(err)
	}
	undo, err := SetHandler("alt-php83", "cgi")
	if err != nil {
		t.Fatal(err)
	}
	read := func(f string) string { b, _ := os.ReadFile(root + f); return string(b) }
	conf := read(HandlerConf)
	for _, want := range []string{"Define XP_ALTPHP83 application/x-httpd-alt-php83\n", "Action application/x-httpd-alt-php83 /xpanel-php-cgi/alt-php83\n", "suPHP_AddHandler application/x-suphp-alt-php52"} {
		if !strings.Contains(conf, want) {
			t.Fatalf("no %q in\n%s", want, conf)
		}
	}
	if s := read(suphpConf); !strings.Contains(s, "[handlers]\n"+suphpStart+"\napplication/x-suphp-alt-php52=\"php:"+cgiDir+"/alt-php52\"\napplication/x-suphp-alt-php83=\"php:"+cgiDir+"/alt-php83\"\n"+suphpEnd+"\na=") {
		t.Fatalf("suphp.conf:\n%s", s)
	}
	if s := read(cgiDir + "/alt-php83"); !strings.Contains(s, "-alt-83\n") || !strings.Contains(s, "exec /opt/alt/php83/usr/bin/php-cgi\n") {
		t.Fatalf("script:\n%s", s)
	}
	undo()
	if use := HandlersInUse(); use["alt-php83"] != "lsapi" || use["alt-php52"] != "suphp" {
		t.Fatalf("taken back: %v", use)
	}
	if _, err := SetHandler("alt-php83", "none"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(HandlerConf), "ALTPHP83") {
		t.Fatal("PHP-FPM needs no variable")
	}
}

func TestVendorProfiles(t *testing.T) {
	fakeRoot(t, "/etc/cloudlinux-release")
	if !WantVendorProfiles() {
		t.Fatal("CloudLinux without profiles")
	}
	if _, err := write(root+vendorDir+"/cloudlinux/default.json", `{"name":"CloudLinux + cPanel Default","desc":"d","version":"0.7","tags":["ALT/EA PHP 8.3","ALT PHP 5.2"],"pkgs":["ea-apache24","ea-nginx","alt-php83","alt-php83-cli","ea-php83-php"]}`); err != nil {
		t.Fatal(err)
	}
	l := vendorProfiles()
	if WantVendorProfiles() || len(l) != 1 || l[0].Name != "CloudLinux + Default" || l[0].Vendor != "cloudlinux" || l[0].Custom || len(l[0].Pkgs) != 3 || len(l[0].Tags) != 2 || !slices.Equal(l[0].Skipped, []string{"ea-nginx", "ea-php83-php"}) {
		t.Fatalf("%+v", l)
	}
	if k, v := Kind("alt-php83"); k != "php" || v != "alt-8.3" {
		t.Fatal(k, v)
	}
	if k, v := Kind("alt-php83-pecl-redis"); k != "ext" || v != "alt-8.3" {
		t.Fatal(k, v)
	}
	for _, n := range []string{"alt-php83", "alt-php83-mysql8.0", "ea-php83"} {
		if !ValidPackage(n) {
			t.Fatal(n)
		}
	}
	for _, n := range []string{"alt-python311", "alt-php8", "alt-php83x", "--x", "alt-php83-a b"} {
		if ValidPackage(n) {
			t.Fatal(n)
		}
	}
}
