package agent

import (
	"context"
	"os"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

// AliasesFile is the system aliases map (a variable for tests).
var AliasesFile = "/etc/aliases"

// AliasesWithRoot returns /etc/aliases content with "root: <email>" (the
// panel's previous root line replaced) and a postmaster alias. Shared by the
// installer (--email) and the mail.root_alias action (handoff-installer H-10).
func AliasesWithRoot(orig, email string) string { return aliasesWith(orig, "root", email) }

func aliasesWith(orig, user, to string) string {
	var out []string
	hasPostmaster := false
	note := "# xPanel: mail for " + user
	for _, l := range strings.Split(strings.TrimRight(orig, "\n"), "\n") {
		t := strings.TrimSpace(l)
		name, _, _ := strings.Cut(t, ":")
		if strings.TrimSpace(name) == user || strings.HasPrefix(t, note+" ") || t == "" && len(out) == 0 {
			continue
		}
		hasPostmaster = hasPostmaster || strings.HasPrefix(t, "postmaster:")
		out = append(out, l)
	}
	if !hasPostmaster {
		out = append(out, "postmaster: root")
	}
	return strings.Join(append(out, note+" goes to the administrator", user+": "+to), "\n") + "\n"
}

// mailRootAlias points the mail of a system user, first of all root's (cron, fail2ban, unattended-upgrades) at
// the panel's contact email and rebuilds the alias database. Only a
// syntactically valid address is written (no ':' / newline / '|' injection
// into /etc/aliases).
func (a *Agent) mailRootAlias(ctx context.Context, p rpc.RootAlias) (rpc.Empty, error) {
	if !slices.Contains([]string{"root", "nobody", "xpanel"}, p.User) || len(p.To) > 10 || len(p.To) == 0 && p.User == "root" {
		return rpc.Empty{}, errf("bad_params", "%s", p.User)
	}
	for _, email := range p.To {
		if err := validate.Email(email); err != nil || strings.ContainsAny(email, ":|\"\\,\n\r ") {
			return rpc.Empty{}, errf("invalid_email", "%s", email)
		}
	}
	to := strings.Join(p.To, ", ")
	if to == "" {
		to = "root"
	}
	defer a.lock("aliases")()
	orig, err := os.ReadFile(AliasesFile)
	if err != nil && !os.IsNotExist(err) {
		return rpc.Empty{}, err
	}
	if err := writeAtomic(AliasesFile, []byte(aliasesWith(string(orig), p.User, to)), 0o644, -1, -1); err != nil {
		return rpc.Empty{}, err
	}
	if AliasesFile != "/etc/aliases" { // tests: rebuild only the given map
		if have("postalias") {
			if _, err := run(ctx, nil, "postalias", a.mapType()+":"+AliasesFile); err != nil {
				return rpc.Empty{}, errf("newaliases_failed", "%v", err)
			}
		}
	} else if have("newaliases") {
		if _, err := run(ctx, nil, "newaliases"); err != nil {
			return rpc.Empty{}, errf("newaliases_failed", "%v", err)
		}
	}
	return rpc.Empty{}, nil
}
