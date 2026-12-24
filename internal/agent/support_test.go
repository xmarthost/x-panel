// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

const (
	testKeyA = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl staff@pc"
	testKeyB = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJGYnG8hTFqGTIR7g0QRgGvTnYgMN5Kx0CqgCNkkaPYb other"
)

func TestSupportAccess(t *testing.T) {
	a, ctx := newTestEnv(t).a, context.Background()
	f := filepath.Join(t.TempDir(), "ssh", "authorized_keys")
	swap(t, &rootAuthKeys, f)
	x, err := a.accessGrant(ctx, rpc.SupportGrant{Name: "Ali (no)", Key: testKeyA, Hours: 2})
	if code(err) != "invalid_name" {
		t.Fatal(x, err)
	}
	for _, bad := range []rpc.SupportGrant{{Name: "a", Key: testKeyA, Hours: 0}, {Name: "a", Key: testKeyA, Hours: 9999}, {Name: "a", Key: testKeyA, Hours: 1, From: `1.2.3.4",command="x`},
		{Name: "a", Key: `command="x" ` + testKeyA, Hours: 1}, {Name: "a", Key: testKeyA + "\n" + testKeyB, Hours: 1}, {Name: "a", Key: "nope", Hours: 1}, {Name: "a\nb", Key: testKeyA, Hours: 1}} {
		if _, err := a.accessGrant(ctx, bad); err == nil {
			t.Error("accepted", bad)
		}
	}
	x, err = a.accessGrant(ctx, rpc.SupportGrant{Name: "Support staff", Key: testKeyA, Hours: 2, From: "192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(time.Unix(x.Until, 0)); d < 110*time.Minute || d > 121*time.Minute || x.From != "192.0.2.0/24" || x.Expired {
		t.Error(d, x)
	}
	if _, err := a.accessGrant(ctx, rpc.SupportGrant{Name: "again", Key: testKeyA, Hours: 2}); code(err) != "ssh_key_exists" {
		t.Error(err)
	}
	b, _ := os.ReadFile(f)
	if n := rootKeyCount(); n != 0 { // a key that ends does not replace the own one
		t.Error(n, string(b))
	}
	old := `expiry-time="202001010000" ` + testKeyB + " " // ended long ago
	old = strings.Replace(old, " other ", " "+accessMark+"0123456789ab Old", 1)
	if err := os.WriteFile(f, append([]byte(testKeyB+"\n"+old+"\n"), b...), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := a.accessList(ctx, rpc.Empty{})
	if err != nil || len(l.Access) != 1 || l.Access[0].Name != "Support staff" {
		t.Fatal(l, err)
	}
	if _, err := a.accessRevoke(ctx, rpc.SupportRevoke{ID: "000000000000"}); code(err) != "not_found" {
		t.Error(err)
	}
	if _, err := a.accessRevoke(ctx, rpc.SupportRevoke{ID: x.ID}); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(f); strings.TrimSpace(string(b)) != testKeyB {
		t.Errorf("own keys changed: %s", b)
	}
}

func TestSupportReportHidesSecrets(t *testing.T) {
	a := newTestEnv(t).a
	swap(t, &supportCmd, func(context.Context, ...string) (string, error) {
		return `login password=abc123 token: "t0k" Authorization: Bearer zzz api_key='k9' ok=1`, nil
	})
	r, err := a.supportReport(context.Background(), rpc.Empty{})
	if err != nil || !strings.Contains(r.Text, "ok=1") || !strings.Contains(r.Text, "== Memory") {
		t.Fatal(r.Text, err)
	}
	for _, s := range []string{"abc123", "t0k", "zzz", "k9"} {
		if strings.Contains(r.Text, s) {
			t.Error("shown:", s)
		}
	}
}

func TestQuotaMounts(t *testing.T) {
	f := filepath.Join(t.TempDir(), "m")
	swap(t, &procMounts, f)
	_ = os.WriteFile(f, []byte("/dev/a / xfs rw,noquota 0 0\n/dev/b /home ext4 rw,usrquota 0 0\n/dev/c /home2 btrfs rw 0 0\n"), 0o600)
	l := quotaMounts()
	if len(l) != 2 || l[0].Mount != "/home" || !l[0].On || !l[0].Supported || l[1].Supported {
		t.Fatal(l)
	}
	_ = os.WriteFile(f, []byte("/dev/a / xfs rw,noquota 0 0\n"), 0o600)
	if l = quotaMounts(); len(l) != 1 || l[0].Mount != "/" || l[0].On {
		t.Fatal(l)
	}
}
