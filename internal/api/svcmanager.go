// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
)

// Service Manager: which services run, and which of them the panel starts
// again when they stopped by themselves.

const (
	keyUnmonitored = "svc_unmonitored" // units, one on each line
	svcWatchEvery  = 5 * time.Minute
)

// services the panel itself depends on: they can not be switched off.
var svcFixed = []string{"OpenSSH", "xPanel API"}

type SvcManagerReq struct {
	Services []SvcManagerItem `json:"services"`
}

type SvcManagerItem struct {
	Unit    string `json:"unit"`
	Enabled bool   `json:"enabled"`
	Monitor bool   `json:"monitor"`
}

type svcManagerRow struct {
	SvcManagerItem
	Name   string `json:"name"`
	Active string `json:"active"`
	Fixed  bool   `json:"fixed"`
}

func (s *Server) mountSvcManager(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/service-manager", "server", "Services: enabled, monitored, running", nil, s.h(s.svcManager))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/service-manager", "server", "Switch services on or off and choose the ones that are started again when they stop", SvcManagerReq{}, s.h(s.svcManagerPut))
}

func (s *Server) svcManagerRows(ctx context.Context) ([]svcManagerRow, error) {
	var st rpc.ServiceStatus
	if err := s.agentCallCtx(ctx, rpc.MServiceStatus, rpc.ServiceStatusReq{}, &st); err != nil {
		return nil, err
	}
	off := lines(s.Store.Get(keyUnmonitored, ""))
	out := []svcManagerRow{}
	for _, x := range st.Services {
		out = append(out, svcManagerRow{Name: x.Name, Active: x.Active, Fixed: slices.Contains(svcFixed, x.Name),
			SvcManagerItem: SvcManagerItem{Unit: x.Unit, Enabled: strings.HasPrefix(x.Enabled, "enabled") || x.Enabled == "alias", Monitor: !slices.Contains(off, x.Unit)}})
	}
	slices.SortFunc(out, func(a, b svcManagerRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

func (s *Server) svcManager(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.svcManagerRows(r.Context())
	return map[string]any{"services": l}, err
}

func (s *Server) svcManagerPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SvcManagerReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.svcManagerSet(r, in.Services); err != nil {
		return nil, err
	}
	return s.svcManager(w, r)
}

// svcManagerSet changes the named services and leaves the others alone.
func (s *Server) svcManagerSet(r *http.Request, items []SvcManagerItem) error {
	now, err := s.svcManagerRows(r.Context())
	if err != nil {
		return err
	}
	want := map[string]SvcManagerItem{}
	for _, x := range items {
		if !slices.ContainsFunc(now, func(y svcManagerRow) bool { return y.Unit == x.Unit }) {
			return badField("invalid_unit", "services")
		}
		want[x.Unit] = x
	}
	off := []string{}
	for _, y := range now {
		x, ok := want[y.Unit]
		if !ok {
			x = y.SvcManagerItem
		}
		if !x.Monitor {
			off = append(off, y.Unit)
		}
	}
	// before the services: the watcher must not start one that is being switched off
	if err := s.Store.Set(keyUnmonitored, strings.Join(off, "\n")); err != nil {
		return err
	}
	for _, y := range now {
		x, ok := want[y.Unit]
		if !ok || x.Enabled == y.Enabled {
			continue
		}
		if y.Fixed {
			return conflict("refused")
		}
		act := map[bool]string{true: "enable", false: "disable"}[x.Enabled]
		err := s.agentCall(r, rpc.MServiceAction, rpc.ServiceAction{Unit: y.Unit, Action: act}, nil)
		s.audit(r, "service."+act, y.Unit, "", err == nil)
		if err != nil {
			return err
		}
		if k := map[string]string{"Pure-FTPd": "ftp", "PowerDNS": "dns"}[y.Name]; k != "" { // same switch as the selection pages
			v := "off"
			if x.Enabled {
				v = ""
			}
			if err := s.Store.Set(setSvc+k, v); err != nil {
				return err
			}
		}
	}
	s.audit(r, "service.monitor", "", strings.Join(off, ","), true)
	return nil
}

// svcWatch starts enabled and monitored services that do not run.
func (s *Server) svcWatch(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	l, err := s.svcManagerRows(c)
	if err != nil {
		s.Log.Warn("service watch", "err", err)
		return
	}
	for _, x := range l {
		if !x.Enabled || !x.Monitor || x.Fixed || (x.Active != "failed" && x.Active != "inactive") {
			continue
		}
		err := s.Agent.Call(c, rpc.MServiceAction, rpc.ServiceAction{Unit: x.Unit, Action: "start"}, nil)
		s.auditSystem("service.recover", x.Unit, x.Active, err == nil)
		s.Log.Warn("a service was down and is started again", "unit", x.Unit, "was", x.Active, "err", err)
	}
}
