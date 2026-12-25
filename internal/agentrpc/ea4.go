// SPDX-License-Identifier: Apache-2.0

package agentrpc

// EasyApache 4: Apache and PHP packages of an AlmaLinux server.
const (
	MEA4State         = "ea4.state"          // server
	MEA4List          = "ea4.list"           // server
	MEA4Plan          = "ea4.plan"           // server
	MEA4Apply         = "ea4.apply"          // server
	MEA4ProfileSave   = "ea4.profile.save"   // server
	MEA4ProfileDelete = "ea4.profile.delete" // server
)

type EA4State struct {
	Enabled  bool         `json:"enabled"` // the server uses EasyApache 4
	Running  bool         `json:"running"`
	Result   string       `json:"result"` // "" (never) | ok | failed | rolled_back
	Log      string       `json:"log"`
	Profiles []EA4Profile `json:"profiles"`
}

type EA4Package struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`          // mpm | module | php | ext | extra | other
	PHP       string `json:"php,omitempty"` // 8.3, alt-8.3
	Version   string `json:"version"`
	Summary   string `json:"summary"`
	Installed string `json:"installed"` // installed version, "" = not
	Update    bool   `json:"update"`
	Needed    bool   `json:"needed"` // cannot be removed
}

type EA4ListResult struct {
	Packages []EA4Package `json:"packages"`
}

type EA4Change struct {
	Install []string `json:"install"`
	Remove  []string `json:"remove"`
	Upgrade bool     `json:"upgrade"`
	Fit     bool     `json:"fit,omitempty"` // a profile: keep what the wanted packages need
}

type EA4Item struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type EA4PlanResult struct {
	Install  []EA4Item `json:"install"`
	Remove   []EA4Item `json:"remove"`
	Upgrade  []EA4Item `json:"upgrade"`
	Missing  []string  `json:"missing"`
	Conflict string    `json:"conflict,omitempty"`
	Download int64     `json:"download"`
}

type EA4Profile struct {
	ID      string   `json:"id"` // file name without .json
	Custom  bool     `json:"custom"`
	Name    string   `json:"name"`
	Desc    string   `json:"desc"`
	Version string   `json:"version"`
	Tags    []string `json:"tags"`
	Pkgs    []string `json:"pkgs"`
	Vendor  string   `json:"vendor,omitempty"`  // brought by a package, e.g. cloudlinux
	Skipped []string `json:"skipped,omitempty"` // packages of the profile that do not work here
}

type EA4ProfileSave struct {
	Profile   EA4Profile `json:"profile"`
	Overwrite bool       `json:"overwrite"`
}

type EA4ProfileDelete struct {
	ID string `json:"id"`
}
