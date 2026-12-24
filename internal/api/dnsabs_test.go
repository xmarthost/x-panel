package api

import (
	"context"
	"testing"
	"time"
)

func TestAbsName(t *testing.T) {
	for in, want := range map[string]string{"a.e2e.test": "a.e2e.test.", "a.e2e.test.": "a.e2e.test.", "192.0.2.1": "192.0.2.1", "2001:db8::1": "2001:db8::1", "": "", "localhost": "localhost"} {
		if got := absName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if a, err := devxNetResolver.LookupHost(ctx, "localhost"); err != nil || len(a) == 0 {
		t.Errorf("names of /etc/hosts: %v %v", a, err)
	}
}
