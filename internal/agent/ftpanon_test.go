// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

type rw struct {
	*strings.Reader
	*bytes.Buffer
}

func (x rw) Read(p []byte) (int, error)  { return x.Reader.Read(p) }
func (x rw) Write(p []byte) (int, error) { return x.Buffer.Write(p) }

func TestAnonymousFTP(t *testing.T) {
	e := newTestEnv(t)
	ent, err := e.a.home("tenant")
	if err != nil {
		t.Fatal(err)
	}
	shadow := filepath.Join(t.TempDir(), "shadow")
	old := shadowFile
	shadowFile = shadow
	defer func() { shadowFile = old }()
	lock := func(h string) {
		if err := os.WriteFile(shadow, []byte("tenant:"+h+":1:\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lock("$6$x")
	srv := func(s ftpServerState) {
		b, _ := json.Marshal(s)
		if err := os.WriteFile(e.a.ftpServerFile(), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv(ftpServerState{Anonymous: true, Uploads: true, IPs: map[string]string{"192.0.2.9": "tenant"}})
	if err := e.a.writeOwner(kindWeb, "a.test", ownerEntry{Owner: "tenant"}); err != nil {
		t.Fatal(err)
	}
	ask := func(login, ip string) string {
		c := rw{strings.NewReader("account:" + login + "\npassword:x:y\nlocalhost:" + ip + "\nend\n"), &bytes.Buffer{}}
		e.a.anonConn(c)
		return c.Buffer.String()
	}
	no := "auth_ok:0\nend\n"
	if got := ask("anonymous@a.test", "192.0.2.1"); got != no {
		t.Fatal("open before it was turned on: " + got)
	}
	if _, err := e.a.ftpAnonSet(context.Background(), rpc.FTPAnonSet{User: "tenant", On: true, Uploads: true, Message: "Hello\r\n"}); err != nil {
		if code(err) == "acl_unsupported" {
			t.Skip("no ACL on this file system")
		}
		t.Fatal(err)
	}
	for _, l := range [][2]string{{"anonymous@a.test", "192.0.2.1"}, {"FTP@A.test", ""}, {"anonymous", "::ffff:192.0.2.9"}} {
		if got := ask(l[0], l[1]); !strings.HasPrefix(got, "auth_ok:1\n") || !strings.Contains(got, "\ndir:"+ent.home+"/public_ftp/./\n") || strings.Contains(got, "uid:"+itoa(ent.uid)+"\n") {
			t.Errorf("%v: %s", l, got)
		}
	}
	for _, l := range [][2]string{{"tenant@a.test", ""}, {"anonymous@b.test", ""}, {"anonymous", "192.0.2.1"}, {"anonymous@../x", ""}} {
		if got := ask(l[0], l[1]); got != no {
			t.Errorf("%v: %s", l, got)
		}
	}
	if st, _ := os.Stat(filepath.Join(ent.home, "public_ftp", "incoming")); st.Mode().Perm() != 0o733 || st.Mode()&os.ModeSticky == 0 {
		t.Error(st.Mode())
	}
	if g, err := e.a.ftpAnonGet(context.Background(), rpc.AccountRef{User: "tenant"}); err != nil || !g.On || !g.Uploads || g.Message != "Hello" {
		t.Errorf("%+v %v", g, err)
	}
	srv(ftpServerState{Anonymous: true})
	ask("anonymous@a.test", "")
	if st, _ := os.Stat(filepath.Join(ent.home, "public_ftp", "incoming")); st.Mode().Perm() != 0o700 {
		t.Error("uploads although the administrator forbids them")
	}
	lock("!$6$x")
	if got := ask("anonymous@a.test", ""); got != no {
		t.Error("a suspended account is open")
	}
	lock("$6$x")
	if _, err := e.a.ftpAnonSet(context.Background(), rpc.FTPAnonSet{User: "tenant"}); err != nil {
		t.Fatal(err)
	}
	if got := ask("anonymous@a.test", ""); got != no {
		t.Error("open after it was turned off")
	}
}
