// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The PEAR installer speaks HTTP/1.1 but cannot read chunked answers, which
// pear.php.net sends now and then, and it asks without TLS. While it works it
// gets a relay on the loopback address as its proxy: that one fetches the
// files over HTTPS and hands them on with a plain length. It serves nothing
// but the public files of the PEAR and PECL servers.

const (
	pearHost = "pear.php.net"
	peclHost = "pecl.php.net"
)

var pearOrigin, peclOrigin = "https://" + pearHost, "https://" + peclHost // tests

type pearRelay struct{ c *http.Client }

func (p pearRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path, host, origin := r.URL.EscapedPath(), pearHost, pearOrigin
	if r.URL.Hostname() == peclHost {
		host, origin = peclHost, peclOrigin
	}
	if r.Method != http.MethodGet || r.URL.Hostname() != host ||
		!(strings.HasPrefix(path, "/rest/") || strings.HasPrefix(path, "/get/") || path == "/channel.xml") {
		http.Error(w, "refused", http.StatusForbidden)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, origin+path, nil)
	if err != nil {
		http.Error(w, "bad address", http.StatusBadRequest)
		return
	}
	res, err := p.c.Do(req)
	if err == nil && res.StatusCode >= 500 { // these servers fail now and then
		res.Body.Close()
		err = http.ErrServerClosed
	}
	if err != nil && r.Context().Err() == nil {
		res, err = p.c.Do(req)
	}
	if err != nil {
		http.Error(w, "not reachable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	const limit = 64 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(b) > limit {
		http.Error(w, "not readable", http.StatusBadGateway)
		return
	}
	if strings.HasPrefix(path, "/rest/") { // links in the lists come back here too
		b = bytes.ReplaceAll(b, []byte("https://"+host+"/"), []byte("http://"+host+"/"))
	}
	for _, h := range []string{"Content-Type", "Content-Disposition", "Last-Modified"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Connection", "close")
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(b)
}

// startPearRelay returns the proxy address and a function that ends it.
func startPearRelay() (string, func(), error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{Handler: pearRelay{&http.Client{Timeout: 2 * time.Minute}}, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	return "http://" + l.Addr().String(), func() { _ = srv.Close() }, nil
}
