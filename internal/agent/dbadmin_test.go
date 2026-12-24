// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"os"
	"path/filepath"
	"testing"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

func TestCleanDBVar(t *testing.T) {
	v := map[string]rpc.DBVar{}
	for _, d := range rpc.DBVars {
		v[d.Name] = d
	}
	for _, c := range []struct {
		name, in, out string
		ok            bool
	}{
		{"max_allowed_packet", "64m", "67108864", true}, {"max_allowed_packet", "9G", "", false}, {"max_connections", "151", "151", true},
		{"max_connections", "1K", "", false}, {"max_connections", "151\nskip-grant-tables", "", false}, {"performance_schema", "on", "ON", true},
		{"long_query_time", "0.50", "0.5", true}, {"long_query_time", "x", "", false}, {"log_output", "FILE", "FILE", true}, {"log_output", "SYSLOG", "", false},
		{"log_error", "/var/log/mariadb/a.log", "/var/log/mariadb/a.log", true}, {"log_error", "/etc/passwd", "", false}, {"log_error", "../a.log", "", false},
		{"sql_mode", "strict_trans_tables, NO_ZERO_DATE", "STRICT_TRANS_TABLES,NO_ZERO_DATE", true}, {"sql_mode", `X"`, "", false}, {"sql_mode", "", "", true},
	} {
		got, ok := cleanVar(v[c.name], c.in)
		if ok != c.ok || ok && got != c.out {
			t.Errorf("%s %q: %q %v", c.name, c.in, got, ok)
		}
	}
	f := filepath.Join(t.TempDir(), "x.cnf")
	if err := os.WriteFile(f, []byte(tuningText(map[string]string{"sql_mode": "A,B", "max_connections": "5"})+"evil = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m := readTuning(f); len(m) != 2 || m["sql_mode"] != "A,B" || m["max_connections"] != "5" {
		t.Fatalf("%v", m)
	}
}

func TestDBHints(t *testing.T) {
	h := dbHints(map[string]string{"max_connections": "100", "innodb_buffer_pool_size": "134217728", "key_buffer_size": "8388608", "tmp_table_size": "16777216", "max_heap_table_size": "16777216"},
		map[string]string{"max_used_connections": "90", "created_tmp_tables": "1000", "created_tmp_disk_tables": "10"}, 1<<30, 0, 8<<30)
	if h["max_connections"][0] != "150" || h["innodb_buffer_pool_size"][0] != "1207959552" || len(h) != 2 {
		t.Fatalf("%v", h)
	}
}

func TestDBUpgradePaths(t *testing.T) {
	if p := rpc.DBUpgradePaths("mariadb-11.4"); len(p) != 1 || p[0] != "mariadb-11.8" {
		t.Fatal(p)
	}
	if len(rpc.DBUpgradePaths("mariadb-11.8")) != 0 || len(rpc.DBUpgradePaths("mariadb-9.9")) != 0 || rpc.DBUpgradePaths("mysql-8.0")[0] != "mysql-8.4" {
		t.Fatal("paths")
	}
	if dbRelease("MariaDB", "10.11.19-MariaDB") != "mariadb-10.11" {
		t.Fatal("release")
	}
}

func TestDBFitsMemory(t *testing.T) {
	const mem = 8 << 30
	if !fitsMemory("innodb_buffer_pool_size", 6<<30-1<<28, mem) || fitsMemory("innodb_buffer_pool_size", 7<<30, mem) || fitsMemory("innodb_buffer_pool_size", 900<<30, mem) ||
		fitsMemory("sort_buffer_size", 3<<30, mem) || !fitsMemory("innodb_log_file_size", 10<<30, mem) {
		t.Fatal("limits")
	}
}
