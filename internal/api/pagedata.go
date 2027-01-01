// SPDX-License-Identifier: Apache-2.0

package api

// A page arrives complete: the answers it is going to ask for travel inside
// its HTML, so that the browser draws it once, with its contents.
//
// Which questions a page asks is known from pagedata.json (made by opening
// every page once) and learned from what the browser of a user asks right
// after a page was sent. They are answered by the panel's own router with the
// session of the visitor: nobody gets more than by asking.

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/distro"
)

const (
	pageDataWait  = 2500 * time.Millisecond // a page does not wait longer for its data
	pageDataLearn = 4 * time.Second         // what is asked this long after a page belongs to it
	pageDataCalls = 14
	pageDataBytes = 512 << 10
	pageDataPages = 2000
	pageDataRest  = 10 * time.Minute // a refused question is left out this long
	pageDataSlow  = time.Minute      // and one that came too late
)

//go:embed pagedata.json
var pageDataFile []byte

// pageDataSeed: realm -> path -> API paths.
var pageDataSeed = sync.OnceValue(func() map[string]map[string][]string {
	m := map[string]map[string][]string{}
	_ = json.Unmarshal(pageDataFile, &m)
	return m
})

// reNoPageData are answers that are files, streams or belong to a click.
var reNoPageData = regexp.MustCompile(`/(ws|stream|download|export|openapi|archive)(/|\?|$)|download=|/terminal|/jobs/|/events`)

type pageNote struct {
	sent  time.Time
	calls []string
	rest  map[string]time.Time // left out until
}

type pageNotes struct {
	mu sync.Mutex
	m  map[string]*pageNote // realm, user and address of the page
}

func pageKey(r *http.Request, page string) string {
	u := userOf(r)
	if u == nil {
		return ""
	}
	box := ""
	if ss := sessionOf(r); ss != nil {
		box = ss.Mailbox
	}
	return realmOf(r) + " " + u.Username + " " + box + " " + page
}

func (n *pageNotes) get(k string) *pageNote {
	if n.m == nil || len(n.m) >= pageDataPages && n.m[k] == nil {
		n.m = map[string]*pageNote{}
	}
	p := n.m[k]
	if p == nil {
		p = &pageNote{rest: map[string]time.Time{}}
		n.m[k] = p
	}
	return p
}

