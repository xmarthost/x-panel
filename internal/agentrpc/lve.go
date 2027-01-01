// SPDX-License-Identifier: Apache-2.0

package agentrpc

// The limits of CloudLinux for a package.
const (
	MLVEPackages   = "lve.packages"
	MLVEPackageSet = "lve.package_set"
	MLVEUsage      = "lve.usage"
)

// LVELimits: 0 = unlimited.
type LVELimits struct {
	Speed      int64 `json:"speed"`   // percent of one CPU core
	PMemMB     int64 `json:"pmem_mb"` // physical memory
	VMemMB     int64 `json:"vmem_mb"` // virtual memory
	EP         int64 `json:"ep"`      // entry processes
	NProc      int64 `json:"nproc"`
	IO         int64 `json:"io"` // KB/s
	IOPS       int64 `json:"iops"`
	InodesSoft int64 `json:"inodes_soft"`
	InodesHard int64 `json:"inodes_hard"`
}

type LVEPackages struct {
	Active   bool                 `json:"active"` // CloudLinux limits the accounts of this server
	Default  LVELimits            `json:"default"`
	Packages map[string]LVELimits `json:"packages"`
}

type LVEPackageSet struct {
	Package string     `json:"package"`
	Limits  *LVELimits `json:"limits"` // nil = the limits of the server
	Delete  bool       `json:"delete,omitempty"`
}

type LVEUsageReq struct {
	User string `json:"user"`
}

// LVEUse is what an account uses at this moment; a limit of 0 = unlimited.
type LVEUse struct {
	CPU   int64 `json:"cpu"`  // percent of one CPU core
	EP    int64 `json:"ep"`   // entry processes
	PMem  int64 `json:"pmem"` // bytes
	IO    int64 `json:"io"`   // bytes a second
	IOPS  int64 `json:"iops"`
	NProc int64 `json:"nproc"`
}

type LVEUsage struct {
	Active bool   `json:"active"`
	Use    LVEUse `json:"use"`
	Limit  LVEUse `json:"limit"`
}
