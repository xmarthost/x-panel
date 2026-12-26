//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"slices"
	"strings"
	"sync"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// DBAdminMethods are handled by mockDBAdmin.
var DBAdminMethods = []string{rpc.MDBSList, rpc.MDBSProcesses, rpc.MDBSRootPassword, rpc.MDBSAdopt, rpc.MDBSAdminUser, rpc.MDBSConfGet, rpc.MDBSConfSet, rpc.MDBSUpgrade, rpc.MDBSUpgradeState,
	rpc.MDBPList, rpc.MDBPActive, rpc.MDBPSave, rpc.MDBPValidate, rpc.MDBPActivate, rpc.MDBPDelete}

var dbsrv = struct {
	sync.Mutex
	set      map[string]string
	version  string
	started  time.Time
	foreign  []string
	foreignU []string
	profiles []rpc.DBProfile
}{set: map[string]string{}, version: "10.11.19-MariaDB", foreign: []string{"old_shop"}, foreignU: []string{"legacy"}}

var mockVars = map[string]string{"max_allowed_packet": "16777216", "max_connect_errors": "100", "max_connections": "200", "open_files_limit": "32768", "performance_schema": "OFF",
	"sql_mode": "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "thread_cache_size": "200", "interactive_timeout": "28800", "wait_timeout": "28800", "log_output": "FILE", "log_error": "/var/log/mariadb/mariadb.log",
	"log_warnings": "2", "general_log": "OFF", "general_log_file": "server.log", "slow_query_log": "OFF", "slow_query_log_file": "server-slow.log", "long_query_time": "10", "join_buffer_size": "262144",
	"key_buffer_size": "134217728", "read_buffer_size": "131072", "read_rnd_buffer_size": "262144", "sort_buffer_size": "2097152", "innodb_log_buffer_size": "16777216", "innodb_log_file_size": "100663296",
	"innodb_sort_buffer_size": "1048576", "innodb_buffer_pool_chunk_size": "0", "innodb_buffer_pool_size": "268435456", "max_heap_table_size": "16777216", "tmp_table_size": "16777216", "query_cache_size": "1048576", "query_cache_type": "0"}

func (m *Mock) mockDBAdmin(method string, params any) (any, error) {
	dbsrv.Lock()
	defer dbsrv.Unlock()
	if !dbsrv.started.IsZero() && time.Since(dbsrv.started) > 15*time.Second && strings.HasPrefix(dbsrv.version, "10.11") {
		dbsrv.version = "11.4.9-MariaDB"
	}
	switch method {
	case rpc.MDBPList:
		local := rpc.DBProfile{Name: rpc.DBProfileLocal, Host: "localhost", Port: 3306, User: "root", Active: true, Version: dbsrv.version}
		for _, p := range dbsrv.profiles {
			local.Active = local.Active && !p.Active
		}
		return rpc.DBProfiles{Profiles: append([]rpc.DBProfile{local}, dbsrv.profiles...)}, nil
	case rpc.MDBPActive:
		for _, p := range dbsrv.profiles {
			if p.Active {
				return rpc.DBServer{Host: p.Host, Port: p.Port, Remote: true}, nil
			}
		}
		return rpc.DBServer{Host: "localhost", Port: 3306}, nil
	case rpc.MDBPSave:
		var p rpc.DBProfileSave
		conv(params, &p)
		n := rpc.DBProfile{Name: p.Name, Host: p.Host, Port: p.Port, User: p.User, Version: dbsrv.version}
		dbsrv.profiles = append(dbsrv.profiles, n)
		return n, nil
	case rpc.MDBPValidate, rpc.MDBPActivate, rpc.MDBPDelete:
		var p rpc.DBProfileRef
		conv(params, &p)
		i := slices.IndexFunc(dbsrv.profiles, func(x rpc.DBProfile) bool { return x.Name == p.Name })
		if i < 0 && p.Name != rpc.DBProfileLocal {
			return nil, &rpc.Error{Code: "not_found", Message: p.Name}
		}
		switch method {
		case rpc.MDBPActivate:
			for k := range dbsrv.profiles {
				dbsrv.profiles[k].Active = k == i
			}
		case rpc.MDBPDelete:
			dbsrv.profiles = slices.Delete(dbsrv.profiles, i, i+1)
		}
		return rpc.Empty{}, nil
	case rpc.MDBSList:
		out := rpc.DBSList{Engine: "MariaDB", Version: dbsrv.version, Databases: []rpc.DBSDatabase{}, Users: []rpc.DBSUser{}}
		for _, n := range append([]string{"demo_shop", "demo_wp"}, dbsrv.foreign...) {
			out.Databases = append(out.Databases, rpc.DBSDatabase{Name: n, Size: 7 << 20, Tables: 12})
		}
		for _, n := range append([]string{"demo_shop", "demo_wp"}, dbsrv.foreignU...) {
			out.Users = append(out.Users, rpc.DBSUser{Name: n, Hosts: []string{"localhost"}})
		}
		return out, nil
	case rpc.MDBSProcesses:
		return rpc.DBXProcList{MariaDB: rpc.DBXEngineStatus{Status: "ok", Name: "MariaDB"}, Processes: []rpc.DBXProcess{
			{ID: 42, User: "demo_wp", Host: "localhost", DB: "demo_wp", Command: "Sleep", Seconds: 3},
			{ID: 57, User: "root", Host: "localhost", Command: "Query", State: "starting", Query: "SHOW PROCESSLIST"}}}, nil
	case rpc.MDBSAdopt:
		var p rpc.DBSAdopt
		conv(params, &p)
		l := &dbsrv.foreign
		if p.User {
			l = &dbsrv.foreignU
		}
		*l = slices.DeleteFunc(*l, func(x string) bool { return x == p.Name })
		*l = append(*l, p.NewName)
	case rpc.MDBSConfGet, rpc.MDBSConfSet:
		var p rpc.DBSConfSet
		if method == rpc.MDBSConfSet {
			conv(params, &p)
		}
		if p.Reset {
			dbsrv.set = map[string]string{}
		}
		for k, v := range p.Values {
			if v == "" {
				delete(dbsrv.set, k)
			} else {
				dbsrv.set[k] = v
			}
		}
		out := rpc.DBSConf{Engine: "MariaDB", Version: dbsrv.version}
		for _, d := range rpc.DBVars {
			v, ch := dbsrv.set[d.Name]
			if !ch {
				v = mockVars[d.Name]
			}
			x := rpc.DBSVar{DBVar: d, Value: v, Changed: ch}
			if d.Name == "innodb_buffer_pool_size" && !ch {
				x.Suggest, x.Why = "1073741824", "pool"
			}
			out.Vars = append(out.Vars, x)
		}
		return out, nil
	case rpc.MDBSUpgrade:
		dbsrv.started = time.Now()
	case rpc.MDBSUpgradeState:
		out := rpc.DBSUpgradeState{Engine: "MariaDB", Version: dbsrv.version, DumpBytes: 14 << 20, FreeBytes: 40 << 30}
		p := strings.SplitN(dbsrv.version, ".", 3)
		out.Current = "mariadb-" + p[0] + "." + p[1]
		out.Choices = rpc.DBUpgradePaths(out.Current)
		if !dbsrv.started.IsZero() {
			out.Running, out.Log = time.Since(dbsrv.started) < 15*time.Second, "== download\n== new packages\n"
			if !out.Running {
				out.Result, out.Log = "ok", out.Log+"== done\n"
			}
		}
		return out, nil
	}
	return rpc.Empty{}, nil
}
