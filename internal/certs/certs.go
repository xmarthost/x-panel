// SPDX-License-Identifier: Apache-2.0

// Package certs reads and makes private keys, certificates and signing
// requests in PEM form.
package certs

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// Problems with what somebody pasted; the text is the error code.
var (
	ErrKey       = errors.New("ssl_bad_key")
	ErrKeyLocked = errors.New("ssl_key_encrypted")
	ErrCert      = errors.New("ssl_bad_cert")
	ErrMismatch  = errors.New("ssl_key_mismatch")
	ErrExpired   = errors.New("ssl_cert_expired")
	ErrName      = errors.New("ssl_cert_name")
	ErrWeak      = errors.New("ssl_key_weak")
)

// KeyTypes in the order they are offered; the first is the default.
var KeyTypes = []string{"rsa-2048", "ecdsa-p384", "ecdsa-p256", "rsa-4096"}

// NewKey makes a private key of one of KeyTypes.
func NewKey(kind string) (crypto.Signer, error) {
	switch kind {
	case "rsa-2048":
		return rsa.GenerateKey(rand.Reader, 2048)
	case "rsa-4096":
		return rsa.GenerateKey(rand.Reader, 4096)
	case "ecdsa-p256":
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "ecdsa-p384":
		return ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	}
	return nil, errors.New("unknown key type")
}

// KeyPEM writes a key in the traditional form that every web server reads.
func KeyPEM(k crypto.Signer) ([]byte, error) {
	switch v := k.(type) {
	case *rsa.PrivateKey:
		return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(v)}), nil
	case *ecdsa.PrivateKey:
		b, err := x509.MarshalECPrivateKey(v)
		if err != nil {
			return nil, err
		}
		return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: b}), nil
	}
	return nil, ErrKey
}

// ParseKey reads the first private key of a PEM text.
func ParseKey(b []byte) (crypto.Signer, error) {
	for rest := b; ; {
		var blk *pem.Block
		if blk, rest = pem.Decode(rest); blk == nil {
			return nil, ErrKey
		}
		if blk.Type == "ENCRYPTED PRIVATE KEY" || strings.Contains(blk.Headers["Proc-Type"], "ENCRYPTED") {
			return nil, ErrKeyLocked
		}
		if !strings.HasSuffix(blk.Type, "PRIVATE KEY") {
			continue
		}
		var k any
		var err error
		if k, err = x509.ParsePKCS8PrivateKey(blk.Bytes); err != nil {
			if k, err = x509.ParsePKCS1PrivateKey(blk.Bytes); err != nil {
				if k, err = x509.ParseECPrivateKey(blk.Bytes); err != nil {
					return nil, ErrKey
				}
			}
		}
		switch v := k.(type) {
		case *rsa.PrivateKey:
			if v.N.BitLen() < 2048 {
				return nil, ErrWeak
			}
			return v, nil
		case *ecdsa.PrivateKey:
			return v, nil
		}
		return nil, ErrKey
	}
}

// KeyType names the type of a public key, e.g. rsa-2048 or ecdsa-p256.
func KeyType(pub any) string {
	switch v := pub.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("rsa-%d", v.N.BitLen())
	case *ecdsa.PublicKey:
		return fmt.Sprintf("ecdsa-p%d", v.Curve.Params().BitSize)
	}
	return "other"
}

// KeyID is the same for a key and for everything made with it.
func KeyID(pub any) string {
	b, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	return hash(b)
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:20])
}

// CertID identifies a certificate.
func CertID(c *x509.Certificate) string { return hash(c.Raw) }

// ParseCerts reads every certificate of a PEM text.
func ParseCerts(b []byte) ([]*x509.Certificate, error) {
	out := []*x509.Certificate{}
	for {
		blk, rest := pem.Decode(b)
		if blk == nil {
			break
		}
		b = rest
		if blk.Type != "CERTIFICATE" {
			continue
		}
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			return nil, ErrCert
		}
		if out = append(out, c); len(out) > 20 {
			return nil, ErrCert
		}
	}
	if len(out) == 0 {
		return nil, ErrCert
	}
	return out, nil
}

// CertPEM writes certificates one after the other.
func CertPEM(cs ...*x509.Certificate) []byte {
	var b bytes.Buffer
	for _, c := range cs {
		_ = pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
	}
	return b.Bytes()
}

