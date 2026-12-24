// SPDX-License-Identifier: Apache-2.0

package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/rbac"
)

// Support, Development, Server Profile and Initial Quota Setup.

type SupportTicket struct {
	To       string `json:"to"`
	Contact  string `json:"contact"`
	Subject  string `json:"subject"`
	Severity string `json:"severity"` // low | normal | high | critical
	Text     string `json:"text"`
	Report   bool   `json:"report"`
}

type ServerProfileReq struct {
	Profile string `json:"profile"`
}

// PluginFileReq describes an entry for the tools page of the accounts.
type PluginFileReq struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	URL      string `json:"url"`
	Order    int    `json:"order"`
	Feature  bool   `json:"feature"`
	NewTab   bool   `json:"new_tab"`
	Icon     string `json:"icon"` // base64
	IconType string `json:"icon_type"`
}

func (s *Server) mountSupport(r chi.Router) {
	const sup, dev = "support", "development"
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/support/report", sup, "State of the server as text, without passwords and keys", nil, agentGet[rpc.SupportReport](s, rpc.MSupportReport))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/support/ticket", sup, "Where requests for help are sent", nil, s.h(s.ticketForm))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/support/ticket", sup, "Send a request for help by e-mail", SupportTicket{}, s.h(s.ticketSend))
	s.opPerm(r, rbac.RootAccess, "GET", "/admin/support/access", sup, "Keys that may log in as root for a limited time", nil, agentGet[rpc.SupportAccessList](s, rpc.MAccessList))
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/support/access", sup, "Let a key log in as root until a time", rpc.SupportGrant{}, s.h(s.accessGrant))
	s.opPermReauth(r, rbac.RootAccess, "DELETE", "/admin/support/access/{id}", sup, "End the access of a key", nil, s.h(s.accessRevoke))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/compat", dev, "Compatibility layer: state, registered plugins and hooks", nil, agentGet[rpc.CompatInfo](s, rpc.MCompatInfo))
	s.opPermReauth(r, rbac.RootAccess, "PUT", "/admin/compat", dev, "Switch the compatibility layer on or off", rpc.CompatSet{}, s.h(s.compatSwitch))
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/compat/unhook", dev, "Remove a hook", compat.Hook{}, s.h(s.compatUnhook))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/compat/functions", dev, "Names of the functions of the compatibility layer", nil, s.h(s.compatFunctions))
	s.opPerm(r, rbac.ServerRead, "POST", "/admin/plugin-file", dev, "Build the file install_plugin reads", PluginFileReq{}, s.h(s.pluginFile))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/server-profile", "server", "What this server is used for", nil, s.h(s.serverProfile))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/server-profile", "server", "Choose what this server is used for; services that are not needed are switched off", ServerProfileReq{}, s.h(s.serverProfilePut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/quota-setup", "server", "Do disk quotas work on the partitions with homes?", nil, agentGet[rpc.QuotaState](s, rpc.MQuotaState))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/quota-setup", "server", "Switch disk quotas on", nil, s.h(s.quotaSetup))
}

// ---- support --------------------------------------------------------------------------

func (s *Server) ticketForm(_ http.ResponseWriter, r *http.Request) (any, error) {
	return map[string]string{"to": s.Store.Get("support_email", ""), "contact": strings.Join(addressList(s.Store.Get("contact_email", "")), ", ")}, nil
}

