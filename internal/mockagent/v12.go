// SPDX-License-Identifier: Apache-2.0

//go:build dev

package mockagent

import (
	"slices"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/modsec"
	"github.com/xmarthost/x-panel/internal/netsec"
)

// V12Methods are the v1.2 server functions handled by mockV12.
var V12Methods = []string{rpc.MRootVerify, rpc.MRootPassword, rpc.MTermRootOpen, rpc.MTimeGet, rpc.MTimeSet, rpc.MResolverGet, rpc.MResolverSet,
	rpc.MReboot, rpc.MProcList, rpc.MProcFiles, rpc.MProcKill, rpc.MProcTrace, rpc.MDiskInfo, rpc.MHostTweaksGet, rpc.MHostTweaksSet, rpc.MHardware,
	rpc.MUserdirSet, rpc.MModSecGet, rpc.MModSecSet, rpc.MModSecVendor, rpc.MModSecRules, rpc.MModSecHits, rpc.MHostAccessGet, rpc.MHostAccessSet, rpc.MWheelGet, rpc.MWheelSet, rpc.MApacheStatus, rpc.MPkgInstall, rpc.MPkgRebuildDB}

var v12 = struct {
	zone     string
	resolver rpc.ResolverConf
	tweaks   map[string]bool
	wheel    []string
	compile  []string
	access   []netsec.HostRule
	modsec   modsec.State
	msFiles  map[string][]string
}{zone: "UTC", modsec: modsec.Default(), msFiles: map[string][]string{modsec.CRS: {"REQUEST-901-INITIALIZATION.conf", "REQUEST-920-PROTOCOL-ENFORCEMENT.conf", "REQUEST-941-APPLICATION-ATTACK-XSS.conf", "REQUEST-942-APPLICATION-ATTACK-SQLI.conf"}}, resolver: rpc.ResolverConf{Servers: []string{"192.0.2.53", "192.0.2.54"}, Search: []string{}, Manager: "file"},
	tweaks: map[string]bool{rpc.TweakTraceroute: true, rpc.TweakSSHPassword: true, rpc.TweakSSHRootPass: true}, wheel: []string{}}

