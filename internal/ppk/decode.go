// SPDX-License-Identifier: Apache-2.0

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
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"math/big"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/ssh"
)

var (
	// ErrFormat: the text is not a complete key file.
	ErrFormat = errors.New("not a PuTTY key file")
	// ErrNoPassphrase: the key is encrypted and none was given.
	ErrNoPassphrase = errors.New("the key has a passphrase")
	// ErrPassphrase: wrong passphrase (or a changed file).
	ErrPassphrase = errors.New("wrong passphrase")
)

const mark = "PuTTY-User-Key-File-"

// Is tells whether a text looks like a PuTTY key file.
func Is(text string) bool { return strings.HasPrefix(strings.TrimSpace(text), mark) }

type file struct {
	version       int
	alg           string
	head          map[string]string
	public, priv  []byte
	macHash       func() hash.Hash
	key, iv, macK []byte
}

func parse(text string) (*file, error) {
	if len(text) > 64<<10 {
		return nil, ErrFormat
	}
	f := &file{head: map[string]string{}}
	rows := strings.Split(strings.ReplaceAll(strings.TrimSpace(text), "\r", ""), "\n")
	for i := 0; i < len(rows); i++ {
		k, v, ok := strings.Cut(rows[i], ": ")
		if !ok {
			return nil, ErrFormat
		}
		switch {
		case i == 0:
			f.version, _ = strconv.Atoi(strings.TrimPrefix(k, mark))
			f.alg = v
		case k == "Public-Lines" || k == "Private-Lines":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > len(rows)-i-1 {
				return nil, ErrFormat
			}
			b, err := base64.StdEncoding.DecodeString(strings.Join(rows[i+1:i+1+n], ""))
			if err != nil {
				return nil, ErrFormat
			}
			if i += n; k == "Public-Lines" {
				f.public = b
			} else {
				f.priv = b
			}
		default:
			f.head[k] = v
		}
	}
	if (f.version != 2 && f.version != 3) || len(f.public) == 0 || len(f.priv) == 0 || f.head["Private-MAC"] == "" {
		return nil, ErrFormat
	}
	return f, nil
}

// keys derives the encryption and the MAC key.
func (f *file) keys(passphrase string) error {
	enc := f.head["Encryption"] == "aes256-cbc"
	if f.version == 2 {
		mac := sha1.Sum([]byte("putty-private-key-file-mac-key" + passphrase)) //nolint:gosec
		f.macHash, f.macK = sha1.New, mac[:]
		if enc {
			a := sha1.Sum(append([]byte{0, 0, 0, 0}, passphrase...)) //nolint:gosec
			b := sha1.Sum(append([]byte{0, 0, 0, 1}, passphrase...)) //nolint:gosec
			f.key, f.iv = append(a[:], b[:]...)[:32], make([]byte, aes.BlockSize)
		}
		return nil
	}
	f.macHash = sha256.New
	if !enc {
		return nil
	}
	num := func(k string, most uint64) uint64 {
		n, err := strconv.ParseUint(f.head[k], 10, 32)
		if err != nil || n > most {
			return 0
		}
		return n
	}
	mem, passes, par := num("Argon2-Memory", 64<<10), num("Argon2-Passes", 1000), num("Argon2-Parallelism", 16)
	salt, err := hex.DecodeString(f.head["Argon2-Salt"])
	// the product bounds the time a file can cost
	if err != nil || mem == 0 || passes == 0 || par == 0 || mem*passes > 2<<20 {
		return ErrFormat
	}
	derive := argon2.IDKey
	switch f.head["Key-Derivation"] {
	case "Argon2id":
	case "Argon2i":
		derive = argon2.Key
	default: // Argon2d exists in the format, but no program offers it by default
		return ErrType
	}
	k := derive([]byte(passphrase), salt, uint32(passes), uint32(mem), uint8(par), 80)
	f.key, f.iv, f.macK = k[:32], k[32:48], k[48:]
	return nil
}

// Decode reads a key file and returns the private key and its comment.
func Decode(text, passphrase string) (any, string, error) {
	f, err := parse(text)
	if err != nil {
		return nil, "", err
	}
	enc, comment := f.head["Encryption"], f.head["Comment"]
	switch enc {
	case "none":
		passphrase = ""
	case "aes256-cbc":
		if passphrase == "" {
			return nil, "", ErrNoPassphrase
		}
		if len(f.priv)%aes.BlockSize != 0 {
			return nil, "", ErrFormat
		}
	default:
		return nil, "", ErrType
	}
	if err := f.keys(passphrase); err != nil {
		return nil, "", err
	}
	plain := f.priv
	if f.key != nil {
		c, err := aes.NewCipher(f.key)
		if err != nil {
			return nil, "", err
		}
		plain = make([]byte, len(f.priv))
		cipher.NewCBCDecrypter(c, f.iv).CryptBlocks(plain, f.priv)
	}
	var data bytes.Buffer
	for _, v := range [][]byte{[]byte(f.alg), []byte(enc), []byte(comment), f.public, plain} {
		str(&data, v)
	}
	m := hmac.New(f.macHash, f.macK)
	m.Write(data.Bytes())
	if want, err := hex.DecodeString(f.head["Private-MAC"]); err != nil || !hmac.Equal(want, m.Sum(nil)) {
		if f.key != nil {
			return nil, "", ErrPassphrase
		}
		return nil, "", ErrFormat
	}
	k, err := build(f.alg, f.public, plain)
	return k, comment, err
}

// next cuts one length-prefixed value off.
func next(b *[]byte) []byte {
	if len(*b) < 4 {
		return nil
	}
	n := binary.BigEndian.Uint32(*b)
	if uint64(n) > uint64(len(*b)-4) {
		return nil
	}
	v := (*b)[4 : 4+n]
	*b = (*b)[4+n:]
	return v
}

func build(alg string, public, priv []byte) (any, error) {
	pub, err := ssh.ParsePublicKey(public)
	if err != nil || pub.Type() != alg {
		return nil, ErrType
	}
	cp, ok := pub.(ssh.CryptoPublicKey)
	if !ok {
		return nil, ErrType
	}
	big1 := func() *big.Int { return new(big.Int).SetBytes(next(&priv)) }
	switch p := cp.CryptoPublicKey().(type) {
	case *rsa.PublicKey:
		k := &rsa.PrivateKey{PublicKey: *p, D: big1()}
		k.Primes = []*big.Int{big1(), big1()}
		if k.Validate() != nil {
			return nil, ErrFormat
		}
		k.Precompute()
		return k, nil
	case ed25519.PublicKey:
		seed := next(&priv)
		if len(seed) == 0 || len(seed) > ed25519.SeedSize {
			return nil, ErrFormat
		}
		k := ed25519.NewKeyFromSeed(append(bytes.Clone(seed), make([]byte, ed25519.SeedSize-len(seed))...))
		if !p.Equal(k.Public()) {
			return nil, ErrFormat
		}
		return k, nil
	case *ecdsa.PublicKey:
		n := (p.Curve.Params().BitSize + 7) / 8
		d := big1()
		if d.BitLen() > n*8 {
			return nil, ErrFormat
		}
		k, err := ecdsa.ParseRawPrivateKey(p.Curve, d.FillBytes(make([]byte, n)))
		if err != nil || !k.PublicKey.Equal(p) {
			return nil, ErrFormat
		}
		return k, nil
	}
	return nil, ErrType
}
