package agent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestMailboxRestrict(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if err := e.a.claim(kindMail, "t.test", "tenant", ""); err != nil {
		t.Fatal(err)
	}
	pw := e.a.dovecotPasswd()
	const line = "a@t.test:{SHA512-CRYPT}$6$s$h:1500:1500::/h/a::\n"
	if err := os.WriteFile(pw, []byte(line), 0o640); err != nil {
		t.Fatal(err)
	}
	set := func(in, login bool, out string) {
		t.Helper()
		if _, err := e.a.mailboxRestrict(ctx, rpc.MailRestrict{User: "tenant", Email: "a@t.test", StopIncoming: in, StopLogin: login, Outgoing: out}); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	pd := e.a.postfixDir()
	set(true, true, "hold")
	if !strings.Contains(read(filepath.Join(pd, mapNoRecv)), "a@t.test REJECT") || !strings.Contains(read(filepath.Join(pd, mapNoSend)), "a@t.test HOLD") || !strings.Contains(read(pw), "a@t.test:"+mailLoginPrefix+"{SHA512") {
		t.Fatalf("not restricted: %s", read(pw))
	}
	// suspending the account and back keeps the mailbox's own restriction
	if err := e.a.setMailLock(1500, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.mailboxPassword(ctx, rpc.Mailbox{User: "tenant", Email: "a@t.test", Password: "Another-Pass-2026"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(pw), "a@t.test:"+mailLockPrefix+mailLoginPrefix+"{") {
		t.Fatalf("locks lost with a new password: %s", read(pw))
	}
	if err := e.a.setMailLock(1500, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(pw), "a@t.test:"+mailLoginPrefix+"{") {
		t.Fatalf("login restriction lost: %s", read(pw))
	}
	set(false, false, "allow")
	if strings.Contains(read(filepath.Join(pd, mapNoRecv))+read(filepath.Join(pd, mapNoSend)), "a@t.test") || strings.Contains(read(pw), "{CRYPT}") {
		t.Fatal("restrictions not removed")
	}
	set(true, false, "suspend")
	if err := e.a.dropRestrictions(ctx, func(k string) bool { return k == "a@t.test" }); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(filepath.Join(pd, mapNoRecv))+read(filepath.Join(pd, mapNoSend)), "a@t.test") {
		t.Fatal("left behind after deleting")
	}
	if _, err := e.a.mailboxRestrict(ctx, rpc.MailRestrict{User: "other", Email: "a@t.test"}); err == nil {
		t.Fatal("another account changed the mailbox")
	}
}

func TestHeldMail(t *testing.T) {
	ids := heldIDs([]byte(`{"queue_name":"hold","queue_id":"4Zx1"}` + "\n" + `{"queue_name":"deferred","queue_id":"AAA"}` + "\nnoise\n" + `{"queue_name":"hold","queue_id":"-d ALL"}`))
	if !reflect.DeepEqual(ids, []string{"4Zx1"}) {
		t.Fatal(ids)
	}
	env := "*** ENVELOPE RECORDS ***\nnamed_attribute: sasl_username=a@t.test\nsender: b@t.test\n"
	if !sentBy(env, "a@t.test") || sentBy(env, "b@t.test") {
		t.Fatal("wrong sender")
	}
}

func TestSentByAccount(t *testing.T) {
	p := rpc.MailUnhold{User: "alice", Hostname: "Server.e2e.test", Domains: []string{"alice.e2e.test"}}
	for env, want := range map[string]bool{
		"sender: x@other.test\nnamed_attribute: sasl_username=Info@alice.e2e.test\n": true,
		"sender: alice@server.e2e.test\n":                                            true,
		"sender: alice\n":                                                            true,
		"sender: shop@alice.e2e.test\n":                                              true,
		"sender: shop@alice.e2e.test\nnamed_attribute: sasl_username=b@bob.test\n":   false,
		"sender: bob@server.e2e.test\n":                                              false,
		"":                                                                           false,
	} {
		if sentByAccount(env, p) != want {
			t.Errorf("%q: not %t", env, want)
		}
	}
}

func init() { milterWait = 0 }
