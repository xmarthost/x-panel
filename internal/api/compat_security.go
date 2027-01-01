// SPDX-License-Identifier: Apache-2.0

package api

// WHM functions security software uses: rule sets of ModSecurity, the lists of
// the brute-force protection, and the outgoing mail of an account.

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/modsec"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

func init() { // after the map is made, whatever the order of the files
	compatSecurity = func() {
		for name, f := range map[string]func(*compatCall) (any, error){
			"modsec_is_installed":                whmModSecInstalled,
			"modsec_get_vendors":                 whmModSecVendors,
			"modsec_get_log":                     whmModSecLog,
			"modsec_add_vendor":                  whmModSecAdd,
			"modsec_remove_vendor":               whmModSecRemove,
			"modsec_update_vendor":               whmModSecUpdate,
			"modsec_enable_vendor":               whmModSecSet(func(v *modsec.Vendor) { v.On = true }),
			"modsec_disable_vendor":              whmModSecSet(func(v *modsec.Vendor) { v.On = false }),
			"modsec_enable_vendor_updates":       whmModSecSet(func(v *modsec.Vendor) { v.Updates = true }),
			"modsec_disable_vendor_updates":      whmModSecSet(func(v *modsec.Vendor) { v.Updates = false }),
			"modsec_enable_vendor_configs":       whmModSecSet(func(v *modsec.Vendor) { v.Off = []string{} }),
			"modsec_disable_vendor_configs":      whmModSecConfigsOff,
			"cphulk_status":                      whmHulkStatus,
			"create_cphulk_record":               whmHulkAdd,
			"delete_cphulk_record":               whmHulkDelete,
			"read_cphulk_records":                whmHulkRead,
			"flush_cphulk_login_history_for_ips": whmHulkFlush,
			"suspend_outgoing_email":             whmMailOut("suspend"),
			"unsuspend_outgoing_email":           whmMailOut("allow", "suspend"),
			"hold_outgoing_email":                whmMailOut("hold"),
			"release_outgoing_email":             whmMailOut("allow", "hold"),
		} {
			whmFuncs[name] = f
		}
	}
}

// ---- ModSecurity -----------------------------------------------------------------------

// The rules of the distribution have another name in this interface.
const crsVendor = "OWASP3"

func vendorName(id string) string {
	if id == modsec.CRS {
		return crsVendor
	}
	return id
}

func (c *compatCall) vendor() (string, error) {
	id := c.arg("vendor_id")
	switch {
	case id == "":
		return "", needArg("vendor_id")
	case id == crsVendor:
		return modsec.CRS, nil
	case !modsec.ValidVendor(id):
		return "", compatErr("The vendor “" + id + "” does not exist.")
	}
	return id, nil
}

func whmModSecInstalled(c *compatCall) (any, error) {
	var g rpc.ModSec
	if err := c.call("GET", "/admin/modsec", nil, &g); err != nil {
		return nil, err
	}
	return map[string]any{"data": map[string]int{"installed": boolInt(g.Available)}}, nil
}

func (c *compatCall) vendorRow(v modsec.Vendor, files []string) map[string]any {
	name, desc := v.Name, v.Desc
	if v.ID == modsec.CRS {
		name, desc = "OWASP CRS", "The OWASP Core Rule Set that is installed with ModSecurity"
	}
	configs, active := []map[string]any{}, 0
	for _, f := range files {
		on := v.On && !slices.Contains(v.Off, f)
		active += boolInt(on)
		configs = append(configs, map[string]any{"config": "modsec_vendor_configs/" + vendorName(v.ID) + "/" + f, "vendor_id": vendorName(v.ID), "active": boolInt(on)})
	}
	return map[string]any{"vendor_id": vendorName(v.ID), "name": cmpOr(name, v.ID), "description": desc, "vendor_url": v.Site, "installed_from": v.Meta, "installed": 1,
		"enabled": boolInt(v.On), "update": boolInt(v.Updates), "in_use": active, "configs": configs, "is_pkg": boolInt(v.ID == modsec.CRS), "path": "/etc/apache2/conf.d/modsec_vendor_configs/" + vendorName(v.ID)}
}

func whmModSecVendors(c *compatCall) (any, error) {
	var g rpc.ModSec
	if err := c.call("GET", "/admin/modsec", nil, &g); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	if g.Available {
		for _, v := range g.State.Vendors {
			out = append(out, c.vendorRow(v, g.Files[v.ID]))
		}
	}
	return map[string]any{"vendors": out}, nil
}

