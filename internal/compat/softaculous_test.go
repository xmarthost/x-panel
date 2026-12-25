// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"fmt"
	"testing"
)

func ser(kv ...string) string {
	s := fmt.Sprintf("a:%d:{", len(kv)/2)
	for _, x := range kv {
		s += fmt.Sprintf("s:%d:%q;", len(x), x)
	}
	return s + "}"
}

func TestSoftApps(t *testing.T) {
	a := ser("sid", "26", "parent", "0", "name", "WordPress", "softname", "wp", "type", "php")
	b := ser("sid", "27", "parent", "26", "name", "Child", "softname", "ch", "type", "php")
	c := ser("sid", "1x", "parent", "0", "name", "Bad", "softname", "../x", "type", "php")
	ok := "a:3:{i:26;" + a + "i:27;" + b + "i:28;" + c + "}"
	l := parseSoft([]byte(ok))
	if len(l) != 1 || l[0].Title != "WordPress" || l[0].Icon != softIcons+"wp.png" || l[0].Entry != softEntry+"?act=software&soft=26" || !l[0].Full {
		t.Fatalf("%+v", l)
	}
	for i := range ok { // a file cut anywhere must not end the program
		parseSoft([]byte(ok[:i]))
	}
	for _, s := range []string{"s:99999999999:x", "a:5:{", "s:-1:", "O:1:x"} {
		if len(parseSoft([]byte(s))) != 0 {
			t.Error(s)
		}
	}
	if !OwnFrame("softaculous") || !OwnFrame("softbackuply") || OwnFrame("lsws") {
		t.Error("OwnFrame")
	}
}
