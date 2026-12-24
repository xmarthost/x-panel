// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ppk"
)

func TestRootKeys(t *testing.T) {
	home := t.TempDir()
	swap(t, &rootAuthKeys, filepath.Join(home, ".ssh", "authorized_keys"))
	recordCmds(t, map[string]string{"sshd -T": "passwordauthentication no\n"})
	a := &Agent{}
	rt := a.rootKeyRoutes()
	call := func(m string, p any) (any, error) {
		raw, _ := json.Marshal(p)
		return rt[m](context.Background(), raw)
	}
	// the name of another user in the request changes nothing
	g, err := call(rpc.MRootKeyGenerate, rpc.SSHKeyGenerateParams{User: "tenant", Name: "id_ed25519", Type: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	if k := g.(rpc.SSHKeyGenerateResult).Key; k.Authorized || !k.HasPrivate {
		t.Fatalf("%+v", k)
	}
	if st, err := os.Stat(filepath.Join(home, ".ssh", "id_ed25519")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal(st, err)
	}
	if rootKeyCount() != 0 {
		t.Fatal("authorized without being asked")
	}
	if _, err := call(rpc.MRootKeyAuthorize, rpc.SSHKeyRef{Name: "id_ed25519", Authorize: true}); err != nil || rootKeyCount() != 1 {
		t.Fatal(err, rootKeyCount())
	}
	// passwords are off: the last key stays
	if _, err := call(rpc.MRootKeyAuthorize, rpc.SSHKeyRef{Name: "id_ed25519"}); !isCode(err, "no_root_key") {
		t.Fatal(err)
	}
	if _, err := call(rpc.MRootKeyDelete, rpc.SSHKeyRef{Name: "id_ed25519"}); !isCode(err, "no_root_key") {
		t.Fatal(err)
	}
	// a PuTTY key arrives in the OpenSSH form
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	text, _ := ppk.Encode(priv, "x@e2e.test", "a test phrase")
	in := rpc.SSHKeyImportParams{Name: "putty", PrivateKey: string(text), Authorize: true}
	if _, err := call(rpc.MRootKeyImport, in); !isCode(err, "ssh_need_passphrase") {
		t.Fatal(err)
	}
	in.Passphrase = "wrong"
	if _, err := call(rpc.MRootKeyImport, in); !isCode(err, "ssh_bad_passphrase") {
		t.Fatal(err)
	}
	in.Passphrase = "a test phrase"
	if _, err := call(rpc.MRootKeyImport, in); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".ssh", "putty")); !strings.HasPrefix(string(b), "-----BEGIN OPENSSH PRIVATE KEY") {
		t.Fatalf("%.40s", b)
	}
	if _, err := call(rpc.MRootKeyDelete, rpc.SSHKeyRef{Name: "id_ed25519"}); err != nil || rootKeyCount() != 1 {
		t.Fatal(err, rootKeyCount())
	}
	// the methods of the accounts never reach root
	if _, err := a.sshKeyList(context.Background(), rpc.SSHKeyListParams{User: "root"}); err == nil {
		t.Fatal("root's keys listed as those of an account")
	}
}

func TestHardwareParsers(t *testing.T) {
	c := parseCPUInfo("processor\t: 0\nvendor_id\t: AuthenticAMD\nmodel name\t: AMD EPYC\ncpu MHz\t\t: 2850.000\ncache size\t: 512 KB\n\nprocessor\t: 1\nvendor_id\t: AuthenticAMD\n\nHardware\t: x")
	if len(c) != 2 || c[0].Cache != "512 KB" || c[0].MHz != "2850.000" || c[0].Name != "AMD EPYC" {
		t.Fatalf("%+v", c)
	}
	m := parseMemInfo("MemTotal: 1000 kB\nMemFree: 100 kB\nMemAvailable: 600 kB\nBuffers: 10 kB\nCached: 200 kB\nSReclaimable: 5 kB\nShmem: 7 kB\nSwapTotal: 50 kB\nSwapFree: 20 kB\n")
	if m.Used != 400<<10 || m.Cache != 215<<10 || m.SwapUsed != 30<<10 || m.Shared != 7<<10 {
		t.Fatalf("%+v", m)
	}
}
