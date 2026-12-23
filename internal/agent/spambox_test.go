// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xmarthost/x-panel/internal/mailx"
)

// A new account must not inherit what a deleted one of the same name did with spam.
func TestSpamRulesGoWithTheAccount(t *testing.T) {
	a, _, _ := newDnsxEnv(t, true)
	a.L.DovecotDir = t.TempDir()
	dir := t.TempDir()
	oldFile, oldDir, oldLook := SpamSieveFile, RspamdXpanelDir, lookPathFn
	SpamSieveFile, RspamdXpanelDir = filepath.Join(dir, "sieve", "spam.sieve"), dir
	lookPathFn = func(string) bool { return false }
	defer func() { SpamSieveFile, RspamdXpanelDir, lookPathFn = oldFile, oldDir, oldLook }()
	if err := os.MkdirAll(filepath.Dir(a.spamBoxState()), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = a.claim(kindMail, "bob.test", "bob", "")
	if err := a.applySpamBox(context.Background(), "bob", mailx.SpamBox{Domains: []string{"bob.test"}, Delete: 7}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(SpamSieveFile); !strings.Contains(string(b), "bob.test") {
		t.Fatalf("rule missing:\n%s", b)
	}
	a.releaseAll("bob")
	a.dropSpamRules(context.Background(), "bob")
	if b, _ := os.ReadFile(SpamSieveFile); strings.Contains(string(b), "bob.test") {
		t.Fatalf("rule stayed:\n%s", b)
	}
	if b, _ := os.ReadFile(a.spamBoxState()); string(b) != "{}" {
		t.Fatalf("state stayed: %s", b)
	}
}
