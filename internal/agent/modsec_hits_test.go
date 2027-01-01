// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// The hits go on in the last rotated file; packed ones are left out.
func TestModSecHitsRotated(t *testing.T) {
	old := wafPrefix
	wafPrefix = t.TempDir()
	defer func() { wafPrefix = old }()
	l := wafPrefix + "/var/log/apache2/modsec_audit.log"
	if err := os.MkdirAll(filepath.Dir(l), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, rule := range map[string]int{"": 3, ".1": 2, ".2.gz": 1} {
		s := fmt.Sprintf("--0fed0001-A--\n[01/Jan/2027:10:00:0%d +0000] x 192.0.2.9 1 * 80\n--0fed0001-H--\nMessage: Warning. x [id \"%d\"]\n--0fed0001-Z--\n", rule, rule)
		if err := os.WriteFile(l+name, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := (&Agent{}).modsecHits(t.Context(), rpc.ModSecHitsParams{Limit: 10})
	if err != nil || len(r.Hits) != 2 || r.Hits[0].Rule != 3 || r.Hits[1].Rule != 2 {
		t.Fatalf("%+v %v", r, err)
	}
}
