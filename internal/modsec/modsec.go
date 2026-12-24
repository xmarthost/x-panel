// SPDX-License-Identifier: Apache-2.0

// Package modsec holds the server-wide part of the web application firewall:
// settings, own rules, rule sets of vendors and the reader of the audit log.
// It only works on text; the agent writes the files and tests them.
package modsec

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// CRS is the id of the rule set that comes with the distribution.
const CRS = "OWASP_CRS"

// State is everything an administrator can choose.
type State struct {
	Engine   string   `json:"engine"`   // On | DetectionOnly | Off: sites without an own choice
	Audit    string   `json:"audit"`    // On | RelevantOnly | Off
	Plain    bool     `json:"plain"`    // no compression between the web servers
	HTTPBL   string   `json:"httpbl"`   // Project Honey Pot key
	PCRE     int      `json:"pcre"`     // match limit of regular expressions
	PCRERec  int      `json:"pcre_rec"` // recursion limit
	Disabled []int    `json:"disabled"` // rule ids of vendors that are switched off
	Rules    []Rule   `json:"rules"`
	Vendors  []Vendor `json:"vendors"`
}

// Rule is a rule of the administrator.
type Rule struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	On   bool   `json:"on"`
}

// Vendor is a source of rules.
type Vendor struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Desc    string   `json:"desc"`
	Site    string   `json:"site"`
	Meta    string   `json:"meta"` // address of the description file; empty for the built-in set
	Dist    string   `json:"dist"` // installed distribution
	On      bool     `json:"on"`
	Updates bool     `json:"updates"`
	Off     []string `json:"off"` // files that are not loaded
}

// Default is the state before anything was chosen.
func Default() State {
	return State{Engine: "Off", Audit: "RelevantOnly", PCRE: 100000, PCRERec: 100000, Disabled: []int{}, Rules: []Rule{},
		Vendors: []Vendor{{ID: CRS, On: true, Off: []string{}}}}
}

