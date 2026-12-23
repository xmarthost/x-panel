// SPDX-License-Identifier: Apache-2.0

package agent

import "testing"

func TestLockFTPLines(t *testing.T) {
	in := "a@x.test:$6$h:1500:1500::/home/a/./::::::\nb@y.test:$6$k:1501:1501::/home/b/./::::::\n"
	out, ch := lockFTPLines(in, 1500, true)
	if want := "a@x.test:!$6$h:1500:1500::/home/a/./::::::\nb@y.test:$6$k:1501:1501::/home/b/./::::::\n"; !ch || out != want {
		t.Fatalf("lock: %v %q", ch, out)
	}
	if _, ch := lockFTPLines(out, 1500, true); ch {
		t.Fatal("a second lock must change nothing")
	}
	if back, ch := lockFTPLines(out, 1500, false); !ch || back != in {
		t.Fatalf("unlock: %v %q", ch, back)
	}
}

func TestParseFTPWho(t *testing.T) {
	l := parseFTPWho("4021|bob@x.test|75| DL |/a\\|b.zip|192.0.2.7|192.0.2.1|21|10|20|50|3\n\nnonsense\n4022|bob|5|IDLE||192.0.2.8|192.0.2.1|21|0|0|0|0\n")
	if len(l) != 2 || l[0].PID != 4021 || l[0].Login != "bob@x.test" || l[0].Seconds != 75 || l[0].State != "DL" || l[0].File != "/a|b.zip" || l[0].Peer != "192.0.2.7" || l[1].State != "IDLE" {
		t.Fatalf("%+v", l)
	}
}
