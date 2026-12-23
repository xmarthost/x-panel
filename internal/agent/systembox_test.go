package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestForwardDestinations(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	sh := filepath.Join(t.TempDir(), "shadow")
	if err := os.WriteFile(sh, []byte("root:x:1\ntenant:$6$salt$hash:1:::\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := shadowFile
	shadowFile = sh
	defer func() { shadowFile = old }()
	te, err := e.a.home("tenant")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(te.home, "in.php"), []byte("<?php"), 0o644); err != nil {
		t.Fatal(err)
	}
	pd := e.a.postfixDir()
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	set := func(src string, d ...string) error {
		_, err := e.a.mailForwardSet(ctx, rpc.MailForward{Owner: "tenant", Source: src, Destinations: d})
		return err
	}
	if err := set("pipe@x.test", "|in.php a=1", ":system:"); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(e.a.forwardDir(), "tenant+p*"))
	if len(files) != 1 || read(files[0]) != "\"|/usr/bin/php "+te.home+"/in.php a=1\"\n" {
		t.Fatalf("pipe file: %v", files)
	}
	va := read(filepath.Join(pd, "valias"))
	if !strings.Contains(va, "pipe@x.test "+filepath.Base(files[0])+"@localhost,tenant@localhost") {
		t.Fatalf("valias: %s", va)
	}
	if read(filepath.Join(e.a.forwardDir(), "tenant")) != te.home+"/mail/\n" || !strings.Contains(read(e.a.dovecotPasswd()), "tenant:{CRYPT}$6$salt$hash:") {
		t.Fatalf("system mailbox: %s", read(e.a.dovecotPasswd()))
	}
	if err := set("bad@x.test", "|missing.php"); err == nil {
		t.Fatal("missing program taken")
	}
	// the message for unknown addresses lists every known one first
	if err := set("@x.test", ":fail: Nobody here"); err != nil {
		t.Fatal(err)
	}
	if err := e.a.ensureIdentityAlias(ctx, "info@x.test"); err != nil {
		t.Fatal(err)
	}
	vd := read(filepath.Join(pd, "vdefault"))
	for _, w := range []string{"info@x.test DUNNO\n", "pipe@x.test DUNNO\n", "\nx.test REJECT 5.1.1 Nobody here\n"} {
		if !strings.Contains(vd, w) {
			t.Fatalf("vdefault lacks %q: %s", w, vd)
		}
	}
	if err := set("@x.test", "@y.test"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(filepath.Join(pd, "vdefault")), "x.test") || !strings.Contains(read(filepath.Join(pd, "valias")), "@x.test @y.test\n") {
		t.Fatal("domain forwarder")
	}
	if err := set("pipe@x.test"); err != nil {
		t.Fatal(err)
	}
	if l, _ := filepath.Glob(filepath.Join(e.a.forwardDir(), "tenant+p*")); len(l) != 0 {
		t.Fatalf("left behind: %v", l)
	}
	e.a.dropSystemBox("tenant")
	if strings.Contains(read(e.a.dovecotPasswd()), "tenant:") || len(read(filepath.Join(e.a.forwardDir(), "tenant"))) != 0 {
		t.Fatal("system mailbox left behind")
	}
}
