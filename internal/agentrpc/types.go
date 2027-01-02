// Package agentrpc defines the typed contract between the unprivileged API
// (xpanel-api) and the root agent (xpanel-agent). Every method has a fixed
// parameter struct; the agent never receives a shell string.
package agentrpc

import "encoding/json"

// Version of the wire contract. Bump when a struct changes incompatibly.
const Version = 1

// Request is one line of JSON on the agent socket.
type Request struct {
	V      int             `json:"v"`
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// Response is one line of JSON back.
type Response struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Method names (whitelist).
const (
	MPing             = "system.ping"
	MSysInfo          = "system.info"
	MAccountCreate    = "account.create"
	MAccountExists    = "account.exists"
	MAccountSuspend   = "account.suspend"
	MAccountTerminate = "account.terminate"
	MAccountPassword  = "account.password"
	MAccountQuota     = "account.quota"
	// MAccountQuotaBatch applies limits to many accounts with one systemd
	// daemon-reload (R2-PERF-9: package edits made one call and one reload
	// per account, 4-30 s).
	MAccountQuotaBatch = "account.quota.batch"
	MVhostApply        = "web.vhost.apply"
	MVhostRemove       = "web.vhost.remove"
	MPHPPoolApply      = "php.pool.apply"
	MPHPPoolRemove     = "php.pool.remove"
	MPHPVersions       = "php.versions"
	MPHPHandler        = "php.handler"
	MPHPInstall        = "php.install"
	MDBCreate          = "db.create"
	MDBDrop            = "db.drop"
	MDBUserCreate      = "db.user.create"
	MDBUserDrop        = "db.user.drop"
	MDBUserPassword    = "db.user.password"
	MDBGrant           = "db.grant"
	MDBRevoke          = "db.revoke"
	MDBSizes           = "db.sizes"
	MDBCheck           = "db.check"
	MDBRename          = "db.rename"
	MDBUserRename      = "db.user.rename"
	MDNSZoneCreate     = "dns.zone.create"
	MDNSZoneDelete     = "dns.zone.delete"
	MDNSZoneGet        = "dns.zone.get"
	MDNSRRSetReplace   = "dns.rrset.replace"
	MDNSRRSetDelete    = "dns.rrset.delete"
	MMailDomainOn      = "mail.domain.enable"
	MMailDomainOff     = "mail.domain.disable"
	MMailDKIMImport    = "mail.dkim.import" // sign the mail of an own domain with the key it had on another server
	MMailDKIMKey       = "mail.dkim.key"    // the DKIM key of an own mail domain (made when it is missing)
	MMailboxCreate     = "mail.box.create"
	MMailboxDelete     = "mail.box.delete"
	MMailboxPassword   = "mail.box.password"
	MMailboxQuota      = "mail.box.quota"
	MMailboxRestrict   = "mail.box.restrict"
	MMailUnhold        = "mail.unhold"
	MMailForwardSet    = "mail.forward.set"
	MMailForwardDel    = "mail.forward.delete"
	MMailUsage         = "mail.usage"
	MMailRootAlias     = "mail.root_alias"
	MFTPCreate         = "ftp.create"
	MFTPDelete         = "ftp.delete"
	MFTPPassword       = "ftp.password"
	MFTPQuota          = "ftp.quota"
	MFTPUsage          = "ftp.usage"
	MFTPSessions       = "ftp.sessions"
	MFTPAnonGet        = "ftp.anon_get"
	MFTPAnonSet        = "ftp.anon_set"
	MFTPKill           = "ftp.kill"
	MCronSet           = "cron.set"
	MSSLIssue          = "ssl.issue"
	MSSLSelfSigned     = "ssl.selfsigned"
	MSSLInfo           = "ssl.info"
	MServiceStatus     = "service.status"
	MServiceAction     = "service.action"
	MServiceReport     = "service.report" // state and start messages of one service
	MLogTail           = "log.tail"
	MDiskUsage         = "disk.usage"
	MFiles             = "files.op"
	MBackupRun         = "backup.run"
	MBackupList        = "backup.list"
	MBackupRestore     = "backup.restore"
)

type Empty struct{}

type PingResult struct {
	Version  string `json:"version"`
	Distro   string `json:"distro"`
	Hostname string `json:"hostname"`
}

type SysInfo struct {
	Hostname   string     `json:"hostname"`
	OS         string     `json:"os"`
	Kernel     string     `json:"kernel"`
	Arch       string     `json:"arch"`
	UptimeSec  int64      `json:"uptime_sec"`
	Load       [3]float64 `json:"load"`
	CPUs       int        `json:"cpus"`
	CPUModel   string     `json:"cpu_model"`
	CPUPercent float64    `json:"cpu_percent"`
	MemTotal   uint64     `json:"mem_total"`
	MemUsed    uint64     `json:"mem_used"`
	SwapTotal  uint64     `json:"swap_total"`
	SwapUsed   uint64     `json:"swap_used"`
	DiskTotal  uint64     `json:"disk_total"`
	DiskUsed   uint64     `json:"disk_used"`
	IPv4       []string   `json:"ipv4"`
	IPv6       []string   `json:"ipv6"`
	Processes  int        `json:"processes"`
	// apache, database, perl, perl_path, sendmail; missing when not installed
	Versions map[string]string `json:"versions,omitempty"`
}

// AccountCreate makes the Linux user, home layout, quota and limits.
type AccountCreate struct {
	User      string `json:"user"`
	Password  string `json:"password"`
	QuotaMB   int64  `json:"quota_mb"`    // 0 = unlimited
	CPUQuota  int    `json:"cpu_percent"` // 0 = unlimited (100 = one core)
	MemoryMB  int64  `json:"memory_mb"`
	MaxTasks  int    `json:"max_tasks"`
	ShellSFTP bool   `json:"sftp"` // allow SFTP (group xpanel-sftp)
	// Adopt lets the agent take over an existing account that carries the
	// panel's own ownership marker (left behind by a crash mid-create)
	// instead of refusing with user_exists (R2-PERF-15). Accounts without
	// the marker are never adopted.
	Adopt bool `json:"adopt,omitempty"`
	// Base is a home partition (MHomePartitions); empty = the usual one.
	Base string `json:"base,omitempty"`
}

type AccountCreateResult struct {
	UID  int    `json:"uid"`
	GID  int    `json:"gid"`
	Home string `json:"home"`
	// Created is true when this call made the Linux user. Rollback may only
	// terminate an account the agent created (SEC-5 / CODE-2).
	Created bool `json:"created"`
}

// AccountExistsResult tells the API whether a name is already taken on the
// host (/etc/passwd) and whether it is a panel-managed account.
type AccountExistsResult struct {
	Exists  bool `json:"exists"`
	Managed bool `json:"managed"`
}

type AccountRef struct {
	User string `json:"user"`
}

type AccountSuspend struct {
	User    string `json:"user"`
	Suspend bool   `json:"suspend"`
	// LoginsOnly leaves keys, cron jobs, processes and applications as they are.
	LoginsOnly bool `json:"logins_only,omitempty"`
}

type AccountPassword struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

type AccountQuota struct {
	User     string `json:"user"`
	QuotaMB  int64  `json:"quota_mb"`
	CPUQuota int    `json:"cpu_percent"`
	MemoryMB int64  `json:"memory_mb"`
	MaxTasks int    `json:"max_tasks"`
}

// AccountQuotaBatch is account.quota for many accounts.
type AccountQuotaBatch struct {
	Items []AccountQuota `json:"items"`
}

// AccountQuotaBatchResult names the accounts whose limits failed (user -> error code).
type AccountQuotaBatchResult struct {
	Failed map[string]string `json:"failed"`
}

// Vhost describes one site (a domain plus its aliases) for Nginx/Apache.
type Vhost struct {
	Later      bool     `json:"later,omitempty"` // written only; web.reload follows
	User       string   `json:"user"`
	Domain     string   `json:"domain"`
	Aliases    []string `json:"aliases"`
	DocRoot    string   `json:"docroot"` // relative to home, e.g. public_html
	PHPVersion string   `json:"php_version"`
	Mode       string   `json:"mode"` // "nginx" or "nginx-apache"
	SSL        bool     `json:"ssl"`
	Suspended  bool     `json:"suspended"`
	Exceeded   bool     `json:"exceeded,omitempty"` // the monthly traffic is used up
	Redirect   string   `json:"redirect,omitempty"` // full URL; whole-site redirect
	// PlainHTTP: http is served too instead of sent to https
	PlainHTTP bool            `json:"plain_http,omitempty"`
	Redirects []VhostRedirect `json:"redirects,omitempty"`
}

// VhostRedirect is one rule of the Redirects page.
type VhostRedirect struct {
	Host     string `json:"host,omitempty"` // "" = every name of the site
	Path     string `json:"path,omitempty"` // without the leading slash
	Target   string `json:"target"`
	Temp     bool   `json:"temp,omitempty"` // 302
	Www      string `json:"www,omitempty"`  // both | only | no
	Wildcard bool   `json:"wildcard,omitempty"`
}

type DomainRef struct {
	Owner  string `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Domain string `json:"domain"`
}

type PHPPool struct {
	User         string            `json:"user"`
	Version      string            `json:"version"`
	MaxChildren  int               `json:"max_children"`
	IdleTimeout  int               `json:"idle_timeout,omitempty"` // seconds, 0 = 20
	MaxRequests  int               `json:"max_requests,omitempty"` // 0 = 500
	MemoryLimit  string            `json:"memory_limit"`
	UploadMax    string            `json:"upload_max"`
	MaxExecution int               `json:"max_execution"`
	INI          map[string]string `json:"ini,omitempty"`
}

type PHPPoolRef struct {
	User    string `json:"user"`
	Version string `json:"version"`
}

type PHPVersion struct {
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Default   bool   `json:"default"`
	Unit      string `json:"unit"`
	Binary    string `json:"binary"`
	// EasyApache 4 only
	Name     string   `json:"name,omitempty"`     // ea-php83, alt-php83
	Handler  string   `json:"handler,omitempty"`  // none (PHP-FPM) | lsapi | cgi | suphp
	Handlers []string `json:"handlers,omitempty"` // the ones that work on this server
	FPM      bool     `json:"fpm"`                // sites with this version run as PHP-FPM
}

type PHPHandler struct {
	Version string `json:"version"`
	Handler string `json:"handler"`
}

type PHPVersionsResult struct {
	Versions []PHPVersion `json:"versions"`
}

type PHPInstall struct {
	Version string `json:"version"`
	Remove  bool   `json:"remove"`
}

// Owner (the hosting account) is optional on the wire for compatibility, but
// when set the agent enforces the "<owner>_" prefix on every name (CODE-27).
type DBRef struct {
	Owner string `json:"owner,omitempty"`
	Name  string `json:"name"`
}

type DBUser struct {
	Owner    string `json:"owner,omitempty"`
	User     string `json:"user"`
	Password string `json:"password"`
	Host     string `json:"host"` // "localhost" by default
}

type DBUserRef struct {
	Owner string `json:"owner,omitempty"`
	User  string `json:"user"`
	Host  string `json:"host"`
}

type DBGrant struct {
	Owner      string   `json:"owner,omitempty"`
	DB         string   `json:"db"`
	User       string   `json:"user"`
	Host       string   `json:"host"`
	Privileges []string `json:"privileges"` // empty = ALL PRIVILEGES
}

// DBCheckReq checks (or repairs) every table of a database.
type DBCheckReq struct {
	Owner  string `json:"owner"`
	Name   string `json:"name"`
	Repair bool   `json:"repair"`
}

type DBTableState struct {
	Table    string `json:"table"`
	Text     string `json:"text"`
	Failed   bool   `json:"failed"`
	NoRepair bool   `json:"no_repair"` // the storage engine has no repair
}

type DBCheckResult struct {
	Tables []DBTableState `json:"tables"`
}

// DBRenameReq renames a database or a database user.
// DBLoaderSuffix names the login "<account>_xprestore" that loads dumps; accounts cannot use it.
const DBLoaderSuffix = "xprestore"

type DBRenameReq struct {
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	NewName string `json:"new_name"`
}

type DBSizesReq struct {
	Prefix string `json:"prefix"`
}

type DBSizes struct {
	Sizes map[string]int64 `json:"sizes"`
}

type DNSRecord struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	TTL      int    `json:"ttl"`
	Content  string `json:"content"`
	Disabled bool   `json:"disabled,omitempty"`
}

type DNSZone struct {
	Owner   string      `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Zone    string      `json:"zone"`
	Records []DNSRecord `json:"records"`
	Serial  int64       `json:"serial,omitempty"`
	// Replace resets an existing zone's record sets in place (PATCH) instead
	// of failing with zone_exists. The zone itself (metadata, DNSSEC keys) is
	// never deleted and re-created.
	Replace bool `json:"replace,omitempty"`
}

type ZoneRef struct {
	Owner string `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Zone  string `json:"zone"`
}

type RRSet struct {
	Owner   string   `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Zone    string   `json:"zone"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	TTL     int      `json:"ttl"`
	Records []string `json:"records"`
}

type RRSetRef struct {
	Owner string `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Zone  string `json:"zone"`
	Name  string `json:"name"`
	Type  string `json:"type"`
}

type MailDomain struct {
	User   string `json:"user"`
	Domain string `json:"domain"`
}

// DKIMKeyReq: Private also returns the private key, for a DNS or mail server elsewhere.
type DKIMKeyReq struct {
	User    string `json:"user"`
	Domain  string `json:"domain"`
	Private bool   `json:"private,omitempty"`
}

// DKIMImport: Selector is "default" (a WHM server) or "xpanel".
type DKIMImport struct {
	User     string `json:"user"`
	Domain   string `json:"domain"`
	Selector string `json:"selector"`
	Key      string `json:"key"` // PEM
}

type DKIMKey struct {
	Selector   string `json:"selector"`
	Record     string `json:"record"`
	PrivateKey string `json:"private_key,omitempty"`
}

type MailDomainResult struct {
	DKIMSelector string `json:"dkim_selector"`
	DKIMRecord   string `json:"dkim_record"` // TXT content "v=DKIM1; k=rsa; p=..."
}

type Mailbox struct {
	User     string `json:"user"` // owning hosting account
	Email    string `json:"email"`
	Password string `json:"password"`
	QuotaMB  int64  `json:"quota_mb"`
	// CryptHash (mail.box.password only) installs an existing crypt(3) hash
	// instead of hashing Password: the Transfer Tool keeps migrated
	// mailboxes' passwords. $6$, $5$, $2y$ (bcrypt) and legacy $1$.
	CryptHash string `json:"crypt_hash,omitempty"`
}

// MailUnhold sends the held mail of an account.
type MailUnhold struct {
	User     string   `json:"user"`
	Hostname string   `json:"hostname"`
	Domains  []string `json:"domains"`
}

// MailRestrict sets what one mailbox may do. Outgoing: allow | suspend | hold
// (accepted, but kept in the queue until it is allowed again).
type MailRestrict struct {
	User         string `json:"user"`
	Email        string `json:"email"`
	StopIncoming bool   `json:"stop_incoming"`
	StopLogin    bool   `json:"stop_login"`
	Outgoing     string `json:"outgoing"`
}

// MailRestrictResult: held messages put back in the queue.
type MailRestrictResult struct {
	Released int `json:"released"`
}

type MailboxRef struct {
	User  string `json:"user"`
	Email string `json:"email"`
}

type MailForward struct {
	Owner        string   `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Source       string   `json:"source"`          // "info@example.com" or "@example.com" for catch-all
	Destinations []string `json:"destinations"`
}

type MailForwardRef struct {
	Owner  string `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Source string `json:"source"`
}

// RootAlias sets an entry of /etc/aliases: mail of a system user goes to
// these addresses. No address removes the entry (not for root).
type RootAlias struct {
	User string   `json:"user"` // root | nobody | xpanel
	To   []string `json:"to"`
}

type MailUsageReq struct {
	User    string   `json:"user"`
	Domains []string `json:"domains"`
}

type MailUsage struct {
	Bytes map[string]int64 `json:"bytes"`
}

type FTPAccount struct {
	User     string `json:"user"` // owning hosting account
	Login    string `json:"login"`
	Password string `json:"password"`
	Dir      string `json:"dir"` // relative to home
	QuotaMB  int64  `json:"quota_mb"`
}

// FTPUsageReq asks for the space used below directories of the home.
type FTPUsageReq struct {
	User string   `json:"user"`
	Dirs []string `json:"dirs"`
}

type FTPUsage struct {
	Bytes map[string]int64 `json:"bytes"`
}

type FTPSession struct {
	PID     int    `json:"pid"`
	Login   string `json:"login"`
	Seconds int64  `json:"seconds"` // since the login
	State   string `json:"state"`   // IDLE, DL, UL
	File    string `json:"file"`
	Peer    string `json:"peer"`
}

type FTPSessions struct {
	Sessions []FTPSession `json:"sessions"`
}

type FTPKill struct {
	User string `json:"user"`
	PID  int    `json:"pid"`
}

type FTPRef struct {
	Owner string `json:"owner,omitempty"` // owning hosting account, checked against the agent registry (CODE-27)
	Login string `json:"login"`
}

type CronEntry struct {
	Schedule [5]string `json:"schedule"`
	Command  string    `json:"command"`
}

type CronSet struct {
	User    string      `json:"user"`
	Email   string      `json:"email"`
	Entries []CronEntry `json:"entries"`
}

type SSLIssue struct {
	User    string   `json:"user"`
	Domain  string   `json:"domain"`
	SANs    []string `json:"sans"`
	Email   string   `json:"email"`
	Staging bool     `json:"staging"`
	KeyType string   `json:"key_type,omitempty"` // one of certs.KeyTypes, "" = the default
}

type SSLInfo struct {
	Domain     string   `json:"domain"`
	Present    bool     `json:"present"`
	Issuer     string   `json:"issuer"`
	NotAfter   string   `json:"not_after"`
	SANs       []string `json:"sans"`
	SelfSigned bool     `json:"self_signed"`
}

type ServiceStatusReq struct {
	Units []string `json:"units"`
}

type ServiceState struct {
	Unit        string `json:"unit"`
	Name        string `json:"name"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Enabled     string `json:"enabled"`
	MemoryBytes uint64 `json:"memory_bytes"`
	SinceUnix   int64  `json:"since_unix"`
}

type ServiceStatus struct {
	Services []ServiceState `json:"services"`
}

// ServiceReportReq asks for one service.
type ServiceReportReq struct {
	Unit string `json:"unit"`
}

type ServiceAction struct {
	Unit   string `json:"unit"`
	Action string `json:"action"` // start|stop|restart|reload
}

type LogTail struct {
	User   string `json:"user"`
	Domain string `json:"domain"`
	Kind   string `json:"kind"` // access|error|apache-error
	Lines  int    `json:"lines"`
}

type LogLines struct {
	Lines []string `json:"lines"`
}

type DiskUsageReq struct {
	User string `json:"user"`
	Path string `json:"path,omitempty"` // a folder below the home
}

type DiskEntry struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"` // space on the disk
	Size  int64  `json:"size"`  // sum of the file sizes
	Dir   bool   `json:"dir,omitempty"`
	Sub   bool   `json:"sub,omitempty"` // has folders of its own
}

type DiskUsage struct {
	TotalBytes int64       `json:"total_bytes"`
	Inodes     int64       `json:"inodes"`
	Entries    []DiskEntry `json:"entries"`
}

// FileOp is executed by a helper process running with the account's uid/gid,
// so the kernel enforces permissions on top of path confinement.
type FileOp struct {
	User    string   `json:"user"`
	Op      string   `json:"op"` // list|search|trash|restore|empty_trash|read|write|mkdir|touch|delete|rename|copy|chmod|zip|unzip|upload|download|write_chunk|read_chunk
	Path    string   `json:"path"`
	Paths   []string `json:"paths,omitempty"`
	Dest    string   `json:"dest,omitempty"`
	Content string   `json:"content,omitempty"` // text for write; base64 for upload/write_chunk
	Mode    uint32   `json:"mode,omitempty"`
	Offset  int64    `json:"offset,omitempty"` // write_chunk/read_chunk
	Length  int64    `json:"length,omitempty"` // read_chunk
}

type FileEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	Perm    uint32 `json:"perm"`
	IsDir   bool   `json:"is_dir"`
	IsLink  bool   `json:"is_link"`
	NoDirs  bool   `json:"no_dirs,omitempty"` // a folder without folders in it
	ModUnix int64  `json:"mod_unix"`
}

