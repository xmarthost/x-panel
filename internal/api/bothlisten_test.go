// SPDX-License-Identifier: Apache-2.0

package api

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestBothListener(t *testing.T) {
	cert, err := selfSigned("panel.e2e.test")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, TLSConfig: &tls.Config{Certificates: []tls.Certificate{*cert}},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "secure") })}
	defer srv.Close()
	go func() { _ = srv.ServeTLS(&bothListener{ln, "panel.e2e.test", 2087}, "", "") }()
	addr := ln.Addr().String()
	hc := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := hc.Get("http://" + addr + "/a?b=1")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if to := res.Header.Get("Location"); res.StatusCode != 302 || to != "https://panel.e2e.test:2087/a?b=1" {
		t.Errorf("http: %d %q", res.StatusCode, to)
	}
	if res, err = hc.Get("https://" + addr + "/"); err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "secure" {
		t.Errorf("https: %q", b)
	}
}
