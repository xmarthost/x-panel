package api

import (
	"context"
	"net"
	"strings"
)

// absResolver asks for names as they are. The plain resolver tries a name that
// does not exist again with the domain of this server behind it, and when that
// domain answers slowly every check of a missing record runs into its timeout.
// PreferGo is needed: glibc does not look up a name with a dot at its end in /etc/hosts.
type absResolver struct{ r *net.Resolver }

// absName leaves names without a dot, such as localhost, for /etc/hosts.
func absName(n string) string {
	if !strings.Contains(n, ".") || strings.HasSuffix(n, ".") || net.ParseIP(n) != nil {
		return n
	}
	return n + "."
}

func (a absResolver) LookupTXT(ctx context.Context, n string) ([]string, error) {
	return a.r.LookupTXT(ctx, absName(n))
}

func (a absResolver) LookupHost(ctx context.Context, n string) ([]string, error) {
	return a.r.LookupHost(ctx, absName(n))
}

func (a absResolver) LookupIPAddr(ctx context.Context, n string) ([]net.IPAddr, error) {
	return a.r.LookupIPAddr(ctx, absName(n))
}

func (a absResolver) LookupMX(ctx context.Context, n string) ([]*net.MX, error) {
	return a.r.LookupMX(ctx, absName(n))
}

func (a absResolver) LookupNS(ctx context.Context, n string) ([]*net.NS, error) {
	return a.r.LookupNS(ctx, absName(n))
}

func (a absResolver) LookupCNAME(ctx context.Context, n string) (string, error) {
	return a.r.LookupCNAME(ctx, absName(n))
}

func (a absResolver) LookupAddr(ctx context.Context, addr string) ([]string, error) {
	return a.r.LookupAddr(ctx, addr)
}
