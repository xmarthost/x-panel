package agent

import "testing"

func TestFullBackupName(t *testing.T) {
	for n, want := range map[string]bool{
		"backup-12.24.2026_10-11-12_demo.tar.gz": true,
		"backup-1.2.2026_10-11-12_demo.tar.gz":   true,
		"../backup-1.2.2026_10-11-12_d.tar.gz":   false,
		"backup-1.2.2026_10-11-12_d.tar.gz.sh":   false,
		"backup.tar.gz":                          false,
	} {
		if got := reFullBackup.MatchString(n); got != want {
			t.Errorf("%s: %v", n, got)
		}
	}
}
