// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/mailx"
)

// SpamSieveFile is the script Dovecot runs before every mailbox's own one
// (sieve_before in the installer's configuration). Mail is delivered as the
// account's user, so the file is world-readable and compiled here.
var SpamSieveFile = "/etc/dovecot/xpanel-sieve/spam.sieve"

func (a *Agent) spamBoxState() string {
	return filepath.Join(filepath.Dir(a.dovecotPasswd()), "spambox.json")
}

// applySpamBox stores what an account wants done with spam and renders the
// script for the whole server. Domains that left an account are dropped.
func (a *Agent) applySpamBox(ctx context.Context, user string, box mailx.SpamBox) error {
	defer a.lock("spambox")()
	all := map[string]mailx.SpamBox{}
	if b, err := os.ReadFile(a.spamBoxState()); err == nil {
		if err := json.Unmarshal(b, &all); err != nil {
			return errf("spam_box_failed", "%s: %v", a.spamBoxState(), err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	all[user] = box
	for u, b := range all {
		keep := []string{}
		for _, d := range b.Domains {
			if a.mustOwn(kindMail, strings.ToLower(d), u) == nil {
				keep = append(keep, d)
			}
		}
		if b.Domains = keep; len(keep) == 0 || (!b.Off && b.Delete == 0) {
			delete(all, u) // the default
		} else {
			all[u] = b
		}
	}
	script, err := mailx.RenderSpamSieve(all)
	if err != nil {
		return mailxErr(err)
	}
	if err := os.MkdirAll(filepath.Dir(SpamSieveFile), 0o755); err != nil {
		return err
	}
	old, oldErr := os.ReadFile(SpamSieveFile)
	if oldErr != nil || string(old) != script {
		if err := writeAtomic(SpamSieveFile, []byte(script), 0o644, -1, -1); err != nil {
			return err
		}
		if lookPathFn("sievec") {
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if out, err := run(cctx, nil, "sievec", SpamSieveFile); err != nil {
				if oldErr == nil {
					_ = writeAtomic(SpamSieveFile, old, 0o644, -1, -1)
				} else {
					_ = os.Remove(SpamSieveFile)
				}
				return errf("spam_box_failed", "%s", strings.TrimSpace(lastLines(out, 3)))
			}
			_ = os.Chmod(strings.TrimSuffix(SpamSieveFile, ".sieve")+".svbin", 0o644)
		}
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return writeAtomic(a.spamBoxState(), b, 0o600, -1, -1)
}

// dropSpamRules forgets the spam settings of a deleted account: a later one
// with the same name must not inherit them. The account's domains are already
// released, so applySpamBox drops its entry.
func (a *Agent) dropSpamRules(ctx context.Context, user string) {
	if _, err := os.Stat(a.spamBoxState()); err == nil {
		if err := a.applySpamBox(ctx, user, mailx.SpamBox{}); err != nil {
			a.Log.Warn("terminate: spam box", "user", user, "err", err)
		}
	}
	f := filepath.Join(RspamdXpanelDir, user+".conf")
	if err := os.Remove(f); err == nil {
		if err := a.systemctl(ctx, "reload", a.L.RspamdUnit); err != nil {
			a.Log.Warn("terminate: rspamd reload", "err", err)
		}
	} else if !os.IsNotExist(err) {
		a.Log.Warn("terminate: rspamd rules", "err", err)
	}
}
