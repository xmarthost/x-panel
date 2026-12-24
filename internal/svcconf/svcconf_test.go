// SPDX-License-Identifier: Apache-2.0

package svcconf

import (
	"strings"
	"testing"
)

func TestDisown(t *testing.T) {
	in := "http {\n    keepalive_timeout   65; # seconds\n    ssl_protocols TLSv1 TLSv1.2;\n    # index a;\n    server {\n        index x.html;\n    }\n}\n"
	got := Disown(in, NginxNames, 1)
	want := "http {\n# set in xpanel-tuning.conf: keepalive_timeout   65; # seconds\n# set in xpanel-tuning.conf: ssl_protocols TLSv1 TLSv1.2;\n    # index a;\n    server {\n        index x.html;\n    }\n}\n"
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	if again := Disown(got, NginxNames, 1); again != got {
		t.Fatal("a second run changed the file")
	}
}

func TestRelisten(t *testing.T) {
	in := "server {\n    listen 80 default_server;\n    listen [::]:80 default_server;\n}\nserver {\n    listen 443 ssl http2;\n    listen [::]:443 ssl http2;\n    listen 127.0.0.1:8999;\n}\n"
	some := Relisten(in, []string{"192.0.2.1", "2001:db8::1"})
	for _, l := range []string{"listen 192.0.2.1:80 default_server;", "listen [2001:db8::1]:443 ssl http2;", "listen 127.0.0.1:8999;"} {
		if strings.Count(some, l) != 1 {
			t.Fatalf("%q missing or doubled in\n%s", l, some)
		}
	}
	if strings.Contains(some, "[::]") {
		t.Fatalf("still on every address:\n%s", some)
	}
	if back := Relisten(some, nil); back != in {
		t.Fatalf("not the same after going back:\n%s", back)
	}
}

func TestSetOptions(t *testing.T) {
	in := "# TLS 1\nPureDB /a\nTLS  2\nTLS  2\nMaxLoad 4\n"
	got := SetOptions(in, map[string]string{"TLS": "3", "MaxLoad": "", "MaxIdleTime": "9"})
	if got != "# TLS 1\nPureDB /a\nTLS  3\nMaxIdleTime  9\n" {
		t.Fatalf("got\n%s", got)
	}
}

func TestChecks(t *testing.T) {
	w := DefaultWeb()
	if err := w.Check(); err != nil {
		t.Fatal(err)
	}
	w.MaxWorkers = 401
	if err := w.Check(); err == nil {
		t.Fatal("more workers than the limit allows")
	}
	w = DefaultWeb()
	w.Index = []string{"a;b"}
	if err := w.Check(); err == nil {
		t.Fatal("unsafe file name")
	}
	w = DefaultWeb()
	w.Ciphers = "HIGH; include /etc/shadow"
	if err := w.Check(); err == nil {
		t.Fatal("unsafe cipher list")
	}
	for _, n := range []string{"../x.log", "a b.log", "x.txt"} {
		if LogName(n) {
			t.Fatal(n)
		}
	}
	l := DefaultLogs
	l.Access, l.Skip = false, []string{"install.log"}
	s := l.Render("httpd", []string{"install.log", "db-upgrade.log"})
	if strings.Contains(s, "*.access.log") || strings.Contains(s, "install.log") || !strings.Contains(s, "db-upgrade.log {\n    size 300M") {
		t.Fatalf("got\n%s", s)
	}
}
