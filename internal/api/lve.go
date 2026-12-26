// SPDX-License-Identifier: Apache-2.0

package api

// "LVE Settings" of a package: the limits CloudLinux enforces.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
)

type LVEPackageReq struct {
	Limits *rpc.LVELimits `json:"limits"` // null = the limits of the server
}

func (s *Server) mountLVE(r chi.Router) {
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/lve/packages", "packages", "The CloudLinux limits of the packages", nil, agentGet[rpc.LVEPackages](s, rpc.MLVEPackages))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/lve/packages/{id}", "packages", "Set the CloudLinux limits of a package", LVEPackageReq{}, s.h(s.lvePackageSet))
}

func (s *Server) lvePackageSet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in LVEPackageReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	p, err := s.ownPackage(r)
	if err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MLVEPackageSet, rpc.LVEPackageSet{Package: p.Name, Limits: in.Limits}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "package.lve", p.Name, "", true)
	return map[string]any{"ok": true}, nil
}
