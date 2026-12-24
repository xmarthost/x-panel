// SPDX-License-Identifier: Apache-2.0

package agentrpc

import (
	"github.com/xmarthost/x-panel/internal/modsec"
	"github.com/xmarthost/x-panel/internal/netsec"
)

// v1.2: the administrator signs in as root with the server's root password,
// and the server functions an administrator expects in the panel.
const (
	MRootVerify    = "root.verify"         // server: is this the root password of the system?
	MRootPassword  = "root.password"       // server: change the root password of the system
	MTermRootOpen  = "term.open_root"      // server: a root shell; the agent checks the root password itself
	MTimeGet       = "system.time.get"     // server: time zone and clock state
	MTimeSet       = "system.time.set"     // server: time zone, NTP synchronisation
	MResolverGet   = "system.resolver.get" // server: nameservers this server asks
	MResolverSet   = "system.resolver.set" // server: change them
	MReboot        = "system.reboot"       // server: restart the machine
	MProcList      = "system.proc.list"    // server: running processes
	MProcFiles     = "system.proc.files"   // server: program file and directory of each
	MProcKill      = "system.proc.kill"    // server: end one process, or all of a hosting account
	MProcTrace     = "system.proc.trace"   // server: system calls of one process for a few seconds
	MDiskInfo      = "system.disk.info"    // server: file systems and disk activity
	MHostTweaksGet = "system.tweaks.get"   // server: security switches of the host
	MHostTweaksSet = "system.tweaks.set"   // server: change one of them
	// root: the actions of ssh.keys.* on ~root/.ssh, with the same parameters
	MRootKeyList      = "system.rootkeys.list"
	MRootKeyImport    = "system.rootkeys.import"
	MRootKeyGenerate  = "system.rootkeys.generate"
	MRootKeyAuthorize = "system.rootkeys.authorize"
	MRootKeyShow      = "system.rootkeys.show"
	MRootKeyDelete    = "system.rootkeys.delete"
	MHardware         = "system.hardware"      // server: processors, memory and disks
	MUserdirSet       = "web.userdir.set"      // server: addresses of the form /~user
	MModSecGet        = "modsec.get"           // server: ModSecurity settings, own rules and vendors
	MModSecSet        = "modsec.set"           // server: replace the settings (tested, taken back on failure)
	MModSecVendor     = "modsec.vendor"        // server: install, replace or remove the files of a vendor
	MModSecRules      = "modsec.rules"         // server: rules of all vendors
	MModSecHits       = "modsec.hits"          // server: newest entries of the audit log
	MHostAccessGet    = "system.access.get"    // server: Host Access Control rules
	MHostAccessSet    = "system.access.set"    // server: replace them
	MWheelGet         = "system.wheel.get"     // server: users that may become root
	MWheelSet         = "system.wheel.set"     // server: add or remove one
	MApacheStatus     = "system.apache.status" // server: Apache workers and requests
	MPkgInstall       = "system.pkg.install"   // server: install distribution packages
	MPkgRebuildDB     = "system.pkg.rebuilddb" // server: rebuild the RPM database
)

type RootVerifyParams struct {
	Password string `json:"password"`
}

type RootVerifyResult struct {
	OK bool `json:"ok"`
	// Ticket opens root shells for a day in place of the password. Only who
	// knows the password gets one, so the API alone still can not open a shell.
	Ticket string `json:"ticket,omitempty"`
}

type RootPasswordParams struct {
	Password string `json:"password"`
}

