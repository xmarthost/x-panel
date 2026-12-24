// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

func TestSRS(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	s := srs{[]byte("0123456789abcdef0123456789abcdef"), "server.e2e.test", func() time.Time { return now }}
	one := s.forward("Ann=x@shop.test")
	if !strings.HasPrefix(one, "SRS0=") || !strings.HasSuffix(one, "=shop.test=Ann=x@server.e2e.test") {
		t.Fatal(one)
	}
	if got := s.back(one); got != "Ann=x@shop.test" {
		t.Fatalf("back = %q", got)
	}
	if got := s.back(strings.Replace(one, "Ann", "Eve", 1)); got != "" {
		t.Fatalf("a forged address led to %q", got)
	}
	other := srs{[]byte("another-key-another-key-another!"), "second.test", s.now}
	two := other.forward(one)
	if !strings.HasPrefix(two, "SRS1=") || other.back(two) != one {
		t.Fatalf("second server: %q -> %q, want %q", two, other.back(two), one)
	}
	third := srs{[]byte("third-key-third-key-third-key-3!"), "third.test", s.now}
	if x := third.forward(two); third.back(x) != one {
		t.Fatalf("third server: %q -> %q", x, third.back(x))
	}
	s.now = func() time.Time { return now.Add((srsDays + 1) * 24 * time.Hour) }
	if got := s.back(one); got != "" {
		t.Fatalf("an old address still leads to %q", got)
	}
	for _, x := range []string{"", "@", "SRS0=@server.e2e.test", "SRS0=a=b=c=d@server.e2e.test", "info@server.e2e.test"} {
		if s.back(x) != "" {
			t.Errorf("%q", x)
		}
	}
}

func TestNetstring(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("11:forward a@b,4:back,"))
	for _, want := range []string{"forward a@b", "back"} {
		if got, err := readNetstring(r); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	for _, bad := range []string{":x,", "99999999:x,", "3:abcd", "x", "5:abc,"} {
		if _, err := readNetstring(bufio.NewReader(strings.NewReader(bad))); err == nil {
			t.Errorf("%q", bad)
		}
	}
}
