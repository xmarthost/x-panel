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
	"github.com/xmarthost/x-panel/internal/modsec"
)

func TestModSecServer(t *testing.T) {
	a, root := wafEnv(t, false)
	put := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(root+p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(wafApacheBaseRHEL, "SecRuleEngine On\n\tIncludeOptional modsecurity.d/activated_rules/*.conf\n")
	put("/usr/lib64/httpd/modules/mod_security2.so", "")
	put("/etc/httpd/modsecurity.d/crs-setup.conf", "")
	put("/usr/share/mod_modsecurity_crs/rules/REQUEST-942-X.conf", "SecRule ARGS x \"id:942100\"\n")
	put("/usr/sbin/apachectl", "#!/bin/sh\n")
	if err := os.Chmod(root+"/usr/sbin/apachectl", 0o755); err != nil {
		t.Fatal(err)
	}
	var bad error
	a.configTestFn = func(context.Context, string) error { return bad }
	ctx := context.Background()
	g, err := a.modsecGet(ctx, rpc.Empty{})
	if err != nil || !g.Available {
		t.Fatalf("%+v %v", g, err)
	}
	s := g.State
	s.Engine = "On"
	s.Rules = []modsec.Rule{{Text: `SecRule ARGS "@contains evil" "id:1001,phase:2,deny"`, On: true}}
	if g, err = a.modsecSet(ctx, s); err != nil || g.State.Rules[0].ID != 1001 {
		t.Fatal(g, err)
	}
	conf := wp(filepath.Join(a.apacheConfDir(), "x-xpanel-modsec.conf"))
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	if c := read(conf); !strings.Contains(c, "SecRuleEngine On") || !strings.Contains(c, "id:1001") {
		t.Fatal(c)
	}
	// a failed test brings everything back
	before := read(conf)
	bad = errors.New("syntax error")
	s.Engine = "Off"
	s.Vendor(modsec.CRS).On = false
	if _, err := a.modsecSet(ctx, s); code(err) != "modsec_test_failed" || read(conf) != before || strings.Contains(read(root+wafApacheBaseRHEL), crsOffMark) {
		t.Fatal(err, read(root+wafApacheBaseRHEL))
	}
	if _, err := a.modsecVendor(ctx, rpc.ModSecVendorParams{Vendor: modsec.Vendor{ID: "ACME", On: true}, Files: map[string]string{"a.conf": "SecMarker A\n"}}); code(err) != "modsec_test_failed" {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.modsecVendors(), "ACME")); err == nil {
		t.Fatal("files of a refused vendor stay")
	}
	bad = nil
	if _, err := a.modsecSet(ctx, s); err != nil || !strings.Contains(read(root+wafApacheBaseRHEL), crsOffMark+"IncludeOptional") {
		t.Fatal(err)
	}
	s.Vendor(modsec.CRS).On = true
	if _, err := a.modsecSet(ctx, s); err != nil || strings.Contains(read(root+wafApacheBaseRHEL), crsOffMark) {
		t.Fatal(err)
	}
	v := rpc.ModSecVendorParams{Vendor: modsec.Vendor{ID: "ACME", Name: "Acme", On: true}, Files: map[string]string{"rules/a.conf": "SecRule ARGS x \"id:5,msg:'m'\"\n"}}
	if g, err = a.modsecVendor(ctx, v); err != nil || len(g.Files["ACME"]) != 1 || !strings.Contains(read(conf), "ACME/rules/a.conf") {
		t.Fatal(g, err)
	}
	if r, _ := a.modsecRules(ctx, rpc.Empty{}); len(r.Rules) == 0 || r.Rules[len(r.Rules)-1].ID != 5 {
		t.Fatal(r)
	}
	v.Files = map[string]string{"a.conf": "LoadModule x y"}
	if _, err := a.modsecVendor(ctx, v); code(err) != "modsec_invalid" {
		t.Fatal(err)
	}
	v.Files = nil
	if g, err = a.modsecVendor(ctx, v); err != nil || len(g.State.Vendors) != 1 || strings.Contains(read(conf), "ACME") {
		t.Fatal(g, err)
	}
}
