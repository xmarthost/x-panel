// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

func init() {
	gateExempt[rpc.MACMEProbe] = "server (one public file in the ACME folder, no parameters)"
	gateExempt[rpc.MACMEAccount] = "server (registration at the certificate authority; admin-only API)"
}

func (a *Agent) acmeProbe(context.Context, rpc.Empty) (rpc.ACMEProbe, error) {
	defer a.lock("acme-probe")()
	f := filepath.Join(a.acmeDir, filepath.FromSlash(rpc.ACMEProbePath))
	if b, err := os.ReadFile(f); err == nil && len(b) == 64 {
		return rpc.ACMEProbe{Token: string(b)}, nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return rpc.ACMEProbe{}, err
	}
	tok := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return rpc.ACMEProbe{}, err
	}
	return rpc.ACMEProbe{Token: tok}, writeAtomic(f, []byte(tok), 0o644, -1, -1)
}

func (a *Agent) acmeFolder(staging bool) string {
	return filepath.Join(a.Cfg.ACMEDir, map[bool]string{true: "staging", false: "production"}[staging])
}

func (a *Agent) acmeAccountInfo(ctx context.Context, p rpc.ACMEAccountReq) (rpc.ACMEAccount, error) {
	var out rpc.ACMEAccount
	if p.Email == "" {
		p.Email = a.Cfg.ACMEEmail
	}
	if p.Email != "" && validate.Email(p.Email) != nil {
		return out, errf("invalid_email", "%s", p.Email)
	}
	defer a.lock("acme")()
	dir := a.acmeFolder(a.Cfg.ACMEStaging)
	reg := filepath.Join(dir, "account.json")
	uri := func() string {
		var u acmeUser
		if b, err := os.ReadFile(reg); err == nil && json.Unmarshal(b, &u) == nil && u.Reg != nil {
			return u.Reg.Location
		}
		return ""
	}
	if !p.Renew {
		out.URI = uri()
		if out.URI == "" {
			return out, nil // reading must not register anybody
		}
		if cl, err := a.acmeAccount(ctx, p.Email, a.Cfg.ACMEStaging); err == nil {
			out.Terms = cl.GetServerMetadata().TermsOfService
		}
		return out, nil
	}
	// the old registration comes back when the new one fails
	files := []string{reg, filepath.Join(dir, "account.key")}
	moved := []string{}
	back := func() {
		for _, f := range moved {
			_ = os.Rename(f+".old", f)
		}
	}
	for _, f := range files {
		if err := os.Rename(f, f+".old"); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			back()
			return out, err
		}
		moved = append(moved, f)
	}
	cl, err := a.acmeAccount(ctx, p.Email, a.Cfg.ACMEStaging)
	if err != nil {
		for _, f := range files {
			_ = os.Remove(f)
		}
		back()
		var re *rpc.Error
		if errors.As(err, &re) {
			return out, err
		}
		return out, errf("acme_register", "%v", err)
	}
	for _, f := range moved {
		_ = os.Remove(f + ".old")
	}
	out.URI, out.Terms = uri(), cl.GetServerMetadata().TermsOfService
	return out, nil
}
