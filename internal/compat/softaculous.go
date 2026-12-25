// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Softaculous brings one entry for accounts. Its applications come from the list it
// installs next to its page, most wanted first, with the pictures of its own server.

const (
	softDir   = Theme + "/softaculous"
	softEntry = ThemePath + "/softaculous/index.live.php"
	softIcons = "https://images.softaculous.com/top15/70/"
	softMost  = 15
)

var (
	reOwnFrame = regexp.MustCompile(`(?i)^(softaculous|(soft)?backuply|sitepad|webuzo)`)
	reSoftID   = regexp.MustCompile(`^[0-9]{1,6}$`)
	reSoftName = regexp.MustCompile(`^[a-z0-9_]{1,30}$`)

	softMu   sync.Mutex
	softTime time.Time
	softList []App
)

// OwnFrame: an administration plugin with a frame and a way back of its own.
func OwnFrame(name string) bool { return reOwnFrame.MatchString(name) }

func softApps() []App {
	if _, err := os.Stat(p(softDir) + "/index.live.php"); err != nil {
		return nil
	}
	out := []App{{Name: "softaculous-wordpress", Service: "cpaneld", Title: "WordPress Manager by Softaculous", Entry: softEntry + "?act=wordpress", Full: true, Side: true}}
	f := p(softDir) + "/scripts.ser"
	fi, err := os.Stat(f)
	if err != nil || fi.Size() > 16<<20 {
		return out
	}
	softMu.Lock()
	defer softMu.Unlock()
	if !fi.ModTime().Equal(softTime) {
		b, err := os.ReadFile(f)
		if err != nil {
			return out
		}
		softList, softTime = parseSoft(b), fi.ModTime()
	}
	return append(out, softList...)
}

func parseSoft(b []byte) []App {
	out := []App{}
	d := phpData{b: b}
	v, err := d.value(0)
	top, ok := v.([]phpPair)
	if err != nil || !ok {
		return out
	}
	for _, x := range top {
		m := map[string]string{}
		l, _ := x.val.([]phpPair)
		for _, kv := range l {
			if s, ok := kv.val.(string); ok {
				m[kv.key] = s
			}
		}
		if m["parent"] != "0" || m["type"] != "php" || !reSoftID.MatchString(m["sid"]) || !reSoftName.MatchString(m["softname"]) || m["name"] == "" || len(m["name"]) > 60 {
			continue
		}
		out = append(out, App{Name: "softaculous-" + m["sid"], Service: "cpaneld", Title: m["name"], Entry: softEntry + "?act=software&soft=" + m["sid"],
			Icon: softIcons + m["softname"] + ".png", Group: "soft_div", Full: true})
		if len(out) == softMost {
			break
		}
	}
	return out
}

// phpData reads what PHP's serialize() writes: numbers, texts and arrays, no objects.
type phpData struct {
	b []byte
	i int
}

type phpPair struct {
	key string
	val any
}

var errPHPData = errors.New("not serialized data")

func (d *phpData) until(c byte) (string, error) {
	for j := d.i; j < len(d.b); j++ {
		if d.b[j] == c {
			s := string(d.b[d.i:j])
			d.i = j + 1
			return s, nil
		}
	}
	return "", errPHPData
}

func (d *phpData) size() (int, error) {
	s, err := d.until(':')
	n, e := strconv.Atoi(s)
	if err != nil || e != nil || n < 0 || n > len(d.b)-d.i {
		return 0, errPHPData
	}
	return n, nil
}

func (d *phpData) value(depth int) (any, error) {
	if depth > 20 || d.i+2 > len(d.b) {
		return nil, errPHPData
	}
	c := d.b[d.i]
	d.i += 2
	switch c {
	case 'N':
		return nil, nil
	case 'i', 'b', 'd':
		return d.until(';')
	case 's':
		n, err := d.size()
		if err != nil || d.i+n+3 > len(d.b) {
			return nil, errPHPData
		}
		s := string(d.b[d.i+1 : d.i+1+n])
		d.i += n + 3
		return strings.ToValidUTF8(s, ""), nil
	case 'a':
		n, err := d.size()
		if err != nil {
			return nil, err
		}
		d.i++
		out := []phpPair{}
		for range n {
			k, err := d.value(depth + 1)
			if err != nil {
				return nil, err
			}
			v, err := d.value(depth + 1)
			if err != nil {
				return nil, err
			}
			ks, _ := k.(string)
			out = append(out, phpPair{ks, v})
		}
		d.i++
		return out, nil
	}
	return nil, errPHPData
}