// SelfSigned reports whether a certificate vouches for itself.
func SelfSigned(c *x509.Certificate) bool {
	return bytes.Equal(c.RawIssuer, c.RawSubject) && c.CheckSignatureFrom(&x509.Certificate{Raw: c.Raw, PublicKey: c.PublicKey,
		PublicKeyAlgorithm: c.PublicKeyAlgorithm, Version: 3, BasicConstraintsValid: true, IsCA: true, RawSubject: c.RawSubject, KeyUsage: x509.KeyUsageCertSign}) == nil
}

// Names are the host names a certificate secures.
func Names(c *x509.Certificate) []string {
	if len(c.DNSNames) == 0 && c.Subject.CommonName != "" {
		return []string{c.Subject.CommonName}
	}
	return c.DNSNames
}

// Chain checks a certificate for one domain and returns it with its issuers in
// the order a web server sends them. complete is false when the way to a
// known authority is not there.
func Chain(cert, bundle []byte, key crypto.Signer, domain string, roots *x509.CertPool, now time.Time) (chain []*x509.Certificate, complete bool, err error) {
	all, err := ParseCerts(cert)
	if err != nil {
		return nil, false, err
	}
	leaf := all[0]
	if len(bytes.TrimSpace(bundle)) > 0 {
		more, err := ParseCerts(bundle)
		if err != nil {
			return nil, false, err
		}
		all = append(all, more...)
	}
	if KeyID(leaf.PublicKey) != KeyID(key.Public()) {
		return nil, false, ErrMismatch
	}
	if now.After(leaf.NotAfter) {
		return nil, false, ErrExpired
	}
	if leaf.VerifyHostname(domain) != nil {
		return nil, false, ErrName
	}
	chain = []*x509.Certificate{leaf}
	used := map[string]bool{CertID(leaf): true}
	for cur := leaf; !SelfSigned(cur); {
		var next *x509.Certificate
		for _, c := range all {
			if !used[CertID(c)] && bytes.Equal(c.RawSubject, cur.RawIssuer) && cur.CheckSignatureFrom(c) == nil {
				next = c
				break
			}
		}
		if next == nil || SelfSigned(next) { // the root itself is not sent
			break
		}
		used[CertID(next)] = true
		chain = append(chain, next)
		cur = next
	}
	mid := x509.NewCertPool()
	for _, c := range chain[1:] {
		mid.AddCert(c)
	}
	_, verr := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: mid, CurrentTime: now})
	return chain, verr == nil || SelfSigned(leaf), nil
}

// Subject is what a request or a self-signed certificate says about its owner.
type Subject struct {
	City, State, Country, Company, Division, Email string
}

func (s Subject) name(cn string) pkix.Name {
	one := func(v string) []string {
		if v == "" {
			return nil
		}
		return []string{v}
	}
	return pkix.Name{CommonName: cn, Locality: one(s.City), Province: one(s.State), Country: one(s.Country), Organization: one(s.Company), OrganizationalUnit: one(s.Division)}
}

func commonName(names []string) string {
	for _, n := range names {
		if len(n) <= 64 { // the limit of the field
			return n
		}
	}
	return ""
}

// NewSelfSigned makes a certificate for one year.
func NewSelfSigned(key crypto.Signer, names []string, s Subject, now time.Time) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	use := x509.KeyUsageDigitalSignature
	if _, ok := key.(*rsa.PrivateKey); ok {
		use |= x509.KeyUsageKeyEncipherment
	}
	t := &x509.Certificate{SerialNumber: serial, Subject: s.name(commonName(names)), DNSNames: names, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(1, 0, 0),
		KeyUsage: use, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	if s.Email != "" {
		t.EmailAddresses = []string{s.Email}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, t, key.Public(), key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// NewCSR makes a certificate signing request.
func NewCSR(key crypto.Signer, names []string, s Subject) ([]byte, error) {
	t := &x509.CertificateRequest{Subject: s.name(commonName(names)), DNSNames: names}
	if s.Email != "" {
		t.EmailAddresses = []string{s.Email}
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, t, key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), nil
}

// ParseCSR reads a certificate signing request.
func ParseCSR(b []byte) (*x509.CertificateRequest, error) {
	for {
		blk, rest := pem.Decode(b)
		if blk == nil {
			return nil, ErrCert
		}
		b = rest
		if strings.HasSuffix(blk.Type, "CERTIFICATE REQUEST") {
			return x509.ParseCertificateRequest(blk.Bytes)
		}
	}
}