// whmModSecLog lists the hits, newest first.
func whmModSecLog(c *compatCall) (any, error) {
	var g rpc.ModSecHitsResult
	if err := c.call("GET", "/admin/modsec/hits", nil, &g); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for i, h := range g.Hits {
		method, rest, _ := strings.Cut(h.Request, " ")
		path, version := rest, ""
		if j := strings.LastIndex(rest, " HTTP/"); j >= 0 {
			path, version = rest[:j], rest[j+1:]
		}
		at := time.Unix(h.Time, 0)
		_, zone := at.Zone()
		out = append(out, map[string]any{"id": len(g.Hits) - i, "timestamp": at.Format(time.DateTime), "timezone": zone / 60, "host": h.Host, "ip": h.IP, "http_method": method, "path": path, "http_version": version, "http_status": h.Status,
			"handler": "", "action_desc": h.Action, "justification": h.Why, "meta_id": h.Rule, "meta_msg": h.Msg, "meta_severity": h.Severity, "meta_logdata": h.Data, "meta_file": h.File, "meta_line": h.Line})
	}
	return map[string]any{"data": out}, nil
}

func whmModSecAdd(c *compatCall) (any, error) {
	u := c.arg("url")
	if u == "" {
		return nil, needArg("url")
	}
	var g rpc.ModSec
	if err := c.call("POST", "/admin/modsec/vendors", ModSecURLReq{URL: u}, &g); err != nil {
		return nil, err
	}
	id, err := modsec.MetaID(u)
	if err != nil {
		return nil, err
	}
	v := g.State.Vendor(id)
	if v == nil {
		return nil, compatErr("The rule set was not installed.")
	}
	if c.arg("enabled") != "" && !c.on("enabled") {
		if err := c.vendorPut(id, func(v *modsec.Vendor) { v.On = false }); err != nil {
			return nil, err
		}
		v.On = false
	}
	return c.vendorRow(*v, g.Files[id]), nil
}

func whmModSecRemove(c *compatCall) (any, error) {
	id, err := c.vendor()
	if err != nil {
		return nil, err
	}
	if id == modsec.CRS {
		return nil, compatErr("This rule set belongs to the server. It can be switched off, but not removed.")
	}
	return nil, c.call("DELETE", "/admin/modsec/vendors/"+url.PathEscape(id), nil, nil)
}

func whmModSecUpdate(c *compatCall) (any, error) {
	u := c.arg("url")
	if u == "" {
		return nil, needArg("url")
	}
	id, err := modsec.MetaID(u)
	if err != nil {
		return nil, compatErr(err.Error())
	}
	return nil, c.call("POST", "/admin/modsec/vendors/"+url.PathEscape(id)+"/update", nil, nil)
}

func (c *compatCall) vendorPut(id string, change func(*modsec.Vendor)) error {
	var g rpc.ModSec
	if err := c.call("GET", "/admin/modsec", nil, &g); err != nil {
		return err
	}
	v := g.State.Vendor(id)
	if v == nil {
		return compatErr("The vendor “" + vendorName(id) + "” does not exist.")
	}
	n := *v
	n.Off = slices.Clone(v.Off)
	change(&n)
	if n.On == v.On && n.Updates == v.Updates && slices.Equal(n.Off, v.Off) {
		return nil // nothing to restart the web server for
	}
	return c.call("PUT", "/admin/modsec/vendors/"+url.PathEscape(id), ModSecVendorReq{On: n.On, Updates: n.Updates, Off: append([]string{}, n.Off...)}, nil)
}

func whmModSecSet(change func(*modsec.Vendor)) func(*compatCall) (any, error) {
	return func(c *compatCall) (any, error) {
		id, err := c.vendor()
		if err != nil {
			return nil, err
		}
		return nil, c.vendorPut(id, change)
	}
}

func whmModSecConfigsOff(c *compatCall) (any, error) {
	id, err := c.vendor()
	if err != nil {
		return nil, err
	}
	var g rpc.ModSec
	if err := c.call("GET", "/admin/modsec", nil, &g); err != nil {
		return nil, err
	}
	return nil, c.vendorPut(id, func(v *modsec.Vendor) { v.Off = append([]string{}, g.Files[id]...) })
}

// ---- brute-force protection --------------------------------------------------------------

func whmHulkStatus(c *compatCall) (any, error) {
	return map[string]any{"is_enabled": boolInt(c.s.bruteConf().On)}, nil
}

func (c *compatCall) hulkList() (string, error) {
	switch c.arg("list_name") {
	case "":
		return "", needArg("list_name")
	case "white":
		return "allow", nil
	case "black":
		return "deny", nil
	}
	return "", compatErr("The parameter “list_name” must be white or black.")
}

type hulkEntries struct {
	Entries []bruteEntry `json:"entries"`
	Refused []string     `json:"refused"`
}

func whmHulkAdd(c *compatCall) (any, error) {
	list, err := c.hulkList()
	if err != nil {
		return nil, err
	}
	ips := c.list("ip")
	if len(ips) == 0 {
		return nil, needArg("ip")
	}
	note := strings.NewReplacer("\n", " ", "\r", " ").Replace(c.arg("comment"))
	lines := []string{}
	for _, ip := range ips {
		if strings.ContainsAny(ip, "\n#") {
			return nil, compatErr("The address is not valid.")
		}
		lines = append(lines, strings.TrimSpace(ip)+" # "+trunc(note, 200))
	}
	var out hulkEntries
	if err := c.call("POST", "/admin/brute-force/lists/"+list, BruteAddReq{Lines: strings.Join(lines, "\n")}, &out); err != nil {
		return nil, err
	}
	bad := map[string]string{}
	for _, x := range out.Refused {
		bad[x] = "not a valid address"
	}
	return map[string]any{"list_name": c.arg("list_name"), "ips_added": len(ips) - len(bad), "ips_failed": bad, "comment": note}, nil
}

