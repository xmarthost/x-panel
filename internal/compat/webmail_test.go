// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWebmailApps(t *testing.T) {
	at(t)
	put := func(f, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p(f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg := func(n, name, url string) {
		put(WebReg+"/webmail_"+n+".yaml", "---\ndisplayname: \""+name+"\"\nicon: /3rdparty/"+n+"/a.svg\nurl: "+url+"\n")
	}
	reg("mail1", "Mail One", "/3rdparty/mail1/index.php")
	put(Web+"/mail1/index.php", "<?php")
	if len(WebmailApps()) != 0 {
		t.Error("listed while the compatibility layer is off")
	}
	if err := On(); err != nil {
		t.Fatal(err)
	}
	reg("gone", "Gone", "/3rdparty/gone/index.php")
	reg("up", "Up", "/3rdparty/up/../mail1/index.php")
	reg("rc", "Other", "/3rdparty/roundcube/index.php")
	reg("html", "<b>", "/3rdparty/mail1/index.php")
	l := WebmailApps()
	if len(l) != 1 || l[0] != (WebmailApp{ID: "mail1", Name: "Mail One", Icon: "/3rdparty/mail1/a.svg", URL: "/3rdparty/mail1/index.php"}) {
		t.Errorf("%+v", l)
	}
	if _, ok := WebmailFor("/3rdparty/mail1/api.php"); !ok {
		t.Error("its own page")
	}
	if _, ok := WebmailFor("/3rdparty/mail12/api.php"); ok {
		t.Error("a page of nobody")
	}
}
