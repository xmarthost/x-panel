// SPDX-License-Identifier: Apache-2.0

package agentrpc

// The Software group of the administration: cache of the web server and
// modules of the server's languages.

const (
	MWebCacheApply = "web.cache.apply" // server: which accounts are cached
	MWebCacheClear = "web.cache.clear" // server: throw away cached answers
	MWebCacheInfo  = "web.cache.info"  // server: size of each account's cache
	MWebFrontState = "web.front.state" // server: is nginx before Apache, state of the last change
	MWebFrontSet   = "web.front.set"   // server: install nginx or remove it
	MWebReload     = "web.reload"      // server: test and load the files of the sites
	MSrvModList    = "mods.server.list"
	MSrvModChange  = "mods.server.change"
)

// Kinds of modules that exist only for the whole server.
const (
	ModPECL = "pecl"
	ModGem  = "gem"
)

type WebFrontState struct {
	Choice  bool   `json:"choice"` // nginx can be installed and removed here
	NGINX   bool   `json:"nginx"`
	Running bool   `json:"running"`
	Result  string `json:"result"` // "" (never) | ok | failed | rolled_back
	Log     string `json:"log"`
}

type WebFrontSet struct {
	NGINX bool `json:"nginx"`
}

type WebCacheUser struct {
	User    string `json:"user"`
	FastCGI bool   `json:"fastcgi,omitempty"` // PHP answers NGINX directly
}

type WebCacheApplyReq struct {
	Minutes int            `json:"minutes"`
	Users   []WebCacheUser `json:"users"`
}

type WebCacheClearReq struct {
	Users []string `json:"users"` // none = all
}

type WebCacheResult struct {
	Bytes map[string]int64 `json:"bytes"`
	NGINX string           `json:"nginx"` // version
}

type SrvModReq struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	Remove bool   `json:"remove,omitempty"`
	PHP    string `json:"php,omitempty"` // pear and pecl
	All    bool   `json:"all,omitempty"` // list: also what came with the language
}