func whmHulkRead(c *compatCall) (any, error) {
	list, err := c.hulkList()
	if err != nil {
		return nil, err
	}
	var l hulkEntries
	if err := c.call("GET", "/admin/brute-force/lists/"+list, nil, &l); err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, x := range l.Entries {
		m[x.IP] = x.Note
	}
	return map[string]any{"list_name": c.arg("list_name"), "ips_in_list": m}, nil
}

func whmHulkDelete(c *compatCall) (any, error) {
	list, err := c.hulkList()
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, v := range c.list("ip") {
		if ip, ok := normIPOrCIDR(strings.TrimSpace(v)); ok {
			want[ip] = true
		}
	}
	if len(want) == 0 {
		return nil, needArg("ip")
	}
	var l hulkEntries
	if err := c.call("GET", "/admin/brute-force/lists/"+list, nil, &l); err != nil {
		return nil, err
	}
	ids, gone := []int64{}, []string{}
	for _, x := range l.Entries {
		if want[x.IP] {
			ids, gone = append(ids, x.ID), append(gone, x.IP)
		}
	}
	if len(ids) > 0 {
		if err := c.call("POST", "/admin/brute-force/lists/"+list+"/delete", BruteIDsReq{IDs: ids}, nil); err != nil {
			return nil, err
		}
	}
	return map[string]any{"list_name": c.arg("list_name"), "ips_removed": gone}, nil
}

func whmHulkFlush(c *compatCall) (any, error) {
	ips := c.list("ip")
	if len(ips) == 0 {
		return nil, needArg("ip")
	}
	n := 0
	for _, ip := range ips {
		if err := c.call("POST", "/admin/brute-force/unblock", BruteUnblockReq{IP: strings.TrimSpace(ip)}, nil); err != nil {
			return nil, err
		}
		n++
	}
	return map[string]any{"records_removed": n}, nil
}

// ---- outgoing mail of an account ----------------------------------------------------------

type OutgoingReq struct {
	Mode string `json:"mode"` // allow | suspend | hold
}

func (s *Server) mountOutgoing(r chi.Router) {
	s.opPerm(r, rbac.AccountsWrite, "PUT", "/admin/accounts/{id}/outgoing-mail", "accounts", "Stop, hold or allow the outgoing mail of an account", OutgoingReq{}, s.h(s.accountOutgoing))
}

// accountOutgoing changes what an account may send. Its waiting mail goes out
// when that is allowed again.
func (s *Server) accountOutgoing(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in OutgoingReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"allow", "suspend", "hold"}, in.Mode) {
		return nil, badField("invalid_value", "mode")
	}
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	ctx, out := r.Context(), map[string]any{"mode": in.Mode, "released": 0}
	if in.Mode == u.MailOut {
		return out, nil
	}
	set := func(mode string) error {
		_, err := s.Store.DB.ExecContext(context.WithoutCancel(ctx), `UPDATE users SET mail_out=? WHERE id=?`, mode, u.ID)
		return err
	}
	if err := set(in.Mode); err != nil {
		return nil, err
	}
	if err := s.applyMail(ctx, false); err != nil {
		if e := set(u.MailOut); e != nil {
			s.Log.Warn("outgoing mail", "user", u.Username, "err", e)
		}
		return nil, err
	}
	if in.Mode == "allow" && u.MailOut == "hold" {
		doms, err := store.Select[store.Domain](ctx, s.Store.DB, `SELECT * FROM domains WHERE user_id=? ORDER BY name`, u.ID)
		if err != nil {
			return nil, err
		}
		names := make([]string, len(doms))
		for i, d := range doms {
			names[i] = d.Name
		}
		var res rpc.MailRestrictResult
		if err := s.agentCall(r, rpc.MMailUnhold, rpc.MailUnhold{User: u.Username, Hostname: s.Cfg.Hostname, Domains: names}, &res); err != nil {
			return nil, err
		}
		out["released"] = res.Released
	}
	s.audit(r, "account.outgoing_mail", u.Username, in.Mode, true)
	return out, nil
}

// whmMailOut sets a mode; with only, just for accounts that have that one now.
func whmMailOut(mode string, only ...string) func(*compatCall) (any, error) {
	return func(c *compatCall) (any, error) {
		a, err := c.acct()
		if err != nil {
			return nil, err
		}
		if len(only) > 0 && !slices.Contains(only, a.MailOut) {
			return nil, nil
		}
		return nil, c.call("PUT", fmt.Sprintf("/admin/accounts/%d/outgoing-mail", a.ID), OutgoingReq{Mode: mode}, nil)
	}
}
