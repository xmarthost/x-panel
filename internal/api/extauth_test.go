// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func idToken(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "x." + base64.RawURLEncoding.EncodeToString(b) + ".x"
}

func TestIDToken(t *testing.T) {
	now := time.Unix(1000, 0)
	good := func() map[string]any {
		return map[string]any{"iss": "https://i.test", "sub": "1", "aud": "c", "exp": 2000, "nonce": "n"}
	}
	if _, err := checkIDToken(idToken(good()), "https://i.test", "c", "n", now); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"iss": "https://j.test", "sub": "", "aud": []string{"c", "d"}, "exp": 900, "nonce": "m"} {
		c := good()
		c[k] = v
		if _, err := checkIDToken(idToken(c), "https://i.test", "c", "n", now); err == nil {
			t.Errorf("bad %s accepted", k)
		}
	}
	c := good()
	c["iss"], c["tid"] = "https://m.test/abc-1/v2.0", "abc-1"
	if _, err := checkIDToken(idToken(c), "https://m.test/{tenantid}/v2.0", "c", "n", now); err != nil {
		t.Fatal(err)
	}
}

func TestExternalLogin(t *testing.T) {
	e := newEnv(t)
	e.srv.Cfg.SecretKeyFile = filepath.Join(t.TempDir(), "secret.key")
	nonce, sub, form := "", "s-1", url.Values{}
	old := extHTTP
	t.Cleanup(func() { extHTTP = old })
	extHTTP = func(_ *Server, r *http.Request) (int, []byte, error) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			b, _ := io.ReadAll(r.Body)
			form, _ = url.ParseQuery(string(b))
			return 200, []byte(`{"id_token":"` + idToken(map[string]any{"iss": "https://i.test", "sub": sub, "aud": "cid", "exp": time.Now().Unix() + 600, "nonce": nonce, "email": "bob@i.test"}) + `"}`), nil
		}
		return 200, []byte(`{"issuer":"https://i.test","authorization_endpoint":"https://i.test/auth","token_endpoint":"https://i.test/token","token_endpoint_auth_methods_supported":["client_secret_post"]}`), nil
	}
	a := mustLoginAdmin(t, e)
	e.tenant("bob", "bob.test")
	e.tenant("eve", "eve.test")
	in := map[string]any{"name": "Own", "discovery": "https://i.test/.well-known/openid-configuration", "client_id": "cid", "user": true}
	if c, m := a.call("PUT", "/api/v1/admin/external-auth/own", in); c != 400 || m["error"] != "secret_required" {
		t.Fatal(c, m)
	}
	in["secret"] = "geheim-1"
	c, m := a.call("PUT", "/api/v1/admin/external-auth/own", in)
	if b, _ := json.Marshal(m); c != 200 || strings.Contains(string(b), "geheim") {
		t.Fatal(c, m)
	}

	host := strings.SplitN(e.srv.extBase(httptest.NewRequest("GET", "/", nil).WithContext(t.Context())), "://", 2)[1]
	jar, n := map[string]string{}, 0
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		n++ // the logins of one address are limited per second
		r.Host, r.RemoteAddr = host, "192.0.2."+strconv.Itoa(100+n)+":1000"
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		for k, v := range jar {
			r.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		w := httptest.NewRecorder()
		e.user.ServeHTTP(w, r)
		for _, ck := range w.Result().Cookies() {
			if ck.Name == extCookie {
				jar[ck.Name] = ck.Value
			}
		}
		return w
	}
	// goes to the provider and back; returns where the browser lands
	trip := func() string {
		w := do("GET", extPath+"/own/start", "")
		u, _ := url.Parse(w.Header().Get("Location"))
		q := u.Query()
		if u.Host != "i.test" || q.Get("code_challenge") == "" || q.Get("client_id") != "cid" {
			t.Fatal(w.Code, u)
		}
		nonce = q.Get("nonce")
		w = do("GET", extPath+"/callback?code=abc&state="+q.Get("state"), "")
		if again := do("GET", extPath+"/callback?code=abc&state="+q.Get("state"), ""); !strings.Contains(again.Header().Get("Location"), "ext_expired") {
			t.Fatal("state used twice")
		}
		return w.Header().Get("Location")
	}
	ticket := func() string { return strings.TrimPrefix(trip(), "/login?ext=") }
	post := func(path string, v map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(v)
		w := do("POST", "/api/v1"+path, string(b))
		m := map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	tk := ticket()
	if form.Get("client_secret") != "geheim-1" || form.Get("code_verifier") == "" {
		t.Fatal(form)
	}
	if c, m := post("/auth/ext/finish", map[string]any{"ticket": tk}); c != 200 || m["link_required"] != true || m["csrf"] != nil {
		t.Fatal("unknown identity:", c, m)
	}
	if c, _ := post("/auth/login", map[string]any{"username": "bob", "password": "wrong-one", "ext": tk}); c != 401 {
		t.Fatal(c)
	}
	mine := jar[extCookie]
	jar[extCookie] = "other"
	if c, m := post("/auth/ext/finish", map[string]any{"ticket": tk}); c != 401 || m["error"] != "ext_expired" {
		t.Fatal("ticket in another browser:", c, m)
	}
	jar[extCookie] = mine
	if c, m := post("/auth/login", map[string]any{"username": "bob", "password": tPW, "ext": tk}); c != 200 || m["csrf"] == nil {
		t.Fatal(c, m)
	}
	tk = ticket()
	if c, m := post("/auth/ext/finish", map[string]any{"ticket": tk}); c != 200 || m["csrf"] == nil {
		t.Fatal("linked identity:", c, m)
	}
	if c, _ := post("/auth/ext/finish", map[string]any{"ticket": tk}); c != 401 {
		t.Fatal("ticket used twice")
	}
	if c, m := post("/auth/login", map[string]any{"username": "eve", "password": tPW, "ext": ticket()}); c != 409 || m["error"] != "ext_linked_elsewhere" {
		t.Fatal("identity of somebody else:", c, m)
	}
	nonce0 := do("GET", extPath+"/own/start", "")
	u, _ := url.Parse(nonce0.Header().Get("Location"))
	nonce = "wrong"
	if l := do("GET", extPath+"/callback?code=abc&state="+u.Query().Get("state"), "").Header().Get("Location"); l != "/login?ext_error=ext_provider_failed" {
		t.Fatal("wrong nonce:", l)
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET totp_enabled=1 WHERE username='bob'`); err != nil {
		t.Fatal(err)
	}
	if c, m := post("/auth/ext/finish", map[string]any{"ticket": ticket()}); c != 200 || m["totp_required"] != true || m["csrf"] != nil {
		t.Fatal("second factor:", c, m)
	}
	if _, err := e.srv.Store.DB.Exec(`UPDATE users SET totp_enabled=0, status='suspended' WHERE username='bob'`); err != nil {
		t.Fatal(err)
	}
	if c, m := post("/auth/ext/finish", map[string]any{"ticket": ticket()}); c != 403 || m["error"] != "account_suspended" {
		t.Fatal(c, m)
	}
	if c, m := a.call("DELETE", "/api/v1/admin/external-auth/own/users/bob", nil); c != 200 {
		t.Fatal(c, m)
	}
	if c, m := post("/auth/ext/finish", map[string]any{"ticket": ticket()}); c != 200 || m["link_required"] != true {
		t.Fatal(c, m)
	}
	// linking from the panel
	v := mustLogin(t, e, e.user, "eve", "192.0.2.78")
	if c, m := v.call("POST", "/api/v1/account/external/own/link", nil); c != 200 && c != 409 {
		t.Fatal(c, m)
	}
	in["user"] = false
	delete(in, "secret")
	if c, m := a.call("PUT", "/api/v1/admin/external-auth/own", in); c != 200 {
		t.Fatal(c, m)
	}
	if l := do("GET", extPath+"/own/start", "").Header().Get("Location"); l != "/login?ext_error=ext_provider_off" {
		t.Fatal(l)
	}
	if c, m := a.call("DELETE", "/api/v1/admin/external-auth/own", nil); c != 200 {
		t.Fatal(c, m)
	}
}
