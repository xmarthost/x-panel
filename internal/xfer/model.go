// SPDX-License-Identifier: Apache-2.0

package xfer

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path"
	"sort"
	"strings"
	"time"
)

// Formats recognised by Analyse.
const (
	FormatXPanel = "xpanel"
	FormatCPanel = "cpanel"
	FormatHestia = "hestia"

	ManifestName    = "manifest.json"
	ManifestFormat  = "xpanel-xfer"
	ManifestVersion = 1
)

// Model is the format-independent description of one account to import.
// It never carries password hashes or key material in JSON (json:"-").
type Model struct {
	Format         string          `json:"format"`
	FormatVersion  int             `json:"format_version,omitempty"`
	Root           string          `json:"root,omitempty"` // archive top directory ("" or "cpmove-alice")
	Account        Account         `json:"account"`
	Domains        []Domain        `json:"domains"`
	Databases      []Database      `json:"databases"`
	Zones          []Zone          `json:"zones"`
	Mailboxes      []Mailbox       `json:"mailboxes"`
	Forwarders     []Forwarder     `json:"forwarders"`
	Certs          []Cert          `json:"certs"`
	DBUsers        []DBUser        `json:"db_users"`
	FTP            []FTPAccount    `json:"ftp"`
	Cron           []CronJob       `json:"cron"`
	CronEmail      string          `json:"cron_email,omitempty"`
	Autoresponders []Autoresponder `json:"autoresponders,omitempty"`
	Filters        []MailFilter    `json:"filters,omitempty"`
	Lists          []MailList      `json:"lists,omitempty"`
	PGDatabases    []Database      `json:"pg_databases,omitempty"`
	PGUsers        []PGUser        `json:"pg_users,omitempty"`
	Limits         Limitset        `json:"limits,omitempty"`
	HasPassword    bool            `json:"has_password"`
	Secrets        Secrets         `json:"-"`
	Home           HomeInfo        `json:"home"`
	Unsupported    []ReportItem    `json:"unsupported"`
	Warnings       []string        `json:"warnings"`
}

type Account struct {
	Username   string `json:"username"`
	Email      string `json:"email,omitempty"`
	MainDomain string `json:"main_domain"`
	Plan       string `json:"plan,omitempty"`
	Was        string `json:"was,omitempty"` // earlier user name: the prefix of the databases in the archive
	IP         string `json:"ip,omitempty"`  // address of the account on the old server
}

