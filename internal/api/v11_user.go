// SPDX-License-Identifier: Apache-2.0

package api

// v1.1 feature parity, user realm: visitor statistics, email routing,
// BoxTrapper, email encryption (GnuPG), calendars & contacts (Radicale,
// proxied at /dav/), SSH keys. Each tool is behind an install/feature flag
// (features.go) and every privileged step goes through a typed agent method
// that re-checks ownership.

import (
	"context"
	"net"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

type EmailRoutingReq struct {
	Mode string `json:"mode"` // auto | local | remote | backup
}

type BoxTrapperReq struct {
	Enabled   bool     `json:"enabled"`
	Whitelist []string `json:"whitelist"`
	Blacklist []string `json:"blacklist"`
	Folder    string   `json:"folder"`
	Ignore    []string `json:"ignorelist"`
	Forwards  []string `json:"forwards"`
	KeepDays  int      `json:"keep_days"`
	Confirm   bool     `json:"confirm"`
	Subject   string   `json:"subject"`
	Body      string   `json:"body"`
	BlackBody string   `json:"black_body"`
}

type GPGImportReq struct {
	Armored string `json:"armored"`
}

type SSHAuthorizeReq struct {
	Authorize bool `json:"authorize"`
}

func (s *Server) mountV11User(r chi.Router) {
	s.op(r, "GET", "/user/stats/visitors", "stats", "Visitor statistics (Awstats/Visitors style) of one own domain (?domain=); without it, the list of domains", nil, s.h(s.visitorStats))
	s.mountMetrics(r)
	s.mountSSL(r)
	s.op(r, "GET", "/user/email/routing", "email", "Email routing (local / remote / backup MX / automatic) of the own mail domains", nil, s.h(s.emailRoutingList))
	s.op(r, "PUT", "/user/email/routing/{domain}", "email", "Set the email routing of one own mail domain", EmailRoutingReq{}, s.h(s.emailRoutingSet))
	s.mountBoxTrapper(r)
	s.mountDav(r)
	s.op(r, "GET", "/user/gpg", "email", "GnuPG keys of the own keyring (email encryption)", nil, s.h(s.gpgList))
	s.op(r, "POST", "/user/gpg/generate", "email", "Generate a GnuPG key pair", rpc.GPGGenerateParams{}, s.h(s.gpgGenerate))
	s.op(r, "POST", "/user/gpg/import", "email", "Import an ASCII-armored GnuPG key", GPGImportReq{}, s.h(s.gpgImport))
	s.op(r, "GET", "/user/gpg/{fpr}/export", "email", "Export the ASCII-armored public key", nil, s.h(s.gpgExport))
	s.op(r, "DELETE", "/user/gpg/{fpr}", "email", "Delete a GnuPG key (and its secret part)", nil, s.h(s.gpgDelete))
	s.op(r, "GET", "/user/ssh-keys", "ssh", "SSH keys of the own account (~/.ssh, authorized_keys)", nil, s.h(s.sshKeyList))
	s.op(r, "POST", "/user/ssh-keys/import", "ssh", "Import a public (and optional private) SSH key", rpc.SSHKeyImportParams{}, s.h(s.sshKeyImport))
	s.op(r, "POST", "/user/ssh-keys/generate", "ssh", "Generate an ed25519 or RSA key pair (the private key is returned once)", rpc.SSHKeyGenerateParams{}, s.h(s.sshKeyGenerate))
	s.op(r, "POST", "/user/ssh-keys/{name}/authorize", "ssh", "Authorize or deauthorize a key for SSH/SFTP logins", SSHAuthorizeReq{}, s.h(s.sshKeyAuthorize))
	s.op(r, "POST", "/user/ssh-keys/{name}/show", "ssh", "Read a public or private key; ppk = the private key for PuTTY", rpc.SSHKeyShowParams{}, s.h(s.sshKeyShow))
	s.op(r, "DELETE", "/user/ssh-keys/{name}", "ssh", "Delete a key (files and authorization)", nil, s.h(s.sshKeyDelete))
}

// ---- visitor statistics ---------------------------------------------------------------

func (s *Server) visitorStats(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	doms, err := s.domainsOf(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, d := range doms {
		if d.Kind != "alias" {
			names = append(names, d.Name)
		}
	}
	sort.Strings(names)
	want := strings.ToLower(r.URL.Query().Get("domain"))
	if want == "" {
		return map[string]any{"domains": names}, nil
	}
	ok := false
	for _, n := range names {
		ok = ok || n == want
	}
	if !ok {
		return nil, notFound()
	}
	var res rpc.LogStatsResult
	if err := s.agentCall(r, rpc.MLogStats, rpc.LogStatsParams{User: u.Username, Domain: want}, &res); err != nil {
		return nil, err
	}
	return map[string]any{"domains": names, "domain": want, "stats": res}, nil
}

// ---- email routing ------------------------------------------------------------------

// mxIsLocal reports whether one of the domain's MX hosts resolves to this
// server (hostname or a server address); unknown = true (local).
var lookupMX = net.DefaultResolver.LookupMX
var lookupHost = net.DefaultResolver.LookupHost

func (s *Server) mxIsLocal(ctx context.Context, domain string) (bool, []string) {
	mxs, err := lookupMX(ctx, domain)
	if err != nil || len(mxs) == 0 {
		return true, []string{}
	}
	hosts := []string{}
	local := map[string]bool{strings.ToLower(s.serverIP()): true}
	for _, ip := range s.ipSetting(setMailIPs) { // a filter in front of this server
		local[ip] = true
	}
	if h := strings.ToLower(strings.TrimSuffix(s.Cfg.Hostname, ".")); h != "" {
		local[h] = true
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if pn, ok := a.(*net.IPNet); ok {
				local[pn.IP.String()] = true
			}
		}
	}
	isLocal := false
	for _, mx := range mxs {
		h := strings.ToLower(strings.TrimSuffix(mx.Host, "."))
		hosts = append(hosts, h)
		if local[h] {
			isLocal = true
			continue
		}
		if ips, err := lookupHost(ctx, h); err == nil {
			for _, ip := range ips {
				if local[ip] {
					isLocal = true
				}
			}
		}
	}
	return isLocal, hosts
}

func (s *Server) emailRoutingList(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	out := []map[string]any{}
	for _, d := range s.mailDomainNames(r.Context(), u.ID) {
		mode, eff := "auto", "local"
		_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT mode, effective FROM mail_routing WHERE domain=? AND user_id=?`, d, u.ID).Scan(&mode, &eff)
		local, mx := s.mxIsLocal(r.Context(), d)
		out = append(out, map[string]any{"domain": d, "mode": mode, "effective": eff, "mx": mx, "mx_local": local})
	}
	return map[string]any{"domains": out, "modes": []string{"auto", "local", "backup", "remote"}}, nil
}

func (s *Server) emailRoutingSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in EmailRoutingReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	d := strings.ToLower(chi.URLParam(r, "domain"))
	ok := false
	for _, n := range s.mailDomainNames(r.Context(), u.ID) {
		ok = ok || n == d
	}
	if !ok {
		return nil, notFound()
	}
	eff := in.Mode
	switch in.Mode {
	case "auto":
		eff = "remote"
		if local, _ := s.mxIsLocal(r.Context(), d); local {
			eff = "local"
		}
	case "local", "remote", "backup":
	default:
		return nil, badField("invalid_mode", "mode")
	}
	var res rpc.MailRoutingResult
	if err := s.agentCall(r, rpc.MMailRoutingSet, rpc.MailRoutingParams{User: u.Username, Domain: d, Mode: eff}, &res); err != nil {
		s.audit(r, "email.routing", d, nsAgentCode(err), false)
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO mail_routing(domain,user_id,mode,effective,updated_at) VALUES(?,?,?,?,?)
		ON CONFLICT(domain) DO UPDATE SET user_id=excluded.user_id, mode=excluded.mode, effective=excluded.effective, updated_at=excluded.updated_at`,
		d, u.ID, in.Mode, eff, s.Now().Unix()); err != nil {
		return nil, err
	}
	s.audit(r, "email.routing", d, in.Mode+"->"+eff, true)
	return map[string]any{"domain": d, "mode": in.Mode, "effective": eff, "status": res.Status, "reason": res.Reason}, nil
}

// ---- GnuPG -----------------------------------------------------------------------------

func (s *Server) gpgList(w http.ResponseWriter, r *http.Request) (any, error) {
	var res rpc.GPGListResult
	if err := s.agentCall(r, rpc.MGPGList, rpc.GPGListParams{User: userOf(r).Username}, &res); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Server) gpgGenerate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.GPGGenerateParams
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.User = userOf(r).Username
	var res rpc.GPGOutput
	if err := s.agentCall(r, rpc.MGPGGenerate, in, &res); err != nil {
		s.audit(r, "gpg.generate", in.Email, nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "gpg.generate", in.Email, in.Algo, true)
	return s.gpgList(w, r)
}

func (s *Server) gpgImport(w http.ResponseWriter, r *http.Request) (any, error) {
	var in GPGImportReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	var res rpc.GPGOutput
	if err := s.agentCall(r, rpc.MGPGImport, rpc.GPGImportParams{User: userOf(r).Username, Armored: in.Armored}, &res); err != nil {
		s.audit(r, "gpg.import", "", nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "gpg.import", "", "", true)
	return s.gpgList(w, r)
}

func (s *Server) gpgExport(w http.ResponseWriter, r *http.Request) (any, error) {
	var res rpc.GPGOutput
	if err := s.agentCall(r, rpc.MGPGExport, rpc.GPGKeyRef{User: userOf(r).Username, Fingerprint: strings.ToUpper(chi.URLParam(r, "fpr"))}, &res); err != nil {
		return nil, err
	}
	return map[string]any{"armored": res.Armored}, nil
}

func (s *Server) gpgDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	f := strings.ToUpper(chi.URLParam(r, "fpr"))
	var res rpc.GPGOutput
	if err := s.agentCall(r, rpc.MGPGDelete, rpc.GPGKeyRef{User: userOf(r).Username, Fingerprint: f}, &res); err != nil {
		s.audit(r, "gpg.delete", f, nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "gpg.delete", f, "", true)
	return s.gpgList(w, r)
}

// ---- SSH keys -------------------------------------------------------------------------------

type rootKeysCtx struct{}

// rootKeys makes the handlers below work on the keys of root (administrators).
func rootKeys(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h(w, r.WithContext(context.WithValue(r.Context(), rootKeysCtx{}, true)))
	}
}

func keyMethod(r *http.Request, m string) string {
	if r.Context().Value(rootKeysCtx{}) != nil {
		return "system.root" + strings.Replace(m, "ssh.keys.", "keys.", 1) // ssh.keys.x -> system.rootkeys.x
	}
	return m
}

func keyOwner(r *http.Request) string {
	if r.Context().Value(rootKeysCtx{}) != nil {
		return "root"
	}
	return userOf(r).Username
}

func keyTarget(r *http.Request, name string) string {
	if r.Context().Value(rootKeysCtx{}) != nil {
		return "root: " + name
	}
	return name
}

func (s *Server) sshKeyList(w http.ResponseWriter, r *http.Request) (any, error) {
	var res rpc.SSHKeyListResult
	if err := s.agentCall(r, keyMethod(r, rpc.MSSHKeyList), rpc.SSHKeyListParams{User: keyOwner(r)}, &res); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Server) sshKeyImport(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.SSHKeyImportParams
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.User = keyOwner(r)
	var k rpc.SSHKey
	if err := s.agentCall(r, keyMethod(r, rpc.MSSHKeyImport), in, &k); err != nil {
		s.audit(r, "ssh_key.import", keyTarget(r, in.Name), nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "ssh_key.import", keyTarget(r, in.Name), k.Fingerprint, true)
	return k, nil
}

func (s *Server) sshKeyGenerate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.SSHKeyGenerateParams
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.User = keyOwner(r)
	var res rpc.SSHKeyGenerateResult
	if err := s.agentCall(r, keyMethod(r, rpc.MSSHKeyGenerate), in, &res); err != nil {
		s.audit(r, "ssh_key.generate", keyTarget(r, in.Name), nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "ssh_key.generate", keyTarget(r, in.Name), res.Key.Fingerprint, true)
	w.Header().Set("Cache-Control", "no-store")
	return res, nil
}

func (s *Server) sshKeyShow(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.SSHKeyShowParams
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.User, in.Name = keyOwner(r), chi.URLParam(r, "name")
	var res rpc.SSHKeyShowResult
	err := s.agentCall(r, keyMethod(r, rpc.MSSHKeyShow), in, &res)
	if err != nil {
		return nil, err
	}
	if in.Private {
		s.audit(r, "ssh_key.view", keyTarget(r, in.Name), "", true)
	}
	w.Header().Set("Cache-Control", "no-store")
	return res, nil
}

func (s *Server) sshKeyAuthorize(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSHAuthorizeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name := chi.URLParam(r, "name")
	if err := s.agentCall(r, keyMethod(r, rpc.MSSHKeyAuthorize), rpc.SSHKeyRef{User: keyOwner(r), Name: name, Authorize: in.Authorize}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "ssh_key.authorize", keyTarget(r, name), map[bool]string{true: "on", false: "off"}[in.Authorize], true)
	return s.sshKeyList(w, r)
}

func (s *Server) sshKeyDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	name := chi.URLParam(r, "name")
	if err := s.agentCall(r, keyMethod(r, rpc.MSSHKeyDelete), rpc.SSHKeyRef{User: keyOwner(r), Name: name}, nil); err != nil {
		s.audit(r, "ssh_key.delete", keyTarget(r, name), nsAgentCode(err), false)
		return nil, err
	}
	s.audit(r, "ssh_key.delete", keyTarget(r, name), "", true)
	return s.sshKeyList(w, r)
}
