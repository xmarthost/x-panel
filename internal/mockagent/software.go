//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"slices"

	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

var mockCache = map[string]int64{}

var mockSrvMods = map[string][]rpc.ModItem{
	"pear": {{Name: "Archive_Tar", Version: "1.4.14"}, {Name: "PEAR", Version: "1.10.14"}, {Name: "XML_Util", Version: "1.4.5"}},
	"pecl": {{Name: "apcu", Version: "5.1.24"}},
	"perl": {{Name: "CPAN", Version: "2.41"}, {Name: "JSON::XS", Version: "4.03"}},
	"gem":  {{Name: "bundler", Version: "2.5.6"}, {Name: "rake", Version: "13.2.1"}},
}

func (m *Mock) mockSoftware(method string, params any) (any, error) {
	mods.Lock()
	defer mods.Unlock()
	switch method {
	case rpc.MWebCacheApply:
		var p rpc.WebCacheApplyReq
		conv(params, &p)
		old := mockCache
		mockCache = map[string]int64{}
		for _, u := range p.Users {
			mockCache[u.User] = max(old[u.User], 48<<10)
		}
	case rpc.MWebCacheClear:
		var p rpc.WebCacheClearReq
		conv(params, &p)
		for u := range mockCache {
			if len(p.Users) == 0 || slices.Contains(p.Users, u) {
				mockCache[u] = 0
			}
		}
	case rpc.MWebReload:
	case rpc.MWebFrontState:
		run := time.Now().Before(mockFrontEnd)
		return rpc.WebFrontState{Choice: true, NGINX: mockFront, Running: run, Result: map[bool]string{false: "ok"}[run], Log: "== Changing the web server on the public ports\n"}, nil
	case rpc.MWebFrontSet:
		var p rpc.WebFrontSet
		conv(params, &p)
		mockFront, mockFrontEnd = p.NGINX, time.Now().Add(4*time.Second)
	case rpc.MWebCacheInfo:
		return rpc.WebCacheResult{Bytes: mockCache, NGINX: "1.26.3"}, nil
	default:
		var p rpc.SrvModReq
		conv(params, &p)
		if method == rpc.MSrvModList {
			path := map[string]string{"pear": "/usr/share/pear", "pecl": "/usr/lib64/php/modules", "perl": "/usr/local/share/perl5/5.32", "gem": "/usr/share/gems"}[p.Kind]
			return rpc.ModListResult{Path: path, Tool: true, Items: mockSrvMods[p.Kind]}, nil
		}
		mockSrvMods[p.Kind] = slices.DeleteFunc(mockSrvMods[p.Kind], func(x rpc.ModItem) bool { return x.Name == p.Name })
		if p.Remove {
			return rpc.ModOutput{Output: "uninstall ok: " + p.Name}, nil
		}
		mockSrvMods[p.Kind] = append(mockSrvMods[p.Kind], rpc.ModItem{Name: p.Name, Version: "1.0.0"})
		return rpc.ModOutput{Output: "install ok: " + p.Name}, nil
	}
	return rpc.Empty{}, nil
}

var (
	mockFront    = true
	mockFrontEnd time.Time
)
