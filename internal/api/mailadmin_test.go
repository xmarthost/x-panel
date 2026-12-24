// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailstat"
)

func TestMailAdmin(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	e.tenant("bob", "bob.test")
	e.ag.mu.Lock()
	if e.ag.result == nil {
		e.ag.result = map[string]any{}
	}
	e.ag.result[rpc.MMailStats] = mailstat.Report{Sent: []mailstat.Sender{{Login: "a@bob.test", Domain: "x.test", OK: 1, Messages: 1}, {User: "bob", Domain: "h.test", OK: 2, OutOK: 2, Messages: 2}, {Remote: true, OK: 5}, {Domain: "far.test", Failed: 1}}}
	e.ag.result[rpc.MMailPerms] = rpc.MailPermsResult{Accounts: []rpc.MailPermsAccount{{User: "bob", Checked: 4, Fixed: 1}}}
	e.ag.result[rpc.MProcHunt] = rpc.ProcHuntResult{Killed: []rpc.ProcHit{{PID: 9, User: "bob", Kind: "ircd", Command: "./pine"}}}
	e.ag.mu.Unlock()
	c, m := a.call("GET", "/api/v1/admin/mail-stats?from=100&to=200", nil)
	sent, _ := m["sent"].([]any)
	if c != 200 || len(sent) != 3 {
		t.Fatal(c, m)
	}
	for i, want := range []string{"bob", "-remote-", "-system-"} {
		if got := sent[i].(map[string]any)["account"]; got != want {
			t.Errorf("%v, want %s", got, want)
		}
	}
	if x := sent[0].(map[string]any); x["ok"] != 3.0 || x["domain"] != "bob.test" {
		t.Error(x)
	}
	if c, _ := a.call("GET", "/api/v1/admin/mail-stats?from=200&to=100", nil); c != 400 {
		t.Error(c)
	}
	if c, m := a.call("POST", "/api/v1/admin/mail-permissions", map[string]any{}); c != 200 || m["job_id"] == nil {
		t.Fatal(c, m)
	}
	out, err := e.srv.runMailPerms(context.Background(), nil)
	if b, _ := json.Marshal(out); err != nil || string(b) != `{"accounts":[{"user":"bob","checked":4,"fixed":1}]}` {
		t.Fatal(string(b), err)
	}
	if c, m := a.call("PUT", "/api/v1/admin/spamd", map[string]any{"children": 99}); c != 400 || m["field"] != "children" {
		t.Error(c, m)
	}
	e.srv.killerTick(context.Background())
	if n := len(e.ag.find(rpc.MProcHunt)); n != 0 {
		t.Error("it hunts before the first save:", n)
	}
	if c, _ := a.call("PUT", "/api/v1/admin/process-killer", map[string]any{"kinds": []string{"init"}, "trusted": []string{}}); c != 400 {
		t.Error(c)
	}
	if c, m := a.call("PUT", "/api/v1/admin/process-killer", map[string]any{"kinds": []string{"ircd"}, "trusted": []string{"amy", " amy "}}); c != 200 || len(m["trusted"].([]any)) != 1 {
		t.Error(c, m)
	}
	e.srv.killerTick(context.Background())
	if n := len(e.ag.find(rpc.MProcHunt)); n != 1 {
		t.Error("hunts:", n)
	}
}
