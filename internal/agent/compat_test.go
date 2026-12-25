package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
)

func TestCompatScript(t *testing.T) {
	swap(t, &compat.Root, t.TempDir())
	swap(t, &compatOwner, func(uint32) bool { return false })
	put := func(f string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(compat.Root+f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(compat.Root+f, []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(compat.Root+f, mode); err != nil {
			t.Fatal(err)
		}
	}
	put(compat.CGI+"/a/index.php", 0o644)
	put(compat.CGI+"/a/open.php", 0o666)
	put("/etc/secret.php", 0o600)
	if f, info, err := compatScript("/cgi/a/index.php/x/y", compat.CGIPath, compat.CGI); err != nil || info != "/x/y" || !strings.HasSuffix(f, "/a/index.php") {
		t.Error(f, info, err)
	}
	for _, bad := range []string{"/cgi/a/open.php", "/cgi/a/none.php", "/cgi/a", "/cgi/../../../../etc/secret.php", "/cgi//a/index.php", "/other/a/index.php", "/cgi/a/index.php\n"} {
		if _, _, err := compatScript(bad, compat.CGIPath, compat.CGI); err == nil {
			t.Error("accepted", bad)
		}
	}
	swap(t, &compatOwner, func(uint32) bool { return true })
	if _, _, err := compatScript("/cgi/a/index.php", compat.CGIPath, compat.CGI); code(err) != "forbidden" {
		t.Error("a file of somebody else runs as root:", err)
	}
}

func TestCompatRunRefuses(t *testing.T) {
	e := newTestEnv(t)
	swap(t, &compat.Root, t.TempDir())
	if err := os.MkdirAll(compat.Root+"/usr/local/bin", 0o755); err != nil {
		t.Fatal(err)
	}
	req := rpc.CompatRun{Path: "/cgi/a/index.php", Method: "GET"}
	if _, err := e.a.compatRun(t.Context(), req); code(err) != "not_found" {
		t.Error("switched off:", err)
	}
	if err := compat.On(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.compatRun(t.Context(), req); code(err) != "forbidden" {
		t.Error("not registered:", err)
	}
	req.Method = "PUT"
	if _, err := e.a.compatRun(t.Context(), req); code(err) != "invalid_params" {
		t.Error("method:", err)
	}
	swap(t, &compatOwner, func(uint32) bool { return false })
	dir := compat.Root + compat.CGI + "/b"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"index.php", "x.css", "b.conf", ".x.js"} {
		if err := os.WriteFile(dir+"/"+n, []byte("body{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(compat.Root+compat.Apps+"/b.conf", []byte("name=b\nservice=whostmgr\nurl=/cgi/b\nuser=root\nacls=all\ndisplayname=B\nentryurl=b/index.php\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pg, err := e.a.compatRun(t.Context(), rpc.CompatRun{Path: "/cgi/b/x.css", Method: "GET"})
	if p, _ := pg.(rpc.CompatPage); err != nil || string(p.Body) != "body{}" || !strings.HasPrefix(p.Header[0][1], "text/css") {
		t.Error("a file only root can read:", pg, err)
	}
	for _, n := range []string{"b.conf", ".x.js", "none.css"} {
		if _, err := e.a.compatRun(t.Context(), rpc.CompatRun{Path: "/cgi/b/" + n, Method: "GET"}); err == nil {
			t.Error("sent:", n)
		}
	}
	if _, err := e.a.compatRun(t.Context(), rpc.CompatRun{User: "root", Path: "/frontend/jupiter/a/index.php", Method: "GET"}); err == nil {
		t.Error("a user plugin as root")
	}
}

func TestCompatAnswer(t *testing.T) {
	run := func(out string) (rpc.CompatPage, error) {
		return compatAnswer(exec.Command("printf", out), 1<<10)
	}
	p, err := run("Status: 404 Not Found\\r\\nContent-Type: text/html\\r\\n\\r\\nhello")
	if err != nil || p.Status != 404 || string(p.Body) != "hello" {
		t.Error(p, err)
	}
	if p, err := run("Location: /x\\r\\n\\r\\n"); err != nil || p.Status != 302 {
		t.Error(p, err)
	}
	if _, err := run("Fatal error"); err == nil {
		t.Error("no page was accepted")
	}
}

func TestCompatRest(t *testing.T) {
	b := make([]byte, compatPart+5)
	b[compatPart] = 7
	id, err := compatKeep("bob", "a@bob.test", b)
	if err != nil {
		t.Fatal(err)
	}
	in := rpc.CompatRun{User: "bob", Mailbox: "a@bob.test", Rest: id}
	p, err := compatNext(in)
	if err != nil || len(p.Body) != compatPart || p.Rest == "" || p.Rest == id {
		t.Fatal(len(p.Body), p.Rest, err)
	}
	in.Rest = p.Rest
	if p, err = compatNext(in); err != nil || len(p.Body) != 5 || p.Body[0] != 7 || p.Rest != "" {
		t.Error(len(p.Body), p.Rest, err)
	}
	if _, err := compatNext(in); code(err) != "not_found" {
		t.Error("the same part twice:", err)
	}
	in.Rest, _ = compatKeep("bob", "b@bob.test", b)
	if _, err := compatNext(in); code(err) != "forbidden" {
		t.Error("the part of another mailbox:", err)
	}
	if len(compatRests) != 0 {
		t.Error("left:", len(compatRests))
	}
}

func TestCompatModule(t *testing.T) {
	if _, err := exec.LookPath("/usr/bin/perl"); err != nil {
		t.Skip("no perl")
	}
	e := newTestEnv(t)
	swap(t, &compat.Root, t.TempDir())
	swap(t, &compatOwner, func(uint32) bool { return false })
	if err := os.MkdirAll(compat.Root+"/usr/local/bin", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := compat.On(); err != nil {
		t.Fatal(err)
	}
	put := func(f, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	put(compat.ModuleFile("Demo"), `package Cpanel::API::Demo;
use Cpanel::API (); use Cpanel::Locale (); use Cpanel::Logger (); use Cpanel::Wrap (); use Cpanel::JSON::XS;
sub show { my ($a, $r) = @_; print "noise"; if (!main::hasfeature('demo')) { $r->error('No [_1]', 'demo'); return 0 }
  $r->message('hello'); $r->data({ x => $a->get('x'), back => decode_json('{"k":1}')->{k} }); return 1 }
1;`, 0o644)
	call := func(p rpc.CompatMod) (rpc.CompatModResult, error) {
		v, err := e.a.compatMod(t.Context(), p)
		r, _ := v.(rpc.CompatModResult)
		return r, err
	}
	r, err := call(rpc.CompatMod{User: "tenant", Module: "Demo", Func: "show", Args: map[string][]string{"x": {"é"}}})
	if err != nil || r.Status != 1 || !strings.Contains(string(r.Data), `"back":1`) || !strings.Contains(string(r.Data), `\u00e9`) || len(r.Messages) != 1 {
		t.Error(r, string(r.Data), err)
	}
	if r, err := call(rpc.CompatMod{User: "tenant", Module: "Demo", Func: "show", Off: []string{"demo"}}); err != nil || r.Status != 0 || r.Errors[0] != "No demo" {
		t.Error("feature:", r, err)
	}
	if r, err := call(rpc.CompatMod{User: "tenant", Module: "Demo", Func: "none"}); err != nil || r.Status != 0 {
		t.Error("a function that does not exist:", r, err)
	}
	for _, m := range []string{"../Demo", "None", "", "Demo.pm"} {
		if _, err := call(rpc.CompatMod{User: "tenant", Module: m, Func: "show"}); err == nil {
			t.Error("module", m)
		}
	}
	put(compat.WrapFile("Vendor/Prog"), "#!/bin/sh\nread a b\necho \"$1 $a $b\"", 0o700)
	swap(t, &compatRoot, func(ctx context.Context, argv, _ []string, _ string) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, argv[0], argv[1:]...), nil
	})
	v, err := e.a.compatWrap(t.Context(), rpc.CompatWrap{User: "tenant", Name: "Vendor/Prog", Func: "do", Data: "abc="})
	if b, _ := v.([]byte); err != nil || !strings.HasSuffix(string(b), " do abc=\n") {
		t.Error(string(b), err)
	}
	for _, p := range []rpc.CompatWrap{{Name: "Vendor/../x", Func: "do"}, {Name: "Prog", Func: "do"}, {Name: "Vendor/Prog", Func: "do it"}, {Name: "Vendor/Prog", Func: "do", Data: "a\nb"}, {Name: "Vendor/None", Func: "do"}} {
		p.User = "tenant"
		if _, err := e.a.compatWrap(t.Context(), p); err == nil {
			t.Error("started", p)
		}
	}
	if _, err := e.a.compatWrap(t.Context(), rpc.CompatWrap{User: "root", Name: "Vendor/Prog", Func: "do"}); err == nil {
		t.Error("for root")
	}
}

// Work that a page leaves in the background must live on, and must not hold its answer back.
func TestCompatBackground(t *testing.T) {
	if !slices.Contains(pluginUnit(), "KillMode=process") {
		t.Error("systemd would end the background work with the page")
	}
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `printf 'Content-Type: text/plain\r\n\r\nok'; sleep 20 &`)
	cmd.WaitDelay = 50 * time.Millisecond
	start := time.Now()
	if p, err := compatAnswer(cmd, 1<<10); err != nil || string(p.Body) != "ok" || time.Since(start) > 10*time.Second {
		t.Error(p, err, time.Since(start))
	}
}
