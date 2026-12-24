// SPDX-License-Identifier: Apache-2.0

package api

// Notices to the administrator: what is told (each kind has an importance) and
// how (each way receives the kinds above its own level). The destinations are
// in Basic Server Setup.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/obsx"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/validate"
)

const setNotice, setNoticeRecv, setSysMail = "notice_", "notice_recv_", "sysmail_"

var (
	noticeLevels = []string{"disabled", "low", "medium", "high"}
	noticeRecvs  = []string{"none", "high", "medium", "all"} // all: low and above
	noticeWays   = []string{"email", "pager", "push", "post", "slack"}
	noticeRecvOf = map[string]string{"pager": "high"} // others: all
)

// serverNotices with the importance they start with. The alert rules of the
// monitoring (internal/obsx) belong to the list as well.
var serverNotices = map[string]string{
	"account_create": "low", "account_terminate": "medium", "account_suspend": "low", "account_unsuspend": "low", "account_package": "low",
	"account_quota": "medium", "account_bandwidth": "medium", "account_ip": "low", "autossl": "medium", "reseller": "low", "package": "disabled",
	"root_login": "disabled", "root_password": "high", "api_token": "medium", "service_recover": "high", "server_change": "medium", "updates": "low", "proc_killer": "high", "root_new_address": "high", "brute_user": "medium",
}

// noticeActions: entries of the audit log that are told.
var noticeActions = map[string]string{
	"account.create": "account_create", "account.terminate": "account_terminate", "account.suspend": "account_suspend", "account.unsuspend": "account_unsuspend",
	"account.package": "account_package", "account.modify": "account_package", "account.ip": "account_ip", "account.ip6": "account_ip",
	"reseller.add": "reseller", "reseller.remove": "reseller", "reseller.reset": "reseller", "reseller.limits": "reseller",
	"package.create": "package", "package.update": "package", "package.delete": "package",
	"server.root_password": "root_password", "db.root_password": "root_password", "account.token_create": "api_token",
	"service.recover": "service_recover", "server.hostname": "server_change", "settings.update": "server_change", "service.config": "server_change",
	"ip.add": "server_change", "ip.remove": "server_change", "ip.migrate": "server_change", "server.updates_apply": "updates",
}

var sevLevel = map[string]string{obsx.SevInfo: "low", obsx.SevWarning: "medium", obsx.SevCritical: "high"}

func (s *Server) mountNotices(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/contacts", "server", "Contact Manager: ways of contact and importance of each notice", nil, s.h(s.getContacts))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/contacts", "server", "Change what is told and how", ContactsReq{}, s.h(s.putContacts))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/contacts/{way}/test", "server", "Send a test notice", nil, s.h(s.testContact))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/system-mail", "server", "Where the mail of system users goes", nil, s.h(s.getSystemMail))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/system-mail/{user}", "server", "Forward the mail of a system user", SystemMailReq{}, s.h(s.putSystemMail))
}

// ---- destinations ------------------------------------------------------------------------

func validNoticeSecret(way, v string) bool {
	if len(v) > 2000 || strings.ContainsAny(v, "\x00") {
		return false
	}
	if way == "push" {
		return len(v) >= 10 && len(v) <= 200 && !strings.ContainsAny(v, " \r\n\t")
	}
	l := addressList(v)
	return len(l) <= 5 && !slices.ContainsFunc(l, func(x string) bool {
		if way == "slack" {
			return !validSecretFor("slack", x)
		}
		p, err := url.Parse(x)
		return err != nil || p.Host == "" || p.Scheme != "https" && p.Scheme != "http"
	})
}

// noticeSecret: tokens and addresses with tokens live in the secret store.
func (s *Server) noticeSecret(ctx context.Context, way string) (string, error) {
	st, ok := s.secretsUsable()
	if !ok {
		return "", errSecretsUnavailable
	}
	b, err := st.Get(ctx, "notice/"+way)
	return string(b), err
}

func (s *Server) setNoticeSecret(ctx context.Context, way, v string) error {
	st, ok := s.secretsUsable()
	if !ok {
		return errSecretsUnavailable
	}
	if v == "" {
		if old, err := st.Get(ctx, "notice/"+way); err != nil || len(old) == 0 {
			return nil
		}
		return st.Delete(ctx, "notice/"+way)
	}
	return st.Put(ctx, "notice/"+way, []byte(v))
}

// noticeDest is where a way leads; "" = nowhere.
func (s *Server) noticeDest(ctx context.Context, way string) string {
	switch way {
	case "email", "pager":
		return s.Store.Get("contact_"+way, "")
	}
	v, _ := s.noticeSecret(ctx, way)
	return v
}

func (s *Server) noticeRecv(way string) string {
	def := noticeRecvOf[way]
	if def == "" {
		def = "all"
	}
	if v := s.Store.Get(setNoticeRecv+way, def); slices.Contains(noticeRecvs, v) {
		return v
	}
	return def
}

