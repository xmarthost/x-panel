// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/shield"
)

func TestModParse(t *testing.T) {
	l := parsePEAR("Installed packages, channel pear.php.net:\n=====\nPackage          Version State\nArchive_Tar      1.4.14  stable\nMail             2.0.0b1 beta\n")
	if len(l) != 2 || l[0].Name != "Archive_Tar" || l[1].Version != "2.0.0b1" {
		t.Fatalf("%+v", l)
	}
	for _, n := range []string{"", "-rf", "a b", "x;id", "../x", "http://evil/x.tgz", "/etc/passwd"} {
		if modCheck(rpc.ModReq{Kind: rpc.ModPEAR, Name: n}, true) == nil || modCheck(rpc.ModReq{Kind: rpc.ModPerl, Name: n}, true) == nil {
			t.Errorf("%q accepted", n)
		}
	}
	for k, n := range map[string]string{rpc.ModPEAR: "Mail-1.6.0", rpc.ModPerl: "JSON::XS"} {
		if err := modCheck(rpc.ModReq{Kind: k, Name: n}, true); err != nil {
			t.Error(err)
		}
	}
	d := t.TempDir()
	m := filepath.Join(d, "perl/lib/perl5/x86_64-linux/.meta/Try-Tiny-0.31")
	os.MkdirAll(m, 0o755)
	os.WriteFile(filepath.Join(m, "install.json"), []byte(`{"name":"Try-Tiny","target":"Try::Tiny","version":"0.31"}`), 0o644)
	pl := filepath.Join(d, "perl/lib/perl5/x86_64-linux/auto/Try/Tiny/.packlist")
	os.MkdirAll(filepath.Dir(pl), 0o755)
	os.WriteFile(pl, nil, 0o644)
	r, err := os.OpenRoot(d)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if l := perlOwn(r); len(l) != 1 || l[0].Name != "Try::Tiny" || l[0].Version != "0.31" {
		t.Fatalf("%+v", l)
	}
	os.Remove(pl)
	if l := perlOwn(r); len(l) != 0 {
		t.Fatalf("removed module listed: %+v", l)
	}
}

func TestShieldTree(t *testing.T) {
	e := shieldEnv(t, false)
	home := homeOf(t, e.a)
	for f, b := range map[string]string{"a/x.txt": "x", "a-b/y.txt": "y", "a/b/bad.txt": shield.EICAR, "z.txt": "z"} {
		os.MkdirAll(filepath.Dir(filepath.Join(home, f)), 0o755)
		os.WriteFile(filepath.Join(home, f), []byte(b), 0o644)
	}
	outside := filepath.Join(filepath.Dir(filepath.Dir(home)), "outside")
	os.MkdirAll(outside, 0o755)
	os.WriteFile(filepath.Join(outside, "bad"), []byte(shield.EICAR), 0o644)
	os.Symlink(outside, filepath.Join(home, "ln"))
	call := func(r rpc.ShieldTreeReq) rpc.ShieldTreeResult {
		t.Helper()
		r.User, r.Seconds = "tenant", 20
		x, c := shCall[rpc.ShieldTreeResult](t, e.a, rpc.MShieldTree, r)
		if c != "ok" {
			t.Fatal(c)
		}
		return x
	}
	n := call(rpc.ShieldTreeReq{Dirs: []string{".", "a", "missing"}, Count: true}).Files
	// continue after a path: only what comes later in the walk
	if x := call(rpc.ShieldTreeReq{Dirs: []string{"a", "a-b"}, After: filepath.Join(home, "a/b/bad.txt"), Count: true}); x.Files != 2 || !x.Done {
		t.Fatalf("after: %+v", x)
	}
	x := call(rpc.ShieldTreeReq{Dirs: []string{".", "a"}})
	if x.Files != n || len(x.Found) != 1 || x.Found[0].Path != "a/b/bad.txt" || x.Found[0].QuarantineID == "" {
		t.Fatalf("%d files: %+v", n, x)
	}
	if _, err := os.Stat(filepath.Join(outside, "bad")); err != nil {
		t.Fatal("followed a link out of the home")
	}
	if _, c := shCall[rpc.ShieldTreeResult](t, e.a, rpc.MShieldTree, rpc.ShieldTreeReq{User: "tenant", Seconds: 5, Dirs: []string{"ln"}}); c != "path_outside_home" {
		t.Fatal(c)
	}
}

func TestPearRelay(t *testing.T) {
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "<g>https://pear.php.net/get/")
		w.(http.Flusher).Flush() // chunked
		io.WriteString(w, "Mail-1.0</g>")
	}))
	defer src.Close()
	old := pearOrigin
	pearOrigin = src.URL
	defer func() { pearOrigin = old }()
	addr, stop, err := startPearRelay()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	proxy, _ := url.Parse(addr)
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	get := func(u string) (int, string, int64) {
		t.Helper()
		r, err := c.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b), r.ContentLength
	}
	if code, b, n := get("http://pear.php.net/rest/r/mail/1.0.xml"); code != 200 || b != "<g>http://pear.php.net/get/Mail-1.0</g>" || n != int64(len(b)) {
		t.Fatal(code, b, n)
	}
	for _, u := range []string{"http://127.0.0.1/rest/x", "http://pear.php.net/other", "http://169.254.169.254/get/x"} {
		if code, _, _ := get(u); code != 403 {
			t.Fatalf("%s: %d", u, code)
		}
	}
}
