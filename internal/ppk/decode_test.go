// SPDX-License-Identifier: Apache-2.0

package ppk

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestDecode(t *testing.T) {
	r, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, e, _ := ed25519.GenerateKey(rand.Reader)
	keys := map[string]any{"rsa": r, "ed25519": e}
	for n, c := range map[string]elliptic.Curve{"p256": elliptic.P256(), "p521": elliptic.P521()} {
		keys[n], _ = ecdsa.GenerateKey(c, rand.Reader)
	}
	for name, k := range keys {
		want, _ := ssh.NewSignerFromKey(k)
		for _, pass := range []string{"", "a test phrase"} {
			b, err := Encode(k, "me@e2e.test", pass)
			if err != nil {
				t.Fatal(err)
			}
			got, comment, err := Decode(string(b), pass)
			if err != nil || comment != "me@e2e.test" {
				t.Fatal(name, pass, comment, err)
			}
			s, err := ssh.NewSignerFromKey(got)
			if err != nil || string(s.PublicKey().Marshal()) != string(want.PublicKey().Marshal()) {
				t.Fatal(name, "another key", err)
			}
			if pass == "" {
				continue
			}
			if _, _, err := Decode(string(b), ""); !errors.Is(err, ErrNoPassphrase) {
				t.Fatal(err)
			}
			if _, _, err := Decode(string(b), "no"); !errors.Is(err, ErrPassphrase) {
				t.Fatal(err)
			}
		}
	}
	for _, bad := range []string{"", "x", mark + "2: ssh-rsa", mark + "3: ssh-rsa\nEncryption: none\nPublic-Lines: 99\nAAAA"} {
		if _, _, err := Decode(bad, ""); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

// Files of version 3 come from puttygen itself, where it is installed.
func TestDecodePuttygen(t *testing.T) {
	tool, err := exec.LookPath("puttygen")
	if err != nil {
		t.Skip("puttygen is not installed")
	}
	dir := t.TempDir()
	r, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, e, _ := ed25519.GenerateKey(rand.Reader)
	pw, none := filepath.Join(dir, "pw"), filepath.Join(dir, "none")
	_ = os.WriteFile(pw, []byte("a test phrase\n"), 0o600)
	_ = os.WriteFile(none, nil, 0o600)
	for name, k := range map[string]any{"rsa": r, "ed25519": e} {
		blk, err := ssh.MarshalPrivateKey(k, "me@e2e.test")
		if err != nil {
			t.Fatal(err)
		}
		in := filepath.Join(dir, name)
		_ = os.WriteFile(in, pem.EncodeToMemory(blk), 0o600)
		for _, pass := range []string{"", "a test phrase"} {
			out, npw := in+".ppk", none
			if pass != "" {
				npw = pw
			}
			if b, err := exec.Command(tool, in, "-O", "private", "-o", out, "--ppk-param", "version=3", "--old-passphrase", none, "--new-passphrase", npw).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v %s", name, err, b)
			}
			b, _ := os.ReadFile(out)
			if !strings.HasPrefix(string(b), mark+"3") {
				t.Fatal("not version 3")
			}
			if _, _, err := Decode(string(b), pass); err != nil {
				t.Fatal(name, pass != "", err)
			}
		}
	}
}