func (s *Server) ticketSend(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in SupportTicket
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	for f, v := range map[string]*string{"to": &in.To, "contact": &in.Contact} {
		a, err := mail.ParseAddress(strings.TrimSpace(*v))
		if err != nil || a.Name != "" || strings.ContainsAny(a.Address, "\r\n") {
			return nil, badField("invalid_email", f)
		}
		*v = a.Address
	}
	if in.Subject = strings.TrimSpace(in.Subject); in.Subject == "" || len(in.Subject) > 200 || strings.ContainsAny(in.Subject, "\r\n") {
		return nil, badField("invalid_subject", "subject")
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" || len(in.Text) > 20000 {
		return nil, badField("invalid_text", "text")
	}
	if !slices.Contains([]string{"low", "normal", "high", "critical"}, in.Severity) {
		return nil, badField("invalid_value", "severity")
	}
	body := fmt.Sprintf("%s\n\n--\nServer: %s\nSeverity: %s\nAnswer to: %s\nPanel: %s\n", in.Text, s.Cfg.Hostname, in.Severity, in.Contact, s.Version)
	if in.Report {
		var rep rpc.SupportReport
		if err := s.agentCall(r, rpc.MSupportReport, rpc.Empty{}, &rep); err != nil {
			return nil, err
		}
		body += "\n" + rep.Text
	}
	err := s.panelMail(in.To, "["+s.Cfg.Hostname+"] "+in.Subject, body)
	s.audit(r, "support.ticket", in.To, in.Subject, err == nil)
	if err != nil {
		s.Log.Warn("support ticket", "err", err)
		return nil, &apiError{Status: 502, Code: "mail_send_failed"}
	}
	return map[string]bool{"ok": true}, s.Store.Set("support_email", in.To)
}

func (s *Server) accessGrant(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.SupportGrant
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	var out rpc.SupportAccess
	err := s.agentCall(r, rpc.MAccessGrant, in, &out)
	s.audit(r, "support.grant", in.Name, fmt.Sprintf("%s %s %dh", out.Fingerprint, in.From, in.Hours), err == nil)
	return out, err
}

func (s *Server) accessRevoke(_ http.ResponseWriter, r *http.Request) (any, error) {
	id := chi.URLParam(r, "id")
	err := s.agentCall(r, rpc.MAccessRevoke, rpc.SupportRevoke{ID: id}, nil)
	s.audit(r, "support.revoke", id, "", err == nil)
	return map[string]bool{"ok": true}, err
}

// ---- development ------------------------------------------------------------------------

func (s *Server) compatSwitch(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.CompatSet
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	err := s.agentCall(r, rpc.MCompatSet, in, nil)
	s.audit(r, "compat.switch", map[bool]string{true: "on", false: "off"}[in.On], "", err == nil)
	return map[string]bool{"ok": true}, err
}

func (s *Server) compatUnhook(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in compat.Hook
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	err := s.agentCall(r, rpc.MCompatUnhook, in, nil)
	s.audit(r, "compat.unhook", in.Command, in.Category+" "+in.Event+" "+in.Stage, err == nil)
	return map[string]bool{"ok": true}, err
}

func (s *Server) compatFunctions(http.ResponseWriter, *http.Request) (any, error) {
	return map[string][]string{"whm": slices.Sorted(maps.Keys(whmFuncs)), "uapi": slices.Sorted(maps.Keys(uapiFuncs)), "api2": slices.Sorted(maps.Keys(api2Funcs))}, nil
}

var (
	rePluginID   = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,39}$`)
	rePluginName = regexp.MustCompile(`^[^\x00-\x1f<>]{1,60}$`)
	rePluginURL  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./-]*(\?[A-Za-z0-9_=&.-]*)?$`)
)

