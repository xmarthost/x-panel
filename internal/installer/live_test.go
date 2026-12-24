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
