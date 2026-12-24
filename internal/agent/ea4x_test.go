package agent

import (
	"context"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ea4"
)

func TestEA4Change(t *testing.T) {
	a := newTestEnv(t).a
	ctx := context.Background()
	if _, err := a.ea4List(ctx, rpc.Empty{}); code(err) != "ea4_not_used" {
		t.Fatalf("not used: %v", err)
	}
	a.L.UseEA4("8.3")
	answer := ""
	swap(t, &ea4Call, func(_ context.Context, cmd string, in []byte) ([]byte, error) {
		if strings.HasPrefix(answer, "!") {
			return nil, &ea4.HelperError{Text: answer[1:]}
		}
		return []byte(answer), nil
	})
	answer = `{"packages":[{"name":"ea-php83-php-fpm","installed":"1"},{"name":"ea-php84","installed":""},{"name":"ea-apache24-mod_proxy_fcgi","installed":"1"}]}`
	l, err := a.ea4List(ctx, rpc.Empty{})
	if err != nil || !l.Packages[0].Needed || l.Packages[1].Needed || l.Packages[1].PHP != "8.4" || !l.Packages[2].Needed {
		t.Fatalf("%+v %v", l, err)
	}
	answer = `{"install":[],"remove":[{"name":"ea-php83-php-mbstring"}],"upgrade":[],"missing":[]}`
	if _, err := a.ea4Plan(ctx, rpc.EA4Change{Remove: []string{"ea-php83-php-mbstring"}}); code(err) != "ea4_needed" {
		t.Fatalf("base package: %v", err)
	}
	if _, err := a.ea4Plan(ctx, rpc.EA4Change{Install: []string{"--installroot=/"}}); code(err) != "bad_params" {
		t.Fatalf("name: %v", err)
	}
	answer = "!x\nea4_source_failed"
	if _, err := a.ea4Plan(ctx, rpc.EA4Change{Upgrade: true}); code(err) != "ea4_source_failed" {
		t.Fatalf("source: %v", err)
	}
	answer = `{"missing":["ea-php99"]}`
	if _, err := a.ea4Apply(ctx, rpc.EA4Change{Install: []string{"ea-php99"}}); code(err) != "ea4_unknown_package" {
		t.Fatalf("missing: %v", err)
	}
}
