// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

func TestServiceConfigPages(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	for _, p := range []string{"web", "web_index", "web_ips", "web_memory", "web_logs", "logs", "ftp", "mailbox", "webdisk", "webservices"} {
		if code, b := a.call("GET", "/api/v1/admin/service-config/"+p, nil); code != 200 || b["settings"] == nil {
			t.Fatalf("%s: %d %v", p, code, b)
		}
	}
	if code, _ := a.call("GET", "/api/v1/admin/service-config/nope", nil); code != 404 {
		t.Fatal("unknown page", code)
	}
	put := func(p string, v map[string]string) (int, map[string]any) {
		return a.call("PUT", "/api/v1/admin/service-config/"+p, map[string]any{"values": v})
	}
	e.ag.reset()
	if code, b := put("web", map[string]string{"wa_keepalive_timeout": "9"}); code != 200 {
		t.Fatal(code, b)
	}
	var w svcconf.Web
	if c := e.ag.find(rpc.MSvcWeb); len(c) == 0 || json.Unmarshal(c[len(c)-1].Params, &w) != nil || w.KeepAliveTimeout != 9 {
		t.Fatalf("the agent got %+v", w)
	}
	// a setting of another page is not taken here
	if code, _ := put("web", map[string]string{"ft_idle": "9"}); code != 400 {
		t.Fatal("key of another page", code)
	}
	e.ag.fail[rpc.MSvcFTP] = &rpc.Error{Code: "svc_per_ip", Message: "no"} // what the agent says
	if code, b := put("ftp", map[string]string{"ft_per_ip": "5000"}); code != 400 || b["error"] != "svc_per_ip" {
		t.Fatal(code, b)
	}
	// refused by the service: the stored value stays the old one
	e.ag.fail[rpc.MSvcFTP] = &rpc.Error{Code: "ftp_config_invalid", Message: "no"}
	if code, b := put("ftp", map[string]string{"ft_idle": "33"}); code != 422 {
		t.Fatal(code, b)
	}
	delete(e.ag.fail, rpc.MSvcFTP)
	if v := e.srv.Store.Get("ft_idle", "unset"); v == "33" {
		t.Fatal("a refused value was kept")
	}
	if code, _ := mustLogin(t, e, e.user, e.tenant("svcu", "svcu.e2e.test").Username, "192.0.2.9").call("GET", "/api/v1/admin/service-config/web", nil); code == 200 {
		t.Fatal("an account can read it")
	}
}

func TestServiceManager(t *testing.T) {
	e := newEnv(t)
	a := mustLoginAdmin(t, e)
	code, b := a.call("GET", "/api/v1/admin/service-manager", nil)
	if code != 200 {
		t.Fatal(code, b)
	}
	if code, _ := a.call("PUT", "/api/v1/admin/service-manager", SvcManagerReq{Services: []SvcManagerItem{{Unit: "evil"}}}); code != 400 {
		t.Fatal("unknown service", code)
	}
	l := b["services"].([]any)
	if len(l) == 0 {
		return
	}
	x := l[0].(map[string]any)
	code, b = a.call("PUT", "/api/v1/admin/service-manager", SvcManagerReq{Services: []SvcManagerItem{{Unit: x["unit"].(string), Enabled: x["enabled"].(bool), Monitor: false}}})
	if code != 200 || !strings.Contains(e.srv.Store.Get(keyUnmonitored, ""), x["unit"].(string)) {
		t.Fatal(code, b)
	}
}