func (s *Server) noticeLevel(kind string) string {
	if v := s.Store.Get(setNotice+kind, serverNotices[kind]); slices.Contains(noticeLevels, v) {
		return v
	}
	return serverNotices[kind]
}

// ---- sending -------------------------------------------------------------------------------

// noticeServer tells the administrator.
func (s *Server) noticeServer(ctx context.Context, kind, subject, text string) {
	s.noticeSend(ctx, s.noticeLevel(kind), subject, text)
}

func (s *Server) noticeSend(ctx context.Context, level, subject, text string) {
	n := slices.Index(noticeLevels, level)
	if n < 1 {
		return
	}
	subject = "[" + s.Cfg.Hostname + "] " + subject
	for _, way := range noticeWays {
		if r := slices.Index(noticeRecvs, s.noticeRecv(way)); r == 0 || n < 4-r {
			continue
		}
		if err := s.noticeBy(ctx, way, subject, text); err != nil && !errors.Is(err, errNoDest) {
			s.Log.Warn("notice", "way", way, "err", err)
		}
	}
}

var errNoDest = errors.New("no destination")

func (s *Server) noticeBy(ctx context.Context, way, subject, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dest := s.noticeDest(ctx, way)
	if dest == "" {
		return errNoDest
	}
	var errs []error
	switch way {
	case "email":
		for _, a := range addressList(dest) {
			errs = append(errs, s.panelMail(a, subject, text+"\n\nServer: "+s.Cfg.Hostname+"\nChoose the notices: Server Contacts, Contact Manager.\n"))
		}
	case "pager":
		for _, a := range addressList(dest) {
			errs = append(errs, s.panelMail(a, subject, subject+"\n"))
		}
	case "push":
		errs = append(errs, s.sendPush(ctx, dest, subject, text))
	case "post":
		for _, x := range addressList(dest) {
			u, err := url.Parse(x)
			if err != nil {
				errs = append(errs, errors.New("invalid address"))
				continue
			}
			v := u.Query()
			v.Set("hostname", s.Cfg.Hostname)
			v.Set("subject", subject)
			v.Set("body", text)
			u.RawQuery = ""
			errs = append(errs, s.noticePost(ctx, u.String(), "application/x-www-form-urlencoded", v.Encode()))
		}
	case "slack":
		for _, x := range addressList(dest) {
			errs = append(errs, s.noticePost(ctx, x, "application/json", mustJSON(map[string]string{"text": "*" + subject + "*\n" + trunc(text, 3000)})))
		}
	}
	return errors.Join(errs...)
}

// noticePost never puts the address into the error: it may hold a token.
func (s *Server) noticePost(ctx context.Context, u, ctype, body string) error {
	code, err := obsxPost(s, ctx, u, ctype, []byte(body))
	if err != nil {
		return errors.New("the address cannot be reached")
	}
	if code < 200 || code > 299 {
		return fmt.Errorf("the address answered %d", code)
	}
	return nil
}

// noticeAudit tells what the log just wrote down.
func (s *Server) noticeAudit(ctx context.Context, actor, ip, action, target, detail string) {
	kind := noticeActions[action]
	if action == "auth.login" && actor == rootUser {
		kind = "root_login"
	}
	if kind == "" || s.noticeLevel(kind) == "disabled" || !slices.ContainsFunc(noticeWays, func(w string) bool { return s.noticeDest(ctx, w) != "" }) {
		return
	}
	text := "What:  " + noticeText[kind] + " (" + action + ")\nWhich: " + target + "\nBy:    " + actor
	if ip != "" {
		text += " from " + ip
	}
	if detail != "" {
		text += "\nMore:  " + trunc(detail, 500)
	}
	go s.noticeServer(context.WithoutCancel(ctx), kind, strings.TrimSpace(noticeText[kind]+" "+target), text)
}

var noticeText = map[string]string{
	"account_create": "Account created:", "account_terminate": "Account terminated:", "account_suspend": "Account suspended:", "account_unsuspend": "Account unsuspended:",
	"account_package": "Account changed:", "account_ip": "Address of an account changed:", "reseller": "Reseller changed:", "package": "Package changed:",
	"root_login": "root logged in", "root_password": "Password of root changed", "api_token": "API token created:", "service_recover": "Service was down and is started again:",
	"server_change": "Server settings changed", "updates": "Updates are being installed",
}

// ---- Contact Manager ---------------------------------------------------------------------------

type ContactsReq struct {
	Receives map[string]string `json:"receives,omitempty"` // way -> all | medium | high | none
	Alerts   map[string]string `json:"alerts,omitempty"`   // kind -> disabled | low | medium | high
}

