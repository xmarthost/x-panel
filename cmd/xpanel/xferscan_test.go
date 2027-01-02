package main

import "testing"

func TestQuotaUse(t *testing.T) {
	kb, files := quotaUse(`*** Report for user quotas on device /dev/vda1
Block grace time: 7days; Inode grace time: 7days
                        Block limits                File limits
User            used    soft    hard  grace    used  soft  hard  grace
----------------------------------------------------------------------
root      --  900000       0       0      0   80000     0     0      0
alice     +-   10240   10000   10000 1700000    365     0     0      0

*** Report for user quotas on device /dev/vdb1
alice     --      10       0       0      0       5     0     0      0
`)
	if kb["alice"] != 10250 || files["alice"] != 370 || kb["root"] != 900000 || len(kb) != 2 {
		t.Fatal(kb, files)
	}
}
