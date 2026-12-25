// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestUserdir(t *testing.T) {
	e := newTestEnv(t)
	a := e.a
	swap(t, &wafPrefix, t.TempDir())
	a.Cfg.Profile = "full"
	var bad error
	a.configTestFn = func(context.Context, string) error { return bad }
	if err := os.MkdirAll(filepath.Dir(wp(nginxDefaultConf)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wp(nginxDefaultConf), []byte("server {\n    server_name h.test _;\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p := rpc.UserdirSetParams{Sites: []rpc.UserdirSite{{User: "tenant", DocRoot: "public_html", PHPVersion: "8.3", Hosts: []string{"a.test", "192.0.2.1", rpc.UserdirDefault}}}}
	r, err := a.userdirSet(ctx, p)
	if err != nil || !r.Changed {
		t.Fatal(r, err)
	}
	f := wp(filepath.Join(a.apacheConfDir(), "x-xpanel-userdir.conf"))
	b, _ := os.ReadFile(f)
	for _, w := range []string{`Alias "/~tenant"`, `a\.test|192\.0\.2\.1`, "xpanel-tenant-"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("missing %s in\n%s", w, b)
		}
	}
	ls := userdirLiteSpeed([]userdirSite{{user: "tenant", dir: "/home/tenant/public_html", ls: "x", own: true}, {user: "far", dir: "/home/far/public_html", ls: "x"},
		{user: "else", dir: "/home/else/site", ls: "x", any: true}})
	if !strings.Contains(ls, "UserDir disabled\nUserDir enabled tenant\n") {
		t.Fatal(ls)
	}
	if b, _ := os.ReadFile(wp(nginxDefaultConf)); strings.Count(string(b), "xpanel-default.d") != 1 {
		t.Fatal(string(b))
	}
	if r, err = a.userdirSet(ctx, p); err != nil || r.Changed {
		t.Fatal("second run", r, err)
	}
	bad = errors.New("no")
	if _, err := a.userdirSet(ctx, rpc.UserdirSetParams{}); err == nil {
		t.Fatal("failed test accepted")
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatal("not taken back")
	}
	bad = nil
	if _, err := a.userdirSet(ctx, rpc.UserdirSetParams{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("file stays")
	}
	p.Sites[0].Hosts = []string{`x" evil`}
	if _, err := a.userdirSet(ctx, p); code(err) != "bad_params" {
		t.Fatal(err)
	}
}