func (m *Mock) mockV12(method string, params any) (any, error) {
	switch method {
	case rpc.MRootVerify:
		var p rpc.RootVerifyParams
		conv(params, &p)
		return rpc.RootVerifyResult{OK: m.RootPW != "" && p.Password == m.RootPW}, nil
	case rpc.MRootPassword:
		var p rpc.RootPasswordParams
		conv(params, &p)
		m.RootPW = p.Password
	case rpc.MTermRootOpen: // no root shell in development mode
		return nil, &rpc.Error{Code: "terminal_unsupported", Message: "no root shell in development mode"}
	case rpc.MTimeGet, rpc.MTimeSet:
		if method == rpc.MTimeSet {
			var p rpc.TimeSetParams
			conv(params, &p)
			if p.Timezone != "" {
				v12.zone = p.Timezone
			}
		}
		now := time.Now().UTC()
		return rpc.TimeInfo{Now: now.Unix(), Local: now.Format("2006-01-02 15:04:05 MST"), Timezone: v12.zone, NTP: true, Synced: true,
			Timezones: []string{"Asia/Karachi", "Europe/Istanbul", "Europe/London", "UTC"}}, nil
	case rpc.MResolverGet, rpc.MResolverSet:
		if method == rpc.MResolverSet {
			var p rpc.ResolverSetParams
			conv(params, &p)
			v12.resolver.Servers, v12.resolver.Search = p.Servers, p.Search
		}
		return v12.resolver, nil
	case rpc.MProcList, rpc.MProcFiles:
		return rpc.ProcListResult{Processes: []rpc.Proc{
			{PID: 812, User: "mysql", Nice: "0", CPU: 3.2, Mem: 11.4, Elapsed: 86400, Command: "/usr/libexec/mariadbd --basedir=/usr", Name: "mariadbd", File: "/usr/libexec/mariadbd", Cwd: "/var/lib/mysql"},
			{PID: 20311, User: "demo", Nice: "0", CPU: 1.1, Mem: 0.9, Elapsed: 42, Command: "php-fpm: pool demo", Name: "php-fpm", File: "/usr/sbin/php-fpm", Cwd: "/"},
			{PID: 1, User: "root", Nice: "0", CPU: 0, Mem: 0.1, Elapsed: 86500, Command: "/usr/lib/systemd/systemd --switched-root --system", Name: "systemd", File: "/usr/lib/systemd/systemd", Cwd: "/"}}}, nil
	case rpc.MProcTrace:
		return rpc.ProcTraceResult{Output: "mock agent: no process is traced\n"}, nil
	case rpc.MProcKill:
		return rpc.ProcKillResult{Killed: 1}, nil
	case rpc.MDiskInfo:
		return rpc.DiskInfoResult{Filesystems: []rpc.Filesystem{{Device: "/dev/vda4", Type: "xfs", Mount: "/", Size: 200 << 30, Used: 62 << 30, Avail: 138 << 30, Inodes: 100000000, InodesUsed: 912345}},
			IO: []rpc.DiskIO{{Device: "vda", TPS: 14, ReadPerSec: 20480, WritePerSec: 409600, ReadTotal: 9 << 30, WrittenTotal: 31 << 30}}}, nil
	case rpc.MHostTweaksGet, rpc.MHostTweaksSet:
		if method == rpc.MHostTweaksSet {
			var p rpc.HostTweakSetParams
			conv(params, &p)
			if p.Key == rpc.TweakCompilerFor {
				v12.compile = slices.DeleteFunc(v12.compile, func(u string) bool { return u == p.User })
				if p.On {
					v12.compile = append(v12.compile, p.User)
				}
			} else {
				v12.tweaks[p.Key] = p.On
			}
		}
		r := rpc.HostTweaksResult{}
		for _, k := range []string{rpc.TweakCompilers, rpc.TweakTraceroute, rpc.TweakForkBomb, rpc.TweakSMTP, rpc.TweakSSHPassword, rpc.TweakSSHRootPass} {
			x := rpc.HostTweak{Key: k, On: v12.tweaks[k], Available: true}
			mode := map[bool]string{true: "755", false: "750"}[x.On]
			switch k {
			case rpc.TweakTraceroute:
				x.Programs = []rpc.HostProgram{{Path: "/usr/bin/traceroute", Mode: mode}}
			case rpc.TweakCompilers:
				x.Programs = []rpc.HostProgram{{Path: "/usr/bin/gcc", Mode: mode}}
				x.Allowed = append([]string{}, v12.compile...)
				for _, u := range []string{"demo", "democlient"} {
					if !slices.Contains(x.Allowed, u) {
						x.Users = append(x.Users, u)
					}
				}
			}
			r.Tweaks = append(r.Tweaks, x)
		}
		return r, nil
	case rpc.MHardware:
		cpu := rpc.Processor{Vendor: "GenuineIntel", Name: "Demo Processor", MHz: "2400.000", Cache: "16384 KB"}
		return rpc.HardwareResult{Processors: []rpc.Processor{cpu, cpu}, Uname: "Linux server.example.com 6.8.0-45-generic x86_64 GNU/Linux", Memory: []string{"Memory: 8045632K/8388608K available"},
			Usage: rpc.MemoryUsage{Total: 8 << 30, Used: 3 << 30, Free: 2 << 30, Shared: 64 << 20, Cache: 3 << 30, Available: 5 << 30, SwapTotal: 2 << 30, SwapUsed: 128 << 20, SwapFree: 1920 << 20},
			Disks: []rpc.PhysicalDisk{{Name: "vda", Model: "Demo Disk", Size: 200 << 30}}}, nil
	case rpc.MModSecGet, rpc.MModSecSet, rpc.MModSecVendor:
		switch method {
		case rpc.MModSecSet:
			var p modsec.State
			conv(params, &p)
			_ = p.Clean()
			v12.modsec = p
		case rpc.MModSecVendor:
			var p rpc.ModSecVendorParams
			conv(params, &p)
			v12.modsec.Vendors = slices.DeleteFunc(v12.modsec.Vendors, func(v modsec.Vendor) bool { return v.ID == p.Vendor.ID })
			delete(v12.msFiles, p.Vendor.ID)
			if len(p.Files) > 0 {
				v12.modsec.Vendors = append(v12.modsec.Vendors, p.Vendor)
				names := []string{}
				for f := range p.Files {
					names = append(names, f)
				}
				v12.msFiles[p.Vendor.ID] = modsec.Files(names)
			}
		}
		return rpc.ModSec{Available: true, Version: "2.9.6", CRS: "3.3.5", State: v12.modsec, Files: v12.msFiles}, nil
	case rpc.MUserdirSet:
		return rpc.UserdirSetResult{Changed: true}, nil
	case rpc.MModSecRules:
		return rpc.ModSecRulesResult{Rules: []modsec.Listed{
			{ID: 920350, Msg: "Host header is a numeric IP address", Vendor: modsec.CRS, File: "REQUEST-920-PROTOCOL-ENFORCEMENT.conf"},
			{ID: 941100, Msg: "XSS Attack Detected via libinjection", Vendor: modsec.CRS, File: "REQUEST-941-APPLICATION-ATTACK-XSS.conf"},
			{ID: 942100, Msg: "SQL Injection Attack Detected via libinjection", Vendor: modsec.CRS, File: "REQUEST-942-APPLICATION-ATTACK-SQLI.conf"}}}, nil
	case rpc.MModSecHits:
		now := time.Now().Unix()
		return rpc.ModSecHitsResult{Size: 48211, Hits: []modsec.Hit{
			{Time: now - 90, Host: "example.test", IP: "192.0.2.44", Request: "GET /?id=1'+OR+1=1 HTTP/1.1", Status: 403, Rule: 942100, Msg: "SQL Injection Attack Detected via libinjection", Severity: "CRITICAL", Data: "Matched Data: s&1", Blocked: true},
			{Time: now - 4000, Host: "shop.example.test", IP: "198.51.100.8", Request: "GET / HTTP/1.1", Status: 200, Rule: 920350, Msg: "Host header is a numeric IP address", Severity: "WARNING"}}}, nil
	case rpc.MHostAccessGet, rpc.MHostAccessSet:
		if method == rpc.MHostAccessSet {
			var p rpc.HostAccessSetParams
			conv(params, &p)
			v12.access = p.Rules
		}
		return rpc.HostAccess{Available: true, Rules: append([]netsec.HostRule{}, v12.access...)}, nil
	case rpc.MWheelGet, rpc.MWheelSet:
		if method == rpc.MWheelSet {
			var p rpc.WheelSetParams
			conv(params, &p)
			v12.wheel = slices.DeleteFunc(v12.wheel, func(u string) bool { return u == p.User })
			if p.Member {
				v12.wheel = append(v12.wheel, p.User)
			}
		}
		r := rpc.WheelResult{Group: "wheel", Members: append([]string{}, v12.wheel...), Users: []string{}}
		if !slices.Contains(v12.wheel, "operator1") {
			r.Users = append(r.Users, "operator1")
		}
		return r, nil
	case rpc.MApacheStatus:
		return rpc.ApacheStatusResult{Status: "ok", Board: "_W_K__....", Fields: map[string]string{"ServerVersion": "Apache/2.4 (mock)", "ServerUptime": "1 day 2 hours", "Total Accesses": "12044", "ReqPerSec": "1.4", "BusyWorkers": "2", "IdleWorkers": "4"}}, nil
	case rpc.MPkgInstall, rpc.MPkgRebuildDB:
		return rpc.PkgResult{Status: "ok", Output: "Complete! (mock)"}, nil
	}
	return rpc.Empty{}, nil
}
