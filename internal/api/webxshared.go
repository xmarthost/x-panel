// SPDX-License-Identifier: Apache-2.0

package api

// Web settings of a whole account. They are stored once and are part of the
// configuration of every site the account has, new ones included.

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/webx"
)

type webxShared struct {
	Blocks   []webx.Block    `json:"blocks"`
	Hotlink  webx.Hotlink    `json:"hotlink"`
	MIME     []webx.MIMEType `json:"mime"`
	Handlers []webx.Handler  `json:"handlers"`
	Compress webx.Compress   `json:"compress"`
}

func (c webxShared) into(d *webx.Config) {
	d.Deny = []string{}
	for _, b := range c.Blocks {
		for _, n := range b.Nets {
			if !slices.Contains(d.Deny, n) {
				d.Deny = append(d.Deny, n)
			}
		}
	}
	d.Hotlink, d.MIME, d.Handlers, d.Compress = c.Hotlink, slices.Clone(c.MIME), slices.Clone(c.Handlers), c.Compress
}

func (c webxShared) empty() bool {
	return len(c.Blocks) == 0 && !c.Hotlink.Enabled && len(c.MIME) == 0 && len(c.Handlers) == 0 && c.Compress.Mode == ""
}

type WebxBlockReq struct {
	Address string `json:"address"` // address, range, network, start of an address or host name
}

type WebxUnblockReq struct {
	Setting string `json:"setting"`
	First   string `json:"first"`
}

func (s *Server) mountWebxShared(r chi.Router) {
	const tg = "web"
	s.op(r, "GET", "/user/web/account", tg, "Web settings of all sites: IP blocker, hotlink protection, MIME types, handlers, compression", nil, s.h(s.webxAccountGet))
	s.op(r, "POST", "/user/web/account/ip-blocker", tg, "Block an address, range, network or host name on all sites", WebxBlockReq{}, s.h(s.webxBlock))
	s.op(r, "POST", "/user/web/account/ip-blocker/remove", tg, "Stop blocking one entry", WebxUnblockReq{}, s.h(s.webxUnblock))
	s.op(r, "PUT", "/user/web/account/hotlink", tg, "Set hotlink protection of all sites", webx.Hotlink{}, s.h(s.webxSetHotlink))
	s.op(r, "PUT", "/user/web/account/mime", tg, "Replace the own MIME types of all sites", WebxMIMEReq{}, s.h(s.webxSetMIME))
	s.op(r, "PUT", "/user/web/account/handlers", tg, "Replace the own Apache handlers of all sites (default-handler, text-plain, server-parsed)", WebxHandlersReq{}, s.h(s.webxSetHandlers))
	s.op(r, "PUT", "/user/web/account/compress", tg, "Set which content all sites send compressed", webx.Compress{}, s.h(s.webxSetCompress))
}

// webxAccount reads the settings of an account. Settings from before they
// counted for the whole account are put together from its sites.
func (s *Server) webxAccount(ctx context.Context, uid int64) webxShared {
	var c webxShared
	var raw string
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT config FROM webx_accounts WHERE user_id=?`, uid).Scan(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &c)
		return c
	}
	type row struct {
		Config string `db:"config"`
	}
	rows, _ := store.Select[row](ctx, s.Store.DB, `SELECT w.config FROM webx_domains w JOIN domains d ON d.id=w.domain_id WHERE d.user_id=? ORDER BY d.id`, uid)
	for _, x := range rows {
		var o webx.Config
		if json.Unmarshal([]byte(x.Config), &o) != nil {
			continue
		}
		for _, n := range o.Deny {
			if b, _, err := webx.ParseBlock(n); err == nil && !slices.ContainsFunc(c.Blocks, func(h webx.Block) bool { return h.First == b.First && h.Last == b.Last }) {
				c.Blocks = append(c.Blocks, b)
			}
		}
		if o.Hotlink.Enabled && !c.Hotlink.Enabled {
			c.Hotlink = o.Hotlink
		}
		used := map[string]bool{}
		for _, m := range c.MIME {
			used[m.Ext] = true
		}
		for _, h := range c.Handlers {
			used[h.Ext] = true
		}
		for _, m := range o.MIME {
			if !used[m.Ext] {
				used[m.Ext] = true
				c.MIME = append(c.MIME, m)
			}
		}
		for _, h := range o.Handlers {
			if !used[h.Ext] {
				used[h.Ext] = true
				c.Handlers = append(c.Handlers, h)
			}
		}
	}
	return c
}

func (s *Server) webxAccountStore(ctx context.Context, uid int64, c webxShared) error {
	_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO webx_accounts(user_id,config,updated_at) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET config=excluded.config, updated_at=excluded.updated_at`,
		uid, mustJSON(c), s.Now().Unix())
	return err
}

