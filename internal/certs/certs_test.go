// SPDX-License-Identifier: Apache-2.0

package certs

import (
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"testing"
	"time"
)

func TestKeysAndRequests(t *testing.T) {
	for _, kind := range []string{"rsa-2048", "ecdsa-p256", "ecdsa-p384"} {
		k, err := NewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		p, err := KeyPEM(k)
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParseKey(append([]byte("# a note\n"), p...))
		if err != nil || KeyID(back.Public()) != KeyID(k.Public()) || KeyType(back.Public()) != kind {
			t.Fatalf("%s: %v %s", kind, err, KeyType(back.Public()))
		}
		names := []string{"a.e2e.test", "*.a.e2e.test"}
		c, err := NewSelfSigned(k, names, Subject{City: "X", Country: "PK"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		cs, err := ParseCerts(c)
		if err != nil || !SelfSigned(cs[0]) || KeyID(cs[0].PublicKey) != KeyID(k.Public()) {
			t.Fatal(kind, err)
		}
		if _, ok, err := Chain(c, nil, back, "b.a.e2e.test", x509.NewCertPool(), time.Now()); err != nil || !ok {
			t.Fatal(kind, ok, err)
		}
		if _, _, err := Chain(c, nil, back, "other.test", nil, time.Now()); !errors.Is(err, ErrName) {
			t.Fatal(err)
		}
		if _, _, err := Chain(c, nil, back, "a.e2e.test", nil, time.Now().AddDate(2, 0, 0)); !errors.Is(err, ErrExpired) {
			t.Fatal(err)
		}
		r, err := NewCSR(k, names, Subject{})
		if err != nil {
			t.Fatal(err)
		}
		if q, err := ParseCSR(r); err != nil || len(q.DNSNames) != 2 {
			t.Fatal(err)
		}
	}
	if _, err := ParseKey([]byte("-----BEGIN ENCRYPTED PRIVATE KEY-----\nAAAA\n-----END ENCRYPTED PRIVATE KEY-----\n")); !errors.Is(err, ErrKeyLocked) {
		t.Fatal(err)
	}
}

func TestChainOrder(t *testing.T) {
	key := func() crypto.Signer { k, _ := NewKey("ecdsa-p256"); return k }
	sign := func(cn string, ca bool, pub, by crypto.Signer, parent *x509.Certificate) *x509.Certificate {
		n, _ := rand.Int(rand.Reader, big.NewInt(1<<60))
		tpl := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: cn}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: ca, BasicConstraintsValid: true}
		if ca {
			tpl.KeyUsage = x509.KeyUsageCertSign
		} else {
			tpl.DNSNames = []string{cn}
		}
		if parent == nil {
			parent = tpl
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, parent, pub.Public(), by)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(der)
		return c
	}
	rk, m1, m2, lk := key(), key(), key(), key()
	root := sign("root", true, rk, rk, nil)
	a := sign("mid a", true, m1, rk, root)
	b := sign("mid b", true, m2, m1, a)
	leaf := sign("a.e2e.test", false, lk, m2, b)
	pool := x509.NewCertPool()
	pool.AddCert(root)
	chain, ok, err := Chain(CertPEM(leaf), CertPEM(root, a, b), lk, "a.e2e.test", pool, time.Now())
	if err != nil || !ok || len(chain) != 3 || chain[1].Subject.CommonName != "mid b" || chain[2].Subject.CommonName != "mid a" {
		t.Fatal(len(chain), ok, err)
	}
	if _, ok, err := Chain(CertPEM(leaf), CertPEM(a), lk, "a.e2e.test", pool, time.Now()); err != nil || ok {
		t.Fatal("incomplete chain not seen", err)
	}
	if _, _, err := Chain(CertPEM(leaf), nil, rk, "a.e2e.test", pool, time.Now()); !errors.Is(err, ErrMismatch) {
		t.Fatal(err)
	}
}
