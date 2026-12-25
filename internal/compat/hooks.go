// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Hook is a command of a plugin that runs when something happens. Only root
// can register one: the file belongs to root and the commands run as root.
type Hook struct {
	Command  string `json:"command"`
	Category string `json:"category"`
	Event    string `json:"event"`
	Stage    string `json:"stage"`            // pre | post
	Weight   int    `json:"weight,omitempty"` // the smaller one runs first
}

const hookFile = Var + "/hooks/xpanel.json"

// HookEvents are sent by xPanel.
var HookEvents = []string{"System upcp pre", "System upcp post", "Whostmgr Accounts::Create post", "Whostmgr Accounts::Remove post", "Whostmgr Accounts::Modify post",
	"Whostmgr Accounts::suspendacct post", "Whostmgr Accounts::unsuspendacct post", "Whostmgr Accounts::change_package post",
	"Whostmgr Accounts::Remove pre", "Whostmgr Accounts::Modify pre", "PkgAcct Restore post", "Whostmgr Domain::delsubdomain post", "Whostmgr Domain::unpark post",
	"Cpanel Api2::AddonDomain::addaddondomain post", "Cpanel Api2::SubDomain::addsubdomain post", "Cpanel Api2::SubDomain::changedocroot pre", "Cpanel Api2::SubDomain::changedocroot post",
	"Cpanel UAPI::Mysql::create_user post", "Cpanel UAPI::Mysql::rename_user post", "Cpanel UAPI::Mysql::delete_user post",
	"Cpanel UAPI::Mysql::create_database post", "Cpanel UAPI::Mysql::rename_database post", "Cpanel UAPI::Mysql::delete_database post"}

func Hooks() []Hook {
	var l []Hook
	if b, err := os.ReadFile(p(hookFile)); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	at := func(h Hook) int { return cmp.Or(h.Weight, 1000) }
	slices.SortStableFunc(l, func(a, b Hook) int { return at(a) - at(b) })
	return l
}

// HooksFor are the commands of an event, each once.
func HooksFor(category, event, stage string) []string {
	out := []string{}
	for _, h := range Hooks() {
		if h.Category == category && h.Event == event && h.Stage == stage && !slices.Contains(out, h.Command) {
			out = append(out, h.Command)
		}
	}
	return out
}

func manageHooks(args []string, out io.Writer) error {
	usage := errors.New("Usage: manage_hooks list | add script COMMAND --manual --category CATEGORY --event EVENT --stage pre|post | delete script COMMAND [the same options]")
	opt, words := map[string]string{}, []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			words = append(words, a)
			continue
		}
		k, v, has := strings.Cut(a[2:], "=")
		if !has && slices.Contains([]string{"category", "event", "stage", "weight", "output"}, k) && i+1 < len(args) {
			i++
			v = args[i]
		}
		if k == "manual" && !has && i+1 < len(args) && (args[i+1] == "0" || args[i+1] == "1") {
			i++ // "--manual 1" is written too
		}
		opt[k] = v
	}
	if strings.EqualFold(opt["output"], "json") && len(words) == 1 && words[0] == "list" { // by category and event
		m := map[string]map[string][]map[string]any{}
		for i, h := range Hooks() {
			if m[h.Category] == nil {
				m[h.Category] = map[string][]map[string]any{}
			}
			m[h.Category][h.Event] = append(m[h.Category][h.Event], map[string]any{"hook": h.Command, "stage": h.Stage, "weight": cmp.Or(h.Weight, 1000), "exectype": "script", "escalateprivs": 1, "id": fmt.Sprintf("xp_%d", i+1)})
		}
		return json.NewEncoder(out).Encode(m)
	}
	if len(words) == 1 && words[0] == "list" {
		for _, h := range Hooks() {
			fmt.Fprintf(out, "%s %s %s: %s\n", h.Category, h.Event, h.Stage, h.Command)
		}
		return nil
	}
	if len(words) > 0 && words[0] == "del" {
		words[0] = "delete"
	}
	if len(words) != 3 || words[0] != "add" && words[0] != "delete" {
		return usage
	}
	if words[1] != "script" {
		return errors.New("only commands (script) can be registered here, no Perl modules")
	}
	if v, ok := opt["action"]; ok { // it is given to the command
		if strings.IndexFunc(v, func(r rune) bool {
			return !(r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
		}) >= 0 {
			return usage
		}
		words[2] += " --action=" + v
	}
	h := Hook{Command: words[2], Category: opt["category"], Event: opt["event"], Stage: orS(opt["stage"], "post")}
	h.Weight, _ = strconv.Atoi(opt["weight"])
	if strings.ContainsAny(h.Command, "\x00\n\r") || h.Weight < 0 {
		return usage
	}
	same := func(x Hook) bool {
		return x.Command == h.Command && (h.Category == "" || x.Category == h.Category) && (h.Event == "" || x.Event == h.Event && x.Stage == h.Stage)
	}
	l := Hooks()
	if words[0] == "delete" {
		n := len(l)
		if l = slices.DeleteFunc(l, same); len(l) == n {
			return errors.New("this command is not registered")
		}
	} else {
		if h.Category == "" || h.Event == "" || h.Stage != "pre" && h.Stage != "post" {
			return usage
		}
		if !slices.Contains(HookEvents, h.Category+" "+h.Event+" "+h.Stage) {
			fmt.Fprintf(out, "note: this server never sends %s %s (%s); the command will not run\n", h.Category, h.Event, h.Stage)
		}
		if !slices.ContainsFunc(l, same) {
			l = append(l, h)
		}
	}
	if err := os.MkdirAll(p(Var+"/hooks"), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	if err := write(hookFile, b, 0o600); err != nil {
		return err
	}
	fmt.Fprintln(out, map[string]string{"add": "Added hook", "delete": "Deleted hook"}[words[0]], h.Category, h.Event, h.Stage)
	return nil
}

// Unhook removes exactly one hook.
func Unhook(h Hook) error {
	l := Hooks()
	i := slices.IndexFunc(l, func(x Hook) bool { x.Weight = h.Weight; return x == h })
	if i < 0 {
		return errors.New("this hook is not registered")
	}
	b, err := json.MarshalIndent(slices.Delete(l, i, i+1), "", "  ")
	if err != nil {
		return err
	}
	return write(hookFile, b, 0o600)
}
