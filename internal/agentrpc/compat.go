// SPDX-License-Identifier: Apache-2.0

package agentrpc

import (
	"encoding/json"

	"github.com/xmarthost/x-panel/internal/compat"
)

// Files and plugin pages of the compatibility layer.
const (
	MCompatSync = "compat.sync" // server
	MCompatHook = "compat.hook" // server
	MCompatRun  = "compat.run"  // server | account
	MCompatMod  = "compat.mod"  // account: a function of a plugin, as the account
	MCompatWrap = "compat.wrap" // server: the part of a plugin that needs root, for one account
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
	User    string            `json:"user"`              // the account; "" = administration plugin
	Remote  string            `json:"remote"`            // who is signed in
	Mailbox string            `json:"mailbox,omitempty"` // a webmail program opens this mailbox of the account
	Path    string            `json:"path"`              // /cgi/... or /frontend/jupiter/...
	Method  string            `json:"method"`
	Query   string            `json:"query"`
	Host    string            `json:"host"`
	IP      string            `json:"ip"`
	Token   string            `json:"token"` // first part of the address
	Header  map[string]string `json:"header"`
	Body    []byte            `json:"body"`
	Rest    string            `json:"rest,omitempty"` // fetches the next part of an earlier answer; needs only user and mailbox
}

// CompatMod calls a function a plugin has brought for accounts.
type CompatMod struct {
	User   string              `json:"user"`
	Module string              `json:"module"`
	Func   string              `json:"func"`
	Args   map[string][]string `json:"args"`
	Off    []string            `json:"off"` // features the account does not have
}

type CompatModResult struct {
	Status   int             `json:"status"`
	Data     json.RawMessage `json:"data"`
	Errors   []string        `json:"errors"`
	Messages []string        `json:"messages"`
	Warnings []string        `json:"warnings"`
	Metadata json.RawMessage `json:"metadata"`
}

// CompatWrap starts the root part of a plugin; it is told which account asks.
type CompatWrap struct {
	User string `json:"user"`
	Name string `json:"name"` // Vendor/Program
	Func string `json:"func"`
	Data string `json:"data"`
}

type CompatPage struct {
	Status int         `json:"status"`
	Header [][2]string `json:"header"`
	Body   []byte      `json:"body"`
	Rest   string      `json:"rest,omitempty"` // more follows, see CompatRun.Rest
}
