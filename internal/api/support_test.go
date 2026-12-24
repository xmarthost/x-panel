// SPDX-License-Identifier: Apache-2.0

package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
)

func TestSupportPages(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	for _, u := range []string{"support/ticket", "compat/functions"} {
		if c, b := a.call("GET", "/api/v1/admin/"+u, nil); c != 200 {
			t.Fatal(u, c, b)
		}
	}
	tk := SupportTicket{To: "help@e2e.test", Contact: "me@e2e.test", Subject: "Mail stops", Severity: "high", Text: "It stops."}
	for _, x := range []func(*SupportTicket){func(x *SupportTicket) { x.To = "nobody" }, func(x *SupportTicket) { x.Subject = "a\r\nBcc: x@e2e.test" }, func(x *SupportTicket) { x.Text = " " }, func(x *SupportTicket) { x.Severity = "now" }} {
		bad := tk
		x(&bad)
		if c, b := a.call("POST", "/api/v1/admin/support/ticket", bad); c != 400 {
			t.Error(bad, c, b)
		}
	}
	e.ag.result = map[string]any{rpc.MAccessGrant: rpc.SupportAccess{ID: "0123456789ab", Fingerprint: "SHA256:x"}}
	if c, b := a.call("POST", "/api/v1/admin/support/access", rpc.SupportGrant{Name: "x", Key: "k", Hours: 1}); c != 200 || b["id"] != "0123456789ab" {
		t.Fatal(c, b)
	}
	// nobody but root
	e.reseller("resi")
	rs, _ := e.login(e.admin, "resi", tPW, "", "192.0.2.77")
	for _, u := range []string{"support/access", "support/report", "compat", "server-profile", "quota-setup"} {
		if c, _ := rs.call("GET", "/api/v1/admin/"+u, nil); c != 403 {
			t.Error("a reseller reads", u, c)
		}
	}
}

func TestPluginFile(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	pic := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nxx"))
	in := PluginFileReq{ID: "my_tool", Name: "My tool", Group: "software", URL: "my_tool/index.live.php", Icon: pic, IconType: "png"}
	c, b := a.call("POST", "/api/v1/admin/plugin-file", in)
	if c != 200 || b["name"] != "my_tool.tar.gz" {
		t.Fatal(c, b)
	}
	// install_plugin accepts what the generator made
	raw, _ := base64.StdEncoding.DecodeString(b["data"].(string))
	dir := t.TempDir()
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		c, _ := io.ReadAll(tr)
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(h.Name)), c, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := compat.Root
	compat.Root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(compat.Root, "usr/local/bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func() { compat.Root = old }()
	if err := compat.On(); err != nil {
		t.Fatal(err)
	}
	if l, err := compat.InstallPlugin(dir); err != nil || len(l) != 1 || l[0] != "my_tool" {
		t.Fatal(l, err)
	}
	for _, x := range []func(*PluginFileReq){func(x *PluginFileReq) { x.URL = "../x" }, func(x *PluginFileReq) { x.URL = "https://e2e.test/" }, func(x *PluginFileReq) { x.ID = "A b" }, func(x *PluginFileReq) { x.Icon = "eA==" }} {
		bad := in
		x(&bad)
		if c, _ := a.call("POST", "/api/v1/admin/plugin-file", bad); c != 400 {
			t.Error(bad.ID, bad.URL, c)
		}
	}
}

func TestServerProfile(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	e.ag.result = map[string]any{rpc.MServiceStatus: rpc.ServiceStatus{Services: []rpc.ServiceState{{Unit: "httpd", Name: "Apache", Enabled: "enabled"}, {Unit: "nginx", Name: "Nginx", Enabled: "disabled"}, {Unit: "postfix", Name: "Postfix", Enabled: "enabled"}}}}
	put := func(p string, want int) {
		t.Helper()
		if c, b := a.call("PUT", "/api/v1/admin/server-profile", ServerProfileReq{Profile: p}); c != want {
			t.Fatal(p, c, b)
		}
	}
	put("x", 400)
	put("dns", 200)
	if v := e.srv.Store.Get(keyProfileOff, ""); v != "httpd" { // nginx was off before: it stays the administrator's choice
		t.Fatalf("%q", v)
	}
	put("standard", 200)
	if v := e.srv.Store.Get(keyProfileOff, "x"); v != "" {
		t.Fatalf("%q", v)
	}
	e.tenant("alice", "alice.e2e.test")
	put("mail", 409)
}
