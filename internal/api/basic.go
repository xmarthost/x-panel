// SPDX-License-Identifier: Apache-2.0

package api

// Basic Server Setup: contacts of the server, addresses, homes, DNS defaults.

import (
	"context"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/validate"
)

type SettingsReq struct {
	DefaultLang  *string `json:"default_lang,omitempty"`
	DefaultPHP   *string `json:"default_php,omitempty"`
	Nameservers  *string `json:"nameservers,omitempty"`
	ServerIP     *string `json:"server_ip,omitempty"`
	SharedIP6    *string `json:"shared_ip6,omitempty"` // "" = the first free one
	NetDev       *string `json:"net_dev,omitempty"`    // "" = the interface of the main address
	HomeBase     *string `json:"home_base,omitempty"`
	HomeExtra    *string `json:"home_extra,omitempty"` // 1 = also /home2, /home3 ...: the one with the most free space
	ZoneTTL      *string `json:"zone_ttl,omitempty"`
	NSTTL        *string `json:"ns_ttl,omitempty"`
	ACMEEmail    *string `json:"acme_email,omitempty"`
	ContactEmail *string `json:"contact_email,omitempty"` // one or more, separated by commas
	ContactName  *string `json:"contact_name,omitempty"`  // sender name of notices
	ContactReply *string `json:"contact_reply,omitempty"` // Reply-To of notices
	ContactPager *string `json:"contact_pager,omitempty"` // addresses that get the subject only
	// write-only; "" removes it
	PushToken *string `json:"push_token,omitempty"`
	PostURLs  *string `json:"post_urls,omitempty"`
	SlackURLs *string `json:"slack_urls,omitempty"`
}

var settingDefaults = map[string]string{"default_lang": "en", "default_php": "8.3", "nameservers": "", "server_ip": "", "shared_ip6": "", "net_dev": "",
	"home_base": "", "home_extra": "1", "zone_ttl": "14400", "ns_ttl": "86400", "acme_email": "", "contact_email": "", "contact_name": "", "contact_reply": "", "contact_pager": ""}

func (s *Server) mountBasic(r chi.Router) {
	s.opPerm(r, rbac.NetworkRead, "GET", "/admin/host-address", "dns", "Addresses a host name has now (?host=)", nil, s.h(s.getHostAddress))
	s.opPerm(r, rbac.NetworkWrite, "POST", "/admin/host-address", "dns", "Set the A and AAAA record of a nameserver of this server", HostAddressReq{}, s.h(s.postHostAddress))
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	out := map[string]any{}
	for k, def := range settingDefaults {
		out[k] = s.Store.Get(k, def)
		if out[k] == "" {
			out[k] = def
		}
	}
	if out["server_ip"] == "" {
		out["server_ip"] = s.serverIP()
	}
	if out["nameservers"] == "" {
		out["nameservers_suggested"] = strings.Join(s.nameservers(), " ")
	}
	for _, t := range []string{"push", "post", "slack"} {
		v, _ := s.noticeSecret(ctx, t)
		out[t+"_set"] = v != ""
	}
	var nets rpc.NetIPsResult
	devs := []string{}
	if err := s.Agent.Call(ctx, rpc.MNetIPs, struct{}{}, &nets); err == nil {
		for _, i := range nets.Interfaces {
			if i.Name != "lo" {
				devs = append(devs, i.Name)
			}
		}
	}
	out["devices"] = devs
	if _, dev, err := s.poolOf(ctx); err == nil {
		out["device_now"] = dev
	}
	homes := []string{}
	for _, p := range s.homesOf(ctx) {
		homes = append(homes, p.Path)
	}
	out["homes"] = homes
	return out, nil
}

// addressList splits "a@x.test, b@y.test".
func addressList(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\r' || r == '\t' })
}

