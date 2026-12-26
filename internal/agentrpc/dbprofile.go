// SPDX-License-Identifier: Apache-2.0

package agentrpc

// Database profiles: the MySQL or MariaDB server the panel works with, this
// one or another.
const (
	MDBPList     = "dbp.list"
	MDBPSave     = "dbp.save"     // checks the login first
	MDBPValidate = "dbp.validate" // DBProfileRef
	MDBPActivate = "dbp.activate" // DBProfileRef
	MDBPDelete   = "dbp.delete"   // DBProfileRef
	MDBPActive   = "dbp.active"   // address of the active server
)

// DBProfileLocal is the name of the server on this machine.
const DBProfileLocal = "localhost"

type DBProfile struct {
	Name    string `json:"name"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	User    string `json:"user"`
	Active  bool   `json:"active"`
	Version string `json:"version,omitempty"`
}

type DBProfiles struct {
	Profiles []DBProfile `json:"profiles"`
}

type DBProfileRef struct {
	Name string `json:"name"`
}

type DBProfileSave struct {
	Name     string        `json:"name"`
	Host     string        `json:"host"`
	Port     int           `json:"port"`
	User     string        `json:"user"`
	Password string        `json:"password"`
	SSH      *DBProfileSSH `json:"ssh,omitempty"` // let the panel make the login on the other server
}

type DBProfileSSH struct {
	Port        int    `json:"port"`
	User        string `json:"user"`
	Password    string `json:"password"`
	Fingerprint string `json:"fingerprint"` // of the host key, confirmed by the administrator
}

type DBServer struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Remote bool   `json:"remote"`
}
