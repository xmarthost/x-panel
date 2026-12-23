package installer

import (
	"fmt"
	"testing"
)

func TestParseHomeMounts(t *testing.T) {
	got := fmt.Sprint(parseHomeMounts("/dev/a / xfs rw 0 0\n/dev/b /home ext4 rw 0 0\n/dev/c /home2 xfs rw 0 0\n/dev/d /home10 ext4 rw 0 0\n/dev/e /home2/x ext4 rw 0 0\n/dev/f /homes ext4 rw 0 0\n"))
	if want := "[[/home2 xfs] [/home10 ext4]]"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