type Domain struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`              // main | addon | parked | sub
	DocRoot string `json:"docroot,omitempty"` // relative to the home directory
	PHP     string `json:"php,omitempty"`     // "8.3"; "" = the default
}

// Secrets are the password hashes and private keys of an archive. They go
// from the agent to the API, never to a browser.
type Secrets struct {
	Account string            `json:"account,omitempty"` // system password hash ($6$…)
	Panel   string            `json:"panel,omitempty"`   // hash of the panel login of another xPanel
	Mail    map[string]string `json:"mail,omitempty"`    // mailbox → hash
	DB      map[string]string `json:"db,omitempty"`      // database user → *HASH
	FTP     map[string]string `json:"ftp,omitempty"`     // FTP login → hash
	Certs   map[string]string `json:"certs,omitempty"`   // domain → key, certificate and chain (PEM)
	PG      map[string]string `json:"pg,omitempty"`      // PostgreSQL user → md5… or SCRAM-SHA-256$…
	DKIM    map[string]string `json:"dkim,omitempty"`    // domain → signing key (PEM); only in cpmove archives
}

// Limitset holds package limits of the source; -1 = unlimited.
type Limitset map[string]int64

type DBUser struct {
	Name    string    `json:"name"`
	Grants  []DBGrant `json:"grants"`
	HasHash bool      `json:"has_hash"`
}

type DBGrant struct {
	DB         string   `json:"db"`
	Privileges []string `json:"privileges"` // ["ALL"] or single ones
}

type FTPAccount struct {
	Login   string `json:"login"` // name@domain
	Dir     string `json:"dir"`   // relative to the home directory
	QuotaMB int64  `json:"quota_mb,omitempty"`
	HasHash bool   `json:"has_hash"`
}

type CronJob struct {
	Schedule [5]string `json:"schedule"`
	Command  string    `json:"command"`
}

type Database struct {
	Name  string `json:"name"`
	Dump  string `json:"dump"` // archive member (relative to Root)
	Bytes int64  `json:"bytes"`
}

type Zone struct {
	Domain string `json:"domain"`
	Member string `json:"member"`
	Text   string `json:"-"`
}

type Mailbox struct {
	Address string `json:"address"`
	QuotaMB int64  `json:"quota_mb"`
	HasHash bool   `json:"has_hash"`
	Hash    string `json:"-"`
}

type Forwarder struct {
	From string   `json:"from"`
	To   []string `json:"to"`
}

type Cert struct {
	Domain  string   `json:"domain"`
	HasKey  bool     `json:"has_key"`
	Members []string `json:"-"`
}

type HomeInfo struct {
	Prefix string `json:"prefix"` // archive dir holding the home directory
	Files  int    `json:"files"`
	Bytes  int64  `json:"bytes"`
}

type ReportItem struct {
	Part   string `json:"part"`
	Reason string `json:"reason"`
}

// ---- xPanel manifest ----------------------------------------------------------

type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is manifest.json of an xPanel account archive.
type Manifest struct {
	Format         string          `json:"format"`
	Version        int             `json:"version"`
	CreatedAt      int64           `json:"created_at"`
	SourceHost     string          `json:"source_host,omitempty"`
	XPanelVersion  string          `json:"xpanel_version,omitempty"`
	Account        Account         `json:"account"`
	Domains        []Domain        `json:"domains"`
	Databases      []Database      `json:"databases"`
	Zones          []Zone          `json:"zones"`
	Forwarders     []Forwarder     `json:"forwarders"`
	Certs          []Cert          `json:"certs"`
	DBUsers        []DBUser        `json:"db_users,omitempty"`
	FTP            []FTPAccount    `json:"ftp,omitempty"`
	Cron           []CronJob       `json:"cron,omitempty"`
	CronEmail      string          `json:"cron_email,omitempty"`
	Autoresponders []Autoresponder `json:"autoresponders,omitempty"`
	Filters        []MailFilter    `json:"filters,omitempty"`
	Lists          []MailList      `json:"lists,omitempty"`
	PGDatabases    []Database      `json:"pg_databases,omitempty"`
	PGUsers        []PGUser        `json:"pg_users,omitempty"`
	Limits         Limitset        `json:"limits,omitempty"`
	Files          []ManifestFile  `json:"files"`
}

// Writer builds an xPanel account archive: members first, manifest.json last
// (with the size and SHA-256 of every member).
type Writer struct {
	Root  string    // folder all members are in ("cpmove-alice/"); then there is no manifest
	Time  time.Time // of the members written next
	tw    *tar.Writer
	files []ManifestFile
	seen  map[string]bool
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{tw: tar.NewWriter(w), seen: map[string]bool{}, Time: time.Now()}
}

// Has reports whether a member was written already.
func (w *Writer) Has(name string) bool { return w.seen[name] }

// AddFile adds a regular member of exactly size bytes.
func (w *Writer) AddFile(name string, mode int64, size int64, r io.Reader) error {
	c, err := CleanName(name)
	if err != nil || c == ManifestName || w.seen[c] {
		return errf(ErrManifest, "bad or duplicate member %q", trunc(name))
	}
	w.seen[c] = true
	if err := w.tw.WriteHeader(&tar.Header{Name: w.Root + c, Mode: mode & 0o777, Size: size, Typeflag: tar.TypeReg, ModTime: w.Time, Format: tar.FormatPAX}); err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(w.tw, io.TeeReader(io.LimitReader(r, size), h))
	if err != nil {
		return err
	}
	if n != size {
		return errf(ErrManifest, "short member %q", trunc(name))
	}
	w.files = append(w.files, ManifestFile{Path: c, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))})
	return nil
}

// AddBytes is AddFile for in-memory content.
func (w *Writer) AddBytes(name string, b []byte) error {
	return w.AddFile(name, 0o600, int64(len(b)), strings.NewReader(string(b)))
}

// AddDir and AddSymlink add structure members (checked by name only).
func (w *Writer) AddDir(name string, mode int64) error {
	c, err := CleanName(name)
	if err != nil {
		return err
	}
	return w.tw.WriteHeader(&tar.Header{Name: w.Root + c + "/", Mode: mode & 0o777, Typeflag: tar.TypeDir, ModTime: w.Time, Format: tar.FormatPAX})
}

func (w *Writer) AddSymlink(name, target string) error {
	c, err := CleanName(name)
	if err != nil {
		return err
	}
	if !LinkInside(c, target) {
		return nil // links leaving the account are not exported
	}
	return w.tw.WriteHeader(&tar.Header{Name: w.Root + c, Linkname: target, Typeflag: tar.TypeSymlink, Mode: 0o777, ModTime: w.Time, Format: tar.FormatPAX})
}

// Close writes manifest.json (Files filled in) and closes the tar stream.
func (w *Writer) Close(m Manifest) error {
	if w.Root != "" { // another panel's layout: no manifest
		return w.tw.Close()
	}
	m.Format, m.Version = ManifestFormat, ManifestVersion
	m.Files = w.files
	b, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	if err := w.tw.WriteHeader(&tar.Header{Name: ManifestName, Mode: 0o600, Size: int64(len(b)), Typeflag: tar.TypeReg, ModTime: w.Time, Format: tar.FormatPAX}); err != nil {
		return err
	}
	if _, err := w.tw.Write(b); err != nil {
		return err
	}
	return w.tw.Close()
}

// ---- Analyse --------------------------------------------------------------------

// secretsName is the member with the hashes and keys of an xPanel archive.
const secretsName = "secrets/secrets.json"

// scan is what one pass over an archive collects.
type scan struct {
	names  []string
	meta   map[string][]byte // small metadata members by name
	sizes  map[string]int64
	sums   map[string]string // sha256 of every regular member
	topDir string
}

func wantMeta(name string) bool {
	rel := name
	if i := strings.IndexByte(name, '/'); i > 0 && (strings.HasPrefix(name, "cpmove-") || strings.HasPrefix(name, "backup-")) {
		rel = name[i+1:]
	}
	if rel == ManifestName || rel == listsName || strings.HasPrefix(rel, "mail/") || strings.HasPrefix(rel, "dnszones/") ||
		strings.HasPrefix(rel, "cp/") || strings.HasPrefix(rel, "userdata/") || strings.HasPrefix(rel, "va/") ||
		strings.HasPrefix(rel, "cron/") || strings.HasPrefix(rel, "apache_tls/") || strings.HasPrefix(rel, "domainkeys/private/") || rel == secretsName ||
		rel == "shadow" || rel == "quota" || rel == "mysql.sql" || rel == "mysql.sql-auth.json" || rel == "proftpdpasswd" ||
		strings.HasPrefix(rel, "sslcerts/") || strings.HasPrefix(rel, "sslkeys/") || strings.HasPrefix(rel, "ssl/") ||
		rel == "version" || rel == "pam/passwd" || rel == "hestia/user.conf" {
		return true
	}
	if strings.HasPrefix(rel, "homedir/.autorespond/") || rel == "homedir/.cpanel/filter.yaml" || strings.HasPrefix(rel, "homedir/etc/") && path.Base(rel) == "filter.yaml" ||
		strings.HasPrefix(rel, "mm/") && path.Base(rel) == "config.pck" || rel == "psql_users.sql" || rel == "psql_grants.sql" {
		return true
	}
	if e, ok := strings.CutPrefix(rel, "homedir/"); ok { // the mail logins are inside the home directory
		rel = e
	}
	if strings.HasPrefix(rel, "etc/") {
		b := path.Base(rel)
		return b == "passwd" || b == "shadow" || b == "quota"
	}
	return false
}

func collect(archive string, lim Limits) (*scan, error) {
	s := &scan{meta: map[string][]byte{}, sizes: map[string]int64{}, sums: map[string]string{}}
	err := WalkFile(archive, lim, func(e Entry, body io.Reader) error {
		s.names = append(s.names, e.Name)
		if e.Type != tar.TypeReg {
			return nil
		}
		s.sizes[e.Name] = e.Size
		h := sha256.New()
		var r io.Reader = body
		if wantMeta(e.Name) && e.Size <= lim.MaxMetaBytes {
			b, err := io.ReadAll(io.TeeReader(body, h))
			if err != nil {
				return err
			}
			s.meta[e.Name] = b
		} else if _, err := io.Copy(h, r); err != nil {
			return err
		}
		s.sums[e.Name] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	return s, err
}

// Analyse reads an archive once and returns its import model. An xPanel
// archive is verified against its manifest (sizes, SHA-256, no extra or
// missing members).
func Analyse(archive string, lim Limits) (*Model, error) {
	if lim.MaxMetaBytes == 0 {
		lim.MaxMetaBytes = DefaultLimits.MaxMetaBytes
	}
	s, err := collect(archive, lim)
	if err != nil {
		return nil, err
	}
	switch {
	case s.meta[ManifestName] != nil:
		return analyseXPanel(s)
	case isCPanel(s):
		return analyseCPanel(s)
	case isHestia(s):
		return analyseHestia(s)
	}
	return nil, errf(ErrFormat, "not an xPanel, cPanel or HestiaCP account backup")
}

func analyseXPanel(s *scan) (*Model, error) {
	var m Manifest
	if err := json.Unmarshal(s.meta[ManifestName], &m); err != nil {
		return nil, errf(ErrManifest, "manifest.json: %v", err)
	}
	if m.Format != ManifestFormat || m.Version < 1 || m.Version > ManifestVersion {
		return nil, errf(ErrManifest, "format %q version %d not supported", m.Format, m.Version)
	}
	listed := map[string]bool{}
	for _, f := range m.Files {
		c, err := CleanName(f.Path)
		if err != nil || listed[c] {
			return nil, errf(ErrManifest, "bad file entry %q", trunc(f.Path))
		}
		listed[c] = true
		sum, ok := s.sums[c]
		if !ok {
			return nil, errf(ErrChecksum, "%q listed in manifest but missing", trunc(c))
		}
		if s.sizes[c] != f.Size || !strings.EqualFold(sum, f.SHA256) {
			return nil, errf(ErrChecksum, "%q does not match the manifest", trunc(c))
		}
	}
	for n := range s.sums {
		if n != ManifestName && !listed[n] {
			return nil, errf(ErrChecksum, "%q is not listed in the manifest", trunc(n))
		}
	}
	md := &Model{Format: FormatXPanel, FormatVersion: m.Version, Account: m.Account, Domains: m.Domains,
		Databases: m.Databases, Forwarders: m.Forwarders, Certs: m.Certs, DBUsers: m.DBUsers, FTP: m.FTP, Cron: m.Cron, CronEmail: m.CronEmail,
		Autoresponders: m.Autoresponders, Filters: m.Filters, Lists: m.Lists, PGDatabases: m.PGDatabases, PGUsers: m.PGUsers, Limits: m.Limits, Home: HomeInfo{Prefix: "homedir"}}
	if b := s.meta[secretsName]; b != nil {
		if err := json.Unmarshal(b, &md.Secrets); err != nil {
			return nil, errf(ErrManifest, "%s: %v", secretsName, err)
		}
		md.HasPassword = md.Secrets.Panel != "" || md.Secrets.Account != ""
		for i := range md.DBUsers {
			md.DBUsers[i].HasHash = md.Secrets.DB[md.DBUsers[i].Name] != ""
		}
		for i := range md.FTP {
			md.FTP[i].HasHash = md.Secrets.FTP[md.FTP[i].Login] != ""
		}
	}
	for _, z := range m.Zones {
		z.Text = string(s.meta[z.Member])
		md.Zones = append(md.Zones, z)
	}
	if b := s.meta["mail/mailboxes.json"]; b != nil {
		var mbs []struct {
			Address string `json:"address"`
			QuotaMB int64  `json:"quota_mb"`
			Hash    string `json:"hash"`
		}
		if err := json.Unmarshal(b, &mbs); err != nil {
			return nil, errf(ErrManifest, "mail/mailboxes.json: %v", err)
		}
		for _, x := range mbs {
			if x.Hash == "" {
				x.Hash = md.Secrets.Mail[x.Address]
			}
			md.Mailboxes = append(md.Mailboxes, Mailbox{Address: x.Address, QuotaMB: x.QuotaMB, Hash: x.Hash, HasHash: x.Hash != ""})
		}
	}
	homeStats(md, s)
	return md.normalise(), nil
}

func homeStats(md *Model, s *scan) {
	pre := strings.Trim(path.Join(md.Root, md.Home.Prefix), "/") + "/"
	for n, sz := range s.sizes {
		if strings.HasPrefix(n, pre) {
			md.Home.Files++
			md.Home.Bytes += sz
		}
	}
}

func (m *Model) normalise() *Model {
	if m.Domains == nil {
		m.Domains = []Domain{}
	}
	if m.Databases == nil {
		m.Databases = []Database{}
	}
	if m.Zones == nil {
		m.Zones = []Zone{}
	}
	if m.Mailboxes == nil {
		m.Mailboxes = []Mailbox{}
	}
	if m.Forwarders == nil {
		m.Forwarders = []Forwarder{}
	}
	if m.Certs == nil {
		m.Certs = []Cert{}
	}
	if m.DBUsers == nil {
		m.DBUsers = []DBUser{}
	}
	if m.FTP == nil {
		m.FTP = []FTPAccount{}
	}
	if m.Cron == nil {
		m.Cron = []CronJob{}
	}
	if m.Unsupported == nil {
		m.Unsupported = []ReportItem{}
	}
	if m.Warnings == nil {
		m.Warnings = []string{}
	}
	sort.Slice(m.Databases, func(i, j int) bool { return m.Databases[i].Name < m.Databases[j].Name })
	sort.Slice(m.Zones, func(i, j int) bool { return m.Zones[i].Domain < m.Zones[j].Domain })
	sort.Slice(m.Mailboxes, func(i, j int) bool { return m.Mailboxes[i].Address < m.Mailboxes[j].Address })
	sort.Slice(m.Forwarders, func(i, j int) bool { return m.Forwarders[i].From < m.Forwarders[j].From })
	return m
}

// Member returns the archive member path of a model-relative path.
func (m *Model) Member(rel string) string {
	if m.Root == "" {
		return rel
	}
	return m.Root + "/" + rel
}

// HomePrefix is the archive directory to extract into the home directory.
func (m *Model) HomePrefix() string { return m.Member(m.Home.Prefix) }