// learnPageData notes what a page asks for when it opens.
func (s *Server) learnPageData(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if call, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/v1/"); ok && r.Method == http.MethodGet && r.Header.Get("Sec-Fetch-Dest") == "empty" && userOf(r) != nil {
			if ref, err := url.Parse(r.Referer()); err == nil && ref.Host == r.Host {
				page := ref.Path
				if m := reSessPath.FindStringSubmatch(page); m != nil {
					page = m[2]
				}
				if call = "/" + call; r.URL.RawQuery != "" {
					call += "?" + r.URL.RawQuery
				}
				s.pageNotes.learn(pageKey(r, pageAddress(page, ref.RawQuery)), call)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func pageAddress(path, query string) string {
	if path = strings.TrimRight(path, "/"); path == "" {
		path = "/"
	}
	if query != "" {
		path += "?" + query
	}
	return path
}

func (n *pageNotes) learn(key, call string) {
	if len(call) > 500 || reNoPageData.MatchString(call) || call == "/meta" || call == "/auth/me" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	p := n.m[key]
	if p == nil || time.Since(p.sent) > pageDataLearn || len(p.calls) >= pageDataCalls {
		return
	}
	for _, c := range p.calls {
		if c == call {
			return
		}
	}
	p.calls = append(p.calls, call)
}

// pageAnswer is one answer inside a page.
type pageAnswer struct {
	Status int             `json:"s"`
	Total  string          `json:"t,omitempty"`
	Data   json.RawMessage `json:"d"`
}

// pageData answers the questions of a page, all at once.
func (s *Server) pageData(r *http.Request) map[string]pageAnswer {
	page := pageAddress(r.URL.Path, r.URL.RawQuery)
	calls, key := []string{"/meta", "/auth/me"}, ""
	if userOf(r) != nil {
		key = pageKey(r, page)
		s.pageNotes.mu.Lock()
		p := s.pageNotes.get(key)
		p.sent = time.Now()
		seen := map[string]bool{}
		first := []string{"/account/activity?limit=10"} // the bell at the top
		if realmOf(r) == RealmWebmail {
			first = nil
		} else if realmOf(r) == RealmAdmin && userOf(r).Role == "admin" {
			first[0] = "/admin/audit?limit=10"
		}
		for _, c := range append(append(first, pageDataSeed()[realmOf(r)][page]...), p.calls...) {
			if !seen[c] && time.Now().After(p.rest[c]) {
				calls = append(calls, c)
			}
			seen[c] = true
		}
		s.pageNotes.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(r.Context(), pageDataWait)
	defer cancel()
	type reply struct {
		call string
		a    pageAnswer
		ok   bool
	}
	ch := make(chan reply, len(calls))
	for _, c := range calls {
		go func() {
			defer func() {
				if e := recover(); e != nil {
					s.Log.Warn("page data", "call", c, "err", e)
					ch <- reply{call: c}
				}
			}()
			a, ok := s.pageCall(ctx, r, c)
			ch <- reply{c, a, ok}
		}()
	}
	out, left := map[string]pageAnswer{}, map[string]bool{}
	for _, c := range calls {
		left[c] = true
	}
	for len(left) > 0 {
		select {
		case x := <-ch:
			if x.ok {
				out[x.call] = x.a
				delete(left, x.call)
			} else if left[x.call] {
				s.pageNotes.skip(key, x.call, pageDataRest)
				delete(left, x.call)
			}
		case <-ctx.Done():
			for c := range left {
				s.pageNotes.skip(key, c, pageDataSlow)
			}
			return out
		}
	}
	return out
}

func (n *pageNotes) skip(key, call string, rest time.Duration) {
	if key == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	p := n.get(key)
	p.rest[call] = time.Now().Add(rest)
	for i, c := range p.calls {
		if c == call { // learned again when the page still asks for it
			p.calls = append(p.calls[:i:i], p.calls[i+1:]...)
			break
		}
	}
}

func (s *Server) pageCall(ctx context.Context, from *http.Request, call string) (pageAnswer, bool) {
	r, err := http.NewRequestWithContext(context.WithValue(ctx, chi.RouteCtxKey, nil), http.MethodGet, "http://"+from.Host+"/api/v1"+call, nil)
	if err != nil {
		return pageAnswer{}, false
	}
	r.RemoteAddr = from.RemoteAddr
	r.Header.Set("User-Agent", from.UserAgent())
	r.Header.Set("Accept-Language", from.Header.Get("Accept-Language"))
	w := &compatWriter{h: http.Header{}}
	s.routers[realmOf(from)].ServeHTTP(w, r)
	a := pageAnswer{Status: w.code, Total: w.h.Get("X-Total-Count"), Data: w.b.Bytes()}
	nobody := w.code == http.StatusUnauthorized && call == "/auth/me"
	if w.code != http.StatusOK && !nobody || w.b.Len() == 0 || w.b.Len() > pageDataBytes || !strings.Contains(w.h.Get("Content-Type"), "application/json") || !json.Valid(a.Data) {
		return a, false
	}
	return a, true
}

// stripInfo is the line at the top of the administration, without asking the agent.
func (s *Server) stripInfo() map[string]any {
	out := map[string]any{"hostname": s.Cfg.Hostname}
	if m, err := distro.OSRelease("/"); err == nil {
		out["os"] = m["PRETTY_NAME"]
	}
	var si syscall.Sysinfo_t
	if syscall.Sysinfo(&si) == nil {
		l := [3]float64{}
		for i := range l {
			l[i] = math.Round(float64(si.Loads[i])/65536*100) / 100
		}
		out["load"] = l
	}
	return out
}

// withPageData puts the answers in front of the program of the page.
func (s *Server) withPageData(r *http.Request, html []byte) []byte {
	i := bytes.Index(html, []byte("<body"))
	if i < 0 {
		return html
	}
	j := bytes.IndexByte(html[i:], '>')
	if j < 0 {
		return html
	}
	b, err := json.Marshal(s.pageData(r)) // writes < as \u003c, also inside the answers
	if err != nil {
		return html
	}
	i += j + 1
	return bytes.Join([][]byte{html[:i], []byte("\n\t\t<script type=\"application/json\" id=\"xp-data\">"), b, []byte("</script>"), html[i:]}, nil)
}
