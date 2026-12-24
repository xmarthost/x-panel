package installer

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

func TestLiveOutput(t *testing.T) {
	var screen, log bytes.Buffer
	in := &Installer{out: &screen, log: &log, S: &State{}}
	if err := in.sh(context.Background(), "sh", "-c", `printf 'Installing: nginx 1/3\r\n=====\nThe pass%s is %s1\nlast' word x`); err != nil {
		t.Fatal(err)
	}
	s := screen.String()
	for _, w := range []string{"  Installing: nginx 1/3\n", "  last\n"} {
		if !strings.Contains(s, w) {
			t.Errorf("%q is not on the screen:\n%s", w, s)
		}
	}
	if strings.Contains(s, "is x1") || strings.Contains(s, "]   =====") || !strings.Contains(log.String(), "is x1") {
		t.Errorf("screen:\n%s\nlog:\n%s", s, log.String())
	}
	screen.Reset()
	in.O.Quiet = true
	_ = in.sh(context.Background(), "echo", "hello")
	if screen.Len() != 0 {
		t.Errorf("--quiet printed %s", screen.String())
	}
	in.out = io.Discard
}

func TestSELinuxContexts(t *testing.T) {
	want := []FContext{{"a_t", "/srv/a(/.*)?"}, {"b_t", `/etc/b\.db`}, {"c_t", "/srv/c"}}
	todo := missingContexts(want, "/srv/a(/.*)?    all files    system_u:object_r:a_t:s0 \n/srv/c   all files   system_u:object_r:old_t:s0\n\nSELinux Local fcontext Equivalence\n\n/home2 = /home\n")
	if got := contextImport(todo); got != "fcontext -a -t b_t '/etc/b\\.db'\nfcontext -a -t c_t '/srv/c'\n" {
		t.Errorf("%s", got)
	}
	if got := strings.Join(missingPorts([]string{"2083", "8080", "2087"}, "http_port_t    tcp   2087, 2083\nother_t   tcp   8080\n"), " "); got != "8080" {
		t.Errorf("ports: %s", got)
	}
}

func TestWatchesFor(t *testing.T) {
	for kb, want := range map[int]int{1 << 20: 65536, 4 << 20: 167772, 64 << 20: 1 << 20} {
		if got := watchesFor(kb); got != want {
			t.Errorf("%d kB: %d", kb, got)
		}
	}
}
