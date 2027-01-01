// SPDX-License-Identifier: Apache-2.0

package agent

// The limits of CloudLinux for a package, through its own command.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

var (
	lveRun      = func(ctx context.Context, argv ...string) (string, error) { return run(ctx, nil, argv...) }
	reLVEPkg    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)
	lvePackages = "/usr/sbin/cloudlinux-packages"
)

func init() {
	gateExempt[rpc.MLVEPackages] = "server (read-only limits of CloudLinux)"
	gateExempt[rpc.MLVEPackageSet] = "server (limits of a package; checked name and numbers)"
	accountField[rpc.MLVEUsage] = struct {
		key      string
		optional bool
	}{"user", false}
}

func (a *Agent) lveRoutes() map[string]handler {
	return map[string]handler{rpc.MLVEPackages: bind(a.lveList), rpc.MLVEPackageSet: bind(a.lveSet), rpc.MLVEUsage: bind(a.lveUsage)}
}

func lveActive() bool {
	_, err := os.Stat(lveList)
	_, err2 := os.Stat(lvePackages)
	return err == nil && err2 == nil
}

type lveNum int64 // the command writes some numbers as strings

func (n *lveNum) UnmarshalJSON(b []byte) error {
	if len(b) > 1 && b[0] == '"' {
		b = b[1 : len(b)-1]
	}
	f, err := strconv.ParseFloat(string(b), 64)
	*n = lveNum(f)
	return err
}

func (a *Agent) lveList(ctx context.Context, _ rpc.Empty) (rpc.LVEPackages, error) {
	res := rpc.LVEPackages{Packages: map[string]rpc.LVELimits{}}
	if !lveActive() {
		return res, nil
	}
	out, err := lveRun(ctx, lvePackages, "get", "--json")
	if err != nil {
		return res, errf("lve_failed", "%v", err)
	}
	var in struct {
		Result  string `json:"result"`
		Package []struct {
			Name   string `json:"package"`
			Limits struct {
				EP     lveNum                      `json:"ep"`
				Inodes struct{ Hard, Soft lveNum } `json:"inodes"`
				IO     struct{ All lveNum }        `json:"io"`
				IOPS   lveNum                      `json:"iops"`
				NProc  lveNum                      `json:"nproc"`
				PMem   lveNum                      `json:"pmem"`
				Speed  lveNum                      `json:"speed"`
				VMem   lveNum                      `json:"vmem"`
			} `json:"limits"`
		} `json:"package"`
	}
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		return res, errf("lve_failed", "%v", err)
	}
	if in.Result != "success" {
		return res, errf("lve_failed", "%s", in.Result)
	}
	res.Active = true
	for _, p := range in.Package {
		l := p.Limits
		v := rpc.LVELimits{Speed: int64(l.Speed), PMemMB: int64(l.PMem) >> 20, VMemMB: int64(l.VMem) >> 20, EP: int64(l.EP), NProc: int64(l.NProc),
			IO: int64(l.IO.All), IOPS: int64(l.IOPS), InodesSoft: int64(l.Inodes.Soft), InodesHard: int64(l.Inodes.Hard)}
		if p.Name == "VE_DEFAULT" {
			res.Default = v
		} else {
			res.Packages[p.Name] = v
		}
	}
	return res, nil
}

func (a *Agent) lveSet(ctx context.Context, p rpc.LVEPackageSet) (rpc.Empty, error) {
	if !lveActive() {
		return rpc.Empty{}, errf("lve_unavailable", "CloudLinux does not limit the accounts of this server")
	}
	if !reLVEPkg.MatchString(p.Package) || p.Package == "VE_DEFAULT" {
		return rpc.Empty{}, errf("invalid_name", "package name")
	}
	if p.Delete {
		if _, err := lveRun(ctx, "/usr/sbin/lvectl", "package-delete", p.Package); err != nil {
			return rpc.Empty{}, errf("lve_failed", "%v", err)
		}
		return rpc.Empty{}, nil
	}
	inodes := "0,0"
	if l := p.Limits; l != nil {
		for _, n := range []int64{l.Speed, l.PMemMB, l.VMemMB, l.EP, l.NProc, l.IO, l.IOPS, l.InodesSoft, l.InodesHard} {
			if n < 0 || n > 1e9 {
				return rpc.Empty{}, errf("invalid_limit", "a limit is out of range")
			}
		}
		if l.Speed == 0 || l.InodesHard > 0 && l.InodesSoft > l.InodesHard {
			return rpc.Empty{}, errf("invalid_limit", "speed, or the soft limit of the inodes is above the hard one")
		}
		inodes = fmt.Sprintf("%d,%d", l.InodesSoft, l.InodesHard)
	} else if _, err := lveRun(ctx, "/usr/sbin/lvectl", "package-set", p.Package, "--default=all"); err != nil {
		return rpc.Empty{}, errf("lve_failed", "%v", err)
	}
	argv := []string{lvePackages, "set", "--json", "--provider", "root", "--package", p.Package, "--inodes", inodes}
	if l := p.Limits; l != nil {
		s := func(n int64) string { return strconv.FormatInt(n, 10) }
		argv = append(argv, "--speed", s(l.Speed), "--pmem", s(l.PMemMB)+"M", "--vmem", s(l.VMemMB)+"M", "--maxEntryProcs", s(l.EP), "--nproc", s(l.NProc), "--io", s(l.IO), "--iops", s(l.IOPS))
	}
	out, err := lveRun(ctx, argv...)
	if err != nil {
		return rpc.Empty{}, errf("lve_failed", "%v", err)
	}
	var res struct {
		Result  string            `json:"result"`
		Context map[string]string `json:"context"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.Result != "success" {
		return rpc.Empty{}, errf("lve_failed", "%s %s", res.Result, res.Context["error"])
	}
	return rpc.Empty{}, nil
}