// TermRootOpen starts a root shell. The password is checked by the agent, so
// that the API alone can never open one.
type TermRootOpen struct {
	Password string `json:"password,omitempty"`
	Ticket   string `json:"ticket,omitempty"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
}

type TimeInfo struct {
	Now       int64    `json:"now"`
	Local     string   `json:"local"`
	Timezone  string   `json:"timezone"`
	NTP       bool     `json:"ntp"`          // synchronisation is switched on
	Synced    bool     `json:"synchronized"` // and has reached a time server
	Timezones []string `json:"timezones,omitempty"`
}

type TimeSetParams struct {
	Timezone string `json:"timezone"` // "" = keep
	Sync     bool   `json:"sync"`     // switch NTP on and step the clock now
}

type ResolverConf struct {
	Servers []string `json:"servers"`
	Search  []string `json:"search"`
	Manager string   `json:"manager"` // who writes resolv.conf: file | networkmanager | systemd-resolved
}

type ResolverSetParams struct {
	Servers []string `json:"servers"`
	Search  []string `json:"search"`
}

type RebootParams struct {
	Force bool `json:"force"` // do not wait for services to stop
}

type Proc struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	Nice    string  `json:"nice"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	Elapsed int64   `json:"elapsed"`
	Command string  `json:"command"`
	// MProcFiles only
	Name string `json:"name,omitempty"`
	File string `json:"file,omitempty"`
	Cwd  string `json:"cwd,omitempty"`
}

type ProcListResult struct {
	Processes []Proc `json:"processes"`
}

type ProcTraceResult struct {
	Output string `json:"output"`
	Ended  bool   `json:"ended"` // the process ended meanwhile
}

// ProcKillParams names one process (PID and the user it must belong to), or
// with PID 0 every process of User (never root).
type ProcKillParams struct {
	PID  int    `json:"pid"`
	User string `json:"user"`
}

type ProcKillResult struct {
	Killed int `json:"killed"`
}

type Filesystem struct {
	Device     string `json:"device"`
	Type       string `json:"type"`
	Mount      string `json:"mount"`
	Size       uint64 `json:"size"`
	Used       uint64 `json:"used"`
	Avail      uint64 `json:"avail"`
	Inodes     uint64 `json:"inodes"`
	InodesUsed uint64 `json:"inodes_used"`
}

type DiskIO struct {
	Device       string  `json:"device"`
	TPS          float64 `json:"tps"`
	ReadPerSec   float64 `json:"read_per_sec"`
	WritePerSec  float64 `json:"write_per_sec"`
	ReadTotal    uint64  `json:"read_total"`
	WrittenTotal uint64  `json:"written_total"`
}

type DiskInfoResult struct {
	Filesystems []Filesystem `json:"filesystems"`
	IO          []DiskIO     `json:"io"`
}

// Keys of the host switches.
const (
	TweakCompilers   = "compilers"      // hosting accounts may run the C compilers
	TweakTraceroute  = "traceroute"     // hosting accounts may run traceroute
	TweakForkBomb    = "forkbomb"       // limit processes and memory of shell users
	TweakSMTP        = "smtp_restrict"  // only the mail server may send to port 25
	TweakSSHPassword = "ssh_password"   // sshd accepts passwords
	TweakSSHRootPass = "ssh_root_login" // root may log in over SSH
	TweakCompilerFor = "compiler_user"  // one account may run the compilers although they are off
)

type HostTweak struct {
	Key       string `json:"key"`
	On        bool   `json:"on"`
	Available bool   `json:"available"`
	// The programs behind a switch and who may run them.
	Programs []HostProgram `json:"programs,omitempty"`
	// Compilers only: accounts that may run them while they are switched off.
	Allowed []string `json:"allowed,omitempty"`
	Users   []string `json:"users,omitempty"`
}

type HostProgram struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

type HostTweaksResult struct {
	Tweaks []HostTweak `json:"tweaks"`
}

type HostTweakSetParams struct {
	Key string `json:"key"`
	On  bool   `json:"on"`
	// With the key compiler_user: the account that On lets run the compilers.
	User string `json:"user"`
}

// HardwareResult is the page Server Information.
type HardwareResult struct {
	Processors []Processor    `json:"processors"`
	Uname      string         `json:"uname"`
	Memory     []string       `json:"memory"` // what the kernel found at start
	Usage      MemoryUsage    `json:"usage"`
	Disks      []PhysicalDisk `json:"disks"`
}

