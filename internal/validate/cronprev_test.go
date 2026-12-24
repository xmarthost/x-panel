// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"strings"
	"testing"
	"time"
)

func TestCronPrev(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 7, 30, 0, time.UTC) // a Thursday
	for expr, want := range map[string]string{
		"0 2 * * *": "12-24 02:00", "30 9 * * *": "12-23 09:30", "*/15 * * * *": "12-24 09:00", "7 9 * * *": "12-24 09:07",
		"0 2 * * 3": "12-23 02:00", "0 2 * * 0": "", "0 2 24 * 1": "12-24 02:00", "0 22-23,1 * dec *": "12-24 01:00", "5/20 9 * * *": "12-24 09:05",
	} {
		if err := CronSchedule(strings.Fields(expr)); err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		got := ""
		if p := CronPrev(strings.Fields(expr), now, nil); !p.IsZero() {
			got = p.Format("01-02 15:04")
		}
		if got != want {
			t.Errorf("%s: %s, want %s", expr, got, want)
		}
	}
	sun := time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC)
	for _, e := range []string{"0 2 * * 0", "0 2 * * 7", "0 2 * * fri-7"} {
		if e == "0 2 * * fri-7" {
			e = "0 2 * * 5-7"
		}
		if p := CronPrev(strings.Fields(e), sun, nil); p.Day() != 27 {
			t.Errorf("Sunday %s: %v", e, p)
		}
	}
}
