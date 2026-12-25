// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWayBackFromPlugins(t *testing.T) {
	h := sessionPath{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(r.URL.Path)) })}
	for _, c := range [][3]string{
		{"/cpsess0123456789/", "", "/xpsess0123456789/"}, {"/cpsess0123456789/frontend/jupiter/", "", "/xpsess0123456789/"},
		{"/cpsess0123456789/scripts/command", "", "/xpsess0123456789/"}, {"/cpsess0123456789/frontend/jupiter/x/index.live.php", "", ""},
		{"/xpsess0123456789/", "", ""}, {"/logout/", "http://example.com/cpsess0123456789/frontend/jupiter/x/", "/xpsess0123456789/logout"},
		{"/cpsess0123456789/webmail/jupiter/index.html?mailclient=none", "", "/xpsess0123456789/"}, {"/cpsess0123456789/logout/", "", "/xpsess0123456789/logout"},
		{"/logout/", "http://evil.test/cpsess0123456789/", ""}, {"/logout/", "", ""},
	} {
		r := httptest.NewRequest("GET", c[0], nil)
		r.Header.Set("Referer", c[1])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := w.Header().Get("Location"); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
}
