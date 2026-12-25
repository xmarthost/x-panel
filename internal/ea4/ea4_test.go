package ea4

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestKind(t *testing.T) {
	for n, want := range map[string]string{"ea-php83": "php 8.3", "ea-php83-php-gd": "ext 8.3", "ea-php83-php": "other 8.3", "ea-apache24-mod_mpm_event": "mpm ",
		"ea-apache24-mod_lua": "module ", "ea-apache24-mod_suphp": "module ", "ea-nodejs22": "extra ", "ea-apr": "other "} {
		if k, v := Kind(n); k+" "+v != want {
			t.Errorf("%s: %s %s, want %s", n, k, v, want)
		}
	}
}

func TestProfiles(t *testing.T) {
	CustomDir = t.TempDir()
	for _, p := range Profiles() {
		for _, n := range Needed {
			if !slices.Contains(p.Pkgs, n) {
				t.Errorf("%s has no %s", p.ID, n)
			}
		}
		c := p
		if err := CleanProfile(&c); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
	p := rpc.EA4Profile{ID: "mine", Name: "Mine", Tags: []string{"PHP 8.3", "<b>"}, Pkgs: []string{"ea-php83", "ea-apache24-config", "ea-nginx", "ea-php83"}}
	if err := SaveProfile(p, false); err != nil {
		t.Fatal(err)
	}
	if err := SaveProfile(p, false); err != os.ErrExist {
		t.Fatalf("overwritten: %v", err)
	}
	got := Profiles()[0]
	if !got.Custom || len(got.Tags) != 1 || len(got.Pkgs) != 1 || got.Pkgs[0] != "ea-php83" {
		t.Fatalf("%+v", got)
	}
	for _, bad := range []rpc.EA4Profile{{ID: "../x", Name: "x", Pkgs: p.Pkgs}, {ID: "x", Name: "x", Pkgs: []string{"--installroot=/"}}, {ID: "x", Name: "x", Pkgs: []string{"httpd"}}, {ID: "x", Name: "x"}} {
		if SaveProfile(bad, true) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if err := DeleteProfile("mine"); err != nil {
		t.Fatal(err)
	}
	if DeleteProfile("../../etc/passwd") == nil {
		t.Fatal("deleted outside")
	}
}

func TestUnit(t *testing.T) {
	old := root
	root = t.TempDir()
	defer func() { root = old }()
	if _, err := write(root+oldDropIn, "x"); err != nil {
		t.Fatal(err)
	}
	if err := writeUnit(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root + oldDropIn); err == nil || Replaced() {
		t.Error("the old drop-in stays, or a file counts as a link")
	}
	if b, _ := os.ReadFile(root + Unit); string(b) != UnitText {
		t.Error("no unit")
	}
	// as LiteSpeed does it
	if err := errors.Join(os.Rename(root+Unit, root+Unit+".ls_bak"), os.WriteFile(root+Unit+".ls_bak", []byte("old"), 0o644), os.Symlink("lshttpd.service", root+Unit)); err != nil {
		t.Fatal(err)
	}
	if err := writeUnit(); err != nil || !Replaced() {
		t.Error("the link of LiteSpeed was replaced", err)
	}
	if b, _ := os.ReadFile(root + Unit + ".ls_bak"); string(b) != UnitText {
		t.Error("the waiting unit was not renewed")
	}
}

func TestFiles(t *testing.T) {
	for _, n := range []string{"ea-apache24-config", "ea-cpanel-tools", "ea-php-cli", "ea-apache24-mod_bwlimited"} {
		if !strings.Contains(Repo, n) {
			t.Errorf("%s is not left out of the source", n)
		}
	}
	if len(RPM) < 2000 || string(RPM[:4]) != "\xed\xab\xee\xdb" {
		t.Error("the embedded package is not an RPM")
	}
}

func TestKeepGlueOut(t *testing.T) {
	d := t.TempDir()
	f := d + "/cloudlinux-ea4.repo"
	if err := os.WriteFile(f, []byte("[cl-ea4]\nname=a\nenabled=1\n\n[cl-ea4-testing]\nname=b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := keepGlueOut(d); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(f); strings.Count(string(b), "excludepkgs=ea-apache24-config,") != 2 || !strings.Contains(string(b), "[cl-ea4]\nexcludepkgs=") {
		t.Error(string(b))
	}
}

func TestPHPConf(t *testing.T) {
	can := func(string) []string { return []string{"cgi", "lsapi", "none"} }
	if s := phpConf("", nil, can); s != "default: ea-php83\n" {
		t.Error(s)
	}
	if s := phpConf("---\ndefault: 'ea-php84'\nea-php81: cgi\nea-php84: lsapi\n", []string{"ea-php83", "ea-php84", "alt-php74"}, can); s != "default: ea-php84\nea-php83: none\nea-php84: lsapi\nalt-php74: lsapi\n" {
		t.Error(s)
	}
}