type Processor struct {
	Vendor string `json:"vendor"`
	Name   string `json:"name"`
	MHz    string `json:"mhz"`
	Cache  string `json:"cache"`
}

// MemoryUsage in bytes.
type MemoryUsage struct {
	Total     uint64 `json:"total"`
	Used      uint64 `json:"used"`
	Free      uint64 `json:"free"`
	Shared    uint64 `json:"shared"`
	Cache     uint64 `json:"cache"`
	Available uint64 `json:"available"`
	SwapTotal uint64 `json:"swap_total"`
	SwapUsed  uint64 `json:"swap_used"`
	SwapFree  uint64 `json:"swap_free"`
}

type PhysicalDisk struct {
	Name     string `json:"name"`
	Model    string `json:"model"`
	Size     uint64 `json:"size"`
	Rotating bool   `json:"rotating"`
	ReadOnly bool   `json:"read_only"`
}

// UserdirDefault among the hosts stands for the addresses of the server.
const UserdirDefault = "_default"

// UserdirSite is an account that can be reached as /~user.
type UserdirSite struct {
	User       string   `json:"user"`
	DocRoot    string   `json:"docroot"` // relative to home
	PHPVersion string   `json:"php_version"`
	Any        bool     `json:"any"`   // on every host name
	Hosts      []string `json:"hosts"` // host names and addresses it works on
}

type UserdirSetParams struct {
	Sites []UserdirSite `json:"sites"`
}

// UserdirSetResult: Changed is false when the files were right already.
type UserdirSetResult struct {
	Changed bool `json:"changed"`
}

// ModSec is the server-wide part of the web application firewall.
type ModSec struct {
	Available bool                `json:"available"`
	Reason    string              `json:"reason,omitempty"`
	Version   string              `json:"version,omitempty"`     // of ModSecurity
	CRS       string              `json:"crs_version,omitempty"` // of the built-in rules
	State     modsec.State        `json:"state"`
	Files     map[string][]string `json:"files"` // rule files per vendor
}

// ModSecVendorParams: without Files the vendor is removed.
type ModSecVendorParams struct {
	Vendor modsec.Vendor     `json:"vendor"`
	Files  map[string]string `json:"files,omitempty"`
}

type ModSecRulesResult struct {
	Rules []modsec.Listed `json:"rules"`
}

type ModSecHitsParams struct {
	Limit int `json:"limit"`
}

type ModSecHitsResult struct {
	Hits []modsec.Hit `json:"hits"`
	Size int64        `json:"size"` // bytes of the log
}

// HostAccess is the ordered list of Host Access Control.
type HostAccess struct {
	Available bool              `json:"available"`
	Rules     []netsec.HostRule `json:"rules"`
}

type HostAccessSetParams struct {
	Rules []netsec.HostRule `json:"rules"`
}

type WheelResult struct {
	Group   string   `json:"group"`
	Members []string `json:"members"`
	Users   []string `json:"users"` // users with a login shell that could be added
}

type WheelSetParams struct {
	User   string `json:"user"`
	Member bool   `json:"member"`
}

type ApacheStatusResult struct {
	Status string            `json:"status"` // ok | not_installed | stopped | no_module
	Fields map[string]string `json:"fields"`
	Board  string            `json:"board"` // one character per worker
}

type PkgInstallParams struct {
	Names []string `json:"names"`
}

type PkgResult struct {
	Status string `json:"status"`
	Output string `json:"output"`
}

// DNS functions for the whole server.
const (
	MDNSZoneList  = "dns.zones.list"  // Empty -> DNSZoneListResult
	MDNSZonePurge = "dns.zones.purge" // ZoneRef (owner "") -> Empty: only a zone no account owns
)

type DNSZoneItem struct {
	Zone   string `json:"zone"`
	Owner  string `json:"owner"` // hosting account in the agent's registry; "" = none
	Serial int64  `json:"serial"`
	DNSSEC bool   `json:"dnssec"`
}

type DNSZoneListResult struct {
	Zones []DNSZoneItem `json:"zones"`
}
