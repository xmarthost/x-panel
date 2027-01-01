// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestLVEPackages(t *testing.T) {
	a, ctx := &Agent{}, context.Background()
	oldList, oldCmd, oldRun := lveList, lvePackages, lveRun
	t.Cleanup(func() { lveList, lvePackages, lveRun = oldList, oldCmd, oldRun })
	lveList = filepath.Join(t.TempDir(), "list")
	if r, err := a.lveList(ctx, rpc.Empty{}); err != nil || r.Active {
		t.Fatalf("without CloudLinux: %+v %v", r, err)
	}
	if _, err := a.lveSet(ctx, rpc.LVEPackageSet{Package: "x"}); err == nil {
		t.Fatal("set without CloudLinux")
	}
	_ = os.WriteFile(lveList, nil, 0o600)
	lvePackages = lveList
	var got []string
	answer := `{"items": 2, "package": [{"limits": {"cpu": {"all": 100, "mysql": 400}, "ep": 20, "inodes": {"hard": 0, "soft": 0}, "io": {"all": 1024, "mysql": 9}, "iops": 1024, "nproc": 100, "pmem": "1073741824", "speed": 100, "vmem": "0"}, "package": "VE_DEFAULT", "provider": ""}, {"limits": {"ep": 5, "inodes": {"hard": 9, "soft": 8}, "io": {"all": 7}, "iops": 6, "nproc": 4, "pmem": "2147483648", "speed": 150, "vmem": "0"}, "package": "small", "provider": "root"}], "result": "success"}`
	lveRun = func(_ context.Context, argv ...string) (string, error) {
		got = append(got, strings.Join(argv[1:], " "))
		return answer, nil
	}
	r, err := a.lveList(ctx, rpc.Empty{})
	if err != nil || !r.Active || r.Default.PMemMB != 1024 || r.Packages["small"] != (rpc.LVELimits{Speed: 150, PMemMB: 2048, EP: 5, NProc: 4, IO: 7, IOPS: 6, InodesSoft: 8, InodesHard: 9}) {
		t.Fatalf("%+v %v", r, err)
	}
	answer, got = `{"result": "success"}`, nil
	l := r.Packages["small"]
	if _, err := a.lveSet(ctx, rpc.LVEPackageSet{Package: "small", Limits: &l}); err != nil || got[0] != "set --json --provider root --package small --inodes 8,9 --speed 150 --pmem 2048M --vmem 0M --maxEntryProcs 5 --nproc 4 --io 7 --iops 6" {
		t.Fatal(got, err)
	}
	got = nil
	if _, err := a.lveSet(ctx, rpc.LVEPackageSet{Package: "small"}); err != nil || len(got) != 2 || got[0] != "package-set small --default=all" {
		t.Fatal(got, err)
	}
	for _, p := range []string{"", "--help", "a;b", "VE_DEFAULT", "a\nb"} {
		if _, err := a.lveSet(ctx, rpc.LVEPackageSet{Package: p, Limits: &l}); err == nil {
			t.Errorf("name %q accepted", p)
		}
	}
	l.Speed = -1
	if _, err := a.lveSet(ctx, rpc.LVEPackageSet{Package: "small", Limits: &l}); err == nil {
		t.Error("negative speed accepted")
	}
	answer, l.Speed = `{"context": {"error": "Speed limit error"}, "result": "%(what)s"}`, 10
	if _, err := a.lveSet(ctx, rpc.LVEPackageSet{Package: "small", Limits: &l}); err == nil {
		t.Error("failure not reported")
	}
}

func TestLVEUsage(t *testing.T) {
	old, oldGap, oldRun := lveList, lveGap, lveRun
	t.Cleanup(func() { lveList, lveGap, lveRun = old, oldGap, oldRun })
	lveList, lveGap = filepath.Join(t.TempDir(), "list"), 0
	head := "10:LVE\tlCPU\tlCPUW\tnCPU\tlEP\tlNPROC\tlMEM\tlMEMPHY\tlIO\tlIOPS\tlNETO\tlNETI\tEP\tCPU\tMEM\tIO\tfMEM\tfEP\tMEMPHY\tfMEMPHY\tNPROC\tfNPROC\tIOPS\tNETO\tNETI\n"
	_ = os.WriteFile(lveList, []byte(head+"0,1001\t10000\t100\t1\t20\t100\t0\t262144\t1024\t1024\t0\t0\t2\t900\t0\t18\t0\t0\t63\t0\t3\t0\t24\t0\t0\n"), 0o600)
	m, ok := lveRow(1001)
	if !ok || m["lMEMPHY"] != 262144 || m["EP"] != 2 || m["MEMPHY"] != 63 || m["NPROC"] != 3 || m["IOPS"] != 24 {
		t.Fatal(m, ok)
	}
	if _, ok := lveRow(1); ok {
		t.Fatal("row of another account")
	}
	lveLimits = nil
	lveRun = func(context.Context, ...string) (string, error) {
		return `{"data":[{"ID":"default","SPEED":"100","CPU":"16","PMEM":"1024M","VMEM":"0K","EP":"20","NPROC":"100","IO":"1024","IOPS":"1024"}]}`, nil
	}
	l, ok := lveLimitOf(context.Background(), "abc")
	if !ok || l != (rpc.LVEUse{CPU: 100, EP: 20, PMem: 1 << 30, IO: 1 << 20, IOPS: 1024, NProc: 100}) {
		t.Fatalf("%+v %v", l, ok)
	}
}
