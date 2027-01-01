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
	File     string `json:"file"`
	Line     int    `json:"line"`
	Action   string `json:"action"` // what was done, in the words of the log
	Why      string `json:"why"`    // the test that matched
	Blocked  bool   `json:"blocked"`
}

var (
	reSection = regexp.MustCompile(`^--([0-9a-f]{8,32})-([A-Z])--$`) // Apache: 8 digits, LiteSpeed: 16
	reTag     = regexp.MustCompile(`\[(file|line|id|msg|severity|data|logdata) "((?:[^"\\]|\\.)*)"\]`)
)

// ParseAudit reads the serial audit log, newest hit first, at most limit hits.
func ParseAudit(text string, limit int) []Hit {
	var out []Hit
	msg := "" // LiteSpeed writes the line breaks of a rule as they are: a message can have several lines
	var cur Hit
	var id, sec string
	var hits []Hit
	line := 0
	flush := func() {
		if h := parseMessage(msg); h.Rule > 0 {
			hits = append(hits, h)
		}
		msg = ""
	}
	for l := range strings.SplitSeq(text, "\n") {
		l = strings.TrimRight(l, "\r")
		if m := reSection.FindStringSubmatch(l); m != nil && (m[2] == "A" || m[1] == id) {
			flush()
			line = 0
			switch {
			case m[2] == "A":
				id, sec, cur, hits = m[1], "A", Hit{}, nil
			case m[2] == "Z":
				for _, h := range hits {
					h.Time, h.Host, h.IP, h.Request, h.Status = cur.Time, cur.Host, cur.IP, cur.Request, cur.Status
					h.Blocked = h.Blocked || cur.Blocked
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
			switch {
			case strings.HasPrefix(l, "Message: "):
				flush()
				msg = l
			case msg != "" && !reField.MatchString(l):
				if len(msg) < 64<<10 {
					msg += "\n" + l
				}
			default:
				flush()
				cur.Blocked = cur.Blocked || strings.HasPrefix(l, "Action: Intercepted")
			}
		}
	}
	slices.Reverse(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// reField starts the other lines of the last part of an entry.
var reField = regexp.MustCompile(`^(?:Action|Apache-Error|Apache-Handler|Engine-Mode|Error|Producer|Rules-Performance-Info|Response-Body-Transformed|Sanitised-Args|Sanitised-Request-Headers|Sanitised-Response-Headers|Server|Stopwatch2?|WebApp-Info): |^$`)

func parseMessage(l string) Hit {
	h := Hit{}
	l, ok := strings.CutPrefix(l, "Message: ")
	if !ok {
		return h
	}
	at := len(l)
	for _, x := range reTag.FindAllStringSubmatchIndex(l, -1) {
		at = min(at, x[0])
		v := strings.ReplaceAll(l[x[4]:x[5]], `\"`, `"`)
		switch l[x[2]:x[3]] {
		case "file":
			h.File = clip(v, 300)
		case "line":
			h.Line, _ = strconv.Atoi(v)
		case "id":
			h.Rule, _ = strconv.Atoi(v)
		case "msg":
			h.Msg = clip(v, 300)
		case "severity":
			h.Severity = v
		case "data", "logdata":
			h.Data = clip(v, 500)
		}
	}
	// "Access denied with code 403 (phase 2). Operator GE matched ... [file"
	h.Action, h.Why, _ = strings.Cut(strings.TrimSpace(l[:at]), ". ")
	h.Action, h.Why = clip(strings.TrimSuffix(h.Action, "."), 200), clip(h.Why, 1000)
	h.Blocked = strings.HasPrefix(h.Action, "Access denied")
	return h
}
