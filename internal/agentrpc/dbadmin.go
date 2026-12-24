// SPDX-License-Identifier: Apache-2.0

package agentrpc

import "strings"

// The database server as a whole, for the administrator.
const (
	MDBSList         = "dbs.list"          // Empty -> DBSList
	MDBSProcesses    = "dbs.processes"     // Empty -> DBXProcList
	MDBSRootPassword = "dbs.root_password" // DBSPassword
	MDBSAdopt        = "dbs.adopt"         // DBSAdopt: give a database or user nobody owns to an account
	MDBSAdminUser    = "dbs.admin_user"    // DBSPassword: short-lived login for phpMyAdmin; "" removes it
	MDBSConfGet      = "dbs.conf.get"      // Empty -> DBSConf
	MDBSConfSet      = "dbs.conf.set"      // DBSConfSet -> DBSConf
	MDBSUpgrade      = "dbs.upgrade"       // DBSUpgradeReq
	MDBSUpgradeState = "dbs.upgrade_state" // Empty -> DBSUpgradeState
)

// DBSAdminUser is the login phpMyAdmin uses for the administrator.
const DBSAdminUser = "xpanel_pma_root"

type DBSDatabase struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Tables int    `json:"tables"`
}

type DBSUser struct {
	Name  string   `json:"name"`
	Hosts []string `json:"hosts"`
}

type DBSList struct {
	Engine    string        `json:"engine"` // MariaDB | MySQL
	Version   string        `json:"version"`
	Databases []DBSDatabase `json:"databases"`
	Users     []DBSUser     `json:"users"`
}

type DBSPassword struct {
	Password string `json:"password"`
}

type DBSAdopt struct {
	Owner   string `json:"owner"`
	User    bool   `json:"user"` // a login, not a database
	Name    string `json:"name"`
	NewName string `json:"new_name"` // <owner>_...
}

// Kinds of a setting.
const (
	DBVarInt    = "int"
	DBVarSize   = "size" // bytes
	DBVarFloat  = "float"
	DBVarSwitch = "switch"
	DBVarChoice = "choice"
	DBVarFile   = "file"
	DBVarModes  = "modes"
)

type DBVar struct {
	Group   string   `json:"group"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Min     int64    `json:"min"`
	Max     int64    `json:"max"`
	Choices []string `json:"choices,omitempty"`
}

const gb = int64(1) << 30

// DBVars are the settings of Edit Database Configuration, in the order of the page.
var DBVars = []DBVar{
	{"general", "max_allowed_packet", DBVarSize, 1024, gb, nil},
	{"general", "max_connect_errors", DBVarInt, 1, 4294967295, nil},
	{"general", "max_connections", DBVarInt, 10, 100000, nil},
	{"general", "open_files_limit", DBVarInt, 1024, 1048576, nil},
	{"general", "performance_schema", DBVarSwitch, 0, 0, nil},
	{"general", "sql_mode", DBVarModes, 0, 0, nil},
	{"general", "thread_cache_size", DBVarInt, 0, 16384, nil},
	{"timeouts", "interactive_timeout", DBVarInt, 1, 31536000, nil},
	{"timeouts", "wait_timeout", DBVarInt, 1, 31536000, nil},
	{"logs", "log_output", DBVarChoice, 0, 0, []string{"FILE", "TABLE", "NONE"}},
	{"logs", "log_error", DBVarFile, 0, 0, nil},
	{"logs", "log_warnings", DBVarChoice, 0, 0, []string{"0", "1", "2", "3", "4", "9"}},
	{"logs", "general_log", DBVarSwitch, 0, 0, nil},
	{"logs", "general_log_file", DBVarFile, 0, 0, nil},
	{"logs", "slow_query_log", DBVarSwitch, 0, 0, nil},
	{"logs", "slow_query_log_file", DBVarFile, 0, 0, nil},
	{"logs", "long_query_time", DBVarFloat, 0, 31536000, nil},
	{"buffers", "join_buffer_size", DBVarSize, 128, gb, nil},
	{"buffers", "key_buffer_size", DBVarSize, 8, 64 * gb, nil},
	{"buffers", "read_buffer_size", DBVarSize, 8192, gb, nil},
	{"buffers", "read_rnd_buffer_size", DBVarSize, 8192, gb, nil},
	{"buffers", "sort_buffer_size", DBVarSize, 32768, gb, nil},
	{"innodb", "innodb_log_buffer_size", DBVarSize, 2 << 20, 4 * gb, nil},
	{"innodb", "innodb_log_file_size", DBVarSize, 4 << 20, 64 * gb, nil},
	{"innodb", "innodb_sort_buffer_size", DBVarSize, 65536, 64 << 20, nil},
	{"innodb", "innodb_buffer_pool_chunk_size", DBVarSize, 0, 16 * gb, nil},
	{"innodb", "innodb_buffer_pool_size", DBVarSize, 32 << 20, 1024 * gb, nil},
	{"memory", "max_heap_table_size", DBVarSize, 16384, 16 * gb, nil},
	{"memory", "tmp_table_size", DBVarSize, 1024, 16 * gb, nil},
	{"cache", "query_cache_size", DBVarSize, 0, gb, nil},
	{"cache", "query_cache_type", DBVarChoice, 0, 0, []string{"0", "1", "2"}},
}

type DBSVar struct {
	DBVar
	Value   string `json:"value"`
	Changed bool   `json:"changed"` // set on this page
	Suggest string `json:"suggest,omitempty"`
	Why     string `json:"why,omitempty"` // connections | pool | keys | tmp
}

type DBSConf struct {
	Engine  string   `json:"engine"`
	Version string   `json:"version"`
	Vars    []DBSVar `json:"vars"`
}

// DBSConfSet: values to change; "" goes back to the default. Reset drops all.
type DBSConfSet struct {
	Values map[string]string `json:"values"`
	Reset  bool              `json:"reset"`
}

type DBSUpgradeReq struct {
	To   string `json:"to"` // mariadb-11.4
	Dump bool   `json:"dump"`
}

type DBSUpgradeState struct {
	Engine    string   `json:"engine"`
	Version   string   `json:"version"`
	Current   string   `json:"current"` // mariadb-10.11
	Choices   []string `json:"choices"`
	Running   bool     `json:"running"`
	Result    string   `json:"result"` // "" | ok | failed
	Log       string   `json:"log"`
	DumpBytes int64    `json:"dump_bytes"` // size of all databases
	FreeBytes int64    `json:"free_bytes"`
}

// DBUpgradePaths: where a release may go. A step back is never offered.
func DBUpgradePaths(current string) []string {
	all := []string{"mariadb-10.11", "mariadb-11.4", "mariadb-11.8"}
	if strings.HasPrefix(current, "mysql-") {
		all = []string{"mysql-8.0", "mysql-8.4"}
	}
	for i, c := range all {
		if c == current {
			return append([]string{}, all[i+1:]...)
		}
	}
	return []string{}
}
