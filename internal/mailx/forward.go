// SPDX-License-Identifier: Apache-2.0

package mailx

import (
	"path"
	"regexp"
	"strings"
)

// Destination is where a forwarder sends mail. The text form, which the API
// and the database use:
//
//	someone@example.com   another address
//	@example.com          the same name at another domain (domain forwarders)
//	:fail: message        refuse it; the sender sees the message
//	:blackhole:           drop it silently
//	:system:              the account's own mailbox (user name without a domain)
//	|scripts/in.php arg   a program below the home directory
type Destination struct {
	Kind  string // address | domain | fail | blackhole | system | pipe
	Value string
}

const (
	DefaultFailText = "No such person at this address."
	maxFailText     = 200
	maxPipe         = 200
)

var rePipe = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]*( [A-Za-z0-9._/:=@,+-]+)*$`)

// ParseDestination checks and normalizes the text form.
func ParseDestination(s string) (Destination, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == ":blackhole:":
		return Destination{Kind: "blackhole"}, nil
	case s == ":system:":
		return Destination{Kind: "system"}, nil
	case strings.HasPrefix(s, ":fail:"):
		msg := strings.TrimSpace(s[6:])
		if msg == "" {
			msg = DefaultFailText
		}
		if len(msg) > maxFailText {
			return Destination{}, bad("invalid_fail_message", "destination")
		}
		for _, r := range msg { // it goes into an SMTP reply: plain ASCII
			if r < 0x20 || r > 0x7e {
				return Destination{}, bad("invalid_fail_message", "destination")
			}
		}
		return Destination{"fail", msg}, nil
	case strings.HasPrefix(s, "|"):
		cmd := strings.TrimPrefix(strings.TrimSpace(s[1:]), "/")
		prog, _, _ := strings.Cut(cmd, " ")
		if len(cmd) > maxPipe || !rePipe.MatchString(cmd) || path.Clean(prog) != prog || strings.HasPrefix(prog, "..") {
			return Destination{}, bad("invalid_pipe_program", "destination")
		}
		return Destination{"pipe", cmd}, nil
	case strings.HasPrefix(s, "@"):
		d := strings.ToLower(s[1:])
		if !IsDomain(d) || !strings.Contains(d, ".") {
			return Destination{}, bad("invalid_domain", "destination")
		}
		return Destination{"domain", d}, nil
	}
	s = strings.ToLower(s)
	if !IsEmail(s) {
		return Destination{}, bad("invalid_email", "destination")
	}
	return Destination{"address", s}, nil
}

func (d Destination) String() string {
	switch d.Kind {
	case "blackhole", "system":
		return ":" + d.Kind + ":"
	case "fail":
		return ":fail: " + d.Value
	case "pipe":
		return "|" + d.Value
	case "domain":
		return "@" + d.Value
	}
	return d.Value
}
