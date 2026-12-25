// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/installer"
	"github.com/xmarthost/x-panel/internal/version"
)

// webFront is started by the agent in a unit of its own (NGINX Manager).
func webFront(args []string) int {
	if len(args) != 1 || args[0] != "nginx" && args[0] != "apache" {
		fmt.Fprintln(os.Stderr, "usage: xpanel web-front nginx|apache")
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "only root can do this")
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	r := installer.WebFront(ctx, args[0] == "nginx", version.Version, os.Stdout)
	fmt.Println(ea4.FrontMark + r)
	if r != "ok" {
		return 1
	}
	return 0
}