func (s *Server) getContacts(_ http.ResponseWriter, r *http.Request) (any, error) {
	type way struct {
		Way         string `json:"way"`
		Receives    string `json:"receives"`
		Destination string `json:"destination"` // addresses; tokens are never shown
		Set         bool   `json:"set"`
	}
	type alert struct {
		Kind       string `json:"kind"`
		Importance string `json:"importance"`
		Default    string `json:"default"`
		Rule       bool   `json:"rule"` // an alert rule of the monitoring
	}
	ways, alerts := []way{}, []alert{}
	for _, w := range noticeWays {
		d := s.noticeDest(r.Context(), w)
		x := way{Way: w, Receives: s.noticeRecv(w), Set: d != ""}
		if w == "email" || w == "pager" {
			x.Destination = strings.Join(addressList(d), ", ")
		}
		ways = append(ways, x)
	}
	for k, def := range serverNotices {
		alerts = append(alerts, alert{Kind: k, Importance: s.noticeLevel(k), Default: def})
	}
	def := map[string]string{}
	for _, x := range obsx.DefaultRules() {
		def[x.ID] = sevLevel[x.Severity]
	}
	for _, x := range s.obsxRules(r.Context()) {
		l := sevLevel[x.Severity]
		if !x.Enabled {
			l = "disabled"
		}
		alerts = append(alerts, alert{Kind: x.ID, Importance: l, Default: def[x.ID], Rule: true})
	}
	slices.SortFunc(alerts, func(a, b alert) int { return strings.Compare(a.Kind, b.Kind) })
	return map[string]any{"ways": ways, "alerts": alerts}, nil
}

func (s *Server) putContacts(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ContactsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	keys, clean := []string{}, map[string]string{}
	for k, v := range in.Receives {
		if !slices.Contains(noticeWays, k) || !slices.Contains(noticeRecvs, v) {
			return nil, badField("invalid_setting", k)
		}
		keys, clean[setNoticeRecv+k] = append(keys, setNoticeRecv+k), v
	}
	rules := map[string]obsx.Rule{}
	for k, v := range in.Alerts {
		if !slices.Contains(noticeLevels, v) {
			return nil, badField("invalid_setting", k)
		}
		if _, ok := serverNotices[k]; ok {
			keys, clean[setNotice+k] = append(keys, setNotice+k), v
			continue
		}
		rule, ok := s.obsxRule(ctx, k)
		if !ok {
			return nil, badField("unknown_setting", k)
		}
		rule.Enabled = v != "disabled"
		for sev, l := range sevLevel {
			if l == v {
				rule.Severity = sev
			}
		}
		rules[k] = rule
	}
	if err := s.setAll(keys, clean); err != nil {
		return nil, err
	}
	for _, x := range rules {
		if err := s.obsxSaveRule(ctx, x); err != nil {
			return nil, err
		}
	}
	s.audit(r, "server.contacts", "", "", true)
	return s.getContacts(w, r)
}

func (s *Server) testContact(_ http.ResponseWriter, r *http.Request) (any, error) {
	way := chi.URLParam(r, "way")
	if !slices.Contains(noticeWays, way) {
		return nil, notFound()
	}
	err := s.noticeBy(r.Context(), way, "["+s.Cfg.Hostname+"] Test notice", "This is a test. Notices of this server reach you here.")
	if errors.Is(err, errNoDest) {
		return nil, conflict("no_notice_target")
	}
	s.audit(r, "server.contact_test", way, "", err == nil)
	if err != nil {
		return nil, &apiError{Status: 502, Code: "notice_failed", Message: err.Error()}
	}
	return map[string]any{"ok": true}, nil
}

// ---- mail of system users --------------------------------------------------------------------------

var sysMailUsers = []string{"root", "nobody", "xpanel"}

type SystemMailReq struct {
	To string `json:"to"` // addresses, separated by commas
}

func (s *Server) getSystemMail(http.ResponseWriter, *http.Request) (any, error) {
	out := []map[string]string{}
	for _, u := range sysMailUsers {
		to := s.Store.Get(setSysMail+u, "")
		if to == "" && u == "root" {
			to = s.Store.Get("contact_email", "")
		}
		out = append(out, map[string]string{"user": u, "to": strings.Join(addressList(to), ", ")})
	}
	return map[string]any{"users": out}, nil
}

func (s *Server) putSystemMail(w http.ResponseWriter, r *http.Request) (any, error) {
	u := chi.URLParam(r, "user")
	var in SystemMailReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains(sysMailUsers, u) {
		return nil, notFound()
	}
	l := addressList(in.To)
	if len(l) > 10 || slices.ContainsFunc(l, func(a string) bool { return validate.Email(a) != nil }) || len(l) == 0 && u == "root" {
		return nil, badField("invalid_email", "to")
	}
	if err := s.agentCall(r, rpc.MMailRootAlias, rpc.RootAlias{User: u, To: l}, nil); err != nil {
		return nil, err
	}
	if err := s.Store.Set(setSysMail+u, strings.Join(l, ", ")); err != nil {
		return nil, err
	}
	s.audit(r, "server.system_mail", u, strings.Join(l, " "), true)
	return s.getSystemMail(w, r)
}
