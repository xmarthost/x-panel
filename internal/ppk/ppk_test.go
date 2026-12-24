// SPDX-License-Identifier: Apache-2.0

package ppk

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

// The files are read back with puttygen where it is installed.
func TestEncode(t *testing.T) {
	r, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, e, _ := ed25519.GenerateKey(rand.Reader)
	c, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tool, _ := exec.LookPath("puttygen")
	for name, k := range map[string]any{"rsa": r, "ed25519": e, "ed25519p": &e, "ecdsa": c} {
		for _, pass := range []string{"", "a test phrase"} {
			b, err := Encode(k, "me@e2e.test\n", pass)
			if err != nil || !bytes.HasPrefix(b, []byte("PuTTY-User-Key-File-2: ")) {
				t.Fatal(name, err)
			}
			if tool == "" {
				continue
			}
			d := t.TempDir()
			f, pf := filepath.Join(d, "k.ppk"), filepath.Join(d, "p")
			_ = os.WriteFile(f, b, 0o600)
			_ = os.WriteFile(pf, []byte(pass+"\n"), 0o600)
			out := filepath.Join(d, "o")
			if msg, err := exec.Command(tool, f, "-O", "private-openssh", "-o", out, "--old-passphrase", pf, "--new-passphrase", "/dev/null").CombinedOutput(); err != nil {
				t.Fatalf("%s: %v %s", name, err, msg)
			}
			got, _ := os.ReadFile(out)
			s, err := ssh.ParsePrivateKey(got)
			if err != nil {
				t.Fatal(name, err)
			}
			if p, ok := k.(*ed25519.PrivateKey); ok {
				k = *p
			}
			w, _ := ssh.NewSignerFromKey(k)
			if !bytes.Equal(s.PublicKey().Marshal(), w.PublicKey().Marshal()) {
				t.Fatal(name, "another key came back")
			}
		}
	}
}
