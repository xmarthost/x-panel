// SPDX-License-Identifier: Apache-2.0

package agentrpc

// Service Configuration: each method takes the whole configuration of one
// service, has it checked by the service and goes back when it is refused.
const (
	MSvcWeb     = "svc.web"       // svcconf.Web -> Empty
	MSvcInclude = "svc.include"   // SvcInclude -> SvcIncludes
	MSvcLogs    = "svc.logs"      // svcconf.Logs -> Empty
	MSvcLogList = "svc.logs.list" // Empty -> SvcLogList
	MSvcFTP     = "svc.ftp"       // svcconf.FTP -> Empty
	MSvcDovecot = "svc.dovecot"   // svcconf.Dovecot -> Empty
	MSvcUnit    = "svc.unit"      // SvcUnit -> Empty
	MSvcCerts   = "svc.certs"     // Empty -> SvcCerts
	MSvcCertSet = "svc.cert.set"  // SvcCertSet -> Empty
)

// SvcInclude writes one file of the Include Editor; with an empty name the
// files are only read.
type SvcInclude struct {
	Name string `json:"name,omitempty"` // one of svcconf.Includes
	Text string `json:"text,omitempty"`
}

type SvcIncludes struct {
	Dir     string            `json:"dir"`
	Version string            `json:"version"` // of Apache
	Files   map[string]string `json:"files"`
}

type SvcLog struct {
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	Rotated int    `json:"rotated"` // older files
}

type SvcLogList struct {
	Panel []SvcLog `json:"panel"`
	Sites []SvcLog `json:"sites"` // access, error, apache_error: sums of all sites
}

// SvcUnit turns an optional server on or off, also for the next boot.
type SvcUnit struct {
	Service string `json:"service"` // ftp | dns
	On      bool   `json:"on"`
}

// SvcServices are the services with a certificate of their own.
var SvcServices = []string{"panel", "dovecot", "smtp", "ftp"}

type SvcCert struct {
	Service string `json:"service"`
	Own     bool   `json:"own"` // false = the certificate of the hostname
	Chain   string `json:"chain"`
}

type SvcCerts struct {
	Certs []SvcCert `json:"certs"`
}

// SvcCertSet: an empty chain goes back to the certificate of the hostname.
type SvcCertSet struct {
	Services []string `json:"services"`
	Chain    string   `json:"chain,omitempty"`
	Key      string   `json:"key,omitempty"`
}
