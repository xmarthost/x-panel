// SPDX-License-Identifier: Apache-2.0

package agentrpc

// v0.4 dnsx: DNSSEC through pdnsutil and mlmmj mailing lists.
const (
	MDNSSEC    = "dns.dnssec"  // status | enable | disable one zone (pdnsutil)
	MListApply = "mlist.apply" // create | delete one mlmmj list (+ Postfix transport map)
	MListSubs  = "mlist.subs"  // list | add | remove subscribers of one list
)

type DNSSECReq struct {
	Owner  string `json:"owner"`
	Zone   string `json:"zone"`
	Action string `json:"action"`           // status | enable | disable | create | import | activate | deactivate | remove
	Algo   int    `json:"algo,omitempty"`   // create: 8 | 10 | 13 | 14 | 15
	KeyID  int    `json:"key_id,omitempty"` // activate | deactivate | remove
	Key    string `json:"key,omitempty"`    // import: private key file in the BIND format
	ZSK    bool   `json:"zsk,omitempty"`    // import: a zone-signing key
}

// DNSSECStatus: active | inactive | not_installed.
type DNSSECStatus struct {
	Status string   `json:"status"`
	Reason string   `json:"reason,omitempty"`
	DS     []string `json:"ds"`
	DNSKEY []string `json:"dnskey"`
	Keys   []DNSKey `json:"keys"`
}

type DNSKey struct {
	ID      int      `json:"id"`
	Type    string   `json:"type"` // KSK | ZSK | CSK
	Tag     int      `json:"tag"`
	Algo    int      `json:"algo"`
	Bits    int      `json:"bits"`
	Active  bool     `json:"active"`
	DNSKEY  string   `json:"dnskey"`
	DS      []string `json:"ds"`
	Created int64    `json:"created,omitempty"` // filled in by the API
}

type ListReq struct {
	User    string `json:"user"`
	Domain  string `json:"domain"`
	Name    string `json:"name"`
	Owner   string `json:"owner,omitempty"`   // list owner address (create)
	Action  string `json:"action"`            // create | delete
	Private bool   `json:"private,omitempty"` // only the owner adds members and only members may write
}

type ListSubsReq struct {
	User    string `json:"user"`
	Domain  string `json:"domain"`
	Name    string `json:"name"`
	Action  string `json:"action"` // list | add | remove
	Address string `json:"address,omitempty"`
}

// ListStatus: ok | not_installed.
type ListStatus struct {
	Status      string   `json:"status"`
	Reason      string   `json:"reason,omitempty"`
	Subscribers []string `json:"subscribers"`
	Bytes       int64    `json:"bytes,omitempty"` // space the list uses (action "info")
}
