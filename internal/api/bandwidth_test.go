// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestBandwidthLimitBlocksSites(t *testing.T) {
	e := newEnv(t)
	u := e.tenant("bwuser", "bw.e2e.test")
	a := mustLoginAdmin(t, e)
	db, ctx := e.srv.Store.DB, t.Context()
	day := e.srv.Now().UTC().Format("2006-01-02")
	if _, err := db.Exec(`INSERT INTO bw_daily(domain,day,bytes,hits) VALUES('bw.e2e.test',?,?,1)`, day, 20<<20); err != nil {
		t.Fatal(err)
	}
	exceeded := func() (v bool) {
		if err := db.QueryRow(`SELECT bw_exceeded FROM users WHERE id=?`, u.ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	set := func(mb string) {
		if c, b := a.call("PUT", "/api/v1/admin/accounts/"+itoa64(u.ID)+"/modify", json.RawMessage(`{"limits":{"bandwidth_mb":`+mb+`}}`)); c != 200 {
			t.Fatalf("limit %s: %d %s", mb, c, b)
		}
	}
	e.ag.reset()
	set("10")
	if !exceeded() {
		t.Fatal("20 MB of 10 MB used and not blocked")
	}
	if c := e.ag.find(rpc.MVhostApply); c == nil || !strings.Contains(string(mustJSON(c)), `"exceeded":true`) {
		t.Fatalf("site not rendered as blocked: %v", c)
	}
	set("30")
	if exceeded() {
		t.Fatal("a higher limit does not open the sites")
	}
	// FTP belongs to the same limit
	if _, err := db.Exec(`INSERT INTO bw_hourly(domain,service,hour,bytes) VALUES('bw.e2e.test','ftp',?,?),('bw.e2e.test','http',?,?)`, e.srv.Now().Unix()/3600*3600, 15<<20, e.srv.Now().Unix()/3600*3600, 20<<20); err != nil {
		t.Fatal(err)
	}
	e.srv.bandwidthEnforce(ctx, 0)
	if !exceeded() {
		t.Fatal("20 MB web and 15 MB FTP of 30 MB used and not blocked")
	}
	_, b := a.call("GET", "/api/v1/admin/bandwidth", nil)
	acc, _ := b["accounts"].([]any)
	if len(acc) != 1 || acc[0].(map[string]any)["ftp_bytes"] != float64(15<<20) || acc[0].(map[string]any)["limit_mb"] != float64(30) || acc[0].(map[string]any)["blocked"] != true {
		t.Fatalf("%v", acc)
	}
	set("10")
	if c, b := a.call("POST", "/api/v1/admin/bandwidth/lift", json.RawMessage(`{}`)); c != 200 || b["unblocked"] != float64(1) {
		t.Fatalf("lift: %d %s", c, b)
	}
	e.srv.bandwidthEnforce(ctx, 0)
	if exceeded() {
		t.Fatal("blocked again in the same month")
	}
}

func TestLogRetentionDefault(t *testing.T) {
	e := newEnv(t)
	u := e.tenant("logs", "logs.e2e.test")
	a := mustLoginAdmin(t, e)
	put := func(days string) {
		if c, b := a.call("PUT", "/api/v1/admin/log-retention", json.RawMessage(`{"accounts":[`+itoa64(u.ID)+`],"days":`+days+`}`)); c != 200 {
			t.Fatalf("%s: %d %s", days, c, b)
		}
	}
	put("12")
	if p := e.srv.logPrefs(t.Context(), u.ID); p.RetentionDays != 12 || !p.Archive {
		t.Fatalf("%+v", p)
	}
	put("null")
	_, b := a.call("GET", "/api/v1/admin/log-retention", nil)
	if rows, _ := b["accounts"].([]any); len(rows) == 0 || rows[0].(map[string]any)["days"] != nil {
		t.Fatalf("%v", b)
	}
}
