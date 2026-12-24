// SPDX-License-Identifier: Apache-2.0

package agentrpc

import "github.com/xmarthost/x-panel/internal/compat"

// Files and plugin pages of the compatibility layer.
const (
	MCompatSync = "compat.sync" // server
	MCompatHook = "compat.hook" // server
	MCompatRun  = "compat.run"  // server | account
)

type CompatSync struct {
	Accounts []compat.Account `json:"accounts"`
	Server   compat.Server    `json:"server"`
}

// CompatHook tells the commands plugins have registered that something happened.
type CompatHook struct {
	Category string            `json:"category"`
	Event    string            `json:"event"`
	Stage    string            `json:"stage"`
	Data     map[string]string `json:"data"`
}

// CompatRun asks for one plugin page.
type CompatRun struct {
	User   string            `json:"user"`   // the account; "" = administration plugin
	Remote string            `json:"remote"` // who is signed in
	Path   string            `json:"path"`   // /cgi/... or /frontend/jupiter/...
	Method string            `json:"method"`
	Query  string            `json:"query"`
	Host   string            `json:"host"`
	IP     string            `json:"ip"`
	Token  string            `json:"token"` // first part of the address
	Header map[string]string `json:"header"`
	Body   []byte            `json:"body"`
}

type CompatPage struct {
	Status int         `json:"status"`
	Header [][2]string `json:"header"`
	Body   []byte      `json:"body"`
}
