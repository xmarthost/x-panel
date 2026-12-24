package agentrpc

// Partial backups, the full backup in the home directory, and older versions
// of one file.
const (
	MBackupPart     = "backup.part"      // write the home or one database to a temporary archive
	MBackupPartRead = "backup.part_read" // read a piece of it
	MBackupPartDrop = "backup.part_drop"
	MBackupDeliver  = "backup.deliver" // move a full backup into the account's home
	MBackupFind     = "backup.find"    // snapshots that hold a path
	MDBLoadFile     = "db.load_file"   // run an SQL file of the home against an own database
)

type BackupPart struct {
	User string `json:"user"`
	ID   string `json:"id"`   // 24 hex digits
	Kind string `json:"kind"` // home | db
	Name string `json:"name,omitempty"`
}

type BackupPartRead struct {
	User   string `json:"user"`
	ID     string `json:"id"`
	Offset int64  `json:"offset"`
}

type BackupPartData struct {
	Content string `json:"content"` // base64
	Size    int64  `json:"size"`    // of the whole archive
}

type BackupDeliver struct {
	User    string `json:"user"`
	Archive string `json:"archive"`
	Name    string `json:"name"` // file name in the home
}

type BackupFind struct {
	User string `json:"user"`
	Path string `json:"path"` // below the home
}

type BackupVersion struct {
	Snapshot string `json:"snapshot"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	ModTime  string `json:"mtime"`
}

type BackupVersions struct {
	Versions []BackupVersion `json:"versions"`
}

type DBLoadFile struct {
	Owner string `json:"owner"`
	DB    string `json:"db"`
	Path  string `json:"path"` // .sql or .sql.gz below the home
}
