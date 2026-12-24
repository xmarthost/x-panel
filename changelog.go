// SPDX-License-Identifier: Apache-2.0

// Package xpanel carries the change log, which the panel shows.
package xpanel

import _ "embed"

//go:embed CHANGELOG.md
var Changelog string
