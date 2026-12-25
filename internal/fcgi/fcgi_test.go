// SPDX-License-Identifier: Apache-2.0

package fcgi

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/fcgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestApp(t *testing.T) {
	dir := t.TempDir()
	for n, c := range map[string]string{"index.php": "<?php", "a.css": "body{}", "config/x.php": "secret", "sub/index.php": "<?php"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sock := filepath.Join(dir, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		_ = fcgi.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			env := fcgi.ProcessEnv(r)
			w.Header().Set("X-Script", env["SCRIPT_FILENAME"])
			w.Header().Add("Set-Cookie", "a=1")
			w.Header().Add("Set-Cookie", "b=2")
			w.WriteHeader(201)
			fmt.Fprintf(w, "%s %s %d %s", r.Method, r.URL.RawQuery, len(b), r.Header.Get("X-Test"))
		}))
	}()
	a := &App{Prefix: "/app/", Dir: dir, Socket: sock, Port: 2096, Deny: regexp.MustCompile(`^(config)/`), Max: 1 << 20}
	s := httptest.NewServer(a)
	defer s.Close()
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(method, p, body string, chunked bool) (int, string, http.Header) {
		var rd io.Reader = strings.NewReader(body)
		if chunked {
			rd = io.MultiReader(rd)
		}
		q, _ := http.NewRequest(method, s.URL+p, rd)
		q.Header.Set("X-Test", strings.Repeat("y", 200))
		r, err := cl.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b), r.Header
	}
	big := strings.Repeat("x", 300000)
	for _, chunked := range []bool{false, true} {
		c, b, h := get("POST", "/app/?q=1", big, chunked)
		if c != 201 || b != "POST q=1 300000 "+strings.Repeat("y", 200) || len(h["Set-Cookie"]) != 2 || !strings.HasSuffix(h.Get("X-Script"), "index.php") {
			t.Fatal(c, len(b), h)
		}
	}
	for p, want := range map[string]int{"/app/a.css": 200, "/app/config/x.php": 403, "/app/%63onfig/x.php": 403, "/app/x/../config/x.php": 403, "/app/.git": 403,
		"/app/no.php": 404, "/app/sub": 301, "/app/sub/": 201, "/app/../../etc/passwd": 404, "/other": 404} {
		if c, _, h := get("GET", p, "", false); c != want || want == 301 && h.Get("Location") == "" {
			t.Errorf("%s: %d, want %d", p, c, want)
		}
	}
	if c, _, _ := get("POST", "/app/", strings.Repeat("x", 2<<20), false); c != 413 {
		t.Error(c)
	}
}
