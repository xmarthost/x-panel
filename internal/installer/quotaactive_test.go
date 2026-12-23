// SPDX-License-Identifier: Apache-2.0

package installer

import "testing"

func TestParseQuotaActive(t *testing.T) {
	m := "/dev/sda4 / xfs rw,seclabel,attr2,usrquota 0 0\n/dev/sdb1 /home2 xfs rw,noquota 0 0\n/dev/loop0 /home3 xfs rw,uquota 0 0\n"
	for mnt, want := range map[string]bool{"/": true, "/home2": false, "/home3": true, "/none": false} {
		if got := parseQuotaActive(m, mnt); got != want {
			t.Errorf("%s: %v, want %v", mnt, got, want)
		}
	}
}
