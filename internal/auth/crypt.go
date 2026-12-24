// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"hash"
	"regexp"
	"strconv"
	"strings"
)

// Password hashes of the operating system (SHA-crypt, "$5$" and "$6$"):
// accounts that come from another server keep their password. The algorithm
// is public domain (Ulrich Drepper, "Unix crypt using SHA-256 and SHA-512").

var cryptRe = regexp.MustCompile(`^\$[56]\$(?:rounds=[0-9]{1,9}\$)?[^$:\s]{1,64}\$[./0-9A-Za-z]{43,86}$`)

// IsCrypt says whether hash is a password hash CheckPassword can verify.
func IsCrypt(hash string) bool {
	return cryptRe.MatchString(hash) && cryptRounds(hash) <= 1_000_000
}

func cryptRounds(h string) int {
	if p := strings.Split(h, "$"); len(p) == 5 {
		n, err := strconv.Atoi(strings.TrimPrefix(p[2], "rounds="))
		if err != nil {
			return 1 << 30
		}
		return max(n, 1000)
	}
	return 5000
}

func checkCrypt(stored, pw string) bool {
	if !IsCrypt(stored) || len(pw) > 256 {
		return false
	}
	p := strings.Split(stored, "$")
	return subtle.ConstantTimeCompare([]byte(shaCrypt(p[1] == "6", pw, p[len(p)-2], cryptRounds(stored))), []byte(p[len(p)-1])) == 1
}

const cryptAlphabet = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// CryptPassword is the $6$ hash of a password, for the operating system.
func CryptPassword(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	for i, c := range salt {
		salt[i] = cryptAlphabet[c&63]
	}
	return "$6$" + string(salt) + "$" + shaCrypt(true, pw, string(salt), 5000)
}

func shaCrypt(long bool, pw, salt string, rounds int) string {
	mk := func() hash.Hash { return sha256.New() }
	if long {
		mk = func() hash.Hash { return sha512.New() }
	}
	if len(salt) > 16 {
		salt = salt[:16]
	}
	key, s := []byte(pw), []byte(salt)
	sum := func(parts ...[]byte) []byte {
		h := mk()
		for _, x := range parts {
			h.Write(x)
		}
		return h.Sum(nil)
	}
	size := mk().Size()
	stretch := func(b []byte, n int) []byte { return bytes.Repeat(b, n/size+1)[:n] }

	b := sum(key, s, key)
	h := mk()
	h.Write(key)
	h.Write(s)
	h.Write(stretch(b, len(key)))
	for n := len(key); n > 0; n >>= 1 {
		if n&1 != 0 {
			h.Write(b)
		} else {
			h.Write(key)
		}
	}
	a := h.Sum(nil)
	dp := stretch(sum(bytes.Repeat(key, len(key))), len(key))
	ds := stretch(sum(bytes.Repeat(s, 16+int(a[0]))), len(s))
	c := a
	for i := range rounds {
		h := mk()
		if i&1 != 0 {
			h.Write(dp)
		} else {
			h.Write(c)
		}
		if i%3 != 0 {
			h.Write(ds)
		}
		if i%7 != 0 {
			h.Write(dp)
		}
		if i&1 != 0 {
			h.Write(c)
		} else {
			h.Write(dp)
		}
		c = h.Sum(nil)
	}

	const set = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	var out strings.Builder
	put := func(x, y, z byte, n int) {
		for v := uint(x)<<16 | uint(y)<<8 | uint(z); n > 0; n-- {
			out.WriteByte(set[v&63])
			v >>= 6
		}
	}
	third := size / 3
	if long {
		for i := range 21 {
			t := [3]int{i, i + third, i + 2*third}
			put(c[t[i%3]], c[t[(i+1)%3]], c[t[(i+2)%3]], 4)
		}
		put(0, 0, c[63], 2)
		return out.String()
	}
	for i := range 10 {
		t := [3]int{i, i + third, i + 2*third}
		k := (3 - i%3) % 3
		put(c[t[k]], c[t[(k+1)%3]], c[t[(k+2)%3]], 4)
	}
	put(0, c[31], c[30], 3)
	return out.String()
}
