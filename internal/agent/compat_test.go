package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
		return compatAnswer(exec.Command("printf", out))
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
