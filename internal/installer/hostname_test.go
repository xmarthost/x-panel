// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostnameInUse(t *testing.T) {
	f := filepath.Join(t.TempDir(), "api.json")
	if h := hostnameInUse(f, "old.e2e.test"); h != "old.e2e.test" {
		t.Error("without a configuration:", h)
	}
	for in, want := range map[string]string{`{"hostname":"new.e2e.test"}`: "new.e2e.test", `{"hostname":""}`: "old.e2e.test", `{`: "old.e2e.test"} {
		if err := os.WriteFile(f, []byte(in), 0o600); err != nil {
			t.Fatal(err)
		}
		if h := hostnameInUse(f, "old.e2e.test"); h != want {
			t.Errorf("%s: %s", in, h)
		}
	}
}
