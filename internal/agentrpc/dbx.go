// SPDX-License-Identifier: Apache-2.0

package agentrpc

// v0.4 dbx: remote MySQL hosts, per-user connection limits, process list /
// kill of own queries, optional PostgreSQL engine (spec §13).

const (
	MDBXRemoteSync  = "dbx.remote.sync" // mirror every <owner>_ MariaDB user to the allowed remote hosts
	MDBXProcessList = "dbx.processlist" // running queries of the owner's DB users (MariaDB + PostgreSQL)
	MDBXKill        = "dbx.kill"        // cancel one running query of the owner
	MPGStatus       = "pg.status"       // PostgreSQL presence/version (server-level)
	MPGCreate       = "pg.create"       // database, owned by a role of its own nobody logs in as
	MPGDrop         = "pg.drop"
	MPGPassword     = "pg.password"
	MPGLimit        = "pg.limit" // CONNECTION LIMIT of the owner's roles
	MPGSizes        = "pg.sizes"
	MPGUser         = "pg.user"      // create a login role
	MPGUserDrop     = "pg.user_drop" // what it owns goes to the databases it was used in
	MPGGrant        = "pg.grant"     // give a login role a database, or take it away
	MPGRename       = "pg.rename"    // a database or a login role
	MPGPurge        = "pg.purge"     // everything of an account that is removed
	MPGServer       = "pg.server"    // install, access rules, password of the superuser
)

type DBXGrant struct {
	DB         string   `json:"db"`
	Privileges []string `json:"privileges"`
}

type DBXRemoteUser struct {
	User   string     `json:"user"`
	Grants []DBXGrant `json:"grants"`
}

// DBXRemoteSync is the complete desired state of one account: the agent
// creates 'user'@'host' for every user x allowed host (same password hash
// and grants as 'user'@'localhost'), drops remote accounts of <owner>_ users
// on hosts no longer allowed, and sets MAX_USER_CONNECTIONS on all of them.
type DBXRemoteSync struct {
	Owner   string          `json:"owner"`
	Hosts   []string        `json:"hosts"` // as entered (IP, IPv4 CIDR, hostname); re-validated by the agent
	Users   []DBXRemoteUser `json:"users"`
	MaxConn int             `json:"max_conn"` // 0 = unlimited
}

type DBXRemoteResult struct {
	Created []string `json:"created"`
	Dropped []string `json:"dropped"`
	Skipped []string `json:"skipped"` // users without a local account (nothing to mirror)
}

type DBXProcReq struct {
	Owner string `json:"owner"`
}

type DBXProcess struct {
	Engine  string `json:"engine"` // mariadb | postgresql
	ID      int64  `json:"id"`
	User    string `json:"user"`
	Host    string `json:"host"`
	DB      string `json:"db"`
	Command string `json:"command"`
	State   string `json:"state"`
	Seconds int64  `json:"seconds"`
	Query   string `json:"query"`
}

type DBXEngineStatus struct {
	Name   string `json:"name,omitempty"` // MariaDB | MySQL
	Status string `json:"status"`         // ok | not_installed | unreachable
	Reason string `json:"reason,omitempty"`
}

type DBXProcList struct {
	Processes  []DBXProcess    `json:"processes"`
	MariaDB    DBXEngineStatus `json:"mariadb"`
	PostgreSQL DBXEngineStatus `json:"postgresql"`
}

type DBXKill struct {
	Owner  string `json:"owner"`
	Engine string `json:"engine"`
	ID     int64  `json:"id"`
}

type PGStatus struct {
	Status  string `json:"status"` // ok | not_installed | unreachable
	Version string `json:"version,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// PGGrant is one login role and the databases it is about.
type PGGrant struct {
	Owner  string   `json:"owner"`
	User   string   `json:"user"`
	DBs    []string `json:"dbs"`
	Revoke bool     `json:"revoke,omitempty"`
}

// PGRename changes the name of a database, or of a login role (IsUser).
type PGRename struct {
	Owner  string `json:"owner"`
	Name   string `json:"name"`
	To     string `json:"to"`
	IsUser bool   `json:"is_user,omitempty"`
}

// PGServer: Op is install, access or password.
type PGServer struct {
	Op       string `json:"op"`
	Password string `json:"password,omitempty"`
}

// PGDB names one database or one login role (Password and MaxConn).
type PGDB struct {
	Owner    string `json:"owner"`
	Name     string `json:"name"`
	Password string `json:"password,omitempty"` // create / password only; hashed to SCRAM by the agent
	MaxConn  int    `json:"max_conn,omitempty"` // 0 = unlimited
}

type PGLimit struct {
	Owner   string   `json:"owner"`
	Names   []string `json:"names"`
	MaxConn int      `json:"max_conn"`
}

type PGSizesReq struct {
	Owner string `json:"owner"`
}
