// SPDX-License-Identifier: Apache-2.0

package agentrpc

const (
	MFTPDir     = "ftp.dir"      // move an FTP login to another folder of the home
	MShieldTree = "shield.tree"  // scan folders of an account, a slice at a time
	MModList    = "mods.list"    // PEAR packages or Perl modules, own or of the system
	MModInstall = "mods.install" // install one into the account's home
	MModRemove  = "mods.remove"
)

// ShieldTreeReq scans what comes after After (a path of the last answer) for
// up to Seconds. With Count it only counts the files.
type ShieldTreeReq struct {
	User    string   `json:"user"`
	Dirs    []string `json:"dirs"` // relative to the home; "." = all of it
	After   string   `json:"after"`
	Seconds int      `json:"seconds"`
	Count   bool     `json:"count"`
}

type ShieldTreeFind struct {
	Path         string `json:"path"` // relative to the home
	Outcome      string `json:"outcome"`
	Signature    string `json:"signature"`
	QuarantineID string `json:"quarantine_id"`
}

type ShieldTreeResult struct {
	Files   int64            `json:"files"`
	Bytes   int64            `json:"bytes"`
	Skipped int64            `json:"skipped"` // too large or gone meanwhile
	Last    string           `json:"last"`
	Current string           `json:"current"` // relative to the home
	Done    bool             `json:"done"`
	Found   []ShieldTreeFind `json:"found"`
}

// Kinds of modules.
const (
	ModPEAR = "pear"
	ModPerl = "perl"
)

type ModReq struct {
	User   string `json:"user"`
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	System bool   `json:"system,omitempty"`
}

type ModItem struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ModListResult struct {
	Path  string    `json:"path"`
	Tool  bool      `json:"tool"` // the installer program exists on this server
	Items []ModItem `json:"items"`
}

type ModOutput struct {
	Output string `json:"output"`
}
