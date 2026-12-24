// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Sender Rewriting Scheme. A forwarded message keeps its sender, whose SPF
// record does not name this server, so many receivers refuse it. The envelope
// sender becomes an address of this server that leads back to the original.
// Postfix asks over its socketmap protocol; the answer is stateless.

const (
	srsPort   = 10047
	srsDays   = 21
	srsBase32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
)

type srs struct {
	key    []byte
	domain string
	now    func() time.Time
}

func (s srs) hash(parts ...string) string {
	h := hmac.New(sha1.New, s.key) // the scheme prescribes SHA-1; four characters are used
	h.Write([]byte(strings.ToLower(strings.Join(parts, ""))))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))[:4]
}

func (s srs) day(t time.Time) int { return int(t.Unix()/86400) % 1024 }

// forward rewrites a foreign sender. "" = leave it.
func (s srs) forward(addr string) string {
	i := strings.LastIndex(addr, "@")
	if i < 1 {
		return ""
	}
	local, dom := addr[:i], addr[i+1:]
	up := strings.ToUpper(local)
	if (strings.HasPrefix(up, "SRS0") || strings.HasPrefix(up, "SRS1")) && len(local) > 5 {
		host, rest := dom, local[4:] // rewritten by another server: keep a short way back
		if strings.HasPrefix(up, "SRS1") {
			f := strings.SplitN(local[5:], "=", 3)
			if len(f) != 3 {
				return ""
			}
			host, rest = f[1], f[2]
		}
		return "SRS1=" + s.hash(host, rest) + "=" + host + "=" + rest + "@" + s.domain
	}
	d := s.day(s.now())
	ts := string([]byte{srsBase32[d>>5], srsBase32[d&31]})
	return "SRS0=" + s.hash(ts, dom, local) + "=" + ts + "=" + dom + "=" + local + "@" + s.domain
}

// back turns a rewritten address into the original one.
func (s srs) back(addr string) string {
	i := strings.LastIndex(addr, "@")
	if i < 6 || !strings.EqualFold(addr[i+1:], s.domain) {
		return ""
	}
	local := addr[:i]
	switch strings.ToUpper(local[:5]) {
	case "SRS0=":
		f := strings.SplitN(local[5:], "=", 4)
		if len(f) != 4 || len(f[1]) != 2 || !hmac.Equal([]byte(strings.ToLower(f[0])), []byte(strings.ToLower(s.hash(f[1], f[2], f[3])))) {
			return ""
		}
		a, b := strings.IndexByte(srsBase32, strings.ToUpper(f[1])[0]), strings.IndexByte(srsBase32, strings.ToUpper(f[1])[1])
		if a < 0 || b < 0 || (s.day(s.now())-(a<<5|b)+1024)%1024 > srsDays {
			return ""
		}
		return f[3] + "@" + f[2]
	case "SRS1=":
		f := strings.SplitN(local[5:], "=", 3)
		if len(f) != 3 || !hmac.Equal([]byte(strings.ToLower(f[0])), []byte(strings.ToLower(s.hash(f[1], f[2])))) {
			return ""
		}
		return "SRS0" + f[2] + "@" + f[1]
	}
	return ""
}

func (a *Agent) srsKey() ([]byte, error) {
	f := filepath.Join(filepath.Dir(a.Cfg.ACMEDir), "srs.key")
	if b, err := os.ReadFile(f); err == nil && len(b) == 32 {
		return b, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, writeAtomic(f, b, 0o600, -1, -1)
}

func (a *Agent) serveSRS(ctx context.Context) {
	if a.Cfg.NoSystemd {
		return // no mail server to serve
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(srsPort))
	if err != nil {
		a.Log.Warn("sender rewriting", "err", err)
		return
	}
	go func() { <-ctx.Done(); _ = ln.Close() }()
	slots := make(chan struct{}, 64)
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(time.Second)
			continue
		}
		slots <- struct{}{}
		go func() {
			defer func() { _ = c.Close(); <-slots }()
			a.srsConn(c)
		}()
	}
}

func (a *Agent) srsConn(c io.ReadWriter) {
	r := bufio.NewReaderSize(c, 4096)
	for {
		if t, ok := c.(net.Conn); ok {
			_ = t.SetDeadline(time.Now().Add(5 * time.Minute))
		}
		q, err := readNetstring(r)
		if err != nil {
			return
		}
		ans := "NOTFOUND "
		if v := a.srsAnswer(q); v != "" {
			ans = "OK " + v
		}
		if _, err := fmt.Fprintf(c, "%d:%s,", len(ans), ans); err != nil {
			return
		}
	}
}

func readNetstring(r *bufio.Reader) (string, error) {
	n := 0
	for i := 0; ; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if b == ':' && i > 0 {
			break
		}
		if b < '0' || b > '9' || i > 4 {
			return "", errors.New("bad netstring")
		}
		n = n*10 + int(b-'0')
	}
	if n > 2048 {
		return "", errors.New("netstring too long")
	}
	b := make([]byte, n+1)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	if b[n] != ',' {
		return "", errors.New("bad netstring")
	}
	return string(b[:n]), nil
}

func (a *Agent) srsAnswer(q string) string {
	name, addr, ok := strings.Cut(q, " ")
	st := a.mailState()
	if !ok || st.SRS == "" || strings.ContainsAny(addr, " \t\r\n") {
		return ""
	}
	key, err := a.srsKey()
	if err != nil {
		a.Log.Warn("sender rewriting", "err", err)
		return ""
	}
	s := srs{key, st.SRS, time.Now}
	if name == "back" {
		return s.back(addr)
	}
	i := strings.LastIndex(addr, "@")
	if name != "forward" || i < 1 {
		return ""
	}
	dom := strings.ToLower(addr[i+1:])
	if dom == st.SRS || dom == "localhost" || !strings.Contains(dom, ".") {
		return ""
	}
	own, err := readMap(filepath.Join(a.postfixDir(), "vdomains"), " ")
	if err != nil {
		return ""
	}
	for _, kv := range own {
		if kv[0] == dom {
			return "" // our own domains name this server in SPF
		}
	}
	return s.forward(addr)
}
