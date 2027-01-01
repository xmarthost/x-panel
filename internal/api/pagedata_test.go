// SPDX-License-Identifier: Apache-2.0

package api

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestPageDataSeed(t *testing.T) {
	for realm, pages := range pageDataSeed() {
		if realm != RealmAdmin && realm != RealmUser && realm != RealmWebmail {
			t.Errorf("realm %q", realm)
		}
		for p, calls := range pages {
			for _, c := range calls {
				if !strings.HasPrefix(c, "/") || reNoPageData.MatchString(c) || len(calls) > pageDataCalls {
					t.Errorf("%s %s: %s", realm, p, c)
				}
			}
		}
	}
}

func TestPageNotes(t *testing.T) {
	var n pageNotes
	n.learn("k", "/a") // no page was sent
	n.mu.Lock()
	n.get("k").sent = time.Now()
	n.mu.Unlock()
	for _, c := range []string{"/user/domains", "/user/domains", "/user/files/download?path=x", "/meta", "/user/x?domain=a.test"} {
		n.learn("k", c)
	}
	if got := strings.Join(n.m["k"].calls, " "); got != "/user/domains /user/x?domain=a.test" {
		t.Fatal(got)
	}
	n.skip("k", "/user/domains", pageDataRest)
	if p := n.m["k"]; len(p.calls) != 1 || !p.rest["/user/domains"].After(time.Now()) {
		t.Fatalf("%+v", p)
	}
	n.m["k"].sent = time.Now().Add(-time.Minute)
	n.learn("k", "/late")
	if len(n.m["k"].calls) != 1 {
		t.Fatal("learned a call long after the page")
	}
}

func TestPageCarriesItsData(t *testing.T) {
	e := newEnv(t)
	e.srv.Static = fstest.MapFS{"index.html": {Data: []byte(`<html><body class="x"><div></div></body></html>`)}}
	e.tenant("alice", "alice.test")
	get := func(s *sess, path string) (map[string]pageAnswer, string) {
		w := e.do(e.user, req{method: "GET", path: path, headers: map[string]string{"Sec-Fetch-Dest": "document"}}, s)
		_, rest, ok := strings.Cut(w.Body.String(), `<body class="x">`+"\n\t\t"+`<script type="application/json" id="xp-data">`)
		raw, _, ok2 := strings.Cut(rest, "</script><div></div>")
		var m map[string]pageAnswer
		if !ok || !ok2 || json.Unmarshal([]byte(raw), &m) != nil || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
		return m, raw
	}
	m, raw := get(nil, "/login")
	if m["/meta"].Status != 200 || m["/auth/me"].Status != 401 || len(m) != 2 || strings.Contains(raw, "csrf") {
		t.Fatalf("login page: %s", raw)
	}
	s := mustLogin(t, e, e.user, "alice", "")
	if m, _ = get(s, "/domains"); m["/auth/me"].Status != 200 || !strings.Contains(string(m["/auth/me"].Data), s.csrf) {
		t.Fatalf("%v", m)
	}
	// what the page asks for afterwards is inside the next time, for this user only
	ref := map[string]string{"Sec-Fetch-Dest": "empty", "Referer": "http://example.com" + s.base + "/domains"}
	e.do(e.user, req{method: "GET", path: "/api/v1/user/cron", headers: ref}, s)
	if m, _ = get(s, "/domains"); m["/user/cron"].Status != 200 {
		t.Fatalf("not learned: %v", m)
	}
	e.tenant("bob", "bob.test")
	if m, _ = get(mustLogin(t, e, e.user, "bob", "198.51.100.9"), "/domains"); m["/user/cron"].Status != 0 || strings.Contains(string(m["/auth/me"].Data), "alice") {
		t.Fatalf("learned for somebody else: %v", m)
	}
	// a page that is not signed in any more carries nothing of the account
	s.base = "/xpsess0000000000"
	if m, _ = get(s, "/domains"); len(m) != 2 || m["/auth/me"].Status != 401 {
		t.Fatalf("%v", m)
	}
}