type FileResult struct {
	Entries []FileEntry `json:"entries,omitempty"`
	Content string      `json:"content,omitempty"`
	Size    int64       `json:"size,omitempty"`
}

type BackupRun struct {
	User       string   `json:"user"`
	Databases  []string `json:"databases"`
	Repo       string   `json:"repo,omitempty"` // empty = local default
	Tag        string   `json:"tag,omitempty"`
	MinFreeMB  int64    `json:"min_free_mb,omitempty"` // refuse when less is free on the disk of the backups
	MinFreePct int      `json:"min_free_pct,omitempty"`
}

type BackupSnapshot struct {
	ID      string   `json:"id"`
	ShortID string   `json:"short_id"`
	Time    string   `json:"time"`
	Paths   []string `json:"paths"`
	Tags    []string `json:"tags"`
}

type BackupList struct {
	Snapshots []BackupSnapshot `json:"snapshots"`
}

type BackupRunResult struct {
	SnapshotIDs []string `json:"snapshot_ids"`
}

type BackupRestore struct {
	User     string `json:"user"`
	Snapshot string `json:"snapshot"`
	Path     string `json:"path"` // relative to home, "" = everything
	InPlace  bool   `json:"in_place"`
	// Skip leaves out these folders of the home when everything is restored.
	Skip []string      `json:"skip,omitempty"`
	From *BackupTarget `json:"from,omitempty"` // nil = the backups on this server
}

