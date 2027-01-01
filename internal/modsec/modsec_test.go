// SPDX-License-Identifier: Apache-2.0

package modsec

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	if id, err := RuleID("# note\nSecRule ARGS \"@contains bad\" \\\n  \"id:'1001',phase:2,deny,chain\"\n  SecRule ARGS:a \"x\""); err != nil || id != 1001 {
		t.Fatal(id, err)
	}
	for _, bad := range []string{"", "LoadModule x y", "SecRule ARGS \"x\" \"deny\"", "SecRule ARGS x \"id:1,exec:/bin/sh\"", "SecRule ARGS x \"id:1\"\nSecRule ARGS y \"id:2\"",
		"SecRule ARGS \"@pmFromFile /etc/shadow\" \"id:1\"", "SecRuleEngine Off", "SecRule FILES_TMPNAMES \"@inspectFile /tmp/x\" \"id:3\"", "SecRule A b \"id:1\" \\\n\nInclude /etc/passwd"} {
		if _, err := RuleID(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	l := List("SecRule ARGS \"@rx a\" \\\n \"id:942100,phase:2,msg:'SQL it\\'s'\"\nSecMarker X")
	if len(l) != 1 || l[0].ID != 942100 || l[0].Msg != "SQL it's" {
		t.Fatal(l)
	}
}

func TestRender(t *testing.T) {
	s := Default()
	s.Rules = []Rule{{Text: "SecRule ARGS x \"id:7,deny\"", On: true}, {Text: "SecRule ARGS y \"id:8,deny\""}}
	s.Vendors[0].Off = []string{"REQUEST-942-APPLICATION-ATTACK-SQLI.conf", "REQUEST-901-INITIALIZATION.conf"}
	s.Vendors = append(s.Vendors, Vendor{ID: "ACME", On: true, Off: []string{"b.conf"}})
	s.Disabled = []int{5, 5}
	if err := s.Clean(); err != nil {
		t.Fatal(err)
	}
	out := s.Render("/v", map[string][]string{"ACME": {"rules/z.conf", "b.conf", "a.conf", "x.data"}})
	for _, w := range []string{`"942000-942999"`, "Include \"/v/ACME/a.conf\"\nInclude \"/v/ACME/rules/z.conf\"", "SecRuleRemoveById 5\n", "id:7"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
	for _, w := range []string{"901000", "id:8", "b.conf", "x.data"} {
		if strings.Contains(out, w) {
			t.Errorf("%q in\n%s", w, out)
		}
	}
}

func TestVendor(t *testing.T) {
	pack := func(files map[string]string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for n, c := range files {
			w, _ := z.Create(n)
			_, _ = w.Write([]byte(c))
		}
		_ = z.Close()
		return b.Bytes()
	}
	good := pack(map[string]string{"ACME/rules/1.conf": "SecRule ARGS \"@pmFromFile w.data\" \"id:1,deny\"\n", "ACME/rules/w.data": "x\n", "ACME/README.md": "hi"})
	h := sha512.Sum512(good)
	text := fmt.Sprintf("---\n2.9.0:\n  distribution: old\n  url: https://a.example/old.zip\n  MD5: x\n2.9.10:\n  distribution: new\n  url: http://a.example/new.zip\n  SHA512: %s\n3.0.0:\n  distribution: next\n  url: https://a.example/3.zip\nattributes:\n  name: 'Acme rules'\n  description: Good: rules\n  vendor_url: https://a.example/\n", hex.EncodeToString(h[:]))
	id, err := MetaID("https://a.example/x/meta_ACME.yaml")
	if err != nil || id != "ACME" {
		t.Fatal(id, err)
	}
	for _, bad := range []string{"http://a.example/meta_ACME.yaml", "https://a.example/other.yaml", "https://a.example/meta_../x.yaml", "https://a.example/meta_OWASP_CRS.yaml"} {
		if _, err := MetaID(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
	m, err := ParseMeta(id, text, "2.9.12")
	if err != nil || m.Dist != "new" || m.Name != "Acme rules" || m.Desc != "Good: rules" {
		t.Fatalf("%+v %v", m, err)
	}
	if _, err := ParseMeta(id, text, "2.8.0"); err == nil {
		t.Fatal("no entry fits")
	}
	f, err := m.Unpack(good)
	if err != nil || len(f) != 2 || f["rules/w.data"] != "x\n" {
		t.Fatal(f, err)
	}
	if _, err := m.Unpack(append(good, 0)); err == nil {
		t.Fatal("wrong checksum accepted")
	}
	if err := CheckFiles(map[string]string{"a.conf": "LoadModule evil evil.so"}); err == nil {
		t.Fatal("directive accepted")
	}
}

// LiteSpeed: longer numbers, logdata, no Action line, rules with line breaks.
func TestParseAuditLiteSpeed(t *testing.T) {
	log := "--03d1a160c2ba6aeb-A--\n[01/Jan/2027:14:58:28 +0100] WOCgdv-njoK2hpNB6@dDUNnG 192.0.2.9 36372 * 80\n--03d1a160c2ba6aeb-B--\nPOST /x HTTP/1.1\nHost: a.test\n\n--03d1a160c2ba6aeb-F--\nHTTP/1.1 200 OK\n\n--03d1a160c2ba6aeb-H--\n" +
		"Message: Detected 200 (phase 1). Test 'ARGS' against '@rx (?:a\nb)' is true. [file \"/r.conf\"] [line \"773\"] [id \"920350\"] [msg \"Host\"] [logdata \"192.0.2.1\"] [severity \"WARNING\"]\n\n--03d1a160c2ba6aeb-C--\na=1\n--0000000000000000-H--\n--03d1a160c2ba6aeb-Z--\n\n" +
		"--2044de78d06934d5-A--\n[01/Jan/2027:14:58:29 +0100] x 192.0.2.9 1 * 80\n--2044de78d06934d5-H--\nMessage: Access denied with code 403 (phase 2). Test 'TX:S' against '@ge 5' is true. [id \"949110\"] [msg \"Score\"]\n--2044de78d06934d5-Z--\n"
	h := ParseAudit(log, 10)
	if len(h) != 2 || !h[0].Blocked || h[1].Blocked || h[1].Rule != 920350 || h[1].Line != 773 || h[1].File != "/r.conf" || h[1].Data != "192.0.2.1" || h[1].Status != 200 || h[1].IP != "192.0.2.9" ||
		h[1].Action != "Detected 200 (phase 1)" || h[1].Why != "Test 'ARGS' against '@rx (?:a\nb)' is true." {
		t.Fatalf("%+v", h)
	}
}

func TestParseAudit(t *testing.T) {
	log := "tail of an old entry\n--aaaaaaaa-H--\nMessage: x [id \"1\"]\n--aaaaaaaa-Z--\n\n--0fed0001-A--\n[24/Dec/2026:02:42:52.000275 +0000] uid 192.0.2.9 1 127.0.0.1 8080\n--0fed0001-B--\nGET /?id=1 HTTP/1.1\nHost: a.test\n\n--0fed0001-F--\nHTTP/1.1 403 Forbidden\n--0fed0001-H--\n" +
		"Message: Warning. [file \"/x\"] [id \"942100\"] [msg \"SQL \\\"q\\\"\"] [severity \"CRITICAL\"]\nMessage: Access denied with code 403 (phase 2). [id \"949110\"] [msg \"Score\"]\nAction: Intercepted (phase 2)\n--0fed0001-Z--\n"
	h := ParseAudit(log, 10)
	if len(h) != 2 || h[1].Rule != 942100 || h[1].Msg != `SQL "q"` || h[1].IP != "192.0.2.9" || h[1].Host != "a.test" || h[0].Status != 403 || !h[1].Blocked || h[1].Time == 0 {
		t.Fatalf("%+v", h)
	}
}
