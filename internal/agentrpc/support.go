// SPDX-License-Identifier: Apache-2.0

package agentrpc

import "github.com/xmarthost/x-panel/internal/compat"

const (
	MCompatInfo    = "compat.info"           // server: compatibility layer, registered plugins and hooks
	MCompatSet     = "compat.set"            // server: switch the compatibility layer on or off
	MCompatUnhook  = "compat.unhook"         // server: remove one hook
	MSupportReport = "support.report"        // server: state of the machine as text, without secrets
	MAccessList    = "support.access.list"   // server: temporary keys of root for support staff
	MAccessGrant   = "support.access.grant"  // server: let a key log in as root until a time
	MAccessRevoke  = "support.access.revoke" // server: take such a key away
	MQuotaState    = "system.quota.state"    // server: disk quotas of the home partitions
	MQuotaSetup    = "system.quota.setup"    // server: switch disk quotas on
)

type CompatInfo struct {
	Installed bool          `json:"installed"`
	Foreign   bool          `json:"foreign"` // another panel owns the folder
	Version   string        `json:"version"`
	Running   bool          `json:"running"` // being switched
	Failed    bool          `json:"failed"`
	Log       string        `json:"log"`
	Apps      []compat.App  `json:"apps"`
	Hooks     []compat.Hook `json:"hooks"`
	Events    []string      `json:"events"`
}

type CompatSet struct {
	On bool `json:"on"`
}

type SupportReport struct {
	Text string `json:"text"`
}

// SupportAccess is a key that sshd accepts for root until Until (unix).
type SupportAccess struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	From        string `json:"from"` // address or network, empty = any
	Until       int64  `json:"until"`
	Expired     bool   `json:"expired"`
	Fingerprint string `json:"fingerprint"`
}

type SupportAccessList struct {
	Access []SupportAccess `json:"access"`
}

type SupportGrant struct {
	Name  string `json:"name"`
	Key   string `json:"key"`
	From  string `json:"from"`
	Hours int    `json:"hours"` // 1 to 720
}

type SupportRevoke struct {
	ID string `json:"id"`
}

type QuotaMount struct {
	Mount     string `json:"mount"`
	Type      string `json:"type"`
	Supported bool   `json:"supported"`
	On        bool   `json:"on"`
}

type QuotaState struct {
	Mounts []QuotaMount `json:"mounts"`
}

type QuotaSetup struct {
	Log    string `json:"log"`
	Reboot bool   `json:"reboot"` // they start with the next restart
}
