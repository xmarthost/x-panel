// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"sort"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// dnsZoneList is every zone PowerDNS serves, with the account that owns it.
func (a *Agent) dnsZoneList(ctx context.Context, _ rpc.Empty) (rpc.DNSZoneListResult, error) {
	out := rpc.DNSZoneListResult{Zones: []rpc.DNSZoneItem{}}
	var zones []struct {
		Name   string `json:"name"`
		Serial int64  `json:"serial"`
		DNSSEC bool   `json:"dnssec"`
	}
	if err := a.pdns(ctx, "GET", "/zones", nil, &zones); err != nil {
		return out, err
	}
	for _, z := range zones {
		name := strings.TrimSuffix(strings.ToLower(z.Name), ".")
		if checkZone(name) != nil {
			continue
		}
		it := rpc.DNSZoneItem{Zone: name, Serial: z.Serial, DNSSEC: z.DNSSEC}
		if e, ok, err := a.readOwner(kindZone, name); err != nil {
			return out, err
		} else if ok {
			it.Owner = e.Owner
		} else {
			it.Owner = a.inferOwner(name)
		}
		out.Zones = append(out.Zones, it)
	}
	sort.Slice(out.Zones, func(i, j int) bool { return out.Zones[i].Zone < out.Zones[j].Zone })
	return out, nil
}

// dnsZonePurge removes a zone that no account owns (left behind by an old
// server or a failed removal). A zone with an owner is refused.
func (a *Agent) dnsZonePurge(ctx context.Context, p rpc.ZoneRef) (rpc.Empty, error) {
	if err := checkZone(p.Zone); err != nil {
		return rpc.Empty{}, err
	}
	e, ok, err := a.readOwner(kindZone, p.Zone)
	if err != nil {
		return rpc.Empty{}, err
	}
	if ok || a.inferOwner(p.Zone) != "" {
		return rpc.Empty{}, errf("owned_by_another_account", "%s belongs to %s", normName(p.Zone), e.Owner)
	}
	defer a.lock("dns")()
	if err := a.pdns(ctx, "DELETE", "/zones/"+fqdn(p.Zone), nil, nil); err != nil && !isPDNSNotFound(err) {
		return rpc.Empty{}, err
	}
	return rpc.Empty{}, nil
}
