package templates

import (
	"strings"
	"testing"
)

func TestRedirectRules(t *testing.T) {
	out, err := redirects([]Redirect{
		{Host: "d.test", Path: "old.html", Target: "https://o.test/n", Www: "both"},
		{Path: "", Target: "https://o.test/", Wildcard: true, Temp: true, Www: "both"},
		{Path: "a", Target: "https://o.test", Wildcard: true, Www: "no"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`if ($host ~* "^(www\.)?d\.test$") { rewrite "^/old\.html/?$" "https://o.test/n" permanent; }`,
		`rewrite "^/(?!\.well-known/acme-challenge/)(.*)$" "https://o.test/$1" redirect;`,
		`if ($host ~* "^(?!www\.)") { rewrite "^/a(?:/(.*))?$" "https://o.test/$1" permanent; }`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
	for _, bad := range []Redirect{{Target: "ftp://x"}, {Target: `https://x";`}, {Path: "a b", Target: "https://x"}, {Host: "a b", Target: "https://x"}} {
		if _, err := redirects([]Redirect{bad}); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestPlainHTTPKeepsBothPorts(t *testing.T) {
	d := vh{TemplateVersion: Version, User: "u", Domain: "d.test", DocRoot: "/home/u/public_html", PHPSocket: "/run/php/x.sock",
		CertFile: "/c.pem", KeyFile: "/k.pem", Mode: "nginx", Names: []string{"d.test"}, SSL: true}
	b, err := Render("nginx-vhost.conf.tmpl", d)
	if err != nil || strings.Count(string(b), "server {") != 2 || !strings.Contains(string(b), "return 301 https://") {
		t.Fatalf("forced: %v\n%s", err, b)
	}
	d.PlainHTTP = true
	b, err = Render("nginx-vhost.conf.tmpl", d)
	if s := string(b); err != nil || strings.Count(s, "server {") != 1 || strings.Contains(s, "return 301") || strings.Contains(s, "Strict-Transport") || !strings.Contains(s, "listen 80;") || !strings.Contains(s, "listen 443") {
		t.Fatalf("open: %v\n%s", err, b)
	}
}
