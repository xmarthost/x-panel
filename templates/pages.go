// SPDX-License-Identifier: Apache-2.0

package templates

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PagesDir holds the pages the web server shows instead of a website. The
// administrator can change them (Web Template Editor).
var PagesDir = "/var/lib/xpanel/webtemplates"

// Pages are their names, without ".html".
var Pages = []string{"default", "suspended", "bandwidth"}

// Page is a page as it is delivered.
func Page(name string) ([]byte, error) { return fs.ReadFile(FS, "pages/"+name+".html") }

// Source is the file that is edited; the web server sends <name>.html, made
// from it by Fill.
func Source(name string) string { return filepath.Join(PagesDir, name+".tmpl") }

// delivered are the pages of versions without a separate source.
var delivered = map[string]bool{
	"88211af441b3bf1966d25c1fe2a91cd87a0fdc15ebae88b43756b3d5038d296b": true,
	"ce74890e35b386b8e945a7e380519da33345d99aa86baa8759cf34f7fe340ac7": true,
	"6d2ad6bd5d25c8679d2116743d31f03015cebd9dc4f206e20febc509da3e7baa": true,
}

// replaced are earlier forms of the pages, with the marks: nobody changed them.
var replaced = map[string]bool{
	"47c16ec4c9dfd6340a5b431c0d2e9624785bdb9cc087b34ce8eee86dc6fabab1": true,
}

var reContact = regexp.MustCompile(`(?s)\[% IF contact %\](.*?)\[% END %\]`)

// Fill puts the name of the provider and the address of its support page in
// place of the marks. The part between IF contact and END is left out when no
// such address is set (Customization).
func Fill(page []byte, company, contact string) []byte {
	s := string(page)
	if contact == "" {
		s = reContact.ReplaceAllString(s, "")
	} else {
		s = reContact.ReplaceAllString(s, "$1")
	}
	if company == "" {
		company = "your hosting provider"
	}
	return []byte(strings.NewReplacer("[% company %]", html.EscapeString(company), "[% contact %]", html.EscapeString(contact)).Replace(s))
}

// WritePages creates the pages that are missing.
func WritePages() error {
	if err := os.MkdirAll(PagesDir, 0o755); err != nil { // #nosec G301 -- the web server reads it
		return err
	}
	for _, n := range Pages {
		f := Source(n)
		src, err := os.ReadFile(f) // #nosec G304 -- fixed names
		if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && !replaced[fmt.Sprintf("%x", sha256.Sum256(src))] {
			continue
		}
		had := err == nil
		b, err := Page(n)
		if err != nil {
			return err
		}
		served := filepath.Join(PagesDir, n+".html")
		// before the marks there was one file: a changed one stays
		if old, err := os.ReadFile(served); err == nil && !had && !delivered[fmt.Sprintf("%x", sha256.Sum256(old))] { // #nosec G304 -- fixed names
			b = old
		}
		if err := os.WriteFile(f, b, 0o644); err != nil { // #nosec G306 -- the same
			return err
		}
		if err := os.WriteFile(served, Fill(b, "", ""), 0o644); err != nil { // #nosec G306 -- the same
			return err
		}
	}
	// the same page by another name, see ea4.DefaultText
	link := filepath.Join(PagesDir, "default.shtml")
	if _, err := os.Lstat(link); errors.Is(err, fs.ErrNotExist) {
		if err := os.Symlink("default.html", link); err != nil {
			return err
		}
	}
	// the look of the list of files of a folder without a start page
	b, err := fs.ReadFile(FS, "pages/index.css")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(PagesDir, "index.css"), b, 0o644) // #nosec G306 -- the same
}