func checkAddresses(v string) bool {
	l := addressList(v)
	return len(l) <= 10 && !slices.ContainsFunc(l, func(a string) bool { return validate.Email(a) != nil })
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SettingsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	ttl := func(v string) bool { n, err := strconv.Atoi(v); return err == nil && n >= 60 && n <= 604800 }
	is := func(f func(string) error) func(string) bool { return func(v string) bool { return f(v) == nil } }
	keys, clean := []string{}, map[string]string{}
	var fail error
	set := func(k string, v *string, good func(string) bool) {
		if v == nil || fail != nil {
			return
		}
		val := strings.TrimSpace(*v)
		if val != "" && !good(val) {
			fail = badField("invalid_setting", k)
			return
		}
		keys, clean[k] = append(keys, k), val
	}
	set("default_lang", in.DefaultLang, is(validate.Lang))
	set("default_php", in.DefaultPHP, is(validate.PHPVersion))
	set("nameservers", in.Nameservers, func(v string) bool {
		return !slices.ContainsFunc(strings.Fields(v), func(n string) bool { return validate.Domain(n) != nil })
	})
	set("server_ip", in.ServerIP, func(v string) bool { return validate.RecordContent("A", v) == nil })
	set("shared_ip6", in.SharedIP6, func(v string) bool {
		list, _, err := s.poolOf(ctx)
		return err == nil && slices.ContainsFunc(list, func(p *poolIP) bool { return p.IP == v && strings.Contains(v, ":") })
	})
	set("net_dev", in.NetDev, func(v string) bool {
		var nets rpc.NetIPsResult
		return s.Agent.Call(ctx, rpc.MNetIPs, struct{}{}, &nets) == nil && slices.ContainsFunc(nets.Interfaces, func(i rpc.NetIface) bool { return i.Name == v && v != "lo" })
	})
	set("home_base", in.HomeBase, func(v string) bool {
		return slices.ContainsFunc(s.homesOf(ctx), func(p rpc.HomePartition) bool { return p.Path == v })
	})
	set("home_extra", in.HomeExtra, func(v string) bool { return v == "0" || v == "1" })
	set("zone_ttl", in.ZoneTTL, ttl)
	set("ns_ttl", in.NSTTL, ttl)
	set("acme_email", in.ACMEEmail, is(validate.Email))
	set("contact_email", in.ContactEmail, checkAddresses)
	set("contact_name", in.ContactName, func(v string) bool { return len(v) <= 100 && !strings.ContainsAny(v, "\r\n<>\"\x00") })
	set("contact_reply", in.ContactReply, is(validate.Email))
	set("contact_pager", in.ContactPager, checkAddresses)
	if fail != nil {
		return nil, fail
	}
	for _, x := range []struct {
		t, field string
		v        *string
	}{{"push", "push_token", in.PushToken}, {"post", "post_urls", in.PostURLs}, {"slack", "slack_urls", in.SlackURLs}} {
		if x.v != nil {
			*x.v = strings.TrimSpace(*x.v)
			if *x.v != "" && !validNoticeSecret(x.t, *x.v) {
				return nil, badField("invalid_notice_target", x.field)
			}
		}
	}
	for t, v := range map[string]*string{"push": in.PushToken, "post": in.PostURLs, "slack": in.SlackURLs} {
		if v != nil {
			if err := s.setNoticeSecret(ctx, t, *v); err != nil {
				return nil, err
			}
		}
	}
	if err := s.setAll(keys, clean); err != nil {
		return nil, err
	}
	s.audit(r, "settings.update", "", strings.Join(keys, " "), true)
	warnings := []Warning{}
	if l := addressList(clean["contact_email"]); len(l) > 0 && s.Store.Get("feature_mail", "1") == "1" && s.Store.Get(setSysMail+"root", "") == "" {
		// root's mail (cron, fail2ban) follows the contact address
		if err := s.agentCall(r, rpc.MMailRootAlias, rpc.RootAlias{User: "root", To: l}, nil); err != nil {
			warnings = append(warnings, warn(WarnRootAliasUpdateFailed, "mail", agentCode(err)))
		}
	}
	if in.ServerIP != nil || in.Nameservers != nil || in.DefaultPHP != nil {
		// existing zones and sites are not written again automatically
		warnings = append(warnings, warn(WarnExistingNotUpdated, "settings", ""))
	}
	return map[string]any{"ok": true, "warnings": warnings}, nil
}

