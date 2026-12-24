// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

// Keep DNS Zone of Terminate Accounts: the records are written down before
// anything is removed, so an interrupted termination still finds them, and
// the zones come back as zones of the server (owner root) at the end.

func keepDNSKey(uid int64) string { return fmt.Sprintf("keep_dns_%d", uid) }

func (s *Server) forgetZones(ctx context.Context, uid int64) error {
	_, err := s.Store.DB.ExecContext(ctx, `DELETE FROM settings WHERE key=?`, keepDNSKey(uid))
	return err
}

func (s *Server) rememberZones(ctx context.Context, u *store.User) error {
	if u.Status == "terminating" && s.Store.Get(keepDNSKey(u.ID), "") != "" {
		return nil // a repeated attempt: the zones may be gone already
	}
	doms, err := s.domainsOf(ctx, u.ID)
	if err != nil {
		return err
	}
	zones := []rpc.DNSZone{}
	for _, d := range doms {
		if d.Kind == "sub" {
			continue
		}
		var z rpc.DNSZone
		if err := s.Agent.Call(ctx, rpc.MDNSZoneGet, rpc.ZoneRef{Owner: u.Username, Zone: d.Name}, &z); err != nil {
			if c := agentCode(err); c == "zone_not_found" || c == "not_found" {
				continue
			}
			return err
		}
		recs := slices.DeleteFunc(z.Records, func(r rpc.DNSRecord) bool { return r.Type == "SOA" })
		zones = append(zones, rpc.DNSZone{Owner: rootUser, Zone: d.Name, Records: recs})
	}
	b, err := json.Marshal(zones)
	if err != nil {
		return err
	}
	return s.Store.Set(keepDNSKey(u.ID), string(b))
}

// restoreZones makes the remembered zones again. While one fails, the setting
// keeps the records for the administrator.
func (s *Server) restoreZones(ctx context.Context, uid int64) {
	raw := s.Store.Get(keepDNSKey(uid), "")
	if raw == "" {
		return
	}
	var zones []rpc.DNSZone
	if err := json.Unmarshal([]byte(raw), &zones); err != nil {
		s.Log.Error("kept zones", "err", err)
		return
	}
	failed := 0
	for _, z := range zones {
		if err := s.newServerZone(ctx, z.Zone, z.Records); err != nil {
			s.Log.Error("kept zone", "zone", z.Zone, "err", err)
			failed++
		}
	}
	if failed == 0 {
		if err := s.forgetZones(ctx, uid); err != nil {
			s.Log.Warn("kept zones", "err", err)
		}
	}
}
