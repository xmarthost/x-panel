// SPDX-License-Identifier: Apache-2.0

package ea4

import (
	"strings"
	"testing"
)

func TestFront(t *testing.T) {
	if s := listenLines(true, nil, true); s != "Listen 127.0.0.1:8080\n" {
		t.Error(s)
	}
	if s := listenLines(false, nil, true); s != "Listen 0.0.0.0:80\nListen [::]:80\nListen 0.0.0.0:443 https\nListen [::]:443 https\n" {
		t.Error(s)
	}
	if s := listenLines(false, []string{"192.0.2.1", "2001:db8::1", "x"}, true); s != "Listen 192.0.2.1:80\nListen [2001:db8::1]:80\nListen 192.0.2.1:443 https\nListen [2001:db8::1]:443 https\n" {
		t.Error(s)
	}
	if !strings.Contains(HTTPD, "Listen 127.0.0.1:8080\n") {
		t.Error("the line to replace is gone")
	}
	if s := SiteText(true); !strings.Contains(s, "remoteip") || !strings.Contains(s, "xpanel.d/*") {
		t.Error(s)
	}
	if s := SiteText(false); strings.Contains(s, "remoteip") || !strings.Contains(s, "xpanel-direct.d/*") || !strings.Contains(s, "acme-challenge") {
		t.Error("the address of visitors must not come from a header", s)
	}
}

func TestWays(t *testing.T) {
	c := panelConf{Hostname: "srv.e2e.test", UserPort: 2083, AdminPort: 2087, WebmailPort: 2096}
	a, n := c.apacheWays(), c.nginxWays()
	for _, w := range []string{"https://srv.e2e.test:2083/", "https://srv.e2e.test:2087/", "https://srv.e2e.test:2096/"} {
		if !strings.Contains(a, w) || !strings.Contains(n, w) {
			t.Error("missing", w)
		}
	}
	if strings.Count(DefaultText("srv.e2e.test", "/c", "/k", "2083"), panelWays) != 6 {
		t.Error("the default site takes the addresses of the panel")
	}
}
