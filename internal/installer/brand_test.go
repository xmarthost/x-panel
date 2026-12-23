package installer

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRoundcubeLogos(t *testing.T) {
	got := roundcubeLogos()
	for _, k := range []string{"'login' => 'data:image/svg+xml;base64,", "'*' => 'data:", "'[favicon]' => 'data:"} {
		if !strings.Contains(got, k) {
			t.Errorf("missing %q", k)
		}
	}
	// the embedded copies are the published logo
	for f, b := range map[string][]byte{"logo.svg": brandLogo, "icon.svg": brandIcon} {
		if want, err := os.ReadFile("../../docs/assets/" + f); err != nil || !bytes.Equal(want, b) {
			t.Errorf("%s differs from docs/assets (%v)", f, err)
		}
	}
}
