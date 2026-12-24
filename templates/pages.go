// SPDX-License-Identifier: Apache-2.0

package templates

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// PagesDir holds the pages the web server shows instead of a website. The
// administrator can change them (Web Template Editor).
var PagesDir = "/var/lib/xpanel/webtemplates"

// Pages are their names, without ".html".
var Pages = []string{"default", "suspended", "bandwidth"}

// Page is a page as it is delivered.
func Page(name string) ([]byte, error) { return fs.ReadFile(FS, "pages/"+name+".html") }

// WritePages creates the pages that are missing.
func WritePages() error {
	if err := os.MkdirAll(PagesDir, 0o755); err != nil { // #nosec G301 -- the web server reads it
		return err
	}
	for _, n := range Pages {
		f := filepath.Join(PagesDir, n+".html")
		if _, err := os.Stat(f); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		b, err := Page(n)
		if err != nil {
			return err
		}
		if err := os.WriteFile(f, b, 0o644); err != nil { // #nosec G306 -- the same
			return err
		}
	}
	return nil
}
