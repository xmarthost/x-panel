//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ea4"
)

var (
	mockEAHave map[string]bool
	mockEAEnd  time.Time
	mockEALog  string
)

// mockEA4 is an EasyApache server for the development panel.
func (m *Mock) mockEA4(method string, params any) (any, error) {
	mods.Lock()
	defer mods.Unlock()
	if mockEAHave == nil {
		ea4.CustomDir = filepath.Join(os.TempDir(), "xpanel-ea4-profiles")
		mockEAHave = map[string]bool{}
		for _, p := range ea4.Profiles() {
			if p.ID == "default" {
				for _, n := range p.Pkgs {
					mockEAHave[n] = true
				}
			}
		}
	}
	diff := func(p rpc.EA4Change) (in, out []rpc.EA4Item) {
		in, out = []rpc.EA4Item{}, []rpc.EA4Item{}
		for _, n := range p.Install {
			if !mockEAHave[n] {
				in = append(in, rpc.EA4Item{Name: n, Version: "1.0-1"})
			}
		}
		for _, n := range p.Remove {
			if mockEAHave[n] {
				out = append(out, rpc.EA4Item{Name: n, Version: "1.0-1"})
			}
		}
		return in, out
	}
	switch method {
	case rpc.MEA4State:
		st := rpc.EA4State{Enabled: true, Profiles: ea4.Profiles(), Log: mockEALog, Running: time.Now().Before(mockEAEnd)}
		if mockEALog != "" && !st.Running {
			st.Result = "ok"
		}
		return st, nil
	case rpc.MEA4List:
		names := []string{"ea-apache24-mod_mpm_worker", "ea-apache24-mod_mpm_prefork", "ea-apache24-mod_mpm_itk", "ea-apache24-mod_dav", "ea-apache24-mod_lua", "ea-nodejs20", "ea-nodejs22"}
		for _, p := range ea4.Profiles() {
			if !p.Custom {
				names = append(names, p.Pkgs...)
			}
		}
		slices.Sort(names)
		out := rpc.EA4ListResult{}
		for _, n := range slices.Compact(names) {
			k, v := ea4.Kind(n)
			x := rpc.EA4Package{Name: n, Kind: k, PHP: v, Version: "1.0-1", Summary: "Package " + strings.TrimPrefix(n, "ea-"), Needed: slices.Contains(ea4.Needed, n)}
			if mockEAHave[n] {
				x.Installed = x.Version
			}
			out.Packages = append(out.Packages, x)
		}
		return out, nil
	case rpc.MEA4Plan:
		var p rpc.EA4Change
		conv(params, &p)
		in, out := diff(p)
		return rpc.EA4PlanResult{Install: in, Remove: out, Upgrade: []rpc.EA4Item{}, Missing: []string{}, Download: int64(len(in)) << 20}, nil
	case rpc.MEA4Apply:
		var p rpc.EA4Change
		conv(params, &p)
		in, out := diff(p)
		mockEALog = "== Packages\n"
		for _, x := range in {
			mockEAHave[x.Name] = true
			mockEALog += "Installing " + x.Name + "\n"
		}
		for _, x := range out {
			delete(mockEAHave, x.Name)
			mockEALog += "Removing " + x.Name + "\n"
		}
		mockEAEnd = time.Now().Add(6 * time.Second)
	case rpc.MEA4ProfileSave:
		var p rpc.EA4ProfileSave
		conv(params, &p)
		if err := ea4.SaveProfile(p.Profile, p.Overwrite); err != nil {
			return nil, &rpc.Error{Code: "ea4_profile_exists", Message: p.Profile.ID}
		}
	case rpc.MEA4ProfileDelete:
		var p rpc.EA4ProfileDelete
		conv(params, &p)
		_ = ea4.DeleteProfile(p.ID)
	}
	return rpc.Empty{}, nil
}
