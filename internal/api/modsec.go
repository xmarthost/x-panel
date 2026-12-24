// SPDX-License-Identifier: Apache-2.0

package api

// ModSecurity for the whole server: settings, hits, own rules and vendors.
// Rule sets are fetched and checked here, without root; the agent checks them
// again, tests the configuration and only then lets Apache read it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/modsec"
	"github.com/xmarthost/x-panel/internal/netsec"
	"github.com/xmarthost/x-panel/internal/rbac"
)

var modsecMu sync.Mutex // one change at a time: every change reads the state first

type ModSecConfigReq struct {
	Engine  string `json:"engine"`
	Audit   string `json:"audit"`
	Plain   bool   `json:"plain"`
	HTTPBL  string `json:"httpbl"`
	PCRE    int    `json:"pcre"`
	PCRERec int    `json:"pcre_rec"`
}

type ModSecRuleReq struct {
	Text string `json:"text"`
	On   bool   `json:"on"`
}

type ModSecOnReq struct {
	On bool `json:"on"`
}

type ModSecURLReq struct {
	URL string `json:"url"`
}

type ModSecVendorReq struct {
	On      bool     `json:"on"`
	Updates bool     `json:"updates"`
	Off     []string `json:"off"`
}

func (s *Server) mountModSec(r chi.Router) {
	const tg = "admin-security"
	rd := func(p, d string, f func(http.ResponseWriter, *http.Request) (any, error)) {
		s.opPerm(r, rbac.WAFRead, "GET", "/admin/modsec"+p, tg, d, nil, s.h(f))
	}
	wr := func(m, p, d string, in any, f func(http.ResponseWriter, *http.Request) (any, error)) {
		s.opPerm(r, rbac.WAFWrite, m, "/admin/modsec"+p, tg, d, in, s.h(f))
	}
	rd("", "ModSecurity settings, own rules and vendors", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.modsecGet(r.Context()) })
	rd("/hits", "Newest hits of the audit log", s.modsecHits)
	rd("/rules", "Rules of the vendors", s.modsecRules)
	wr("PUT", "/config", "Set the server-wide ModSecurity settings", ModSecConfigReq{}, s.modsecConfig)
	wr("POST", "/rules", "Add an own rule", ModSecRuleReq{}, s.modsecRuleAdd)
	wr("PUT", "/rules/{id}", "Change an own rule", ModSecRuleReq{}, s.modsecRulePut)
	wr("DELETE", "/rules/{id}", "Delete an own rule", nil, s.modsecRuleDel)
	wr("PUT", "/vendor-rules/{id}", "Switch a rule of a vendor on or off", ModSecOnReq{}, s.modsecVendorRule)
	wr("POST", "/vendors/check", "Read the description of a rule set", ModSecURLReq{}, s.modsecVendorCheck)
	wr("POST", "/vendors", "Install a rule set", ModSecURLReq{}, s.modsecVendorAdd)
	wr("PUT", "/vendors/{vendor}", "Switch a vendor, its updates or single files", ModSecVendorReq{}, s.modsecVendorPut)
	wr("POST", "/vendors/{vendor}/update", "Install the newest rules of a vendor", nil, s.modsecVendorUpdate)
	wr("DELETE", "/vendors/{vendor}", "Remove a vendor and its rules", nil, s.modsecVendorDel)
}

func (s *Server) modsecGet(ctx context.Context) (rpc.ModSec, error) {
	var g rpc.ModSec
	err := s.Agent.Call(ctx, rpc.MModSecGet, rpc.Empty{}, &g)
	return g, err
}

// modsecEdit changes the state with fn and writes it.
func (s *Server) modsecEdit(r *http.Request, target string, fn func(*modsec.State) error) (any, error) {
	modsecMu.Lock()
	defer modsecMu.Unlock()
	g, err := s.modsecGet(r.Context())
	if err != nil {
		return nil, err
	}
	if !g.Available {
		return nil, conflict("modsec_unavailable")
	}
	if err := fn(&g.State); err != nil {
		return nil, err
	}
	if err := g.State.Clean(); err != nil {
		return nil, badMsg("modsec_invalid", err.Error())
	}
	var out rpc.ModSec
	err = s.Agent.Call(r.Context(), rpc.MModSecSet, g.State, &out)
	s.audit(r, "modsec.change", target, "", err == nil)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) modsecConfig(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecConfigReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	out, err := s.modsecEdit(r, "settings", func(st *modsec.State) error {
		st.Engine, st.Audit, st.Plain, st.HTTPBL, st.PCRE, st.PCRERec = in.Engine, in.Audit, in.Plain, strings.TrimSpace(in.HTTPBL), in.PCRE, in.PCRERec
		return nil
	})
	if err == nil && in.Engine != "Off" && s.Store.Get("modsec_off_kept", "") == "" {
		// sites that were switched off while the server default was Off had no file of their own
		rows, qerr := s.Store.R.QueryContext(r.Context(), `SELECT domain,version FROM waf_domains WHERE mode='off'`)
		if qerr != nil {
			return nil, qerr
		}
		vers := map[string]int64{}
		for rows.Next() {
			var d string
			var v int64
			if qerr = rows.Scan(&d, &v); qerr != nil {
				break
			}
			vers[d] = v
		}
		_ = rows.Close()
		if qerr = errors.Join(qerr, rows.Err()); qerr != nil {
			return nil, qerr
		}
		for d, v := range vers {
			var res rpc.NetsecWafApplyResult
			if err := s.Agent.Call(r.Context(), rpc.MNetsecWafApply, rpc.NetsecWafApplyParams{Config: netsec.WAFConfig{Domain: d, Mode: netsec.WAFOff, Exclusions: []int{}}, Version: v, Vhost: s.wafVhost(r.Context(), d)}, &res); err != nil {
				return nil, err
			}
		}
		_ = s.Store.Set("modsec_off_kept", "1")
	}
	return out, err
}

