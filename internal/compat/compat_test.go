package compat

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func at(t *testing.T) string {
	t.Helper()
	old := Root
	Root = t.TempDir()
	t.Cleanup(func() { Root = old })
	for _, d := range []string{"/usr/local/bin", "/etc"} {
		if err := os.MkdirAll(p(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return Root
}

func have(f string) bool { _, err := os.Lstat(p(f)); return err == nil }

func TestOnOff(t *testing.T) {
	at(t)
	if err := On(); err != nil || !Active() {
		t.Fatal(err)
	}
	if err := On(); err != nil { // again, e.g. after an upgrade
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p(Base + "/version")); string(b) != Version+"\n" {
		t.Errorf("version %q", b)
	}
	if l, _ := os.Readlink(p("/scripts")); l != Base+"/scripts" {
		t.Errorf("/scripts -> %q", l)
	}
	own := CGI + "/other/index.php"
	_ = os.MkdirAll(filepath.Dir(p(own)), 0o755)
	_ = os.WriteFile(p(own), []byte("x"), 0o644)
	if err := Write([]Account{{User: "alice", Domain: "alice.e2e.test"}}); err != nil {
		t.Fatal(err)
	}
	if err := Off(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{Marker, Base + "/bin", "/scripts", "/usr/local/bin/whmapi1", "/etc/userdomains", "/etc/userplans", "/etc/userdatadomains", "/usr/sbin/whmapi1", "/usr/bin/uapi", Base + "/Cpanel/SafeRun", Var} {
		if have(f) {
			t.Error("left behind:", f)
		}
	}
	if !have(own) {
		t.Error("the file of a plugin was removed")
	}
}

func TestOnRefuses(t *testing.T) {
	at(t)
	_ = os.WriteFile(p("/usr/local/bin/uapi"), []byte("mine"), 0o755)
	if On() == nil {
		t.Error("a program of somebody else was replaced")
	}
	at(t)
	_ = os.MkdirAll(p(Base), 0o755)
	_ = os.WriteFile(p(Base+"/cpsrvd"), nil, 0o755)
	if On() == nil {
		t.Error("switched on beside another panel")
	}
}

func TestApps(t *testing.T) {
	at(t)
	f := filepath.Join(t.TempDir(), "x.conf")
	_ = os.WriteFile(f, []byte("name=hello\nservice=whostmgr\nurl=/cgi/hello/\nuser=root\nacls=any\ndisplayname=Hello World\nentryurl=hello/index.php\n"), 0o644)
	run := func(want int, args ...string) string {
		t.Helper()
		b := &strings.Builder{}
		if c, ok := Tool(args[0], args[1:], b); !ok || c != want {
			t.Errorf("%v: %d %v %s", args, c, ok, b)
		}
		return b.String()
	}
	run(1, "is_registered_with_appconfig", "whostmgr", "hello")
	run(0, "register_appconfig", f)
	run(0, "unregister_appconfig", f) // by the file, whatever its name is
	run(0, "register_appconfig", f)
	run(0, "is_registered_with_appconfig", "whostmgr", "hello")
	if s := run(0, "show_appconfig"); !strings.Contains(s, "Hello World") {
		t.Error(s)
	}
	a, ok := AppFor("whostmgr", "/cgi/hello/index.php")
	if !ok || a.Entry != "/cgi/hello/index.php" || a.Title != "Hello World" {
		t.Errorf("%+v", a)
	}
	for _, bad := range []string{"/cgi/hello2/index.php", "/cgi/index.php", "/cgi"} {
		if _, ok := AppFor("whostmgr", bad); ok {
			t.Error("covered:", bad)
		}
	}
	_ = os.WriteFile(f, []byte("name=../x\nservice=whostmgr\nurl=/cgi/x\n"), 0o644)
	run(1, "register_appconfig", f)
	run(0, "unregister_appconfig", "hello")
	run(1, "unregister_appconfig", "hello")
}

func TestPlugin(t *testing.T) {
	at(t)
	d := t.TempDir()
	_ = os.WriteFile(d+"/hi.svg", []byte("<svg/>"), 0o644)
	_ = os.WriteFile(d+"/install.json", []byte(`[{"type":"link","id":"hi","name":"Hi, there","group_id":"software","uri":"hi/index.live.php","icon":"hi.svg","order":1,"featuremanager":true}]`), 0o644)
	if l, err := InstallPlugin(d); err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	l := ThemeItems()
	if len(l) != 1 || l[0].Entry != "/frontend/jupiter/hi/index.live.php" || l[0].Icon != "/frontend/jupiter/branding/hi.svg" || l[0].Title != "Hi  there" || l[0].Feature != "hi" {
		t.Errorf("%+v", l)
	}
	if _, err := UninstallPlugin(d); err != nil || len(ThemeItems()) != 0 {
		t.Error("not removed", err)
	}
}

func TestWrite(t *testing.T) {
	at(t)
	a := Account{User: "alice", Domain: "alice.e2e.test", IP: "192.0.2.1", Home: "/home/alice", Email: "a@x.e2e.test\nUSER=root", Limits: map[string]string{"MAXSQL": "5"},
		Domains: []Domain{{Name: "alice.e2e.test", Kind: "main", DocRoot: "/home/alice/public_html", PHP: "ea-php83"}, {Name: "shop.e2e.test", Kind: "addon", DocRoot: "/home/alice/shop's"}, {Name: "old.e2e.test", Kind: "alias", DocRoot: "/home/alice/public_html"}}}
	if err := Write([]Account{a, {User: "bob", Domain: "bob.e2e.test"}}); err != nil {
		t.Fatal(err)
	}
	read := func(f string) string { b, _ := os.ReadFile(p(f)); return string(b) }
	if s := read("/etc/userdomains"); !strings.Contains(s, "\nshop.e2e.test: alice\n") {
		t.Error(s)
	}
	if s := read("/etc/trueuserdomains"); !strings.Contains(s, "\nalice.e2e.test: alice\n") || strings.Contains(s, "shop") {
		t.Error(s)
	}
	if s := read(Var + "/users/alice"); !strings.Contains(s, "\nMAXSQL=5\n") || strings.Contains(s, "\nUSER=root") || !strings.Contains(s, "\nDNS=alice.e2e.test\n") {
		t.Error(s)
	}
	if s := read(Var + "/userdata/alice/shop.e2e.test"); !strings.Contains(s, "documentroot: '/home/alice/shop''s'\n") {
		t.Error(s)
	}
	a.Domains = a.Domains[:1]
	if err := Write([]Account{a}); err != nil {
		t.Fatal(err)
	}
	if have(Var+"/users/bob") || have(Var+"/userdata/bob") || have(Var+"/userdata/alice/shop.e2e.test") || !have(Var+"/userdata/alice/main") {
		t.Error("old files stay or needed ones are gone")
	}
	if Write([]Account{{User: "../x"}}) == nil {
		t.Error("a path as a user name")
	}
}

func TestHooks(t *testing.T) {
	at(t)
	run := func(want int, args ...string) string {
		t.Helper()
		b := &strings.Builder{}
		if c, _ := Tool("manage_hooks", args, b); c != want {
			t.Errorf("%v: %d %s", args, c, b)
		}
		return b.String()
	}
	run(0, "add", "script", "/bin/true --x", "--manual", "--category", "System", "--event", "upcp", "--stage=post")
	run(0, "add", "script", "/bin/true --x", "--manual", "--category", "System", "--event", "upcp", "--stage=post")
	if s := run(0, "add", "script", "/bin/y", "--category", "PkgAcct", "--event", "Create", "--stage", "pre"); !strings.Contains(s, "never sends") {
		t.Error(s)
	}
	if l := HooksFor("System", "upcp", "post"); len(l) != 1 || l[0] != "/bin/true --x" {
		t.Error(l)
	}
	run(0, "add", "script", "/bin/z.sh", "--category", "Whostmgr", "--event", "Accounts::Modify", "--manual", "1", "--stage", "post", "--action=modify")
	if l := HooksFor("Whostmgr", "Accounts::Modify", "post"); len(l) != 1 || l[0] != "/bin/z.sh --action=modify" {
		t.Error(l)
	}
	run(0, "delete", "script", "/bin/z.sh", "--category", "Whostmgr", "--event", "Accounts::Modify", "--manual", "1", "--stage", "post", "--action=modify")
	run(1, "add", "script", "/bin/z.sh", "--category", "Whostmgr", "--event", "Accounts::Modify", "--stage", "post", "--action=a;b")
	run(1, "add", "module", "X::Y")
	run(1, "add", "script", "/bin/true")
	run(0, "delete", "script", "/bin/true --x")
	run(1, "delete", "script", "/bin/true --x")
	if len(Hooks()) != 1 {
		t.Error(Hooks())
	}
}

func TestDatabaseFiles(t *testing.T) {
	root := at(t)
	if err := On(); err != nil {
		t.Fatal(err)
	}
	a := Account{User: "alice", Domain: "alice.e2e.test", DBs: []string{"alice_shop"}, DBUsers: map[string][]string{"alice_web": {"alice_shop"}, "alice_new": nil}}
	if err := Write([]Account{a, {User: "bob", Domain: "bob.e2e.test"}}); err != nil {
		t.Fatal(err)
	}
	if err := WriteServer(Server{DB: "10.11"}); err != nil {
		t.Fatal(err)
	}
	if have(dbMaps + "/bob.json") {
		t.Error("an account without databases has a file")
	}
	if b, _ := os.ReadFile(p(cpConfig)); !strings.Contains(string(b), "\nmysql-version=10.11\n") {
		t.Errorf("%s", b)
	}
	if perl, err := exec.LookPath("perl"); err == nil { // the modules plugins use, on these files
		ours := map[string]string{"/var/cpanel": root + "/var/cpanel"}
		inc := t.TempDir()
		err := filepath.WalkDir("files/perl", func(f string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			s := string(b)
			for k, v := range ours {
				s = strings.ReplaceAll(s, k, v)
			}
			to := filepath.Join(inc, strings.TrimPrefix(filepath.ToSlash(f), "files/perl"))
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return err
			}
			return os.WriteFile(to, []byte(s), 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(perl, "-I"+inc, "-e", `use strict; use warnings;
			use Cpanel::CleanINC (); use Cpanel::Usage (); use Cpanel::Update::Logger (); use Cpanel::RPM::Versions::File (); use Cpanel::Sys::Hostname ();
			use Cpanel::TempFile (); use Cpanel::SysPkgs (); use Cpanel::OSSys (); use Cpanel::Config::LoadCpConf (); use Cpanel::Config::Users (); use Cpanel::DB (); use Cpanel::DB::Map (); use Whostmgr::Mysql::Upgrade ();
			my %c = Cpanel::Config::LoadCpConf::loadcpconf();
			my $m = Cpanel::DB::get_map( { cpuser => 'alice' } );
			my $none = Cpanel::DB::Map->new( { cpuser => 'bob', db => 'MYSQL' } );
			Cpanel::Update::Logger->new( { stdout => 1, log_level => 'info' } )->debug('hidden');
			print join ' ', $c{'mysql-version'}, sort( keys %{ $m->{stash}{MYSQL}{dbusers} } ), scalar $none->get_databases, Cpanel::RPM::Versions::File->new( {} )->url( 'a;b', 1 ) eq '' ? 'none' : 'bad';`).CombinedOutput()
		if err != nil || string(out) != "10.11 alice_new alice_web 0 none" {
			t.Errorf("%v %s", err, out)
		}
	}
	if err := Write([]Account{{User: "alice", Domain: "alice.e2e.test"}}); err != nil || have(dbMaps+"/alice.json") {
		t.Error("the list of removed databases stays", err)
	}
	b := &strings.Builder{}
	for _, x := range [][]string{{"--edit", "target_settings.MariaDB106", "installed"}, {"--edit", "target_settings.MySQL80", "unmanaged"}, {"--del", "target_settings.MySQL80"}, {"--del", "target_settings.MySQL57"}} {
		if c, _ := Tool("update_local_rpm_versions", x, b); c != 0 {
			t.Error(x, b)
		}
	}
	if c, _ := Tool("update_local_rpm_versions", []string{"--edit", "x", "y"}, b); c == 0 {
		t.Error("a wrong name is accepted")
	}
	if s, _ := os.ReadFile(p(rpmLocal)); !strings.HasSuffix(string(s), "target_settings:\n  MariaDB106: installed\n") {
		t.Errorf("%s", s)
	}
	if err := Off(); err != nil || have(cpConfig) {
		t.Error("settings stay", err)
	}
}

func TestTemplateFile(t *testing.T) {
	for in, ok := range map[string]bool{"/templates/jb/libraries/main.js": true, "/templates/jb/app/lang/en/a.json": true, "/templates/jb/index.tmpl": false, "/templates/a.js": false,
		"/templates/jb/../../x.js": false, "/templates/master_templates/x.js": false, "/templates/jb/.x.js": false, "/other/jb/x.js": false, "": false} {
		if f := TemplateFile(in); (f != "") != ok {
			t.Errorf("%s: %q", in, f)
		}
	}
}

func TestServerID(t *testing.T) {
	old := Root
	Root = t.TempDir()
	defer func() { Root = old }()
	_ = os.MkdirAll(Root+"/etc", 0o755)
	_ = os.WriteFile(Root+"/etc/machine-id", []byte("0123456789abcdef0123456789abcdef\n"), 0o644)
	var a, b strings.Builder
	if c, ok := Tool("cpanel", []string{"-S"}, &a); c != 0 || !ok {
		t.Fatal(a.String())
	}
	Tool("cpanel", []string{"-S"}, &b)
	// it goes into the address of a licence request: no space, no machine id
	if id := strings.TrimSpace(a.String()); a.String() != b.String() || len(id) != 32 || strings.ContainsAny(id, " &") || strings.HasPrefix(id, "0123") {
		t.Fatalf("%q", id)
	}
}

// What CloudLinux and others read: "user: plan" and "domain: user==owner==type==main domain==folder==...".
func TestAccountLists(t *testing.T) {
	at(t)
	if err := On(); err != nil {
		t.Fatal(err)
	}
	if err := Write([]Account{{User: "alice", Domain: "alice.e2e.test", Plan: "small", Owner: "root", Resells: true, Home: "/home/alice", IP: "192.0.2.1",
		Domains: []Domain{{Name: "alice.e2e.test", Kind: "main", DocRoot: "/home/alice/public_html"}, {Name: "s.alice.e2e.test", Kind: "sub", Parent: "alice.e2e.test", DocRoot: "/home/alice/s"}}}}); err != nil {
		t.Fatal(err)
	}
	read := func(f string) string { b, _ := os.ReadFile(p(f)); return string(b) }
	if s := read("/etc/userplans"); !strings.Contains(s, "\nalice: small\n") {
		t.Error(s)
	}
	if s := read(Var + "/resellers"); !strings.Contains(s, "\nalice:") {
		t.Error(s)
	}
	for _, l := range strings.Split(strings.TrimSpace(read("/etc/userdatadomains")), "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		_, v, ok := strings.Cut(l, ": ")
		if f := strings.Split(v, "=="); !ok || len(f) < 6 || f[0] != "alice" || !strings.HasPrefix(f[4], "/home/alice/") {
			t.Error(l)
		}
	}
}

func TestHookList(t *testing.T) {
	at(t)
	b := &strings.Builder{}
	for _, a := range [][]string{{"/bin/late", "200"}, {"/bin/soon", "5"}} {
		if c, _ := Tool("manage_hooks", []string{"add", "script", a[0], "--category", "Whostmgr", "--event", "Accounts::Create", "--stage", "post", "--manual", "--weight", a[1]}, b); c != 0 {
			t.Fatal(b)
		}
	}
	if l := HooksFor("Whostmgr", "Accounts::Create", "post"); len(l) != 2 || l[0] != "/bin/soon" {
		t.Error(l)
	}
	b.Reset()
	var m map[string]map[string][]map[string]any
	if _, _ = Tool("manage_hooks", []string{"list", "--output=JSON"}, b); json.Unmarshal([]byte(b.String()), &m) != nil || len(m["Whostmgr"]["Accounts::Create"]) != 2 {
		t.Error(b)
	}
}

func TestPackageFiles(t *testing.T) {
	at(t)
	f := func(n string) string { return p(Var + "/packages/" + n) }
	if err := WriteServer(Server{Packages: map[string]map[string]string{"small plan": {"QUOTA": "10"}, "../x": {"QUOTA": "1"}}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f("small plan"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(f("small plan"), append(b, "lve_cpu=50\n"...), 0o644)
	_ = os.WriteFile(f("foreign"), []byte("QUOTA=1\n"), 0o644)
	if err := WriteServer(Server{Packages: map[string]map[string]string{"small plan": {"QUOTA": "20"}}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f("small plan")); string(b) != "QUOTA=20\n_XPANEL=1\nlve_cpu=50\n" {
		t.Errorf("%s", b)
	}
	if err := WriteServer(Server{}); err != nil {
		t.Fatal(err)
	}
	if have(Var+"/packages/small plan") || !have(Var+"/packages/foreign") || have(Var+"/x") {
		t.Error("wrong files removed or written")
	}
}

func TestWriteIPs(t *testing.T) {
	Root = t.TempDir()
	defer func() { Root = "" }()
	_ = os.MkdirAll(p("/etc"), 0o755)
	l := []Account{{User: "a", Domain: "a.test", IP: "192.0.2.1"}, {User: "b", Domain: "b.test", IP: "192.0.2.2"}, {User: "c", Domain: "c.test", IP: "192.0.2.3"}, {User: "d", Domain: "d.test", IP: "192.0.2.3"}}
	if err := WriteIPs(l, "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p(domainIPs)); string(b) != "#domainips v1\n192.0.2.2: b.test\n" {
		t.Fatalf("%q", b)
	}
}

// A WHM server that scans this one leaves two programs here that cannot work.
func TestOnReplacesScanPrograms(t *testing.T) {
	at(t)
	dir := Base + "/scripts/"
	_ = os.MkdirAll(p(dir), 0o755)
	for _, n := range []string{"analyze_config", "dump_databases_and_users", "upcp"} {
		_ = os.WriteFile(p(dir+n), []byte("#!/usr/bin/perl\n"), 0o755)
	}
	if err := On(); err != nil {
		t.Fatal(err)
	}
	for n, ours := range map[string]bool{"analyze_config": true, "dump_databases_and_users": true, "upcp": false, "dumpquotas": true} {
		if b, _ := os.ReadFile(p(dir + n)); strings.Contains(string(b), "compat-tool") != ours {
			t.Errorf("%s: %q", n, b)
		}
	}
}

// A WHM server that scans this one brings its programs for another panel.
func TestPackers(t *testing.T) {
	at(t)
	if err := On(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p(otherList)); !strings.Contains(string(b), "\ndirectadmin:") {
		t.Fatalf("%q", b)
	}
	dir := Base + "/scripts/"
	for _, n := range []string{"pkgacct.whm.example.com", "updateuserdomains-universal", "pkgacct-of-somebody"} {
		_ = os.WriteFile(p(dir+n), []byte("#!/usr/bin/perl\n"), 0o755)
	}
	if err := TakePackers(); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]string{"pkgacct.whm.example.com": "compat-tool pkgacct ", "updateuserdomains-universal": "compat-tool updateuserdomains ", "pkgacct-of-somebody": "/usr/bin/perl"} {
		if b, _ := os.ReadFile(p(dir + n)); !strings.Contains(string(b), want) {
			t.Errorf("%s: %q", n, b)
		}
	}
	if err := Off(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p(otherPanel)); err == nil {
		t.Error("the folder is still there")
	}
	if l, _ := os.ReadDir(p(dir)); len(l) != 1 {
		t.Error("left in scripts:", l)
	}

	// that panel is really installed: nothing of it is touched
	at(t)
	_ = os.MkdirAll(p(otherPanel), 0o755)
	_ = os.WriteFile(p(otherPanel+"/directadmin"), nil, 0o755)
	if err := On(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p(otherList)); err == nil {
		t.Error("written into a real installation")
	}
}