var (
	reVendor = regexp.MustCompile(`^[A-Za-z0-9_-]{1,60}$`)
	reFile   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]{0,120}$`)
	reBL     = regexp.MustCompile(`^[a-z]{12}$`)
	reID     = regexp.MustCompile(`(?i)(?:^|[\s"',])id\s*:\s*'?(\d{1,9})`)
	reMsg    = regexp.MustCompile(`(?i)[\s"',]msg\s*:\s*'((?:[^'\\]|\\.)*)'`)
	reExec   = regexp.MustCompile(`(?i)(^|[\s"',])exec\s*:|@(inspectFile|fuzzyHash)\b`)
	reFrom   = regexp.MustCompile(`(?i)@(?:pmFromFile|pmf|ipMatchFromFile|ipMatchF)\s+([^"]+)`)
	reCRSNum = regexp.MustCompile(`^(?:REQUEST|RESPONSE)-(\d{3})-`)
)

// ValidVendor reports whether id can be a folder name.
func ValidVendor(id string) bool { return reVendor.MatchString(id) }

// ValidFile checks the relative path of a file of a vendor.
func ValidFile(p string) bool {
	parts := strings.Split(p, "/")
	if len(parts) > 4 {
		return false
	}
	for _, x := range parts {
		if !reFile.MatchString(x) {
			return false
		}
	}
	return true
}

// directives a rule file may hold. Everything else could change the web server itself.
var allowed = map[string]bool{"secrule": true, "secaction": true, "secmarker": true, "secruleremovebyid": true, "secruleremovebytag": true, "secruleremovebymsg": true,
	"secruleupdateactionbyid": true, "secruleupdatetargetbyid": true, "secruleupdatetargetbytag": true, "secruleupdatetargetbymsg": true}
var allowedVendor = map[string]bool{"seccomponentsignature": true, "secdefaultaction": true, "seccollectiontimeout": true, "secunicodemapfile": true, "secargumentseparator": true,
	"<ifmodule": true, "</ifmodule>": true, "<ifdefine": true, "</ifdefine>": true, "<ifversion": true, "</ifversion>": true, "<locationmatch": true, "</locationmatch>": true,
	"<location": true, "</location>": true, "<filesmatch": true, "</filesmatch>": true}

// Logical splits a rule file into directives; continued lines are joined.
func Logical(text string) []string {
	var out []string
	cur := ""
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if cur == "" {
			if t := strings.TrimSpace(l); t == "" || t[0] == '#' {
				continue
			}
		}
		if t := strings.TrimRight(l, " \t"); strings.HasSuffix(t, `\`) {
			cur += t[:len(t)-1] + " "
			continue
		}
		out = append(out, strings.TrimSpace(cur+l))
		cur = ""
	}
	if s := strings.TrimSpace(cur); s != "" {
		out = append(out, s)
	}
	return out
}

// Check refuses directives that are not rules, and rules that start programs.
func Check(text string, vendor bool) error {
	if strings.ContainsRune(text, 0) {
		return fmt.Errorf("binary data")
	}
	for _, l := range Logical(text) {
		w := strings.ToLower(strings.Fields(l)[0])
		if !allowed[w] && !(vendor && allowedVendor[w]) {
			return fmt.Errorf("directive %.40q is not allowed", strings.Fields(l)[0])
		}
		if reExec.MatchString(l) {
			return fmt.Errorf("a rule may not start a program")
		}
		for _, m := range reFrom.FindAllStringSubmatch(l, -1) {
			for _, f := range strings.Fields(m[1]) {
				if !vendor || !ValidFile(strings.TrimPrefix(f, "./")) {
					return fmt.Errorf("file %.60q is not allowed", f)
				}
			}
		}
	}
	return nil
}

// RuleID checks an own rule and returns its number.
func RuleID(text string) (int, error) {
	if len(text) > 64<<10 {
		return 0, fmt.Errorf("the rule is too long")
	}
	if err := Check(text, false); err != nil {
		return 0, err
	}
	ids := map[int]bool{}
	id := 0
	for _, l := range Logical(text) {
		if w := strings.ToLower(l); !strings.HasPrefix(w, "secrule ") && !strings.HasPrefix(w, "secrule\t") && !strings.HasPrefix(w, "secaction") {
			continue
		}
		if m := reID.FindStringSubmatch(l); m != nil {
			id, _ = strconv.Atoi(m[1])
			ids[id] = true
		}
	}
	if len(ids) != 1 || id < 1 {
		return 0, fmt.Errorf("a rule needs exactly one id")
	}
	return id, nil
}

// Clean validates a state in place.
func (s *State) Clean() error {
	if !slices.Contains([]string{"On", "DetectionOnly", "Off"}, s.Engine) || !slices.Contains([]string{"On", "RelevantOnly", "Off"}, s.Audit) {
		return fmt.Errorf("unknown mode")
	}
	if s.HTTPBL != "" && !reBL.MatchString(s.HTTPBL) {
		return fmt.Errorf("the key has 12 small letters")
	}
	for _, n := range []int{s.PCRE, s.PCRERec} {
		if n < 100 || n > 10000000 {
			return fmt.Errorf("limit out of range")
		}
	}
	if len(s.Rules) > 1000 || len(s.Vendors) > 20 || len(s.Disabled) > 5000 {
		return fmt.Errorf("too many entries")
	}
	seen := map[int]bool{}
	for i := range s.Rules {
		id, err := RuleID(s.Rules[i].Text)
		if err != nil {
			return err
		}
		if seen[id] {
			return fmt.Errorf("rule %d exists twice", id)
		}
		seen[id], s.Rules[i].ID = true, id
	}
	ids := map[string]bool{}
	for i, v := range s.Vendors {
		if !ValidVendor(v.ID) || ids[v.ID] {
			return fmt.Errorf("vendor %.60q", v.ID)
		}
		ids[v.ID] = true
		for _, f := range v.Off {
			if !ValidFile(f) {
				return fmt.Errorf("file %.60q", f)
			}
		}
		if v.Off == nil {
			s.Vendors[i].Off = []string{}
		}
	}
	if !ids[CRS] {
		return fmt.Errorf("the built-in rule set is missing")
	}
	for _, id := range s.Disabled {
		if id < 1 || id > 999999999 {
			return fmt.Errorf("rule %d", id)
		}
	}
	if s.Rules == nil {
		s.Rules = []Rule{}
	}
	if s.Disabled == nil {
		s.Disabled = []int{}
	}
	slices.Sort(s.Disabled)
	s.Disabled = slices.Compact(s.Disabled)
	return nil
}

// Vendor returns the entry of a vendor.
func (s *State) Vendor(id string) *Vendor {
	for i := range s.Vendors {
		if s.Vendors[i].ID == id {
			return &s.Vendors[i]
		}
	}
	return nil
}

// CRSFixed are the parts the built-in set cannot work without.
func CRSFixed(file string) bool {
	m := reCRSNum.FindStringSubmatch(file)
	return m == nil || slices.Contains([]string{"900", "901", "949", "959", "980", "999"}, m[1])
}

// Files returns the .conf files of a vendor in the order they are loaded.
func Files(names []string) []string {
	var out []string
	for _, n := range names {
		if strings.HasSuffix(n, ".conf") {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		if d := strings.Count(a, "/") - strings.Count(b, "/"); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	return out
}

// Render writes the server-wide Apache file. files lists the installed files per vendor, dir is their folder.
func (s State) Render(dir string, files map[string][]string) string {
	var b strings.Builder
	b.WriteString("# Managed by xPanel: ModSecurity settings, own rules and vendors. Do not edit.\n<IfModule security2_module>\n")
	fmt.Fprintf(&b, "SecRuleEngine %s\nSecAuditEngine %s\nSecPcreMatchLimit %d\nSecPcreMatchLimitRecursion %d\n", s.Engine, s.Audit, s.PCRE, s.PCRERec)
	if s.Plain {
		b.WriteString("SecDisableBackendCompression On\n")
	}
	if s.HTTPBL != "" {
		fmt.Fprintf(&b, "SecHttpBlKey %s\n", s.HTTPBL)
	}
	for _, v := range s.Vendors {
		if !v.On {
			continue
		}
		if v.ID == CRS {
			for _, f := range v.Off {
				if m := reCRSNum.FindStringSubmatch(f); m != nil && !CRSFixed(f) {
					fmt.Fprintf(&b, "SecRuleRemoveById \"%s000-%s999\"\n", m[1], m[1])
				}
			}
			continue
		}
		for _, f := range Files(files[v.ID]) {
			if !slices.Contains(v.Off, f) {
				fmt.Fprintf(&b, "Include \"%s\"\n", path.Join(dir, v.ID, f))
			}
		}
	}
	for _, id := range s.Disabled {
		fmt.Fprintf(&b, "SecRuleRemoveById %d\n", id)
	}
	for _, r := range s.Rules {
		if r.On {
			b.WriteString(strings.TrimSpace(strings.ReplaceAll(r.Text, "\r\n", "\n")) + "\n")
		}
	}
	b.WriteString("</IfModule>\n")
	return b.String()
}

// Listed is one rule of a vendor for the list.
type Listed struct {
	ID     int    `json:"id"`
	Msg    string `json:"msg"`
	Vendor string `json:"vendor"`
	File   string `json:"file"`
}

// List reads the numbered rules of a file.
func List(text string) []Listed {
	var out []Listed
	for _, l := range Logical(text) {
		if w := strings.ToLower(l); !strings.HasPrefix(w, "secrule ") && !strings.HasPrefix(w, "secrule\t") && !strings.HasPrefix(w, "secaction") {
			continue
		}
		m := reID.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		r := Listed{}
		r.ID, _ = strconv.Atoi(m[1])
		if m := reMsg.FindStringSubmatch(l); m != nil {
			r.Msg = strings.ReplaceAll(m[1], `\'`, "'")
		}
		out = append(out, r)
	}
	return out
}
