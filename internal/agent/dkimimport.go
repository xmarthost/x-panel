// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

// A transferred domain keeps its DKIM key. The public DNS may stay with a
// company that knows nothing of the transfer, so the key also keeps the name
// (selector) it is published under: "default" on a WHM server. A list tells
// Rspamd which domains do not use the selector of this panel.

const dkimOldSelector = "default"

func dkimFile(domain, selector string) string {
	return filepath.Join(DKIMDir, domain+"."+selector+".key")
}
func dkimMap() string { return filepath.Join(DKIMDir, "selectors.map") }

func parseRSA(b []byte) *rsa.PrivateKey {
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil
	}
	if k, err := x509.ParsePKCS8PrivateKey(blk.Bytes); err == nil {
		r, _ := k.(*rsa.PrivateKey)
		return r
	}
	k, _ := x509.ParsePKCS1PrivateKey(blk.Bytes)
	return k
}

func dkimRecord(k *rsa.PrivateKey) (string, error) {
	pub, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	return "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(pub), err
}

// dkimInUse is the selector a domain signs with.
func dkimInUse(domain string) string {
	if fileExists(dkimFile(domain, dkimOldSelector)) {
		return dkimOldSelector
	}
	return DKIMSelector
}

func rspamdIDs() (int, int) {
	for _, n := range []string{"_rspamd", "rspamd"} {
		if u, err := lookupUser(n); err == nil {
			return u.uid, u.gid
		}
	}
	return -1, -1
}

func (a *Agent) mailDKIMImport(ctx context.Context, p rpc.DKIMImport) (rpc.DKIMKey, error) {
	var res rpc.DKIMKey
	d := strings.ToLower(p.Domain)
	if err := validate.Domain(d); err != nil {
		return res, errf(err.Error(), "%s", p.Domain)
	}
	if p.Selector != dkimOldSelector && p.Selector != DKIMSelector {
		return res, errf("bad_params", "selector")
	}
	key := parseRSA([]byte(p.Key))
	if key == nil || key.Validate() != nil || key.N.BitLen() < 1024 || key.N.BitLen() > 4096 {
		return res, errf("invalid_key", "%s", d)
	}
	if err := a.mustOwn(kindMail, d, p.User); err != nil {
		return res, err
	}
	defer a.lock("mail")()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(DKIMDir, 0o750); err != nil {
		return res, err
	}
	uid, gid := rspamdIDs()
	if err := writeAtomic(dkimFile(d, p.Selector), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o640, uid, gid); err != nil {
		return res, err
	}
	if p.Selector == dkimOldSelector {
		if err := a.writeDKIMMap(); err != nil {
			return res, err
		}
		if err := a.useDKIMMap(ctx); err != nil {
			return res, err
		}
	} else if err := a.dropOldDKIM(d); err != nil {
		return res, err
	}
	res.Selector = p.Selector
	res.Record, err = dkimRecord(key)
	return res, err
}

// writeDKIMMap lists the domains that have a key of another server.
func (a *Agent) writeDKIMMap() error {
	l, err := filepath.Glob(filepath.Join(DKIMDir, "*."+dkimOldSelector+".key"))
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, f := range l {
		b.WriteString(strings.TrimSuffix(filepath.Base(f), "."+dkimOldSelector+".key") + " " + dkimOldSelector + "\n")
	}
	uid, gid := rspamdIDs()
	return writeAtomic(dkimMap(), []byte(b.String()), 0o640, uid, gid)
}

func (a *Agent) dropOldDKIM(domain string) error {
	if err := os.Remove(dkimFile(domain, dkimOldSelector)); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return a.writeDKIMMap()
}

// useDKIMMap names the list in the settings of Rspamd, once.
func (a *Agent) useDKIMMap(ctx context.Context) error {
	f := filepath.Join(RspamdConfDir, "local.d", "dkim_signing.conf")
	b, err := os.ReadFile(f) // #nosec G304 -- fixed path
	if err != nil || bytes.Contains(b, []byte("selector_map")) {
		return nil // no Rspamd, or named already
	}
	next := append(bytes.TrimRight(b, "\n"), []byte("\nselector_map = \""+dkimMap()+"\";\n")...)
	if err := writeAtomic(f, next, 0o644, -1, -1); err != nil {
		return err
	}
	if _, err := run(ctx, nil, "systemctl", "restart", "rspamd"); err != nil {
		_ = writeAtomic(f, b, 0o644, -1, -1)
		_, _ = run(ctx, nil, "systemctl", "restart", "rspamd")
		return errf("service_restart_failed", "rspamd")
	}
	return nil
}
