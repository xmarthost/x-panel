// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestDKIMImport(t *testing.T) {
	old, oldConf := DKIMDir, RspamdConfDir
	DKIMDir, RspamdConfDir = filepath.Join(t.TempDir(), "dkim"), t.TempDir()
	t.Cleanup(func() { DKIMDir, RspamdConfDir = old, oldConf })
	e := newTestEnv(t)
	a, user, domain := e.a, "tenant", "t.test"
	if _, err := a.mailDomainEnable(context.Background(), rpc.MailDomain{User: user, Domain: domain}); err != nil {
		t.Fatal(err)
	}
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
	want, _ := dkimRecord(k)
	in := rpc.DKIMImport{User: user, Domain: domain, Selector: "default", Key: pemKey}
	got, err := a.mailDKIMImport(context.Background(), in)
	if err != nil || got.Record != want || got.Selector != "default" {
		t.Fatalf("%+v %v", got, err)
	}
	if b, _ := os.ReadFile(dkimMap()); string(b) != domain+" default\n" {
		t.Errorf("list: %q", b)
	}
	if x, err := a.mailDKIMKey(context.Background(), rpc.DKIMKeyReq{User: user, Domain: domain, Private: true}); err != nil || x.Record != want || x.Selector != "default" || !strings.Contains(x.PrivateKey, "PRIVATE KEY") {
		t.Errorf("read back: %+v %v", x, err)
	}
	for _, bad := range []rpc.DKIMImport{{User: user, Domain: domain, Selector: "../x", Key: pemKey}, {User: user, Domain: domain, Selector: "default", Key: "x"}, {User: "someone", Domain: domain, Selector: "default", Key: pemKey}} {
		if _, err := a.mailDKIMImport(context.Background(), bad); err == nil {
			t.Errorf("accepted %s %s", bad.User, bad.Selector)
		}
	}
	// from another xPanel: under its own name again
	in.Selector = DKIMSelector
	if x, err := a.mailDKIMImport(context.Background(), in); err != nil || x.Selector != DKIMSelector || dkimInUse(domain) != DKIMSelector {
		t.Errorf("own name: %+v %v", x, err)
	}
	if b, _ := os.ReadFile(dkimMap()); len(b) != 0 {
		t.Errorf("list: %q", b)
	}
}
