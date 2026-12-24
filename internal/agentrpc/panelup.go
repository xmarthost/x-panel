// SPDX-License-Identifier: Apache-2.0

package agentrpc

// Upgrade of the panel itself.
const (
	MPanelUpState = "panel.upgrade.state" // server
	MPanelUpStart = "panel.upgrade.start" // server
)

type PanelUpState struct {
	Installer bool   `json:"installer"` // the release installer is on this server
	Key       bool   `json:"key"`       // and it knows the key releases are signed with
	Version   string `json:"version"`   // installed, as the installer recorded it
	Running   bool   `json:"running"`
	Result    string `json:"result"` // "" (never) | ok | failed
	Log       string `json:"log"`
}

type PanelUpStart struct {
	Version string `json:"version"`
	Base    string `json:"base"` // https address with download/v<version>/ below it
	Force   bool   `json:"force,omitempty"`
}
