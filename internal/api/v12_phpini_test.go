package api

import (
	"strings"
	"testing"
)

func TestMergeINI(t *testing.T) {
	in := "; mine\nmemory_limit = 64M\r\nauto_prepend_file = x.php\nmemory_limit=32M\ndisplay_errors = On ; note\n"
	if g := parseINI(in); g["memory_limit"] != "32M" || g["display_errors"] != "On" || len(g) != 2 {
		t.Errorf("parse: %v", g)
	}
	out := mergeINI(in, map[string]string{"memory_limit": "256M", "post_max_size": "80M"})
	for _, w := range []string{"; mine\n", "memory_limit = 256M\n", "auto_prepend_file = x.php\n", "post_max_size = 80M\n"} {
		if strings.Count(out, w) != 1 {
			t.Errorf("%q not once in %q", w, out)
		}
	}
	if strings.Contains(out, "display_errors") || strings.Contains(out, "32M") {
		t.Errorf("removed setting still there: %q", out)
	}
	if out := mergeINI("", map[string]string{"log_errors": "Off"}); out != userINIMarker+"\nlog_errors = Off\n" {
		t.Errorf("new file: %q", out)
	}
}
