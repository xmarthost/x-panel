// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const movedUsage = `Usage:
  xferpoint USER OLD-ADDRESS|-1 NEW-ADDRESS DOMAIN [NAME-SERVER ...]
  xfertool --setupmaildest USER local|secondary|remote|auto
  xfertool --disallowlogins USER
  xfertool --allowlogins USER`

// compatMoved: a WHM server that has taken an account with "Live Transfer" runs
// these two here. ask sends a function to the panel.
func compatMoved(name string, args []string, ask func(string, url.Values) (map[string]any, error)) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	usage := func() int { fmt.Fprintln(os.Stderr, movedUsage); return 1 }
	if name == "xferpoint" {
		if len(args) == 1 && args[0] == "--version" {
			fmt.Println("0") // the plain form, without the additions of a cPanel server
			return 0
		}
		if len(args) < 4 || strings.HasPrefix(args[0], "-") {
			return usage()
		}
		in := url.Values{"user": {args[0]}, "ip": {args[2]}, "ns": {strings.Join(args[4:], " ")}}
		if args[1] != "-1" {
			in.Set("from", args[1])
		}
		d, err := ask("xpanel_point", in)
		if err != nil {
			return fail(err)
		}
		l, _ := d["zones"].([]any)
		for _, z := range l {
			m, _ := z.(map[string]any)
			fmt.Printf("%v: %v record sets point to %s\n", m["zone"], m["changed"], args[2])
			if m["signed"] == true {
				fmt.Printf("%v: signed with DNSSEC, so its name servers were not changed\n", m["zone"])
			}
		}
		if len(l) == 0 {
			fmt.Println("This server has no DNS zones of the account.")
		}
		return 0
	}
	if len(args) < 2 {
		return usage()
	}
	in := url.Values{"user": {args[1]}}
	switch {
	case args[0] == "--setupmaildest" && len(args) == 3:
		in.Set("mode", args[2])
		if _, err := ask("xpanel_maildest", in); err != nil {
			return fail(err)
		}
		fmt.Printf("Mail routing of %s: %s\n", args[1], args[2])
	case (args[0] == "--disallowlogins" || args[0] == "--allowlogins") && len(args) == 2:
		word := "on"
		if args[0] == "--disallowlogins" {
			word = "off"
			in.Set("off", "1")
		}
		if _, err := ask("xpanel_logins", in); err != nil {
			return fail(err)
		}
		fmt.Printf("The logins of %s are %s.\n", args[1], word)
	default:
		return usage()
	}
	return 0
}
