// SPDX-License-Identifier: Apache-2.0

// Package svcctl tells how a service runs: its process and what it wrote
// while it started. The panel and the commands restartsrv_* show the same.
package svcctl

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Report is the state of one service.
type Report struct {
	Unit    string   `json:"unit"`
	Loaded  bool     `json:"loaded"` // the service exists on this server
	Running bool     `json:"running"`
	Status  string   `json:"status"` // one line for people
	Log     []string `json:"log"`    // of the newest start
}

const logLines = 60

// proc is the folder with the processes; tests change it.
var proc = "/proc"

func systemctl(ctx context.Context, args ...string) string {
	c := exec.CommandContext(ctx, "systemctl", args...)
	c.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0")
	out, _ := c.Output()
	return string(out)
}

func props(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			m[k] = v
		}
	}
	return m
}

var reInvocation = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Inspect reads the state of a service under the name the reader knows.
func Inspect(ctx context.Context, name, unit string) Report {
	kv := props(systemctl(ctx, "show", "-p", "LoadState,ActiveState,SubState,MainPID,InvocationID,Id", "--", unit))
	r := Report{Unit: unit, Loaded: kv["LoadState"] != "" && kv["LoadState"] != "not-found", Running: kv["ActiveState"] == "active" || kv["ActiveState"] == "reloading"}
	pid, _ := strconv.Atoi(kv["MainPID"])
	r.Status = line(name, kv["ActiveState"], kv["SubState"], pid)
	if id := kv["InvocationID"]; reInvocation.MatchString(id) {
		c := exec.CommandContext(ctx, "journalctl", "--no-pager", "-q", "-o", "short", "-n", strconv.Itoa(logLines), "_SYSTEMD_INVOCATION_ID="+id, "+", "INVOCATION_ID="+id)
		c.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
		out, _ := c.Output()
		r.Log = split(string(out))
	}
	return r
}

func split(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimRight(l, " \r"); l == "" || strings.HasPrefix(l, "-- ") {
			continue
		}
		if len(l) > 600 {
			l = strings.ToValidUTF8(l[:600], "") + "…"
		}
		out = append(out, l)
	}
	return out
}

func line(name, active, sub string, pid int) string {
	if active != "active" && active != "reloading" {
		if active == "" {
			active = "unknown"
		}
		return fmt.Sprintf("%s is not running (%s, %s).", name, active, orS(sub, "-"))
	}
	if pid <= 0 {
		return fmt.Sprintf("%s is running (systemd check method).", name)
	}
	cmd, owner := process(pid)
	return fmt.Sprintf("%s (%s) is running as %s with PID %d (systemd+/proc check method).", name, orS(cmd, name), owner, pid)
}

func orS(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// process is the command line and the owner of a process.
func process(pid int) (cmd, owner string) {
	dir := filepath.Join(proc, strconv.Itoa(pid))
	b, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
	cmd = strings.TrimSpace(strings.ReplaceAll(strings.TrimRight(string(b), "\x00"), "\x00", " "))
	if len(cmd) > 200 {
		cmd = strings.ToValidUTF8(cmd[:200], "") + "…"
	}
	owner = "root"
	st, _ := os.ReadFile(filepath.Join(dir, "status"))
	for _, l := range strings.Split(string(st), "\n") {
		if f := strings.Fields(l); len(f) > 2 && f[0] == "Uid:" {
			owner = f[2] // the effective one
			if u, err := user.LookupId(owner); err == nil {
				owner = u.Username
			}
		}
	}
	return cmd, owner
}

// Settle waits until a service has finished its start, at most the time given.
func Settle(ctx context.Context, unit string, most time.Duration) {
	end := time.Now().Add(most)
	for time.Now().Before(end) && ctx.Err() == nil {
		switch strings.TrimSpace(props(systemctl(ctx, "show", "-p", "ActiveState", "--", unit))["ActiveState"]) {
		case "activating", "deactivating", "reloading":
			time.Sleep(300 * time.Millisecond)
		default:
			return
		}
	}
}
