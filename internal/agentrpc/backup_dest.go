// SPDX-License-Identifier: Apache-2.0

package agentrpc

const (
	MBackupCopy  = "backup.copy"        // copy an account's snapshots to a destination, then apply the retention there
	MBackupProbe = "backup.target.test" // write and read something at a destination
)

// BackupTarget is a place for copies of the backups. It carries secrets:
// callers must never log it.
type BackupTarget struct {
	Kind      string `json:"kind"` // local | sftp | s3
	Path      string `json:"path"`
	Host      string `json:"host,omitempty"`
	User      string `json:"user,omitempty"`
	Port      int    `json:"port,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Region    string `json:"region,omitempty"`
	AccessKey string `json:"access_key,omitempty"`
	SecretKey string `json:"secret_key,omitempty"`
}

func (t BackupTarget) String() string   { return "BackupTarget{" + t.Kind + " [redacted]}" }
func (t BackupTarget) GoString() string { return t.String() }

type BackupCopy struct {
	User   string          `json:"user"`
	Target BackupTarget    `json:"target"`
	Policy RetentionPolicy `json:"policy"`
}
