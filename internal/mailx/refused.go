// SPDX-License-Identifier: Apache-2.0

package mailx

import (
	"regexp"
	"strings"
)

// Refused is a message, or an attempt to send one, that the server did not take.
type Refused struct {
	Time    string `json:"time"`
	Host    string `json:"host"`
	IP      string `json:"ip"`
	From    string `json:"from"`
	To      string `json:"to"`
	Reason  string `json:"reason"`
	Delayed bool   `json:"delayed"` // greylisting: the sender tries again
}

var reRefused = regexp.MustCompile(`^((?:[A-Z][a-z]{2}\s+\d{1,2}\s+\d\d:\d\d:\d\d)|\d{4}-\d\d-\d\dT\S+)\s+\S+\s+postfix\S*\[\d+\]:\s+\w+:\s+(milter-reject|reject):\s+[A-Z-]+(?: [A-Z-]+)? from ([^\s\[]*)\[([^\]]*)\]:\s+(.*?)(?:; from=<([^>]*)>)?(?: to=<([^>]*)>)?(?: proto=.*)?$`)

// ParseRefused reads one line of the mail log.
func ParseRefused(l string) (Refused, bool) {
	m := reRefused.FindStringSubmatch(l)
	if m == nil {
		return Refused{}, false
	}
	why := m[5]
	if len(why) > MaxDetail {
		why = strings.ToValidUTF8(why[:MaxDetail], "")
	}
	return Refused{Time: m[1], Host: m[3], IP: m[4], Reason: why, From: m[6], To: m[7],
		Delayed: m[2] == "milter-reject" && strings.HasPrefix(why, "4.7.1 Try again later")}, true
}
