package agent

import (
	"context"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/certs"
	"github.com/xmarthost/x-panel/internal/validate"
)

func init() {
	for _, m := range []string{rpc.MSSLInstall, rpc.MSSLUninstall, rpc.MSSLShow} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"user", false}
	}
}

func (a *Agent) sslInstallRoutes() map[string]handler {
	return map[string]handler{rpc.MSSLInstall: bind(a.sslInstall), rpc.MSSLUninstall: bind(a.sslUninstall), rpc.MSSLShow: bind(a.sslShow)}
}

func (a *Agent) sslOwn(user, domain string) (string, error) {
	d := strings.ToLower(domain)
	if validate.Domain(d) != nil {
		return "", errf("invalid_domain", "%s", domain)
	}
	return d, a.ownsAny(d, user, kindWeb)
}

func (a *Agent) sslInstall(ctx context.Context, p rpc.SSLInstall) (rpc.SSLInstalled, error) {
	var out rpc.SSLInstalled
	d, err := a.sslOwn(p.User, p.Domain)
	if err != nil {
		return out, err
	}
	if len(p.Cert)+len(p.Bundle)+len(p.Key) > 256<<10 {
		return out, errf("bad_params", "too long")
	}
	keyText := []byte(p.Key)
	if strings.TrimSpace(p.Key) == "" {
		_, k := a.certPaths(d)
		if keyText, err = os.ReadFile(k); err != nil {
			return out, errf("ssl_bad_key", "no key")
		}
	}
	key, err := certs.ParseKey(keyText)
	if err != nil {
		return out, errf(err.Error(), "%s", d)
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	chain, complete, err := certs.Chain([]byte(p.Cert), []byte(p.Bundle), key, d, roots, time.Now())
	if err != nil {
		return out, errf(err.Error(), "%s", d)
	}
	kp, err := certs.KeyPEM(key)
	if err != nil {
		return out, errf("ssl_bad_key", "%s", d)
	}
	c, k := a.certPaths(d)
	oldC, errC := os.ReadFile(c)
	oldK, errK := os.ReadFile(k)
	if err := a.installCert(d, certs.CertPEM(chain...), kp); err != nil {
		return out, errf("io_error", "%v", err)
	}
	if p.Later && d != a.Cfg.Hostname {
		a.certsWait.Store(true) // web.reload tells the mail server too
	} else if err := a.reloadForCert(ctx, d); err != nil {
		if errC == nil && errK == nil {
			_ = a.installCert(d, oldC, oldK)
		}
		return out, err
	}
	out.Complete = complete
	out.Info, err = a.sslInfo(ctx, rpc.DomainRef{Domain: d})
	return out, err
}

// sslUninstall removes the certificate files; the caller writes the site again.
func (a *Agent) sslUninstall(ctx context.Context, p rpc.SSLRef) (rpc.Empty, error) {
	d, err := a.sslOwn(p.User, p.Domain)
	if err != nil {
		return rpc.Empty{}, err
	}
	if d == a.Cfg.Hostname {
		return rpc.Empty{}, errf("refused", "%s is the server's own name", d)
	}
	if err := os.RemoveAll(filepath.Join(a.Cfg.SSLDir, d)); err != nil {
		return rpc.Empty{}, errf("io_error", "%v", err)
	}
	return rpc.Empty{}, nil
}

func (a *Agent) sslShow(ctx context.Context, p rpc.SSLRef) (rpc.SSLChain, error) {
	d, err := a.sslOwn(p.User, p.Domain)
	if err != nil {
		return rpc.SSLChain{}, err
	}
	c, _ := a.certPaths(d)
	b, err := os.ReadFile(c)
	if err != nil && !os.IsNotExist(err) {
		return rpc.SSLChain{}, errf("io_error", "%v", err)
	}
	return rpc.SSLChain{Chain: string(b)}, nil
}
