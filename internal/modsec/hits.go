// SPDX-License-Identifier: Apache-2.0

package modsec

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Hit is a rule that matched a request.
type Hit struct {
	Time     int64  `json:"time"`
	Host     string `json:"host"`
	IP       string `json:"ip"`
	Request  string `json:"request"`
	Status   int    `json:"status"`
	Rule     int    `json:"rule"`
	Msg      string `json:"msg"`
	Severity string `json:"severity"`
	Data     string `json:"data"`
	Blocked  bool   `json:"blocked"`
}

var (
	reSection = regexp.MustCompile(`^--([0-9a-f]{8})-([A-Z])--$`)
	reTag     = regexp.MustCompile(`\[(id|msg|severity|data) "((?:[^"\\]|\\.)*)"\]`)
)

// ParseAudit reads the serial audit log, newest hit first, at most limit hits.
func ParseAudit(text string, limit int) []Hit {
	var out []Hit
	var cur Hit
	var id, sec string
	var hits []Hit
	line := 0
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimRight(l, "\r")
		if m := reSection.FindStringSubmatch(l); m != nil {
			line = 0
			switch {
			case m[2] == "A":
				id, sec, cur, hits = m[1], "A", Hit{}, nil
			case m[1] != id: // the start of this entry is not in the text
				sec = ""
			case m[2] == "Z":
				for _, h := range hits {
					h.Time, h.Host, h.IP, h.Request, h.Status, h.Blocked = cur.Time, cur.Host, cur.IP, cur.Request, cur.Status, cur.Blocked
					out = append(out, h)
				}
				id, sec = "", ""
			default:
				sec = m[2]
			}
			continue
		}
		line++
		switch sec {
		case "A":
			if line == 1 && strings.HasPrefix(l, "[") {
				if stamp, rest, ok := strings.Cut(l[1:], "] "); ok {
					if t, err := time.Parse("02/Jan/2006:15:04:05 -0700", stamp); err == nil {
						cur.Time = t.Unix()
					}
					if f := strings.Fields(rest); len(f) > 1 {
						cur.IP = f[1]
					}
				}
			}
		case "B":
			if line == 1 {
				cur.Request = clip(l, 500)
			} else if len(l) > 5 && strings.EqualFold(l[:5], "host:") {
				cur.Host = clip(strings.TrimSpace(l[5:]), 253)
			}
		case "F":
			if line == 1 {
				if f := strings.Fields(l); len(f) > 1 {
					cur.Status, _ = strconv.Atoi(f[1])
				}
			}
		case "H":
			if strings.HasPrefix(l, "Action: Intercepted") {
				cur.Blocked = true
			}
			if !strings.HasPrefix(l, "Message: ") {
				continue
			}
			h := Hit{}
			for _, m := range reTag.FindAllStringSubmatch(l, -1) {
				v := strings.ReplaceAll(m[2], `\"`, `"`)
				switch m[1] {
				case "id":
					h.Rule, _ = strconv.Atoi(v)
				case "msg":
					h.Msg = clip(v, 300)
				case "severity":
					h.Severity = v
				case "data":
					h.Data = clip(v, 500)
				}
			}
			if h.Rule > 0 {
				hits = append(hits, h)
			}
		}
	}
	slices.Reverse(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