// pluginFile packs install.json and the picture the way install_plugin reads them.
func (s *Server) pluginFile(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PluginFileReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	switch {
	case !rePluginID.MatchString(in.ID):
		return nil, badField("invalid_name", "id")
	case !rePluginName.MatchString(in.Name):
		return nil, badField("invalid_name", "name")
	case !rePluginID.MatchString(in.Group):
		return nil, badField("invalid_value", "group")
	case !rePluginURL.MatchString(in.URL) || strings.Contains(in.URL, ".."):
		return nil, badField("invalid_url", "url")
	case in.Order < 0 || in.Order > 9999:
		return nil, badField("invalid_value", "order")
	}
	pic, err := base64.StdEncoding.DecodeString(in.Icon)
	ok := map[string]bool{"png": bytes.HasPrefix(pic, []byte("\x89PNG\r\n\x1a\n")), "svg": bytes.Contains(pic[:min(len(pic), 1000)], []byte("<svg"))}[in.IconType]
	if err != nil || !ok || len(pic) > 256<<10 {
		return nil, badField("invalid_icon", "icon")
	}
	e := map[string]any{"type": "link", "id": in.ID, "name": in.Name, "group_id": in.Group, "uri": in.URL, "icon": in.ID + "." + in.IconType, "order": in.Order, "featuremanager": in.Feature}
	if in.NewTab {
		e["target"] = "_blank"
	}
	b, err := json.MarshalIndent([]any{e}, "", "  ")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	t := tar.NewWriter(z)
	for _, f := range []struct {
		name string
		data []byte
	}{{"install.json", b}, {in.ID + "." + in.IconType, pic}} {
		if err := t.WriteHeader(&tar.Header{Name: in.ID + "/" + f.name, Mode: 0o644, Size: int64(len(f.data)), ModTime: s.Now()}); err != nil {
			return nil, err
		}
		if _, err := t.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := t.Close(); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return map[string]string{"name": in.ID + ".tar.gz", "data": base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}

// ---- what the server is used for ----------------------------------------------------------

const keyProfile, keyProfileOff = "server_profile", "server_profile_off"

// serverProfiles names the services a use does without.
var serverProfiles = map[string][]string{
	"standard": {},
	"mail":     {"Apache", "Pure-FTPd"},
	"dns":      {"Apache", "Nginx", "PHP", "database", "Dovecot", "Rspamd", "Redis", "ClamAV", "Pure-FTPd"},
	"database": {"Apache", "Nginx", "PHP", "Dovecot", "Rspamd", "Redis", "ClamAV", "Pure-FTPd", "PowerDNS"},
}

func profileDrops(profile, name string) bool {
	return slices.ContainsFunc(serverProfiles[profile], func(x string) bool {
		return x == name || x == "PHP" && strings.HasPrefix(name, "PHP ") || x == "database" && (name == "MariaDB" || name == "MySQL")
	})
}

func (s *Server) serverProfile(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.svcManagerRows(r.Context())
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, id := range []string{"standard", "dns", "mail", "database"} {
		on, off := []string{}, []string{}
		for _, x := range l {
			if profileDrops(id, x.Name) && !x.Fixed {
				off = append(off, x.Name)
			} else {
				on = append(on, x.Name)
			}
		}
		out = append(out, map[string]any{"id": id, "on": on, "off": off})
	}
	return map[string]any{"profile": s.Store.Get(keyProfile, "standard"), "profiles": out, "accounts": s.count(`SELECT COUNT(*) FROM users WHERE system_user=1`)}, nil
}

func (s *Server) serverProfilePut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ServerProfileReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if _, ok := serverProfiles[in.Profile]; !ok {
		return nil, badField("invalid_value", "profile")
	}
	if in.Profile != "standard" && s.count(`SELECT COUNT(*) FROM users WHERE system_user=1`) > 0 {
		return nil, conflict("profile_accounts") // their websites would stop
	}
	l, err := s.svcManagerRows(r.Context())
	if err != nil {
		return nil, err
	}
	was, set, off := lines(s.Store.Get(keyProfileOff, "")), []SvcManagerItem{}, []string{}
	for _, x := range l {
		switch drop := profileDrops(in.Profile, x.Name) && !x.Fixed; {
		case drop && (x.Enabled || slices.Contains(was, x.Unit)):
			off = append(off, x.Unit) // switched off by a profile: the next one may switch it on again
			set = append(set, SvcManagerItem{Unit: x.Unit})
		case !drop && slices.Contains(was, x.Unit):
			set = append(set, SvcManagerItem{Unit: x.Unit, Enabled: true, Monitor: true})
		}
	}
	// remembered first: after a failure half way the units can still be switched on again
	if err := s.Store.Set(keyProfileOff, strings.Join(append(slices.Clone(off), was...), "\n")); err != nil {
		return nil, err
	}
	err = s.svcManagerSet(r, set)
	s.audit(r, "server.profile", in.Profile, strings.Join(off, ","), err == nil)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Set(keyProfileOff, strings.Join(off, "\n")); err != nil {
		return nil, err
	}
	if err := s.Store.Set(keyProfile, in.Profile); err != nil {
		return nil, err
	}
	return s.serverProfile(w, r)
}

func (s *Server) quotaSetup(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.QuotaSetup
	err := s.agentCallCtx(context.WithoutCancel(r.Context()), rpc.MQuotaSetup, rpc.Empty{}, &out)
	s.audit(r, "server.quota", "", "", err == nil)
	return out, err
}
