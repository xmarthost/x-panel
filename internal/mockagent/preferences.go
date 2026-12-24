//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// PrefMethods are handled by mockPref.
var PrefMethods = []string{rpc.MFTPDir, rpc.MShieldTree, rpc.MModList, rpc.MModInstall, rpc.MModRemove}

var mods = struct {
	sync.Mutex
	own map[string][]rpc.ModItem
}{own: map[string][]rpc.ModItem{}}

func (m *Mock) mockPref(method string, params any) (any, error) {
	switch method {
	case rpc.MShieldTree:
		var p rpc.ShieldTreeReq
		conv(params, &p)
		res := rpc.ShieldTreeResult{Found: []rpc.ShieldTreeFind{}}
		var files []string
		for _, d := range p.Dirs {
			_ = filepath.WalkDir(filepath.Join(m.home(p.User), d), func(f string, de fs.DirEntry, err error) error {
				if err == nil && de.Type().IsRegular() {
					r, _ := filepath.Rel(m.home(p.User), f)
					files = append(files, filepath.ToSlash(r))
				}
				return nil
			})
		}
		if p.Count {
			res.Files, res.Done = int64(len(files)), true
			return res, nil
		}
		for i, f := range files {
			if p.After != "" && i <= indexOf(files, strings.TrimPrefix(p.After, "/")) {
				continue
			}
			if res.Files == 5 {
				time.Sleep(700 * time.Millisecond)
				return res, nil
			}
			res.Files++
			res.Bytes += 1024
			res.Last, res.Current = "/"+f, f
			if strings.Contains(strings.ToLower(f), "eicar") {
				res.Found = append(res.Found, rpc.ShieldTreeFind{Path: f, Outcome: "infected", Signature: "Eicar-Test-Signature", QuarantineID: "q-demo"})
			}
		}
		res.Done = true
		return res, nil
	case rpc.MModList, rpc.MModInstall, rpc.MModRemove:
		var p rpc.ModReq
		conv(params, &p)
		mods.Lock()
		defer mods.Unlock()
		k := p.User + p.Kind
		switch method {
		case rpc.MModInstall:
			mods.own[k] = append(mods.own[k], rpc.ModItem{Name: p.Name, Version: "1.0.0"})
			return rpc.ModOutput{Output: fmt.Sprintf("install ok: %s", p.Name)}, nil
		case rpc.MModRemove:
			l := []rpc.ModItem{}
			for _, x := range mods.own[k] {
				if x.Name != p.Name {
					l = append(l, x)
				}
			}
			mods.own[k] = l
			return rpc.ModOutput{Output: "uninstall ok: " + p.Name}, nil
		}
		dir := map[string]string{"pear": "php", "perl": "perl"}[p.Kind]
		l := append([]rpc.ModItem{}, mods.own[k]...)
		if p.System {
			l = map[string][]rpc.ModItem{"pear": {{Name: "Archive_Tar", Version: "1.4.14"}, {Name: "PEAR", Version: "1.10.14"}}, "perl": {{Name: "CGI", Version: "4.51"}, {Name: "DBI", Version: "1.643"}, {Name: "JSON::PP", Version: "4.06"}}}[p.Kind]
		}
		return rpc.ModListResult{Path: "/home/" + p.User + "/" + dir, Tool: true, Items: l}, nil
	}
	return rpc.Empty{}, nil
}

func indexOf(l []string, v string) int {
	for i, x := range l {
		if x == v {
			return i
		}
	}
	return -1
}
