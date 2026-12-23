package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestReplacePath(t *testing.T) {
	in := "root /home/bob/public_html;\nd /home/bob\nx:/home/bob:/home/bob:\n/home/bobby /home/bob2/x /home/bob-2 /home/bob.old \"/home/bob\""
	want := "root /home2/bob/public_html;\nd /home2/bob\nx:/home2/bob:/home2/bob:\n/home/bobby /home/bob2/x /home/bob-2 /home/bob.old \"/home2/bob\""
	if got := string(replacePath([]byte(in), "/home/bob", "/home2/bob")); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestHomeBases(t *testing.T) {
	e := newTestEnv(t)
	base := e.a.Cfg.HomeBase
	for _, s := range []string{"2", "3", "10", "x"} {
		if err := os.Mkdir(base+s, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mf := filepath.Join(e.base, "mounts")
	// home3 is read-only, homex has no number, home4 does not exist, home2 is fine
	if err := os.WriteFile(mf, []byte("/dev/a / ext4 rw 0 0\n/dev/b "+base+"10 xfs rw,usrquota 0 0\n/dev/b "+base+"2 xfs rw,usrquota 0 0\n/dev/c "+base+"3 ext4 ro 0 0\n/dev/d "+base+"x ext4 rw 0 0\n/dev/e "+base+"4 ext4 rw 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := mountsFile
	mountsFile = mf
	t.Cleanup(func() { mountsFile = old })
	got := strings.Join(e.a.homeBases(), " ")
	if want := base + " " + base + "2 " + base + "10"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	res, err := e.a.homePartitions(context.Background(), rpc.Empty{})
	if err != nil || len(res.Partitions) != 3 || res.Partitions[0].Quota || !res.Partitions[1].Quota || res.Partitions[1].TotalBytes == 0 {
		t.Fatalf("%+v %v", res, err)
	}
	for h, want := range map[string]bool{base + "/a": true, base + "2/a": true, base + "02/a": false, base + "/a/b": false, base + "x/a": false, "/etc/a": false, base + "/a/": false, base: false} {
		if e.a.inHomeBase(h) != want {
			t.Errorf("inHomeBase(%s) != %v", h, want)
		}
	}
	if _, err := e.a.accountMove(context.Background(), rpc.AccountMove{User: "tenant", To: base + "3"}); code(err) != "partition_not_found" {
		t.Errorf("read-only partition: %v", err)
	}
	if _, err := e.a.accountMove(context.Background(), rpc.AccountMove{User: "tenant", To: base}); code(err) != "already_on_partition" {
		t.Errorf("same partition: %v", err)
	}
}

// A former name stays a valid database prefix, and is never given away.
func TestFormerNames(t *testing.T) {
	e := newTestEnv(t)
	if err := checkOwned("tenant", "oldname_db", "x"); code(err) != "x" {
		t.Fatalf("unknown prefix accepted: %v", err)
	}
	if err := e.a.writeMarker("tenant", []string{"oldname", "tenant", "oldname"}); err != nil {
		t.Fatal(err)
	}
	if f := e.a.readFormer("tenant"); len(f) != 1 || f[0] != "oldname" {
		t.Fatalf("former: %v", f)
	}
	if err := checkOwned("tenant", "oldname_db", "x"); err != nil {
		t.Fatal(err)
	}
	if err := checkOwned("tenant", "oldname2_db", "x"); code(err) != "x" {
		t.Fatalf("longer name accepted: %v", err)
	}
	r, err := e.a.accountExists(context.Background(), rpc.AccountRef{User: "oldname"})
	if err != nil || !r.Exists || r.Managed {
		t.Fatalf("former name must count as taken: %+v %v", r, err)
	}
	if _, err := e.a.accountCreate(context.Background(), rpc.AccountCreate{User: "oldname", Password: "Str0ng-pass-word!"}); code(err) != "user_exists" {
		t.Fatalf("former name given away: %v", err)
	}
	if _, err := e.a.accountRename(context.Background(), rpc.AccountRename{User: "tenant", NewUser: "opsuser"}); code(err) != "user_exists" {
		t.Fatalf("rename onto another user: %v", err)
	}
}

// Before the switch everything goes back; after it everything goes forward.
func TestRelocationRecovery(t *testing.T) {
	e := newTestEnv(t)
	base := e.a.Cfg.HomeBase
	u, err := lookupUser("tenant")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(u.home, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.a.L.NginxVhosts, 0o755); err != nil {
		t.Fatal(err)
	}
	vh := filepath.Join(e.a.L.NginxVhosts, "t.test.conf")
	os.WriteFile(vh, []byte("root \""+u.home+"/public_html\";\n"), 0o644)
	r := relocation{User: "tenant", NewUser: "tenant", UID: u.uid, From: u.home, To: base + "2/tenant"}
	prep := func() {
		os.MkdirAll(base+"2", 0o755)
		for _, d := range []string{filepath.Dir(r.srcStage()), filepath.Dir(r.dstStage())} {
			if err := rootDir(d); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.a.saveJournal(r); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(r.From, r.srcStage()); err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(r.dstStage(), 0o700)
		os.WriteFile(filepath.Join(r.dstStage(), "keep"), []byte("x"), 0o600)
	}
	// crash before the switch
	prep()
	e.a.RecoverRelocations(context.Background())
	if _, err := os.Stat(filepath.Join(r.From, "keep")); err != nil {
		t.Fatalf("home not restored: %v", err)
	}
	for _, p := range []string{r.dstStage(), filepath.Join(base, stageDirName), e.a.journalPath(r)} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s left behind", p)
		}
	}
	// crash after the switch
	prep()
	b, _ := os.ReadFile(passwdFile)
	os.WriteFile(passwdFile, []byte(strings.Replace(string(b), u.home+":", r.To+":", 1)), 0o644)
	e.a.RecoverRelocations(context.Background())
	if _, err := os.Stat(filepath.Join(r.To, "keep")); err != nil {
		t.Fatalf("home not placed: %v", err)
	}
	if l, err := os.Readlink(r.From); err != nil || l != r.To {
		t.Errorf("old path link: %q %v", l, err)
	}
	if _, err := os.Lstat(r.srcStage()); err == nil {
		t.Error("old copy left behind")
	}
	if b, _ := os.ReadFile(vh); !strings.Contains(string(b), r.To+"/public_html") {
		t.Errorf("vhost not rewritten: %s", b)
	}
}
