// SPDX-License-Identifier: Apache-2.0

// Package fcgi serves a folder with PHP programs: the files itself, the
// scripts through a PHP-FPM socket. The panel uses it for the webmail and
// phpMyAdmin, so these need no web server.
package fcgi

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// App is one program below a prefix of the address.
type App struct {
	Prefix string // "/3rdparty/roundcube/"
	Dir    string
	Socket string
	Port   int
	Deny   *regexp.Regexp // path below the prefix that is never served
	Client func(*http.Request) string
	Max    int64 // largest request body
	// Base is what stands before Prefix in the address the browser uses, e.g.
	// "/xpsess0123456789"; Env adds parameters. NoStore: pages are not kept by
	// the browser. All three are optional.
	Base    func(*http.Request) string
	Env     func(*http.Request) [][2]string
	NoStore bool
}

const (
	begin, end, params, stdin, stdout, stderr = 1, 3, 4, 5, 6, 7
	maxRecord                                 = 65535
)

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rel, ok := strings.CutPrefix(path.Clean(r.URL.Path), strings.TrimSuffix(a.Prefix, "/"))
	if !ok || strings.Contains(r.URL.Path, "\x00") {
		http.NotFound(w, r)
		return
	}
	rel = strings.TrimPrefix(rel, "/")
	if strings.HasPrefix(rel, ".") || strings.Contains(rel, "/.") || a.Deny != nil && a.Deny.MatchString(rel+"/") {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	file := filepath.Join(a.Dir, filepath.FromSlash(rel))
	fi, err := os.Stat(file)
	if err == nil && fi.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			// relative: the address may carry the session in front
			http.Redirect(w, r, path.Base(r.URL.Path)+"/", http.StatusMovedPermanently)
			return
		}
		rel, file = path.Join(rel, "index.php"), filepath.Join(file, "index.php")
		fi, err = os.Stat(file)
	}
	if err != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if !strings.HasSuffix(rel, ".php") {
		http.ServeFile(w, r, file)
		return
	}
	if err := a.php(w, r, a.Prefix+rel, file); err != nil {
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
	}
}

func pair(b []byte, k, v string) []byte {
	for _, n := range []int{len(k), len(v)} {
		if n < 128 {
			b = append(b, byte(n))
		} else {
			b = binary.BigEndian.AppendUint32(b, uint32(n)|1<<31) // #nosec G115 -- header sizes are limited by net/http
		}
	}
	return append(append(b, k...), v...)
}

