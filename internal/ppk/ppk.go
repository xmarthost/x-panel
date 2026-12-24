// SPDX-License-Identifier: Apache-2.0

// Package ppk writes SSH private keys in the format of PuTTY and WinSCP
// (version 2, which old and new versions read) and reads versions 2 and 3.
package ppk

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // fixed by the file format
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/ssh"
)

// ErrType means that the format has no place for this kind of key.
var ErrType = errors.New("unsupported key type")

func str(b *bytes.Buffer, v []byte) {
	_ = binary.Write(b, binary.BigEndian, uint32(len(v)))
	b.Write(v)
}

func mpint(b *bytes.Buffer, n *big.Int) {
	v := n.Bytes()
	if len(v) > 0 && v[0]&0x80 != 0 {
		v = append([]byte{0}, v...)
	}
	str(b, v)
}

// Encode converts a key as ssh.ParseRawPrivateKey returns it. With a
// passphrase the private part is encrypted.
func Encode(key any, comment, passphrase string) ([]byte, error) {
	if p, ok := key.(*ed25519.PrivateKey); ok {
		key = *p
	}
	var priv bytes.Buffer
	switch k := key.(type) {
	case *rsa.PrivateKey:
		if len(k.Primes) != 2 {
			return nil, ErrType
		}
		mpint(&priv, k.D)
		mpint(&priv, k.Primes[0])
		mpint(&priv, k.Primes[1])
		mpint(&priv, new(big.Int).ModInverse(k.Primes[1], k.Primes[0]))
	case ed25519.PrivateKey:
		str(&priv, k.Seed())
	case *ecdsa.PrivateKey:
		b, err := k.Bytes()
		if err != nil {
			return nil, ErrType
		}
		mpint(&priv, new(big.Int).SetBytes(b))
	default:
		return nil, ErrType
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return nil, ErrType
	}
	comment = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, comment)
	alg, pub, enc := signer.PublicKey().Type(), signer.PublicKey().Marshal(), "none"
	plain := priv.Bytes()
	if passphrase != "" {
		enc = "aes256-cbc"
		if n := len(plain) % aes.BlockSize; n != 0 {
			pad := sha1.Sum(plain) //nolint:gosec
			plain = append(plain, pad[:aes.BlockSize-n]...)
		}
	}
	macKey := sha1.Sum([]byte("putty-private-key-file-mac-key" + passphrase)) //nolint:gosec
	m := hmac.New(sha1.New, macKey[:])
	var data bytes.Buffer
	for _, v := range [][]byte{[]byte(alg), []byte(enc), []byte(comment), pub, plain} {
		str(&data, v)
	}
	m.Write(data.Bytes())
	secret := plain
	if passphrase != "" {
		a := sha1.Sum(append([]byte{0, 0, 0, 0}, passphrase...)) //nolint:gosec
		b := sha1.Sum(append([]byte{0, 0, 0, 1}, passphrase...)) //nolint:gosec
		c, err := aes.NewCipher(append(a[:], b[:]...)[:32])
		if err != nil {
			return nil, err
		}
		secret = make([]byte, len(plain))
		cipher.NewCBCEncrypter(c, make([]byte, aes.BlockSize)).CryptBlocks(secret, plain)
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "PuTTY-User-Key-File-2: %s\r\nEncryption: %s\r\nComment: %s\r\n", alg, enc, comment)
	lines(&out, "Public", pub)
	lines(&out, "Private", secret)
	fmt.Fprintf(&out, "Private-MAC: %s\r\n", hex.EncodeToString(m.Sum(nil)))
	return out.Bytes(), nil
}

func lines(out *bytes.Buffer, name string, v []byte) {
	s := base64.StdEncoding.EncodeToString(v)
	fmt.Fprintf(out, "%s-Lines: %d\r\n", name, (len(s)+63)/64)
	for len(s) > 0 {
		n := min(64, len(s))
		out.WriteString(s[:n] + "\r\n")
		s = s[n:]
	}
}