func (s *Server) modsecHits(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.ModSecHitsResult
	err := s.Agent.Call(r.Context(), rpc.MModSecHits, rpc.ModSecHitsParams{Limit: 2000}, &out)
	return out, err
}

func (s *Server) modsecRules(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.ModSecRulesResult
	err := s.Agent.Call(r.Context(), rpc.MModSecRules, rpc.Empty{}, &out)
	return out, err
}

func (s *Server) modsecRuleAdd(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecRuleReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	id, err := modsec.RuleID(in.Text)
	if err != nil {
		return nil, badMsg("modsec_invalid", err.Error())
	}
	return s.modsecEdit(r, itoa64(int64(id)), func(st *modsec.State) error {
		if slices.ContainsFunc(st.Rules, func(x modsec.Rule) bool { return x.ID == id }) {
			return conflict("modsec_rule_exists")
		}
		st.Rules = append(st.Rules, modsec.Rule{ID: id, Text: in.Text, On: in.On})
		return nil
	})
}

func (s *Server) modsecRulePut(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecRuleReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	id := int(idParam(r, "id"))
	nid, err := modsec.RuleID(in.Text)
	if err != nil {
		return nil, badMsg("modsec_invalid", err.Error())
	}
	return s.modsecEdit(r, itoa64(int64(id)), func(st *modsec.State) error {
		i := slices.IndexFunc(st.Rules, func(x modsec.Rule) bool { return x.ID == id })
		if i < 0 {
			return notFound()
		}
		if nid != id && slices.ContainsFunc(st.Rules, func(x modsec.Rule) bool { return x.ID == nid }) {
			return conflict("modsec_rule_exists")
		}
		st.Rules[i] = modsec.Rule{ID: nid, Text: in.Text, On: in.On}
		return nil
	})
}

func (s *Server) modsecRuleDel(_ http.ResponseWriter, r *http.Request) (any, error) {
	id := int(idParam(r, "id"))
	return s.modsecEdit(r, itoa64(int64(id)), func(st *modsec.State) error {
		n := len(st.Rules)
		if st.Rules = slices.DeleteFunc(st.Rules, func(x modsec.Rule) bool { return x.ID == id }); len(st.Rules) == n {
			return notFound()
		}
		return nil
	})
}

func (s *Server) modsecVendorRule(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecOnReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	id := int(idParam(r, "id"))
	return s.modsecEdit(r, itoa64(int64(id)), func(st *modsec.State) error {
		st.Disabled = slices.DeleteFunc(st.Disabled, func(x int) bool { return x == id })
		if !in.On {
			st.Disabled = append(st.Disabled, id)
		}
		return nil
	})
}

// publicClient refuses private targets at connect time.
func publicClient(limit time.Duration, private bool) *http.Client {
	d := &net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if !private && blockedIP(net.ParseIP(host)) {
			return errBlockedTarget
		}
		return nil
	}}
	return &http.Client{Timeout: limit, Transport: &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 15 * time.Second, DisableKeepAlives: true}}
}

// modsecFetch loads a public address; private targets are refused at connect time, redirects included.
var modsecFetch = func(ctx context.Context, raw string, limit int64) ([]byte, error) {
	c := publicClient(2*time.Minute, false)
	c.CheckRedirect = func(q *http.Request, via []*http.Request) error {
		if len(via) > 4 || via[0].URL.Scheme == "https" && q.URL.Scheme != "https" {
			return errors.New("redirect refused")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "xPanel")
	res, err := c.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("the file is too large")
	}
	return b, err
}

func (s *Server) modsecMeta(ctx context.Context, raw string) (modsec.Meta, rpc.ModSec, error) {
	g, err := s.modsecGet(ctx)
	if err != nil {
		return modsec.Meta{}, g, err
	}
	if !g.Available {
		return modsec.Meta{}, g, conflict("modsec_unavailable")
	}
	id, err := modsec.MetaID(raw)
	if err != nil {
		return modsec.Meta{}, g, badMsg("invalid_vendor_url", err.Error())
	}
	b, err := modsecFetch(ctx, raw, 1<<20)
	if err != nil {
		return modsec.Meta{}, g, badMsg("vendor_fetch_failed", err.Error())
	}
	m, err := modsec.ParseMeta(id, string(b), g.Version)
	if err != nil {
		return m, g, badMsg("invalid_vendor", err.Error())
	}
	return m, g, nil
}

