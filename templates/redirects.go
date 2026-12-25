package templates

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/xmarthost/x-panel/internal/validate"
)

// Redirect is one rule of the Redirects page. It is the only part of a vhost
// with regular expressions, so they are built here from checked values and
// never taken from outside.
type Redirect struct {
	Host     string // "" = every name of the vhost
	Path     string // without the leading slash
	Target   string // http(s) URL
	Temp     bool   // 302 instead of 301
	Www      string // both | only | no
	Wildcard bool   // also everything below Path, keeping the rest of the address
}

// HostRe is the condition on the host name; "" = none.
func (r Redirect) HostRe() string {
	switch {
	case r.Host == "" && r.Www == "only":
		return `^www\.`
	case r.Host == "" && r.Www == "no":
		return `^(?!www\.)`
	case r.Host == "":
		return ""
	}
	h := regexp.QuoteMeta(r.Host)
	switch r.Www {
	case "only":
		return `^www\.` + h + "$"
	case "no":
		return "^" + h + "$"
	}
	return `^(www\.)?` + h + "$"
}

// PathRe matches the path. A certificate request is never redirected.
func (r Redirect) PathRe() string {
	p := regexp.QuoteMeta(strings.Trim(r.Path, "/"))
	switch {
	case p == "" && r.Wildcard:
		return `^/(?!\.well-known/acme-challenge/)(.*)$`
	case p == "":
		return "^/$"
	case r.Wildcard:
		return "^/" + p + "(?:/(.*))?$"
	}
	return "^/" + p + "/?$"
}

func redirects(rules []Redirect) (string, error) {
	var b strings.Builder
	for _, r := range rules {
		if r.Host != "" && validate.Domain(r.Host) != nil || !validate.ConfigSafe(r.Path) || !validate.ConfigSafe(r.Target) ||
			!strings.HasPrefix(r.Target, "http://") && !strings.HasPrefix(r.Target, "https://") {
			return "", fmt.Errorf("unsafe redirect refused by template")
		}
		to, kind := r.Target, "permanent"
		if r.Wildcard {
			to = strings.TrimRight(to, "/") + "/$1"
		}
		if r.Temp {
			kind = "redirect"
		}
		rule := fmt.Sprintf(`rewrite "%s" "%s" %s;`, r.PathRe(), to, kind)
		if h := r.HostRe(); h != "" {
			rule = fmt.Sprintf(`if ($host ~* "%s") { %s }`, h, rule)
		}
		b.WriteString("\n    " + rule)
	}
	return b.String(), nil
}

// pct keeps Apache from reading a % of an address as a back-reference.
func pct(v any) string { s := fmt.Sprint(v); return strings.ReplaceAll(s, "%", "\\%") }

// aredirects are the same rules for Apache.
func aredirects(rules []Redirect) (string, error) {
	if _, err := redirects(rules); err != nil { // the same checks
		return "", err
	}
	var b strings.Builder
	for _, r := range rules {
		to, code := pct(r.Target), "301"
		if r.Wildcard {
			to = strings.TrimRight(to, "/") + "/$1"
		}
		if r.Temp {
			code = "302"
		}
		if h := r.HostRe(); h != "" { // the port may be part of the name here
			if strings.HasSuffix(h, "$") {
				h = strings.TrimSuffix(h, "$") + "(:[0-9]+)?$"
			}
			b.WriteString("\n    RewriteCond %{HTTP_HOST} \"" + h + "\" [NC]")
		}
		b.WriteString("\n    RewriteRule \"" + r.PathRe() + "\" \"" + to + "\" [R=" + code + ",NE,QSA,L]")
	}
	return b.String(), nil
}
