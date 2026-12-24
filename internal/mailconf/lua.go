// SPDX-License-Identifier: Apache-2.0

package mailconf

import _ "embed"

// lua holds the rules Rspamd has no option for: mail per hour, own mail that
// looks like spam, countries, forged signatures.
//
//go:embed xpanel.lua
var lua string
