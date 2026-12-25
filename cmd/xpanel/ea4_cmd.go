// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"

	_ "github.com/xmarthost/x-panel/internal/agent" // pool files of a new PHP version
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
)

// ea4Rebuild writes, tests and loads the Apache and PHP configuration again.
// With a configuration that does not pass, the running servers are left alone.
func ea4Rebuild() int {
	if os.Getenv("XPANEL_EA4_JOB") != "" {
		return 0 // the job does it itself at its end
	}
	l, err := distro.Detect()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !l.EA4 {
		fmt.Fprintln(os.Stderr, "this server does not use EasyApache 4")
		return 1
	}
	if _, err := os.Stat(ea4.HTTPConf); err != nil {
		return 0 // being installed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := ea4.Rebuild(ctx, l); err != nil {
		fmt.Fprintln(os.Stderr, "not loaded, the old configuration keeps running:", err)
		return 1
	}
	fmt.Println("Apache and PHP: configuration tested and loaded")
	return 0
}

// ea4Apply carries out the package change the agent has written down. When
// the new packages do not give a working configuration, they are taken back.
func ea4Apply() int {
	end := func(r string) int {
		fmt.Println(ea4.JobMark + r)
		return map[string]int{"ok": 0}[r] + map[string]int{"failed": 1, "rolled_back": 1}[r]
	}
	fail := func(err error) {
		var h *ea4.HelperError
		if !errors.As(err, &h) || h.Text != "" { // the helper has written its messages already
			fmt.Println("error:", err)
		}
	}
	l, err := distro.Detect()
	if err != nil || !l.EA4 {
		return end("failed")
	}
	in, err := os.ReadFile(ea4.JobFile)
	if err != nil {
		fail(err)
		return end("failed")
	}
	_ = os.Setenv("XPANEL_EA4_JOB", "1")
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	fmt.Println("== Packages")
	b, err := ea4.Call(ctx, "apply", in, os.Stdout)
	if err != nil {
		fail(err)
		return end("failed")
	}
	var res struct {
		Changed  bool   `json:"changed"`
		ID       int    `json:"id"`
		Conflict string `json:"conflict"`
	}
	if err := json.Unmarshal(b, &res); err != nil || res.Conflict != "" {
		fmt.Println("error:", res.Conflict)
		return end("failed")
	}
	if !res.Changed {
		fmt.Println("nothing to change")
		return end("ok")
	}
	fmt.Println("== Checking and loading the configuration")
	if err = ea4.Rebuild(ctx, l); err == nil {
		return end("ok")
	}
	fail(err)
	if res.ID == 0 {
		return end("failed")
	}
	fmt.Println("== The new packages do not work with this configuration, going back")
	c := exec.CommandContext(ctx, "dnf", "-y", "history", "undo", strconv.Itoa(res.ID)) // #nosec G204 -- a number
	c.Stdout, c.Stderr = os.Stdout, os.Stdout
	if err := c.Run(); err != nil {
		fail(err)
		return end("failed")
	}
	if err := ea4.Rebuild(ctx, l); err != nil {
		fail(err)
		return end("failed")
	}
	return end("rolled_back")
}

// ea4Sync notes which PHP versions of CloudLinux there are now.
func ea4Sync() int {
	if os.Getenv("XPANEL_EA4_JOB") != "" {
		return 0
	}
	if l, err := distro.Detect(); err != nil || !l.EA4 {
		return 0
	}
	if _, err := os.Stat(ea4.HTTPConf); err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := ea4.Sync(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "Apache keeps the old configuration:", err)
		return 1
	}
	return 0
}
