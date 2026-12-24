// SPDX-License-Identifier: Apache-2.0

package api

// v1.2 server functions of the administrator panel. The work happens in the
// agent (internal/agent/v12_system.go); here are the permission, the step-up
// authentication and the audit record.

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/events"
	"github.com/xmarthost/x-panel/internal/rbac"
)

type RootPasswordReq struct {
	New string `json:"new"`
}

type RootTerminalReq struct {
	Password string `json:"password"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
}

func (s *Server) mountV12System(r chi.Router) {
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/root-password", "server", "Change Root Password (of the server itself)", RootPasswordReq{}, s.h(s.rootPasswordSet))
	s.opPerm(r, rbac.RootAccess, "POST", "/admin/terminal", "server", "Terminal: open a root shell (the root password is asked every time)", RootTerminalReq{}, s.h(s.rootTerminalOpen))
	s.opPerm(r, rbac.RootAccess, "GET", "/admin/terminal/ws", "server", "Terminal: WebSocket of an open root shell (?id=)", nil, s.rootTerminalWS)

	s.opPerm(r, rbac.ServerRead, "GET", "/admin/time", "server", "Server Time: time zone and clock state", nil, agentGet[rpc.TimeInfo](s, rpc.MTimeGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/time", "server", "Server Time: change the time zone, synchronise the clock", rpc.TimeSetParams{},
		agentDo[rpc.TimeSetParams, rpc.TimeInfo](s, rpc.MTimeSet, "server.time", func(p rpc.TimeSetParams) string { return p.Timezone }))
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/resolver", "server", "Resolver Configuration: nameservers this server asks", nil, agentGet[rpc.ResolverConf](s, rpc.MResolverGet))
	s.opPermReauth(r, rbac.NetworkWrite, "PUT", "/admin/resolver", "server", "Resolver Configuration: change them", rpc.ResolverSetParams{},
		agentDo[rpc.ResolverSetParams, rpc.ResolverConf](s, rpc.MResolverSet, "server.resolver", func(p rpc.ResolverSetParams) string { return strings.Join(p.Servers, " ") }))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/reboot", "server", "Restart the machine", rpc.RebootParams{},
		agentDo[rpc.RebootParams, rpc.Empty](s, rpc.MReboot, "server.reboot", func(p rpc.RebootParams) string { return map[bool]string{true: "forceful", false: "graceful"}[p.Force] }))

	s.opPerm(r, rbac.ServerRead, "GET", "/admin/processes", "server", "Process Manager: running processes", nil, agentGet[rpc.ProcListResult](s, rpc.MProcList))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/processes/files", "server", "Running processes with their program file and current directory", nil, agentGet[rpc.ProcListResult](s, rpc.MProcFiles))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/processes/kill", "server", "Process Manager: end one process, or all of an account (pid 0)", rpc.ProcKillParams{},
		agentDo[rpc.ProcKillParams, rpc.ProcKillResult](s, rpc.MProcKill, "server.process_kill", func(p rpc.ProcKillParams) string { return p.User + " " + strconv.Itoa(p.PID) }))
	s.opPerm(r, rbac.RootAccess, "POST", "/admin/processes/trace", "server", "Process Manager: system calls of one process for a few seconds", rpc.ProcKillParams{},
		agentDo[rpc.ProcKillParams, rpc.ProcTraceResult](s, rpc.MProcTrace, "server.process_trace", func(p rpc.ProcKillParams) string { return p.User + " " + strconv.Itoa(p.PID) }))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/disks", "server", "Current disk usage and disk activity", nil, agentGet[rpc.DiskInfoResult](s, rpc.MDiskInfo))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/hardware", "server", "Server Information: processors, memory and physical disks", nil, agentGet[rpc.HardwareResult](s, rpc.MHardware))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/apache-status", "server", "Apache Status: workers and requests", nil, agentGet[rpc.ApacheStatusResult](s, rpc.MApacheStatus))

	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/host-tweaks", "security", "Host security switches (compilers, traceroute, shell limits, SMTP, SSH)", nil, agentGet[rpc.HostTweaksResult](s, rpc.MHostTweaksGet))
	s.opPermReauth(r, rbac.RootAccess, "PUT", "/admin/host-tweaks", "security", "Change one host security switch", rpc.HostTweakSetParams{},
		agentDo[rpc.HostTweakSetParams, rpc.HostTweaksResult](s, rpc.MHostTweaksSet, "server.host_tweak", func(p rpc.HostTweakSetParams) string {
			return strings.TrimSpace(p.Key + "=" + strconv.FormatBool(p.On) + " " + p.User)
		}))
	s.opPerm(r, rbac.RootAccess, "GET", "/admin/root-keys", "security", "SSH keys of root", nil, rootKeys(s.h(s.sshKeyList)))
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/root-keys/import", "security", "Import a public or private SSH key for root (OpenSSH or .ppk)", rpc.SSHKeyImportParams{}, rootKeys(s.h(s.sshKeyImport)))
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/root-keys/generate", "security", "Generate an SSH key pair for root", rpc.SSHKeyGenerateParams{}, rootKeys(s.h(s.sshKeyGenerate)))
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/root-keys/{name}/authorize", "security", "Let a key log in as root, or not", SSHAuthorizeReq{}, rootKeys(s.h(s.sshKeyAuthorize)))
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/root-keys/{name}/show", "security", "Read a public or private key of root", rpc.SSHKeyShowParams{}, rootKeys(s.h(s.sshKeyShow)))
	s.opPermReauth(r, rbac.RootAccess, "DELETE", "/admin/root-keys/{name}", "security", "Delete an SSH key of root", nil, rootKeys(s.h(s.sshKeyDelete)))
	s.opPerm(r, rbac.RootAccess, "GET", "/admin/wheel", "security", "Wheel group: users that may become root", nil, agentGet[rpc.WheelResult](s, rpc.MWheelGet))
	s.opPermReauth(r, rbac.RootAccess, "PUT", "/admin/wheel", "security", "Add a user to the wheel group or remove it", rpc.WheelSetParams{},
		agentDo[rpc.WheelSetParams, rpc.WheelResult](s, rpc.MWheelSet, "server.wheel", func(p rpc.WheelSetParams) string { return p.User + "=" + strconv.FormatBool(p.Member) }))

	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/distro-packages", "server", "Install distribution packages", rpc.PkgInstallParams{},
		agentDo[rpc.PkgInstallParams, rpc.PkgResult](s, rpc.MPkgInstall, "server.packages", func(p rpc.PkgInstallParams) string { return strings.Join(p.Names, " ") }))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/rpmdb", "server", "Rebuild the RPM database", rpc.Empty{},
		agentDo[rpc.Empty, rpc.PkgResult](s, rpc.MPkgRebuildDB, "server.rpmdb", func(rpc.Empty) string { return "" }))
}

// agentGet answers with the result of a read-only agent action.
func agentGet[R any](s *Server, method string) http.HandlerFunc {
	return s.h(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var out R
		if err := s.agentCall(r, method, rpc.Empty{}, &out); err != nil {
			return nil, err
		}
		return out, nil
	})
}

// agentDo decodes the body, runs the agent action and writes the audit record.
func agentDo[P, R any](s *Server, method, action string, target func(P) string) http.HandlerFunc {
	return s.h(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in P
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		var out R
		err := s.agentCall(r, method, in, &out)
		detail := ""
		if err != nil {
			detail = agentCode(err)
		}
		s.audit(r, action, target(in), detail, err == nil)
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

func (s *Server) rootPasswordSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in RootPasswordReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.passwordErr("passwd", in.New, "new"); err != nil {
		return nil, err
	}
	err := s.agentCall(r, rpc.MRootPassword, rpc.RootPasswordParams{Password: in.New}, nil)
	s.audit(r, "server.root_password", rootUser, "", err == nil)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.Exec(`DELETE FROM sessions WHERE id_hash<>? AND user_id IN (SELECT id FROM users WHERE username=?)`, sessionHash(r), rootUser); err != nil {
		s.Log.Warn("end other sessions", "err", err)
	}
	events.Publish(r.Context(), events.Event{Type: "server.root_password_changed", Severity: events.Warning, Data: map[string]any{"by": userOf(r).Username}})
	return nil, nil
}

func sessionHash(r *http.Request) string {
	if ss := sessionOf(r); ss != nil {
		return ss.IDHash
	}
	return ""
}

// rootTermWait is how long an opened root shell waits for its browser.
var rootTermWait = 30 * time.Second

// rootTerms binds an opened root shell to the panel session that opened it,
// until the browser attaches (30 seconds).
var rootTerms = struct {
	sync.Mutex
	m map[string]rootTerm
}{m: map[string]rootTerm{}}

type rootTerm struct {
	session string
}

func (s *Server) rootTerminalOpen(w http.ResponseWriter, r *http.Request) (any, error) {
	ss := sessionOf(r)
	if ss == nil || tokenOf(r) != nil || ss.ImpersonatorID != 0 {
		return nil, forbidden()
	}
	var in RootTerminalReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ip := s.clientIP(r)
	if in.Password == "" { // the login with the root password is enough
		t := s.tickets.get(ss.IDHash)
		if t == "" {
			return nil, conflict("root_password_needed")
		}
		var out rpc.TermOpenResult
		err := s.Agent.Call(r.Context(), rpc.MTermRootOpen, rpc.TermRootOpen{Ticket: t, Cols: in.Cols, Rows: in.Rows}, &out)
		s.audit(r, "terminal.open", rootUser, agentCode(err), err == nil)
		if err != nil {
			if agentCode(err) == "root_password_needed" {
				s.tickets.drop(ss.IDHash)
			}
			return nil, err
		}
		return s.keepRootTerm(out, ss.IDHash), nil
	}
	// the same throttle and lockout as the login page
	if !s.loginIP.Allow(ip) {
		w.Header().Set("Retry-After", "10")
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	if _, err := s.loginGate(r.Context(), ip, rootUser); err != nil {
		if errors.Is(err, errTooMany) {
			s.authFailure(r, rootUser, ip, "terminal locked")
		}
		return nil, err
	}
	var out rpc.TermOpenResult
	err := s.Agent.Call(r.Context(), rpc.MTermRootOpen, rpc.TermRootOpen{Password: in.Password, Cols: in.Cols, Rows: in.Rows}, &out)
	if err != nil {
		if agentCode(err) == "wrong_current_password" {
			s.recordFailure(r, ip, rootUser)
			s.authFailure(r, rootUser, ip, "terminal bad password")
		}
		s.audit(r, "terminal.open", rootUser, agentCode(err), false)
		return nil, err
	}
	s.audit(r, "terminal.open", rootUser, "", true)
	return s.keepRootTerm(out, ss.IDHash), nil
}

func (s *Server) keepRootTerm(out rpc.TermOpenResult, session string) rpc.TermOpenResult {
	rootTerms.Lock()
	defer rootTerms.Unlock()
	rootTerms.m[out.ID] = rootTerm{session: session}
	time.AfterFunc(rootTermWait, func() { // no browser came: end the shell, or it counts as an open one
		rootTerms.Lock()
		_, waiting := rootTerms.m[out.ID]
		delete(rootTerms.m, out.ID)
		rootTerms.Unlock()
		if waiting {
			_ = s.Agent.Call(context.Background(), rpc.MTermClose, rpc.TermIO{User: rootUser, ID: out.ID}, nil)
		}
	})
	return out
}

func (s *Server) rootTerminalWS(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	rootTerms.Lock()
	t, ok := rootTerms.m[id]
	ok = ok && t.session != "" && t.session == sessionHash(r) && strings.EqualFold(r.Header.Get("Upgrade"), "websocket") && sameOrigin(r)
	if ok {
		delete(rootTerms.m, id) // one browser; a refused request leaves it to the timer
	}
	rootTerms.Unlock()
	switch {
	case t.session == "" || t.session != sessionHash(r):
		writeJSON(w, 404, apiError{Code: "terminal_not_found"})
	case !strings.EqualFold(r.Header.Get("Upgrade"), "websocket"):
		writeJSON(w, 400, apiError{Code: "websocket_required"})
	case !sameOrigin(r):
		writeJSON(w, 403, apiError{Code: "bad_origin"})
	default:
		s.bridgeTerminal(w, r, rootUser, id)
	}
}
