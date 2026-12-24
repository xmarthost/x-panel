// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestWebCache(t *testing.T) {
	e := newTestEnv(t)
	a := e.a
	swap(t, &wafPrefix, t.TempDir())
	var bad error
	a.configTestFn = func(context.Context, string) error { return bad }
	if err := os.MkdirAll(filepath.Dir(wp(webCacheConf)), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	inc := filepath.Join(wp(webCacheInc), "tenant.inc")
	if _, err := a.webCacheApply(ctx, rpc.WebCacheApplyReq{Minutes: 5, Users: []rpc.WebCacheUser{{User: "tenant"}, {User: "nobodyhere"}}}); err != nil {
		t.Fatal(err)
	}
	conf, _ := os.ReadFile(wp(webCacheConf))
	b, _ := os.ReadFile(inc)
	if !strings.Contains(string(conf), "keys_zone=xpc_tenant:") || strings.Contains(string(conf), "nobodyhere") || !strings.Contains(string(b), "proxy_cache_valid 200 301 302 5m;") {
		t.Fatalf("%s\n%s", conf, b)
	}
	// a refused configuration leaves the old one
	bad = errf("x", "refused")
	if _, err := a.webCacheApply(ctx, rpc.WebCacheApplyReq{Minutes: 9}); err == nil {
		t.Fatal("bad configuration accepted")
	}
	if after, err := os.ReadFile(inc); err != nil || string(after) != string(b) {
		t.Fatal("not rolled back", err)
	}
	bad = nil
	f := filepath.Join(wp(webCacheDir), "tenant", "a", "x")
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, []byte("12345"), 0o644)
	if r, _ := a.webCacheInfo(ctx, rpc.Empty{}); r.Bytes["tenant"] != 5 {
		t.Fatal(r)
	}
	if _, err := a.webCacheClear(ctx, rpc.WebCacheClearReq{Users: []string{"../x"}}); err == nil {
		t.Fatal("path accepted")
	}
	if _, err := a.webCacheClear(ctx, rpc.WebCacheClearReq{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("not cleared")
	}
	if _, err := a.webCacheApply(ctx, rpc.WebCacheApplyReq{Minutes: 9}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{inc, wp(webCacheConf), f} {
		if _, err := os.Stat(x); err == nil {
			t.Fatal("left behind:", x)
		}
	}
}

func TestServerModules(t *testing.T) {
	e := newTestEnv(t)
	a := e.a
	swap(t, &wafPrefix, t.TempDir())
	for _, f := range []string{"/usr/bin/pecl", "/usr/bin/pecl8.3", "/usr/bin/php-config", "/usr/bin/php-config8.3", "/usr/bin/gem"} {
		_ = os.MkdirAll(filepath.Dir(wp(f)), 0o755)
		_ = os.WriteFile(wp(f), nil, 0o755)
	}
	for _, d := range a.peclIniDirs("8.3") {
		_ = os.MkdirAll(wp(d), 0o755)
	}
	var calls []string
	broken := false
	swap(t, &srvModRun, func(_ context.Context, _ time.Duration, argv ...string) (string, error) {
		l := strings.Join(argv, " ")
		calls = append(calls, l)
		switch {
		case strings.Contains(l, "gemdir"):
			return "/usr/share/gems\n", nil
		case strings.Contains(l, "list --local"):
			return "bundler (default: 2.4.1)\nrake (13.0.6)\nbase64 (0.2.0, default: 0.1.0)\n", nil
		case strings.Contains(l, " install "):
			return "install ok: channel://pecl.php.net/xdebug-3.4\nYou should add \"zend_extension=xdebug.so\" to php.ini\n", nil
		case broken && strings.HasSuffix(l, " -v"):
			return "Warning: PHP Startup: Unable to load dynamic library", nil
		}
		return "", nil
	})
	ctx := context.Background()
	r, err := a.srvModList(ctx, rpc.SrvModReq{Kind: "gem"})
	if err != nil || len(r.Items) != 2 || r.Items[0].Name != "rake" {
		t.Fatal(r, err)
	}
	for _, p := range []rpc.SrvModReq{{Kind: "gem", Name: "--config-file"}, {Kind: "perl", Name: "https://x/y.tgz"}, {Kind: "pecl", Name: "/tmp/x.tgz"}, {Kind: "pecl", Name: "apcu", PHP: "../8"}, {Kind: "npm", Name: "x"}} {
		if _, err := a.srvModChange(ctx, p); err == nil {
			t.Fatal("accepted", p)
		}
	}
	ini := filepath.Join(wp(a.peclIniDirs("8.3")[0]), "60-xpanel-pecl-xdebug.ini")
	broken = true
	if _, err := a.srvModChange(ctx, rpc.SrvModReq{Kind: "pecl", Name: "xdebug", PHP: "8.3"}); !isCode(err, "mod_not_loaded") {
		t.Fatal(err)
	}
	if _, err := os.Stat(ini); err == nil {
		t.Fatal("a broken extension stays switched on")
	}
	broken = false
	if _, err := a.srvModChange(ctx, rpc.SrvModReq{Kind: "pecl", Name: "xdebug", PHP: "8.3"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ini); !strings.Contains(string(b), "zend_extension=xdebug.so") {
		t.Fatal(string(b))
	}
	if _, err := a.srvModChange(ctx, rpc.SrvModReq{Kind: "pecl", Name: "xdebug", PHP: "8.3", Remove: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ini); err == nil {
		t.Fatal("a removed extension stays switched on")
	}
}

func TestUpdPick(t *testing.T) {
	n := []string{"kernel-core.x86_64", "linux-image-amd64", "httpd.x86_64", "vim", "php8.3-fpm"}
	if g := updPick(slices.Clone(n), rpc.UpdatesApply{NoKernel: true}); strings.Join(g, " ") != "httpd.x86_64 vim php8.3-fpm" {
		t.Fatal(g)
	}
	if g := updPick(slices.Clone(n), rpc.UpdatesApply{Services: true}); strings.Join(g, " ") != "httpd.x86_64 php8.3-fpm" {
		t.Fatal(g)
	}
}
