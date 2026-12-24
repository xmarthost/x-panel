// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestCustomization(t *testing.T) {
	e := newEnv(t)
	c := mustLoginAdmin(t, e)
	put := func(body any, want int) string {
		code, out := c.call("PUT", "/api/v1/admin/customization", body)
		if code != want {
			t.Fatalf("%v: %d %v", body, code, out)
		}
		return mustJSON(out)
	}
	if b := put(BrandReq{Primary: "#ffee00"}, 400); !strings.Contains(b, "color_too_light") {
		t.Fatal(b)
	}
	put(BrandReq{Primary: "red;}"}, 400)
	put(BrandReq{HelpURL: "javascript:alert(1)"}, 400)
	put(BrandReq{Company: "Example Hosting", Primary: "#1D4ED8", HelpURL: "https://help.e2e.test/"}, 200)

	var pic bytes.Buffer
	_ = png.Encode(&pic, image.NewGray(image.Rect(0, 0, 40, 20)))
	if code, out := c.call("PUT", "/api/v1/admin/customization/logo", BrandFileReq{Data: base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>"))}); code != 400 {
		t.Fatalf("no picture: %d %v", code, out)
	}
	if code, out := c.call("PUT", "/api/v1/admin/customization/other", BrandFileReq{}); code != 404 {
		t.Fatalf("unknown kind: %d %v", code, out)
	}
	if code, out := c.call("PUT", "/api/v1/admin/customization/logo", BrandFileReq{Data: base64.StdEncoding.EncodeToString(pic.Bytes())}); code != 200 {
		t.Fatalf("logo: %d %s", code, out)
	}
	var m struct {
		Brand map[string]string `json:"brand"`
	}
	_ = json.Unmarshal(e.do(e.user, req{method: "GET", path: "/api/v1/meta"}, nil).Body.Bytes(), &m)
	if m.Brand["company"] != "Example Hosting" || m.Brand["primary"] != "#1d4ed8" || m.Brand["logo"] == "" {
		t.Fatalf("meta: %+v", m)
	}
	w := e.do(e.user, req{method: "GET", path: m.Brand["logo"]}, nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), pic.Bytes()) {
		t.Fatalf("picture: %d %v", w.Code, w.Header())
	}
	c.call("DELETE", "/api/v1/admin/customization/logo", nil)
	if w := e.do(e.user, req{method: "GET", path: "/brand/logo"}, nil); w.Code != 404 {
		t.Fatalf("removed picture: %d", w.Code)
	}
}

func TestDefaultThemes(t *testing.T) {
	e := newEnv(t)
	old := e.tenant("themeold", "themeold.e2e.test")
	c := mustLoginAdmin(t, e)
	theme := func(id int64) (v string) {
		_ = e.srv.Store.DB.QueryRow(`SELECT theme FROM users WHERE id=?`, id).Scan(&v)
		return
	}
	if code, out := c.call("PUT", "/api/v1/admin/themes", ThemeReq{Area: "user", Theme: "dark"}); code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	if theme(old.ID) != "light" {
		t.Fatal("an existing account changed")
	}
	if n := e.tenant("themenew", "themenew.e2e.test"); theme(n.ID) != "dark" {
		t.Fatal("a new account does not get the default")
	}
	c.call("PUT", "/api/v1/admin/themes", ThemeReq{Area: "user", Theme: "dark", Existing: true})
	if theme(old.ID) != "dark" {
		t.Fatal("existing accounts were asked for")
	}
	if code, out := c.call("PUT", "/api/v1/admin/themes", ThemeReq{Area: "user", Theme: "pink"}); code != 400 {
		t.Fatalf("%d %v", code, out)
	}
}

func TestPanelUpgrade(t *testing.T) {
	e := newEnv(t)
	c := mustLoginAdmin(t, e)
	e.srv.Version = "1.2.1"
	latest := "1.3.0"
	rel := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rel/latest/download/latest.txt" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(latest + "\n"))
	}))
	defer rel.Close()
	oldClient := releaseClient
	releaseClient = rel.Client()
	defer func() { releaseClient = oldClient }()

	if code, out := c.call("PUT", "/api/v1/admin/panel-upgrade", PanelUpPrefs{URL: "http://plain.e2e.test"}); code != 400 {
		t.Fatalf("plain http: %d %v", code, out)
	}
	if code, out := c.call("PUT", "/api/v1/admin/panel-upgrade", PanelUpPrefs{URL: rel.URL + "/rel/", Auto: true}); code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	start := func(force bool) int {
		code, _ := c.call("POST", "/api/v1/admin/panel-upgrade", PanelUpReq{Force: force})
		return code
	}
	if code := start(false); code != 200 {
		t.Fatalf("start: %d", code)
	}
	l := e.ag.find(rpc.MPanelUpStart)
	if len(l) != 1 {
		t.Fatalf("calls: %v", l)
	}
	if b, _ := json.Marshal(l[0].Params); !strings.Contains(string(b), `"version":"1.3.0"`) || !strings.Contains(string(b), rel.URL+`/rel"`) {
		t.Fatalf("params: %s", b)
	}
	latest = "1.2.1"
	if start(false) != 409 || start(true) != 200 {
		t.Fatal("up to date: only with force")
	}
	latest = "<html>"
	if start(true) != 422 {
		t.Fatal("an answer that is no version was accepted")
	}

	// by itself: once in the chosen hour, only for a newer release
	e.ag.reset()
	latest = "1.2.1"
	day := func(d, h int) time.Time { return time.Date(2026, 5, d, h, 5, 0, 0, time.Local) }
	e.srv.panelUpTick(context.Background(), day(1, 3))
	latest = "1.10.0"
	e.srv.panelUpTick(context.Background(), day(2, 9))
	if n := len(e.ag.find(rpc.MPanelUpStart)); n != 0 {
		t.Fatalf("started %d times", n)
	}
	e.srv.panelUpTick(context.Background(), day(3, 3))
	e.srv.panelUpTick(context.Background(), day(3, 3))
	if n := len(e.ag.find(rpc.MPanelUpStart)); n != 1 {
		t.Fatalf("started %d times", n)
	}
}
