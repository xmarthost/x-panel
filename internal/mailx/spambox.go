// SPDX-License-Identifier: Apache-2.0

package mailx

import (
	"sort"
	"strconv"
	"strings"
)

// SpamBox is what happens to mail Rspamd marked as spam, for some domains.
type SpamBox struct {
	Domains []string `json:"domains"`
	Off     bool     `json:"off"`    // leave spam in the inbox
	Delete  int      `json:"delete"` // delete from this score on, 0 = never
}

// RenderSpamSieve renders the script Dovecot runs before the mailbox's own
// one: marked mail goes to Junk, except for the domains that turned this off,
// and mail above a domain's delete score is dropped.
func RenderSpamSieve(accounts map[string]SpamBox) (string, error) {
	var off []string
	del := map[int][]string{}
	for _, b := range accounts {
		for _, d := range b.Domains {
			d = strings.ToLower(strings.TrimSpace(d))
			if !IsDomain(d) {
				return "", bad("invalid_domain", "domains")
			}
			if b.Off {
				off = append(off, d)
			}
			if b.Delete > 0 {
				del[b.Delete] = append(del[b.Delete], d)
			}
		}
	}
	var b strings.Builder
	b.WriteString("# Managed by xPanel: what happens to spam. Changes are overwritten.\nrequire [\"envelope\", \"fileinto\", \"mailbox\"];\n")
	scores := make([]int, 0, len(del))
	for n := range del {
		scores = append(scores, n)
	}
	sort.Ints(scores)
	for _, n := range scores {
		sort.Strings(del[n])
		b.WriteString("if allof(envelope :domain :is \"to\" " + uclList(del[n]) + ", header :contains \"X-Spam-Level\" " + strconv.Quote(strings.Repeat("*", n)) + ") {\n  discard;\n  stop;\n}\n")
	}
	cond := `header :contains "X-Spam" "Yes"`
	if len(off) > 0 {
		sort.Strings(off)
		cond = "allof(" + cond + ", not envelope :domain :is \"to\" " + uclList(off) + ")"
	}
	b.WriteString("if " + cond + " {\n  fileinto :create \"Junk\";\n  stop;\n}\n")
	return b.String(), nil
}