// ---- homes of new accounts -----------------------------------------------------------

func (s *Server) homesOf(ctx context.Context) []rpc.HomePartition {
	var res rpc.HomePartitionsResult
	if err := s.Agent.Call(ctx, rpc.MHomePartitions, struct{}{}, &res); err != nil {
		s.Log.Warn("home partitions", "err", err)
	}
	return res.Partitions
}

// newHome is the partition of a new account; "" leaves it to the agent.
func (s *Server) newHome(ctx context.Context) string {
	base, extra := s.Store.Get("home_base", ""), s.Store.Get("home_extra", "1") == "1"
	parts := s.homesOf(ctx)
	if len(parts) < 2 {
		return ""
	}
	if base != "" && !slices.ContainsFunc(parts, func(p rpc.HomePartition) bool { return p.Path == base }) {
		base = "" // no longer mounted
	}
	if !extra {
		return base
	}
	return slices.MaxFunc(parts, func(a, b rpc.HomePartition) int { return int(min(1, max(-1, a.FreeBytes-b.FreeBytes))) }).Path
}

// ---- time to live ----------------------------------------------------------------------

func (s *Server) newTTL() int { return s.settingInt("zone_ttl", 14400) }

func (s *Server) withTTL(text string) string {
	return strings.NewReplacer("{ttl}", strconv.Itoa(s.newTTL()), "{nsttl}", strconv.Itoa(s.settingInt("ns_ttl", 86400))).Replace(text)
}

// ---- addresses of the nameservers ---------------------------------------------------------

type HostAddressReq struct {
	Host string `json:"host"`
	IP   string `json:"ip"`
	IP6  string `json:"ip6,omitempty"`
}

func (s *Server) getHostAddress(_ http.ResponseWriter, r *http.Request) (any, error) {
	h := strings.ToLower(r.URL.Query().Get("host"))
	if validate.Domain(h) != nil {
		return nil, badField("invalid_domain", "host")
	}
	return map[string]any{"host": h, "zone": s.hostZone(r.Context(), h), "resolves": lookupAddrs(r.Context(), h)}, nil
}

func (s *Server) postHostAddress(w http.ResponseWriter, r *http.Request) (any, error) {
	var in HostAddressReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(in.Host), "."))
	if validate.Domain(in.Host) != nil {
		return nil, badField("invalid_domain", "host")
	}
	a, err := netip.ParseAddr(strings.TrimSpace(in.IP))
	if err != nil || !a.Is4() {
		return nil, badField("invalid_ipv4", "ip")
	}
	var b netip.Addr
	if in.IP6 = strings.TrimSpace(in.IP6); in.IP6 != "" {
		if b, err = netip.ParseAddr(in.IP6); err != nil || !b.Is6() || b.Is4In6() {
			return nil, badField("invalid_ipv6", "ip6")
		}
	}
	ctx := r.Context()
	if s.hostZone(ctx, in.Host) == "" {
		if err := s.createServerZone(ctx, tplSimple, in.Host, a.String()); err != nil {
			return nil, err
		}
	}
	z := s.hostZone(ctx, in.Host)
	_, owner, err := s.zoneOwner(ctx, z)
	if err != nil {
		return nil, err
	}
	for typ, ip := range map[string]netip.Addr{"A": a, "AAAA": b} {
		if ip.IsValid() {
			if err := s.agentCall(r, rpc.MDNSRRSetReplace, rpc.RRSet{Owner: owner, Zone: z, Name: in.Host, Type: typ, TTL: s.newTTL(), Records: []string{ip.String()}}, nil); err != nil {
				return nil, err
			}
		}
	}
	s.audit(r, "dns.host_address", in.Host, strings.TrimSpace(in.IP+" "+in.IP6), true)
	return map[string]any{"host": in.Host, "zone": z}, nil
}
