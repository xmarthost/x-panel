// SPDX-License-Identifier: Apache-2.0

package agentrpc

import (
	"encoding/json"

	"github.com/xmarthost/x-panel/internal/xfer"
)

// v0.4 xfer (spec §10): account transfer archives. Archives live only in the
// agent's xfer directory and are named by a generated basename, never a path.
const (
	MXferList        = "xfer.list"         // archives in the xfer directory
	MXferAnalyse     = "xfer.analyse"      // parse + verify an archive into an import model (read-only)
	MXferFetch       = "xfer.fetch"        // pull an archive from a remote host over SFTP
	MXferDelete      = "xfer.delete"       // remove an archive
	MXferRestoreHome = "xfer.restore_home" // extract the archive's home directory into the account's home
	MXferRestoreDB   = "xfer.restore_db"   // load one SQL dump into an existing <owner>_ database
	MXferPassword    = "xfer.password"     // set the imported password hash of an account, database user or FTP login
	MXferUpload      = "xfer.upload"       // add a part to an archive that is being uploaded
	MXferRemote      = "xfer.remote"       // list the accounts of another server over SSH
	MXferLog         = "xfer.log"          // read on in the log of a running fetch
	MXferExport      = "xfer.export"       // write an account archive
	MXferLive        = "xfer.live"         // the other server points DNS, mail and visitors of a transferred account here
	MXferPush        = "xfer.push"         // send an archive to another server and restore it there
)

type XferArchiveRef struct {
	Archive string `json:"archive"`
}

// XferPush sends an archive in the cPanel layout to a server that has
// /scripts/restorepkg and lets it make the account.
type XferPush struct {
	Remote       xfer.Remote     `json:"remote"`
	Secret       string          `json:"secret"`
	AllowPrivate bool            `json:"allow_private"`
	Archive      string          `json:"archive"`
	User         string          `json:"user"`
	Overwrite    bool            `json:"overwrite"`
	Lists        []xfer.MailList `json:"lists,omitempty"`
}

type XferPushResult struct {
	Bytes int64    `json:"bytes"`
	Log   string   `json:"log"`             // the end of what the other server printed
	Notes []string `json:"notes,omitempty"` // lists that were not made
}

type XferArchive struct {
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	ModTime int64  `json:"mtime"`
	Dir     string `json:"dir"`
}

type XferArchiveList struct {
	Archives []XferArchive `json:"archives"`
	Dir      string        `json:"dir"`
}

type XferAnalyseResult struct {
	Model xfer.Model `json:"model"`
	// MailHashes carries mailbox crypt hashes to the API only (the API never
	// returns them to a browser).
	MailHashes map[string]string `json:"mail_hashes,omitempty"`
	// ZoneTexts carries the zone files (by domain) to the API, which imports
	// them; xfer.Zone.Text is not serialised.
	ZoneTexts map[string]string `json:"zone_texts,omitempty"`
	Secrets   xfer.Secrets      `json:"secrets"`
}

type XferFetch struct {
	Remote       xfer.Remote `json:"remote"`
	Secret       string      `json:"secret"` // private key (auth=key) or password (auth=password)
	Archive      string      `json:"archive"`
	AllowPrivate bool        `json:"allow_private"`
	MaxBytes     int64       `json:"max_bytes"`
	Pack         string      `json:"pack,omitempty"` // let the other server pack this account first; remote_path is not used
	RootSecret   string      `json:"root_secret,omitempty"`
	Compressed   bool        `json:"compressed,omitempty"`
	xfer.PackOptions
}

// XferLog reads the log of a running fetch from an offset on.
type XferLog struct {
	Archive string `json:"archive"`
	Offset  int64  `json:"offset"`
}

type XferLogResult struct {
	Text string `json:"text"`
	Next int64  `json:"next"`
}

// XferRemote names a server; the credential is used for this call only.
type XferRemote struct {
	Remote       xfer.Remote `json:"remote"`
	Secret       string      `json:"secret"`
	RootSecret   string      `json:"root_secret,omitempty"` // for remote.escalate; "" = the same password
	AllowPrivate bool        `json:"allow_private"`
}

// XferLive ends the work of the other server for an account that is here now.
type XferLive struct {
	XferRemote
	Live xfer.Live `json:"live"`
}

// XferLiveStep is a step of it: dns, mail, proxy or logins.
type XferLiveStep struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Log  string `json:"log"`
}

type XferLiveResult struct {
	Steps []XferLiveStep `json:"steps"`
}

type XferPassword struct {
	User string `json:"user"`
	Kind string `json:"kind"`           // account | db | ftp
	Name string `json:"name,omitempty"` // database user or FTP login
	Hash string `json:"hash"`
}

type XferUpload struct {
	Archive string `json:"archive"`
	Offset  int64  `json:"offset"`
	Data    []byte `json:"data"`
	Done    bool   `json:"done"` // the archive is complete
}

type XferFetchResult struct {
	Bytes int64 `json:"bytes"`        // 0 = there was nothing to fetch
	At    int64 `json:"at,omitempty"` // when the other server began to pack, by its clock
}

type XferRestoreHome struct {
	User    string `json:"user"`
	Archive string `json:"archive"`
	Prefix  string `json:"prefix"`
}

type XferRestoreDB struct {
	Owner   string `json:"owner"`
	Archive string `json:"archive"`
	Member  string `json:"member"`
	DB      string `json:"db"`
}

type XferRestoreResult struct {
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
	Note  string `json:"note,omitempty"`
	// Links and special files of a home that lead out of it; Skipped names the first.
	SkippedN int      `json:"skipped_n,omitempty"`
	Skipped  []string `json:"skipped,omitempty"`
}

// XferBlob is a small generated member (zone text, mail config) added to an export.
type XferBlob struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type XferExport struct {
	User      string          `json:"user"`
	Archive   string          `json:"archive"`
	Databases []string        `json:"databases"`
	PG        []string        `json:"pg,omitempty"` // PostgreSQL databases
	Blobs     []XferBlob      `json:"blobs"`
	Manifest  json.RawMessage `json:"manifest"` // xfer.Manifest without Files (filled in by the agent)
	PanelHash string          `json:"panel_hash,omitempty"`
	// Paths limits the archive to parts of the home directory (one site that
	// becomes an account); PanelHash is then the crypt hash of the new account.
	Paths []XferPath `json:"paths,omitempty"`
	// Root makes it an archive that a WHM server restores: the folder in it,
	// "cpmove-USER" or "backup-DATE_USER".
	Root  string         `json:"root,omitempty"`
	Boxes []xfer.Mailbox `json:"boxes,omitempty"` // with Root: the mailboxes, their hashes are added by the agent
	// SkipHome leaves the files out; Log writes what is done into XferLogFile.
	SkipHome bool `json:"skip_home,omitempty"`
	Log      bool `json:"log,omitempty"`
}

// XferPath is a directory in the home and its place in the archive.
type XferPath struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type XferExportResult struct {
	Archive string `json:"archive"`
	Bytes   int64  `json:"bytes"`
	Files   int    `json:"files"`
}
