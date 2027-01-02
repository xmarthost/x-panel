// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"os/exec"
	"strings"
	"testing"
)

func TestParseScan(t *testing.T) {
	in := ParseScan("Password: \nXPHOST srv.e2e.test\nXPVER 11.138.0.46\nXPUSERS\nalice:DNS=Alice.e2e.test\nalice:DNS1=shop.e2e.test\nalice:PLAN=Gold Plan\nalice:OWNER=root\nalice:IP=192.0.2.4\n" +
		"bob:DNS=bob.e2e.test\nroot:DNS=x\n" + `XPACCT {"data":{"acct":[{"user":"alice","diskused":"2.5G","suspended":1},{"user":"bob","diskused":"none","suspended":false}]},"metadata":{"result":1}}` + "\n" +
		`XPPKG {"data":{"pkg":[{"name":"Gold Plan","QUOTA":"1024","MAXSQL":"unlimited","LANG":null}]}}` + "\n" + `XPHULKwhite {"data":{"ips_in_list":{"198.51.100.1":"me"}}}` + "\n" +
		"XPSQL mysql  Ver 15.1 Distrib 10.11.8-MariaDB\nXPEA ea-php83 8.3.14\nXPEA evil x\nXPEND\n")
	if in.Host != "srv.e2e.test" || in.Version != "138.0.46" || len(in.Accounts) != 2 || len(in.EA) != 1 || in.Hulk["white"]["198.51.100.1"] != "me" {
		t.Fatalf("%+v", in)
	}
	a := in.Accounts[0]
	if a.Domain != "alice.e2e.test" || len(a.Domains) != 1 || a.Plan != "Gold Plan" || a.IP != "192.0.2.4" || a.DiskMB != 2560 || !a.Suspended || in.Accounts[1].DiskMB != 0 || in.Accounts[1].Suspended {
		t.Errorf("%+v", in.Accounts)
	}
	if p := in.Packages[0]; p["QUOTA"] != "1024" || p["LANG"] != "" {
		t.Errorf("%v", p)
	}
	for s, n := range map[string]int64{"512K": 1, "794M": 794, "1T": 1 << 20, "": -1, "x": -1} {
		if got := sizeMB(s); got != n {
			t.Errorf("%q: %d", s, got)
		}
	}
}

func TestPackCommand(t *testing.T) {
	c, err := PackCommand("alice", PackOptions{SkipHome: true, LowPriority: true})
	if err != nil || !strings.Contains(c, "--skiphomedir alice") || !strings.Contains(c, "nice -n 19 /scripts/pkgacct") {
		t.Fatal(c, err)
	}
	if _, err := PackCommand("a;b", PackOptions{}); err == nil {
		t.Error("accepted")
	}
	out := "x\nXPDIR /home/xpanel-xfer.Ab12Cd34\nlog\nXPSUM 123 " + strings.Repeat("a", 64) + "\n"
	if n, sum := PackSum(out); n != 123 || len(sum) != 64 || PackDir(out) != "/home/xpanel-xfer.Ab12Cd34" {
		t.Error(n, sum)
	}
	for _, c := range []string{c, ScanCommand, AsRoot("sudo", c), AsRoot("su", "echo 'it''s'")} {
		if b, err := exec.Command("sh", "-n", "-c", c).CombinedOutput(); err != nil {
			t.Errorf("%s: %s", err, b)
		}
	}
	if b, err := exec.Command("sh", "-c", strings.Replace(AsRoot("su", `printf %s "it's '$((1+1))'"`), "su root -s /bin/sh", "sh", 1)).Output(); err != nil || string(b) != "it's '2'" {
		t.Errorf("quotes: %q %v", b, err)
	}
}
