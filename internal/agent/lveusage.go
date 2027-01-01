// SPDX-License-Identifier: Apache-2.0

package agent

// What an account uses at this moment, as the kernel module of CloudLinux
// counts it.

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// lveSample holds the counters that only grow (CPU, disk): their use is the
// difference between two looks.
type lveSample struct {
	at            time.Time
	cpu, io, iops int64
}

var (
	lveSampleMu sync.Mutex
	lveSamples  = map[int]lveSample{}
	lveGap      = 300 * time.Millisecond // between two looks when there is no earlier one

	lveLimitMu sync.Mutex
	lveLimits  map[string]rpc.LVEUse // of accounts that run nothing: the kernel knows none of theirs
	lveLimitAt time.Time
)

// lveRow reads the line of an account, by the names of the columns.
func lveRow(uid int) (map[string]int64, bool) {
	b, err := os.ReadFile(lveList)
	if err != nil {
		return nil, false
	}
	lines := strings.Split(string(b), "\n")
	head := strings.Fields(lines[0])
	if len(head) == 0 {
		return nil, false
	}
	id := strconv.Itoa(uid)
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) != len(head) {
			continue
		}
		own := f[0] // <reseller>,<account>
		if i := strings.IndexByte(own, ','); i >= 0 {
			own = own[i+1:]
		}
		if own != id {
			continue
		}
		m := make(map[string]int64, len(f))
		for i := 1; i < len(f); i++ {
			m[head[i]], _ = strconv.ParseInt(f[i], 10, 64)
		}
		return m, true
	}
	return nil, false
}

func (a *Agent) lveUsage(ctx context.Context, p rpc.LVEUsageReq) (rpc.LVEUsage, error) {
	var res rpc.LVEUsage
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	if _, err := os.Stat(lveList); err != nil {
		return res, nil
	}
	m, ok := lveRow(e.uid)
	if !ok { // nothing of the account has run yet
		res.Limit, res.Active = lveLimitOf(ctx, p.User)
		return res, nil
	}
	res.Active = true
	res.Limit = rpc.LVEUse{CPU: m["lCPU"] / 100, EP: m["lEP"], PMem: m["lMEMPHY"] * 4096, IO: m["lIO"] << 10, IOPS: m["lIOPS"], NProc: m["lNPROC"]}
	now := lveSample{time.Now(), m["CPU"], m["IO"], m["IOPS"]}
	lveSampleMu.Lock()
	old, had := lveSamples[e.uid]
	lveSampleMu.Unlock()
	if age := now.at.Sub(old.at); !had || age < time.Second || age > time.Minute || now.cpu < old.cpu {
		old = now
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-time.After(lveGap):
		}
		if n, ok := lveRow(e.uid); ok {
			m, now = n, lveSample{time.Now(), n["CPU"], n["IO"], n["IOPS"]}
		}
	}
	lveSampleMu.Lock()
	if len(lveSamples) > 5000 {
		clear(lveSamples)
	}
	lveSamples[e.uid] = now
	lveSampleMu.Unlock()
	res.Use = rpc.LVEUse{EP: m["EP"], PMem: m["MEMPHY"] * 4096, NProc: m["NPROC"]}
	if s := now.at.Sub(old.at).Seconds(); s > 0 {
		per := func(a, b int64) float64 { return float64(max(a-b, 0)) / s }
		res.Use.CPU = int64(per(now.cpu, old.cpu)/1e7 + .5) // nanoseconds of one core
		res.Use.IO = int64(per(now.io, old.io) * 1024)
		res.Use.IOPS = int64(per(now.iops, old.iops) + .5)
	}
	return res, nil
}

func lveLimitOf(ctx context.Context, user string) (rpc.LVEUse, bool) {
	lveLimitMu.Lock()
	defer lveLimitMu.Unlock()
	if lveLimits == nil || time.Since(lveLimitAt) > time.Minute {
		out, err := lveRun(ctx, "/usr/sbin/lvectl", "list-user", "--json")
		var in struct {
			Data []struct{ ID, SPEED, PMEM, EP, NPROC, IO, IOPS string }
		}
		if err != nil || json.Unmarshal([]byte(out), &in) != nil {
			return rpc.LVEUse{}, false
		}
		num := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
		lveLimits, lveLimitAt = map[string]rpc.LVEUse{}, time.Now()
		for _, d := range in.Data {
			mem := int64(0)
			if n := len(d.PMEM); n > 1 {
				mem = num(d.PMEM[:n-1]) << map[byte]int{'K': 10, 'M': 20, 'G': 30}[d.PMEM[n-1]]
			}
			lveLimits[d.ID] = rpc.LVEUse{CPU: num(d.SPEED), EP: num(d.EP), PMem: mem, IO: num(d.IO) << 10, IOPS: num(d.IOPS), NProc: num(d.NPROC)}
		}
	}
	l, ok := lveLimits[user]
	if !ok {
		l, ok = lveLimits["default"]
	}
	return l, ok
}
