// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
)

// bothListener is a port with TLS where a visitor who typed http:// is sent
// to https:// instead of reading an error.
type bothListener struct {
	net.Listener
	hostname string
	port     int
}

func (l *bothListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &bothConn{Conn: c, l: l}, nil
}

// bothConn looks at the first byte, in the goroutine of the connection and
// under its time limit for the handshake.
type bothConn struct {
	net.Conn
	l    *bothListener
	seen bool
}

func (c *bothConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if c.seen || n == 0 {
		return n, err
	}
	c.seen = true
	if b[0] < 'A' || b[0] > 'Z' { // a TLS record starts with 0x16, a request with its method
		return n, err
	}
	rd := io.LimitReader(io.MultiReader(bytes.NewReader(bytes.Clone(b[:n])), c.Conn), 64<<10)
	if r, err := http.ReadRequest(bufio.NewReader(rd)); err == nil {
		if to := httpsTarget(c.l.hostname, c.l.port, r); to != "" {
			_, _ = fmt.Fprintf(c.Conn, "HTTP/1.1 302 Found\r\nLocation: %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", to)
		}
	}
	return 0, io.EOF
}
