// SPDX-License-Identifier: Apache-2.0

package modsec

import (
	"archive/zip"
	"bytes"
	"crypto/md5" //nolint:gosec // the format of the vendors; SHA-512 is used when it is there
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Meta is what a description file says about a rule set.
type Meta struct {
	ID, Name, Desc, Site string
	Dist, URL            string
	MD5, SHA512          string
}

var (
	reMeta = regexp.MustCompile(`^meta_([A-Za-z0-9_-]{1,60})\.ya?ml$`)
	reDist = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,120}$`)
)

// MetaID takes the vendor id from the address of the description file: .../meta_<id>.yaml over https.
func MetaID(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(raw) > 1000 {
		return "", fmt.Errorf("an https address is needed")
	}
	m := reMeta.FindStringSubmatch(path.Base(u.Path))
	if m == nil || m[1] == CRS {
		return "", fmt.Errorf("the file has to be named meta_<vendor>.yaml")
	}
	return m[1], nil
}

func scalar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// ParseMeta reads the two-level description file and picks the entry for a ModSecurity version.
func ParseMeta(id, text, version string) (Meta, error) {
	secs := map[string]map[string]string{}
	var cur map[string]string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if t == "" || t == "---" || t == "..." || t[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		k = scalar(k)
		if l[0] != ' ' && l[0] != '\t' {
			cur = map[string]string{}
			secs[k] = cur
		} else if cur != nil {
			cur[k] = scalar(v)
		}
	}
	at := secs["attributes"]
	if at == nil {
		return Meta{}, fmt.Errorf("not a description of a rule set")
	}
	best := ""
	for k := range secs {
		if k != "attributes" && cmpVer(k, version) <= 0 && (best == "" || cmpVer(k, best) > 0) {
			best = k
		}
	}
	if best == "" {
		return Meta{}, fmt.Errorf("no rules for ModSecurity %s", version)
	}
	e := secs[best]
	m := Meta{ID: id, Name: clip(at["name"], 120), Desc: clip(at["description"], 500), Dist: e["distribution"], URL: e["url"], MD5: strings.ToLower(e["MD5"]), SHA512: strings.ToLower(e["SHA512"])}
	if u, err := url.Parse(at["vendor_url"]); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		m.Site = clip(u.String(), 500)
	}
	if m.Name == "" {
		m.Name = id
	}
	u, err := url.Parse(m.URL)
	// without SHA-512 only the encrypted connection vouches for the archive
	if err != nil || u.Host == "" || !(u.Scheme == "https" || u.Scheme == "http" && m.SHA512 != "") || !reDist.MatchString(m.Dist) {
		return Meta{}, fmt.Errorf("no usable archive for ModSecurity %s", version)
	}
	return m, nil
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func cmpVer(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		p, q := 0, 0
		if i < len(x) {
			p, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			q, _ = strconv.Atoi(y[i])
		}
		if p != q {
			return p - q
		}
	}
	return 0
}

// Unpack verifies an archive and returns its rule and data files.
func (m Meta) Unpack(b []byte) (map[string]string, error) {
	switch {
	case m.SHA512 != "":
		if h := sha512.Sum512(b); hex.EncodeToString(h[:]) != m.SHA512 {
			return nil, fmt.Errorf("the checksum of the archive is wrong")
		}
	case m.MD5 != "":
		if h := md5.Sum(b); hex.EncodeToString(h[:]) != m.MD5 { //nolint:gosec
			return nil, fmt.Errorf("the checksum of the archive is wrong")
		}
	default:
		return nil, fmt.Errorf("the archive has no checksum")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	total := 0
	for _, f := range z.File {
		n := strings.TrimPrefix(path.Clean(f.Name), m.ID+"/")
		if !f.Mode().IsRegular() || !Wanted(n) {
			continue
		}
		if !ValidFile(n) {
			return nil, fmt.Errorf("file name %.60q", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		c, err := io.ReadAll(io.LimitReader(r, MaxTotal+1))
		_ = r.Close()
		if err != nil {
			return nil, err
		}
		if total += len(c); total > MaxTotal || len(out) >= MaxFiles {
			return nil, fmt.Errorf("the archive is too large")
		}
		out[n] = string(c)
	}
	if err := CheckFiles(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Limits of a rule set.
const (
	MaxTotal = 12 << 20
	MaxFiles = 500
)

// Wanted reports whether a file of an archive is needed.
func Wanted(n string) bool {
	return strings.HasSuffix(n, ".conf") || strings.HasSuffix(n, ".data") || strings.HasSuffix(n, ".mapping")
}

// CheckFiles checks an unpacked rule set.
func CheckFiles(files map[string]string) error {
	n, total := 0, 0
	for f, text := range files {
		if !ValidFile(f) || !Wanted(f) {
			return fmt.Errorf("file name %.60q", f)
		}
		total += len(text)
		if strings.HasSuffix(f, ".conf") {
			n++
			if err := Check(text, true); err != nil {
				return fmt.Errorf("%s: %w", f, err)
			}
		}
	}
	if n == 0 {
		return fmt.Errorf("the archive holds no rules")
	}
	if total > MaxTotal || len(files) > MaxFiles {
		return fmt.Errorf("the archive is too large")
	}
	return nil
}