type BackupListReq struct {
	User string        `json:"user"`
	From *BackupTarget `json:"from,omitempty"`
}

type BackupRestoreResult struct {
	RestoredTo string `json:"restored_to"`
}

// ---- home partitions, moving and renaming accounts (List Accounts) ------------

const (
	MHomePartitions = "home.partitions"
	MAccountMove    = "account.move"
	MAccountRename  = "account.rename"
)

// HomePartition is a place hosting homes can live: /home, or a separate
// filesystem mounted at /home2, /home3, ...
type HomePartition struct {
	Path       string `json:"path"`
	FSType     string `json:"fstype"`
	TotalBytes int64  `json:"total_bytes"`
	FreeBytes  int64  `json:"free_bytes"`
	Quota      bool   `json:"quota"` // user quotas are enforced there
}

type HomePartitionsResult struct {
	Partitions []HomePartition `json:"partitions"`
}

// AccountMove moves a home directory to another partition of HomePartitions.
type AccountMove struct {
	User string `json:"user"`
	To   string `json:"to"` // e.g. "/home2"
}

// AccountRename gives a hosting account a new system user name. Databases
// keep their names; the agent remembers the former name as a valid prefix.
type AccountRename struct {
	User    string `json:"user"`
	NewUser string `json:"new_user"`
}

type AccountRelocateResult struct {
	Home     string   `json:"home"`
	Bytes    int64    `json:"bytes"`
	Quota    bool     `json:"quota"`
	Warnings []string `json:"warnings"`
}

// FTPAnon is the anonymous FTP of an account.
type FTPAnon struct {
	On      bool   `json:"on"`
	Uploads bool   `json:"uploads"`
	Message string `json:"message"`
}

type FTPAnonSet struct {
	User    string `json:"user"`
	On      bool   `json:"on"`
	Uploads bool   `json:"uploads"`
	Message string `json:"message"`
}
