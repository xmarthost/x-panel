// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// Server Status > Server Information: what the machine is made of.

var blockDir = "/sys/block" // procDir: mailadmin.go

func init() { gateExempt[rpc.MHardware] = "server (read-only hardware list)" }

func (a *Agent) hardware(ctx context.Context, _ rpc.Empty) (rpc.HardwareResult, error) {
	read := func(p ...string) string {
		b, _ := os.ReadFile(filepath.Join(p...))
		return strings.TrimSpace(string(b))
	}
	r := rpc.HardwareResult{Processors: parseCPUInfo(read(procDir, "cpuinfo")), Usage: parseMemInfo(read(procDir, "meminfo")), Memory: []string{}, Disks: []rpc.PhysicalDisk{}}
	if out, err := v11Cmd(ctx, nil, "uname", "-a"); err == nil {
		r.Uname = strings.TrimSpace(out)
	}
	if out, err := v11Cmd(ctx, nil, "dmesg"); err == nil { // containers may not read it
		for _, l := range strings.Split(out, "\n") {
			if _, m, ok := strings.Cut(l, "] "); ok && strings.HasPrefix(m, "Memory: ") {
				r.Memory = append(r.Memory, m)
			}
		}
	}
	ents, _ := os.ReadDir(blockDir)
	for _, e := range ents {
		d := filepath.Join(blockDir, e.Name())
		// loop devices, RAM disks and logical volumes have no device behind them
		if _, err := os.Stat(filepath.Join(d, "device")); err != nil {
			continue
		}
		n, _ := strconv.ParseUint(read(d, "size"), 10, 64)
		if n == 0 {
			continue
		}
		r.Disks = append(r.Disks, rpc.PhysicalDisk{Name: e.Name(), Model: strings.TrimSpace(read(d, "device", "vendor") + " " + read(d, "device", "model")),
			Size: n * 512, Rotating: read(d, "queue", "rotational") == "1", ReadOnly: read(d, "ro") == "1"})
	}
	sort.Slice(r.Disks, func(i, j int) bool { return r.Disks[i].Name < r.Disks[j].Name })
	return r, nil
}

func parseCPUInfo(text string) []rpc.Processor {
	out := []rpc.Processor{}
	for _, part := range strings.Split(text, "\n\n") {
		m := map[string]string{}
		for _, l := range strings.Split(part, "\n") {
			if k, v, ok := strings.Cut(l, ":"); ok {
				m[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		if _, ok := m["processor"]; !ok {
			continue // ARM: the board, after the processors
		}
		p := rpc.Processor{Vendor: m["vendor_id"], Name: m["model name"], MHz: m["cpu MHz"], Cache: m["cache size"]}
		if p.Vendor == "" {
			p.Vendor = m["CPU implementer"]
		}
		out = append(out, p)
	}
	return out
}

func parseMemInfo(text string) rpc.MemoryUsage {
	m := map[string]uint64{}
	for _, l := range strings.Split(text, "\n") {
		if f := strings.Fields(l); len(f) >= 2 {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			m[strings.TrimSuffix(f[0], ":")] = n << 10
		}
	}
	less := func(a, b uint64) uint64 {
		if b > a {
			return 0
		}
		return a - b
	}
	return rpc.MemoryUsage{Total: m["MemTotal"], Used: less(m["MemTotal"], m["MemAvailable"]), Free: m["MemFree"], Shared: m["Shmem"],
		Cache: m["Buffers"] + m["Cached"] + m["SReclaimable"], Available: m["MemAvailable"],
		SwapTotal: m["SwapTotal"], SwapFree: m["SwapFree"], SwapUsed: less(m["SwapTotal"], m["SwapFree"])}
}