// webxAccountSave puts new settings on every site. When one site refuses
// them, all sites get the old ones back.
func (s *Server) webxAccountSave(r *http.Request, c webxShared, what, target string) (any, error) {
	u := userOf(r)
	ctx := r.Context()
	old := s.webxAccount(ctx, u.ID)
	try := webx.Config{Domain: "check.example"}
	c.into(&try)
	if err := try.Normalize(); err != nil {
		return nil, webxErr(err)
	}
	c.Hotlink, c.MIME, c.Handlers, c.Compress = try.Hotlink, try.MIME, try.Handlers, try.Compress
	doms, _, err := s.webDomains(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if err := s.webxAccountStore(ctx, u.ID, c); err != nil {
		return nil, err
	}
	for i, d := range doms {
		cfg, ver := s.webxStored(ctx, d)
		if _, _, _, err = s.webxApply(ctx, d, cfg, ver); err == nil {
			continue
		}
		uctx, cancel := undoCtx(ctx)
		defer cancel()
		if e := s.webxAccountStore(uctx, u.ID, old); e != nil {
			s.Log.Error("web settings undo", "user", u.Username, "err", e)
		}
		for _, b := range doms[:i] {
			cfg, ver := s.webxStored(uctx, b)
			if _, _, _, e := s.webxApply(uctx, b, cfg, ver); e != nil {
				s.Log.Error("web settings undo", "domain", b.Name, "err", e)
			}
		}
		s.audit(r, "webx."+what, target, agentCode(err), false)
		return nil, err
	}
	s.audit(r, "webx."+what, target, "", true)
	return s.webxAccountOut(ctx, u.ID, doms), nil
}

// webxFollow gives a new site the settings of its account.
func (s *Server) webxFollow(ctx context.Context, d store.Domain) error {
	var n int
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM webx_domains WHERE domain_id=?`, d.ID).Scan(&n); err != nil || n > 0 {
		return err
	}
	if s.webxAccount(ctx, d.UserID).empty() {
		return nil
	}
	c, ver := s.webxStored(ctx, d)
	_, _, _, err := s.webxApply(ctx, d, c, ver)
	return err
}

func (s *Server) webxAccountGet(w http.ResponseWriter, r *http.Request) (any, error) {
	doms, _, err := s.webDomains(r.Context(), userOf(r).ID)
	if err != nil {
		return nil, err
	}
	return s.webxAccountOut(r.Context(), userOf(r).ID, doms), nil
}

func (s *Server) webxAccountOut(ctx context.Context, uid int64, doms []store.Domain) map[string]any {
	c := s.webxAccount(ctx, uid)
	all, _ := s.domainsOf(ctx, uid)
	names := []string{}
	for _, d := range doms {
		names = append(names, siteNames(d, all)...)
	}
	if c.Hotlink.Allowed == nil {
		c.Hotlink.Allowed = []string{}
	}
	if c.Hotlink.Exts == nil {
		c.Hotlink.Exts = []string{}
	}
	if c.Compress.Types == nil {
		c.Compress.Types = []string{}
	}
	blocks := make([]map[string]string, 0, len(c.Blocks))
	for _, b := range c.Blocks {
		blocks = append(blocks, map[string]string{"setting": b.Setting, "first": b.First, "last": b.Last})
	}
	return map[string]any{"blocks": blocks, "hotlink": c.Hotlink, "mime": append([]webx.MIMEType{}, c.MIME...), "handlers": append([]webx.Handler{}, c.Handlers...),
		"compress": c.Compress, "handler_names": webx.Handlers, "system_mime": systemMIME(), "names": names}
}

func (s *Server) webxBlock(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebxBlockReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := maxLen("address", in.Address, 255); err != nil {
		return nil, err
	}
	b, host, err := webx.ParseBlock(in.Address)
	if err != nil {
		return nil, webxErr(err)
	}
	add := []webx.Block{b}
	if host {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", b.Setting)
		cancel()
		if err != nil || len(ips) == 0 {
			return nil, badField("webx_unknown_host", "address")
		}
		add = nil
		for _, ip := range ips {
			if x, err := webx.BlockAddr(b.Setting, netip.Addr(ip)); err == nil {
				add = append(add, x)
			}
		}
	}
	c := s.webxAccount(r.Context(), userOf(r).ID)
	fresh := 0
	for _, x := range add {
		if !slices.ContainsFunc(c.Blocks, func(h webx.Block) bool { return h.First == x.First && h.Last == x.Last }) {
			c.Blocks = append(c.Blocks, x)
			fresh++
		}
	}
	if fresh == 0 {
		return nil, conflict("webx_ip_blocked")
	}
	return s.webxAccountSave(r, c, "ip_blocker", b.Setting)
}

func (s *Server) webxUnblock(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebxUnblockReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	c := s.webxAccount(r.Context(), userOf(r).ID)
	n := len(c.Blocks)
	c.Blocks = slices.DeleteFunc(slices.Clone(c.Blocks), func(b webx.Block) bool { return b.Setting == in.Setting && b.First == in.First })
	if len(c.Blocks) == n {
		return nil, notFound()
	}
	return s.webxAccountSave(r, c, "ip_unblock", in.Setting)
}

func (s *Server) webxSetHotlink(w http.ResponseWriter, r *http.Request) (any, error) {
	var in webx.Hotlink
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	c := s.webxAccount(r.Context(), userOf(r).ID)
	c.Hotlink = in
	return s.webxAccountSave(r, c, "hotlink", "")
}

func (s *Server) webxSetMIME(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebxMIMEReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	c := s.webxAccount(r.Context(), userOf(r).ID)
	c.MIME = in.Types
	return s.webxAccountSave(r, c, "mime", "")
}

func (s *Server) webxSetHandlers(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebxHandlersReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	c := s.webxAccount(r.Context(), userOf(r).ID)
	c.Handlers = in.Handlers
	return s.webxAccountSave(r, c, "handlers", "")
}

func (s *Server) webxSetCompress(w http.ResponseWriter, r *http.Request) (any, error) {
	var in webx.Compress
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	c := s.webxAccount(r.Context(), userOf(r).ID)
	c.Compress = in
	return s.webxAccountSave(r, c, "compress", in.Mode)
}

type mimeRow struct {
	Type string `json:"type"`
	Exts string `json:"exts"`
}

// systemMIME are the types the web server knows by itself.
var systemMIME = sync.OnceValue(func() []mimeRow {
	out := []mimeRow{}
	f, err := os.Open("/etc/mime.types")
	if err != nil {
		return out
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if p := strings.Fields(sc.Text()); len(p) > 1 && !strings.HasPrefix(p[0], "#") {
			out = append(out, mimeRow{p[0], strings.Join(p[1:], " ")})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })
	return out
})