func record(w io.Writer, kind byte, body []byte) error {
	h := []byte{1, kind, 0, 1, byte(len(body) >> 8), byte(len(body)), 0, 0} // #nosec G115 -- at most maxRecord
	if _, err := w.Write(h); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

func stream(w io.Writer, kind byte, r io.Reader) error {
	b := make([]byte, 32<<10)
	for {
		n, err := r.Read(b)
		if n > 0 {
			if e := record(w, kind, b[:n]); e != nil {
				return e
			}
		}
		if errors.Is(err, io.EOF) {
			return record(w, kind, nil)
		}
		if err != nil {
			return err
		}
	}
}

func (a *App) env(r *http.Request, script, file string, length int64) []byte {
	host, port, _ := net.SplitHostPort(r.RemoteAddr)
	if a.Client != nil {
		host = a.Client(r)
	}
	base := ""
	if a.Base != nil {
		base = a.Base(r)
	}
	script = base + script
	kvs := [][2]string{
		{"GATEWAY_INTERFACE", "CGI/1.1"}, {"SERVER_SOFTWARE", "xpanel"}, {"SERVER_PROTOCOL", r.Proto}, {"REQUEST_METHOD", r.Method},
		{"QUERY_STRING", r.URL.RawQuery}, {"REQUEST_URI", base + r.URL.RequestURI()}, {"SCRIPT_NAME", script}, {"DOCUMENT_URI", script},
		{"SCRIPT_FILENAME", file}, {"DOCUMENT_ROOT", a.Dir}, {"REMOTE_ADDR", host}, {"REMOTE_PORT", port}, {"SERVER_ADDR", "127.0.0.1"},
		{"SERVER_PORT", strconv.Itoa(a.Port)}, {"SERVER_NAME", hostName(r.Host)}, {"HTTP_HOST", r.Host}, {"HTTPS", "on"}, {"REQUEST_SCHEME", "https"},
		{"CONTENT_TYPE", r.Header.Get("Content-Type")}, {"CONTENT_LENGTH", strconv.FormatInt(length, 10)}, {"REDIRECT_STATUS", "200"},
	}
	if a.Env != nil {
		kvs = append(kvs, a.Env(r)...)
	}
	var b []byte
	for _, kv := range kvs {
		b = pair(b, kv[0], kv[1])
	}
	for k, v := range r.Header {
		n := strings.ToUpper(strings.ReplaceAll(k, "-", "_"))
		if n == "PROXY" || n == "CONTENT_TYPE" || n == "CONTENT_LENGTH" || strings.Contains(k, "_") {
			continue
		}
		sep := ", "
		if n == "COOKIE" {
			sep = "; "
		}
		b = pair(b, "HTTP_"+n, strings.Join(v, sep))
	}
	return b
}

func hostName(h string) string {
	if n, _, err := net.SplitHostPort(h); err == nil {
		return n
	}
	return h
}

func (a *App) php(w http.ResponseWriter, r *http.Request, script, file string) error {
	body, length := r.Body, r.ContentLength
	if a.Max > 0 && length > a.Max {
		http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
		return nil
	}
	if length < 0 { // PHP needs the size first
		f, err := os.CreateTemp("", "fcgi")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		defer f.Close()
		if length, err = io.Copy(f, http.MaxBytesReader(w, r.Body, a.Max)); err != nil {
			http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
			return nil //nolint:nilerr // answered
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		body = f
	}
	c, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(r.Context(), "unix", a.Socket)
	if err != nil {
		return err
	}
	defer c.Close()
	stop := make(chan struct{})
	defer close(stop)
	go func() { // the visitor left: PHP may stop
		select {
		case <-r.Context().Done():
			c.Close()
		case <-stop:
		}
	}()
	bw := bufio.NewWriter(c)
	if err := record(bw, begin, []byte{0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return err
	}
	e := a.env(r, script, file, length)
	for len(e) > 0 {
		n := min(len(e), maxRecord)
		if err := record(bw, params, e[:n]); err != nil {
			return err
		}
		e = e[n:]
	}
	if err := record(bw, params, nil); err != nil {
		return err
	}
	go func() { // PHP may answer before it has read everything
		if stream(bw, stdin, body) == nil {
			_ = bw.Flush()
		}
	}()
	out, in := io.Pipe()
	defer out.Close()
	go func() { in.CloseWithError(demux(c, in)) }()
	return answer(w, r, out, a.NoStore)
}

func demux(r io.Reader, w io.Writer) error {
	br := bufio.NewReader(r)
	var h [8]byte
	for {
		if _, err := io.ReadFull(br, h[:]); err != nil {
			return err
		}
		n := int64(binary.BigEndian.Uint16(h[4:6]))
		dst := io.Discard
		if h[1] == stdout {
			dst = w
		}
		if _, err := io.CopyN(dst, br, n); err != nil {
			return err
		}
		if _, err := io.CopyN(io.Discard, br, int64(h[6])); err != nil {
			return err
		}
		if h[1] == end {
			return io.EOF
		}
	}
}

func answer(w http.ResponseWriter, r *http.Request, out io.Reader, noStore bool) error {
	br := bufio.NewReader(out)
	hd, err := textproto.NewReader(br).ReadMIMEHeader()
	if err != nil {
		return fmt.Errorf("php: %w", err)
	}
	code := http.StatusOK
	if s := hd.Get("Status"); s != "" {
		if code, err = strconv.Atoi(strings.Fields(s + " ")[0]); err != nil || code < 200 || code > 599 {
			return errors.New("php: status")
		}
		hd.Del("Status")
	} else if hd.Get("Location") != "" {
		code = http.StatusFound
	}
	for k, v := range hd {
		if k != "Connection" && k != "Transfer-Encoding" {
			w.Header()[k] = v
		}
	}
	// phpMyAdmin lets the browser keep a redirect for hours: the way to the end
	// of a login was then used again after the next login
	if code >= 300 && code < 400 && code != http.StatusNotModified || noStore && strings.HasPrefix(hd.Get("Content-Type"), "text/html") {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Del("Expires")
	}
	w.WriteHeader(code)
	if r.Method == http.MethodHead {
		return nil
	}
	b, fl := make([]byte, 32<<10), http.NewResponseController(w)
	for {
		n, err := br.Read(b)
		if n > 0 {
			if _, e := w.Write(b[:n]); e != nil {
				return nil //nolint:nilerr // the visitor left
			}
			if br.Buffered() == 0 {
				_ = fl.Flush()
			}
		}
		if err != nil {
			return nil //nolint:nilerr // the answer has begun
		}
	}
}
