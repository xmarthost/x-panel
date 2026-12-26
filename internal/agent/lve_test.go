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
