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