func (s *Server) modsecVendorCheck(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecURLReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, g, err := s.modsecMeta(r.Context(), strings.TrimSpace(in.URL))
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": m.ID, "name": m.Name, "desc": m.Desc, "site": m.Site, "dist": m.Dist, "installed": g.State.Vendor(m.ID) != nil}, nil
}

// modsecInstall fetches a rule set. An installed vendor keeps its switches.
func (s *Server) modsecInstall(ctx context.Context, raw string, update bool) (rpc.ModSec, string, error) {
	modsecMu.Lock()
	defer modsecMu.Unlock()
	m, g, err := s.modsecMeta(ctx, raw)
	if err != nil {
		return g, "", err
	}
	v := modsec.Vendor{ID: m.ID, On: true, Updates: true, Off: []string{}}
	if old := g.State.Vendor(m.ID); old != nil {
		if !update {
			return g, "", conflict("vendor_exists")
		}
		if old.Dist == m.Dist {
			return g, m.Dist, nil
		}
		v = *old
	} else if update {
		return g, "", notFound()
	}
	v.Name, v.Desc, v.Site, v.Meta, v.Dist = m.Name, m.Desc, m.Site, raw, m.Dist
	b, err := modsecFetch(ctx, m.URL, modsec.MaxTotal)
	if err != nil {
		return g, "", badMsg("vendor_fetch_failed", err.Error())
	}
	files, err := m.Unpack(b)
	if err != nil {
		return g, "", badMsg("invalid_vendor", err.Error())
	}
	var out rpc.ModSec
	err = s.Agent.Call(ctx, rpc.MModSecVendor, rpc.ModSecVendorParams{Vendor: v, Files: files}, &out)
	return out, m.Dist, err
}

func (s *Server) modsecVendorAdd(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecURLReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	out, dist, err := s.modsecInstall(r.Context(), strings.TrimSpace(in.URL), false)
	s.audit(r, "modsec.vendor", trunc(in.URL, 200), dist, err == nil)
	return out, err
}

func (s *Server) modsecVendorUpdate(_ http.ResponseWriter, r *http.Request) (any, error) {
	g, err := s.modsecGet(r.Context())
	if err != nil {
		return nil, err
	}
	v := g.State.Vendor(chi.URLParam(r, "vendor"))
	if v == nil || v.Meta == "" {
		return nil, notFound()
	}
	out, dist, err := s.modsecInstall(r.Context(), v.Meta, true)
	s.audit(r, "modsec.vendor", v.ID, dist, err == nil)
	return out, err
}

func (s *Server) modsecVendorPut(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ModSecVendorReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	id := chi.URLParam(r, "vendor")
	return s.modsecEdit(r, trunc(id, 60), func(st *modsec.State) error {
		v := st.Vendor(id)
		if v == nil {
			return notFound()
		}
		v.On, v.Updates, v.Off = in.On, in.Updates && v.Meta != "", append([]string{}, in.Off...)
		return nil
	})
}

func (s *Server) modsecVendorDel(_ http.ResponseWriter, r *http.Request) (any, error) {
	modsecMu.Lock()
	defer modsecMu.Unlock()
	g, err := s.modsecGet(r.Context())
	if err != nil {
		return nil, err
	}
	v := g.State.Vendor(chi.URLParam(r, "vendor"))
	if v == nil || v.ID == modsec.CRS {
		return nil, notFound()
	}
	var out rpc.ModSec
	err = s.Agent.Call(r.Context(), rpc.MModSecVendor, rpc.ModSecVendorParams{Vendor: *v}, &out)
	s.audit(r, "modsec.vendor", v.ID, "removed", err == nil)
	return out, err
}

// modsecTick installs new rules of vendors with updates on, once a day.
func (s *Server) modsecTick(ctx context.Context, now time.Time) {
	day := now.Format("2006-01-02")
	if now.Hour() != 4 || s.Store.Get("modsec_update_day", "") == day {
		return
	}
	_ = s.Store.Set("modsec_update_day", day)
	g, err := s.modsecGet(ctx)
	if err != nil || !g.Available {
		return
	}
	for _, v := range g.State.Vendors {
		if v.Updates && v.Meta != "" {
			if _, dist, err := s.modsecInstall(ctx, v.Meta, true); err != nil {
				s.Log.Warn("rule set update", "vendor", v.ID, "err", err)
			} else if dist != v.Dist {
				s.auditSystem("modsec.vendor", v.ID, dist, true)
			}
		}
	}
}

// wafDefault is the mode of a site without an own choice.
func wafDefault(st rpc.NetsecWafStatusResult) string {
	switch st.Engine {
	case "On":
		return netsec.WAFBlock
	case "DetectionOnly":
		return netsec.WAFAudit
	}
	return netsec.WAFOff
}
