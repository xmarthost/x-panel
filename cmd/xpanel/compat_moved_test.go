// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/url"
	"testing"
)

// The calls are those a WHM server makes after "Live Transfer".
func TestCompatMoved(t *testing.T) {
	var fn string
	var in url.Values
	ask := func(f string, v url.Values) (map[string]any, error) { fn, in = f, v; return map[string]any{}, nil }
	if c := compatMoved("xferpoint", []string{"alice", "-1", "198.51.100.7", "a.test", "ns1.new.test", "ns2.new.test"}, ask); c != 0 || fn != "xpanel_point" ||
		in.Get("ip") != "198.51.100.7" || in.Get("from") != "" || in.Get("ns") != "ns1.new.test ns2.new.test" {
		t.Errorf("xferpoint: %d %s %v", c, fn, in)
	}
	if c := compatMoved("xfertool", []string{"--setupmaildest", "alice", "secondary"}, ask); c != 0 || fn != "xpanel_maildest" || in.Get("mode") != "secondary" {
		t.Errorf("setupmaildest: %d %s %v", c, fn, in)
	}
	if c := compatMoved("xfertool", []string{"--disallowlogins", "alice"}, ask); c != 0 || fn != "xpanel_logins" || in.Get("off") != "1" {
		t.Errorf("disallowlogins: %d %s %v", c, fn, in)
	}
	fn = ""
	if c := compatMoved("xfertool", []string{"--unknown", "alice"}, ask); c == 0 || fn != "" {
		t.Errorf("an unknown option did something: %d %s", c, fn)
	}
}
