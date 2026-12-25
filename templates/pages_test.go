// SPDX-License-Identifier: Apache-2.0

package templates

import (
	"strings"
	"testing"
)

func TestFillPages(t *testing.T) {
	for _, n := range Pages {
		b, err := Page(n)
		if err != nil {
			t.Fatal(err)
		}
		plain, full := string(Fill(b, "", "")), string(Fill(b, "A <b> & Co", "https://help.test/?a=1&b=2"))
		if strings.Contains(plain, "[%") || strings.Contains(full, "[%") {
			t.Errorf("%s: a mark is left", n)
		}
		if strings.Contains(plain, "<a href") || !strings.Contains(full, `href="https://help.test/?a=1&amp;b=2"`) {
			t.Errorf("%s: link to the support page", n)
		}
		if strings.Contains(full, "A <b>") {
			t.Errorf("%s: the name is not escaped", n)
		}
	}
}
