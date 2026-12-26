// SPDX-License-Identifier: Apache-2.0

package api

// v0.4 adminx: Modify Account, Change Contact Email, Edit Reseller,
// Update Preferences and the user-realm User Manager.
//
//   - Modify Account (admin / owning reseller): package, owner reseller (admin
//     only), shell access (re-renders the sshd jail via isolation.ssh.apply),
//     max addon/sub domain overrides (applied in packageOf), contact email.
//     Change primary domain (v1.2): an addon domain of the account becomes the
//     primary domain and the old primary domain becomes an addon domain. Both
//     already have their vhost, DNS zone, mail domain, SSL certificate and
//     document root, which stay as they are: the swap is one transaction on
//     domains.kind + users.primary_domain, nothing is moved on disk and the
//     agent keeps no main/addon distinction. A name that is not an addon
//     domain of the account answers 422 primary_domain_not_addon (add it as
//     an addon domain first).
//   - Change Contact Email (user realm): own address, validated, audited. The
//     panel has no outbound mail path, so the old address is NOT notified; the
//     change is recorded in the audit log only.
//   - Edit Reseller (admin): max accounts, disk/bandwidth pools, allowed
//     packages, ACL = subset of the reseller RBAC role. Enforced on account
//     create (CreateAccount → checkResellerLimits), package changes and on
//     every admin-realm request of the reseller (resellerACL middleware).
//   - Update Preferences (admin): policy security|all|manual + auto-reboot in
//     settings; status from the agent (system.updates.status); apply only on
//     an explicit POST, as a job (system.updates.apply).
//   - User Manager (user realm): read-only unified list of the account's
//     mailboxes and FTP accounts with links to their pages. No new auth system.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// WarnSSHJailNotApplied: shell access was saved but the sshd jail could not be re-rendered.
const WarnSSHJailNotApplied = "ssh_jail_not_applied"

const (
	updatesStatusTimeout = 3 * time.Minute
	updatesApplyTimeout  = 50 * time.Minute
	jobUpdatesApply      = "system.updates.apply"
)

// ---- routes -----------------------------------------------------------------

func (s *Server) mountAdminx(r chi.Router) {
	s.mountFeatureLists(r)
	s.mountServerConf(r)
	s.mountSoftware(r)
	s.mountPanelGroup(r)
	s.mountEasyApache(r)
	s.mountLocales(r)
	s.opPerm(r, rbac.AccountsRead, "GET", "/admin/accounts/defaults", "accounts", "What a new account gets: address, name servers and SPF record", nil, s.h(s.accountDefaults))
	s.opPerm(r, rbac.AccountsWrite, "GET", "/admin/accounts/{id}/mail-records", "accounts", "DKIM, SPF and DMARC records of the primary domain", nil, s.h(s.getMailRecords))
	s.opPerm(r, rbac.AccountsWrite, "PUT", "/admin/accounts/{id}/mail-records", "accounts", "Add or remove them", MailRecordsReq{}, s.h(s.putMailRecords))
	s.opPerm(r, rbac.AccountsRead, "GET", "/admin/accounts/{id}/modify", "accounts", "Modify Account: current package, owner, shell access, overrides, contact email", nil, s.h(s.getModifyAccount))
	s.opPerm(r, rbac.AccountsWrite, "PUT", "/admin/accounts/{id}/modify", "accounts", "Modify Account (package, owner [admin], shell access, domain overrides, contact email)", ModifyAccountReq{}, s.h(s.putModifyAccount))
	s.opPerm(r, rbac.AccountsRead, "GET", "/admin/resellers/{id}/limits", "accounts", "Edit Reseller: limits, packages, privileges, name servers, addresses", nil, s.h(s.getResellerLimits))
	s.opPerm(r, rbac.AccountsWrite, "PUT", "/admin/resellers/{id}/limits", "accounts", "Edit Reseller (admin only)", ResellerLimitsReq{}, s.h(s.putResellerLimits))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/updates/prefs", "server", "Update preferences", nil, s.h(s.getUpdatePrefs))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/updates/prefs", "server", "Set update preferences", UpdatePrefs{}, s.h(s.putUpdatePrefs))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/updates/status", "server", "Pending package updates and reboot-required (agent probe)", nil, s.h(s.getUpdatesStatus))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/updates/apply", "server", "Apply package updates now (job)", nil, s.h(s.postUpdatesApply))
	s.Jobs().Register(jobUpdatesApply, s.runUpdatesApply)
}

func (s *Server) mountAdminxUser(r chi.Router) {
	s.contactRoutes(r)
	s.virusRoutes(r)
	s.modRoutes(r)
	s.mountSoftwareUser(r)
	s.subUserRoutes(r)
	s.teamRoutes(r)
}

func (s *Server) accountDefaults(_ http.ResponseWriter, r *http.Request) (any, error) {
	const example = "example.com"
	spf := ""
	for _, rec := range s.zoneTemplate(example, "") {
		if c := strings.Trim(rec.Content, `"`); rec.Type == "TXT" && rec.Name == example && strings.HasPrefix(c, "v=spf1") {
			spf = c
		}
	}
	me := userOf(r)
	ip := s.resellerMainIP(r.Context(), me)
	if ip == "" {
		ip = s.serverIP()
	}
	return map[string]any{"ip": ip, "nameservers": s.nameserversFor(r.Context(), &store.User{OwnerID: &me.ID}), "spf": strings.ReplaceAll(spf, s.serverIP(), ip)}, nil
}

func adminOnly(r *http.Request) error {
	if u := userOf(r); u == nil || u.Role != "admin" {
		return &apiError{Status: 403, Code: "permission_denied"}
	}
	return nil
}

// ---- account overrides --------------------------------------------------------

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type accountOverrides struct {
	ShellAccess     bool   `json:"shell_access"`
	ShellJailed     bool   `json:"shell_jailed"`
	MaxAddonDomains *int64 `json:"max_addon_domains"` // nil = package value
	MaxSubdomains   *int64 `json:"max_subdomains"`
	// Limits holds the other custom limits by package field name.
	Limits map[string]int64 `json:"limits"`
}

func (s *Server) overridesOf(ctx context.Context, q rowQuerier, uid int64) accountOverrides {
	o := accountOverrides{Limits: limitOverrides(ctx, q, uid)}
	var sh, jailed int
	var ad, sd sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT shell_access, shell_jailed, max_addon_domains, max_subdomains FROM account_overrides WHERE user_id=?`, uid).Scan(&sh, &jailed, &ad, &sd); err != nil {
		return o
	}
	o.ShellAccess, o.ShellJailed = sh == 1, sh == 1 && jailed == 1
	if ad.Valid {
		o.MaxAddonDomains = &ad.Int64
	}
	if sd.Valid {
		o.MaxSubdomains = &sd.Int64
	}
	return o
}

// applyAccountOverrides is called by packageOf so every limit check (domain
// create, stats) sees the Modify Account overrides.
func (s *Server) applyAccountOverrides(ctx context.Context, u *store.User, p *store.Package) {
	if u == nil || u.ID == 0 {
		return
	}
	o := s.overridesOf(ctx, s.Store.R, u.ID)
	if o.MaxAddonDomains != nil {
		p.MaxDomains = *o.MaxAddonDomains
	}
	if o.MaxSubdomains != nil {
		p.MaxSubdomains = *o.MaxSubdomains
	}
	setLimits(p, o.Limits)
}

// ---- Modify Account -------------------------------------------------------------

type ModifyAccountReq struct {
	PackageID       *int64 `json:"package_id,omitempty"`
	OwnerID         *int64 `json:"owner_id,omitempty"`          // admin only
	ShellAccess     *bool  `json:"shell_access,omitempty"`      // true = normal shell
	Shell           string `json:"shell,omitempty"`             // none | jailed | normal (instead of shell_access)
	MaxAddonDomains *int64 `json:"max_addon_domains,omitempty"` // -1 unlimited, >=0 limit
	MaxSubdomains   *int64 `json:"max_subdomains,omitempty"`
	ResetOverrides  bool   `json:"reset_overrides,omitempty"` // back to the package values
	// Limits sets custom limits: disk_mb, bandwidth_mb, max_aliases, max_email,
	// max_db, max_ftp, mail_quota_mb. null = the package value, -1 = unlimited.
	Limits        map[string]*int64 `json:"limits,omitempty"`
	Email         *string           `json:"email,omitempty"`
	Lang          *string           `json:"lang,omitempty"`           // "" = the server's language
	CreatedAt     *int64            `json:"created_at,omitempty"`     // start date (administrators)
	MailQuotas    bool              `json:"mail_quotas,omitempty"`    // every mailbox gets the largest size allowed
	PrimaryDomain *string           `json:"primary_domain,omitempty"` // an addon domain of the account to promote (see file comment)
	Version       *int64            `json:"version,omitempty"`
}

func (s *Server) getModifyAccount(w http.ResponseWriter, r *http.Request) (any, error) {
	u, err := s.visibleAccount(r)
	if err != nil {
		return nil, err
	}
	o := s.overridesOf(r.Context(), s.Store.R, u.ID)
	pkg := s.packageOf(r.Context(), &u)
	return map[string]any{"id": u.ID, "username": u.Username, "role": u.Role, "package_id": u.PackageID, "owner_id": u.OwnerID,
		"email": u.Email, "primary_domain": u.PrimaryDomain, "version": u.Version, "overrides": o,
		"effective": effectiveLimits(pkg), "package_limits": effectiveLimits(s.plainPackage(r.Context(), &u)), "home": u.Home,
		"rename_supported": true, "lang": u.Lang, "created_at": u.CreatedAt, "addon_domains": s.addonDomainNames(r.Context(), u.ID)}, nil
}

// addonDomainNames lists the addon domains that can become the primary domain.
func (s *Server) addonDomainNames(ctx context.Context, uid int64) []string {
	out := []string{}
	rows, err := s.Store.R.QueryContext(ctx, `SELECT name FROM domains WHERE user_id=? AND kind='addon' ORDER BY name`, uid)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			out = append(out, n)
		}
	}
	return out
}

func validOverride(v *int64, field string) error {
	if v != nil && (*v < -1 || *v > 100000) {
		return &apiError{Status: 400, Code: "invalid_limit", Field: field, Max: 100000}
	}
	return nil
}

func validContactEmail(e string) error {
	if len(e) > 254 {
		return tooLong("email", 254)
	}
	if e != "" && validate.Email(e) != nil {
		return badField("invalid_email", "email")
	}
	return nil
}

// modifyPrivs: each part of Modify Account has its own privilege.
func (s *Server) modifyPrivs(ctx context.Context, me *store.User, in *ModifyAccountReq, primary bool) error {
	need := map[string]bool{}
	need["upgrade-account"] = in.PackageID != nil
	need["allow-shell"] = in.Shell != "" && in.Shell != "none" || in.ShellAccess != nil && *in.ShellAccess
	need["edit-account"] = in.Email != nil || in.Lang != nil || in.MailQuotas || primary || in.MaxAddonDomains != nil || in.MaxSubdomains != nil || in.ResetOverrides
	for k := range in.Limits {
		switch k {
		case "disk_mb":
			need["quota"] = true
		case "bandwidth_mb":
			need["limit-bandwidth"] = true
		default:
			need["edit-account"] = true
		}
	}
	for c, on := range need {
		if on {
			codes := []string{c}
			if c != "allow-shell" && c != "upgrade-account" {
				codes = append(codes, "edit-account")
			}
			if err := s.mustMay(ctx, me, "", codes...); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) putModifyAccount(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ModifyAccountReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	me := userOf(r)
	u, err := s.manageableAccount(r)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(w, r, in.Version, u.Version); err != nil {
		return nil, err
	}
	switch in.Shell {
	case "", "none", "jailed", "normal":
	default:
		return nil, badField("invalid_shell", "shell")
	}
	var newPrimaryID int64
	var newPrimary string
	if in.PrimaryDomain != nil && !strings.EqualFold(strings.TrimSpace(*in.PrimaryDomain), u.PrimaryDomain) {
		newPrimary = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(*in.PrimaryDomain), "."))
		var kind string
		err := s.Store.DB.QueryRowContext(r.Context(), `SELECT id, kind FROM domains WHERE user_id=? AND name=?`, u.ID, newPrimary).Scan(&newPrimaryID, &kind)
		if err != nil || kind != "addon" {
			return nil, &apiError{Status: 422, Code: "primary_domain_not_addon", Field: "primary_domain"}
		}
	}
	if in.OwnerID != nil && me.Role != "admin" {
		return nil, &apiError{Status: 403, Code: "permission_denied", Field: "owner_id"}
	}
	if in.CreatedAt != nil && me.Role != "admin" {
		return nil, &apiError{Status: 403, Code: "permission_denied", Field: "created_at"}
	}
	if in.CreatedAt != nil && (*in.CreatedAt < 0 || *in.CreatedAt > s.Now().Add(24*time.Hour).Unix()) {
		return nil, badField("invalid_value", "created_at")
	}
	if in.Lang != nil && *in.Lang != "" && validate.Lang(*in.Lang) != nil {
		return nil, badField("invalid_language", "lang")
	}
	if err := validOverride(in.MaxAddonDomains, "max_addon_domains"); err != nil {
		return nil, err
	}
	if err := validOverride(in.MaxSubdomains, "max_subdomains"); err != nil {
		return nil, err
	}
	if err := s.checkLimitOverrides(r.Context(), in.Limits, me); err != nil {
		return nil, err
	}
	if err := s.modifyPrivs(r.Context(), me, &in, newPrimaryID != 0); err != nil {
		return nil, err
	}
	var email string
	if in.Email != nil {
		email = strings.TrimSpace(*in.Email)
		if err := validContactEmail(email); err != nil {
			return nil, err
		}
	}
	ctx := r.Context()
	s.compatBefore("Whostmgr", "Accounts::Modify", s.compatAbout(ctx, u.Username))
	// target package and owner
	pkgID := u.PackageID
	var pkg store.Package
	if in.PackageID != nil {
		pkgID = in.PackageID
	}
	if pkgID != nil {
		p, err := store.One[store.Package](ctx, s.Store.DB, `SELECT *, 0 AS accounts FROM packages WHERE id=?`, *pkgID)
		if err != nil {
			return nil, badField("invalid_package", "package_id")
		}
		pkg = p
	} else {
		pkg = unlimitedPackage()
	}
	ownerID := u.OwnerID
	var newOwner *store.User
	if in.OwnerID != nil && *in.OwnerID == 0 { // the server itself
		in.OwnerID = &me.ID
		if root, err := s.userByName(ctx, rootUser); err == nil {
			in.OwnerID = &root.ID
		}
	}
	if in.OwnerID != nil && (u.OwnerID == nil || *u.OwnerID != *in.OwnerID) {
		o, err := s.userByID(ctx, *in.OwnerID)
		if u.Role != "user" && (err != nil || o.Role != "admin" && o.ID != u.ID) { // a reseller belongs to the server or to itself
			return nil, &apiError{Status: 409, Code: "owner_change_not_allowed", Field: "owner_id"}
		}
		if err != nil || (o.Role != "reseller" && o.Role != "admin") || o.Status == "terminating" {
			return nil, badField("invalid_owner", "owner_id")
		}
		newOwner, ownerID = &o, in.OwnerID
	}
	// limits bind what a reseller does itself; the administrator may go past them
	var reseller *store.User
	if me.Role == "reseller" {
		reseller = me
	}
	pkgChanged := in.PackageID != nil && (u.PackageID == nil || *u.PackageID != *in.PackageID)
	if reseller != nil && pkgChanged {
		if err := s.resellerPackageAllowed(ctx, reseller, pkg); err != nil {
			return nil, err
		}
	}
	var shellChanged bool
	old := s.overridesOf(ctx, s.Store.DB, u.ID)
	limits := map[string]int64{} // custom limits after the change; a new plan starts clean
	if !pkgChanged && !in.ResetOverrides {
		for k, v := range old.Limits {
			limits[k] = v
		}
	}
	for k, v := range in.Limits {
		if v == nil {
			delete(limits, k)
		} else {
			limits[k] = *v
		}
	}
	setLimits(&pkg, limits)
	_, diskChanged := in.Limits["disk_mb"]
	diskChanged = diskChanged || in.ResetOverrides
	_, bwChanged := in.Limits["bandwidth_mb"]
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if reseller != nil && (pkgChanged || diskChanged || bwChanged) {
			if err := s.checkResellerAllocation(ctx, tx, reseller, pkg, u.ID, false); err != nil {
				return err
			}
		}
		guard, gargs := versionGuard(r, in.Version)
		res, err := tx.ExecContext(ctx, `UPDATE users SET package_id=?, owner_id=?, email=CASE WHEN ? THEN ? ELSE email END, version=version+1 WHERE id=?`+guard,
			append([]any{pkgID, ownerID, in.Email != nil, email, u.ID}, gargs...)...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err == nil && n == 0 {
			return &apiError{Status: http.StatusPreconditionFailed, Code: "version_conflict"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET lang=COALESCE(?,lang), created_at=COALESCE(?,created_at) WHERE id=?`, in.Lang, in.CreatedAt, u.ID); err != nil {
			return err
		}
		if newPrimaryID != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE domains SET kind='addon' WHERE user_id=? AND kind='main'`, u.ID); err != nil {
				return err
			}
			if res, err := tx.ExecContext(ctx, `UPDATE domains SET kind='main' WHERE id=? AND user_id=? AND kind='addon'`, newPrimaryID, u.ID); err != nil {
				return err
			} else if n, _ := res.RowsAffected(); n != 1 {
				return &apiError{Status: 409, Code: "version_conflict"}
			}
			// the logins of the team carry the main domain; one that is taken keeps its name
			if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE team_users SET login=substr(login,1,instr(login,'@'))||? WHERE user_id=?`, newPrimary, u.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE users SET primary_domain=? WHERE id=?`, newPrimary, u.ID); err != nil {
				return err
			}
		}
		o := old
		if in.ResetOverrides {
			o.MaxAddonDomains, o.MaxSubdomains = nil, nil
		}
		if in.MaxAddonDomains != nil {
			o.MaxAddonDomains = in.MaxAddonDomains
		}
		if in.MaxSubdomains != nil {
			o.MaxSubdomains = in.MaxSubdomains
		}
		if in.ShellAccess != nil {
			if *in.ShellAccess != old.ShellAccess { // a jailed shell stays jailed
				o.ShellAccess, o.ShellJailed = *in.ShellAccess, false
			}
		}
		if in.Shell != "" {
			o.ShellAccess, o.ShellJailed = in.Shell != "none", in.Shell == "jailed"
		}
		shellChanged = o.ShellAccess != old.ShellAccess || o.ShellJailed != old.ShellJailed
		_, err = tx.ExecContext(ctx, `INSERT INTO account_overrides(user_id,shell_access,shell_jailed,max_addon_domains,max_subdomains,updated_at) VALUES(?,?,?,?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET shell_access=excluded.shell_access, shell_jailed=excluded.shell_jailed, max_addon_domains=excluded.max_addon_domains,
			max_subdomains=excluded.max_subdomains, updated_at=excluded.updated_at`, u.ID, o.ShellAccess, o.ShellJailed, o.MaxAddonDomains, o.MaxSubdomains, s.Now().Unix())
		if err != nil {
			return err
		}
		return saveLimitOverrides(ctx, tx, u.ID, limits)
	}); err != nil {
		return nil, err
	}
	warnings := []Warning{}
	if (pkgChanged || diskChanged) && u.SystemUser {
		if err := s.agentCall(r, rpc.MAccountQuota, rpc.AccountQuota{User: u.Username, QuotaMB: agentLimit(pkg.DiskMB), CPUQuota: int(agentLimit(pkg.CPUPercent)), MemoryMB: agentLimit(pkg.MemoryMB), MaxTasks: int(agentLimit(pkg.MaxTasks))}, nil); err != nil {
			warnings = append(warnings, warn(WarnQuotaUpdateFailed, "quota", ""))
		}
	}
	if pkgChanged || bwChanged || in.ResetOverrides {
		s.bandwidthEnforce(ctx, u.ID)
	}
	if in.MailQuotas {
		warnings = append(warnings, s.allMailQuotas(r, &u, pkg.MailQuotaMB)...)
	}
	shellStatus := ""
	if shellChanged {
		shellStatus = s.applySSHJail(r)
		if shellStatus != "applied" {
			warnings = append(warnings, warn(WarnSSHJailNotApplied, "ssh", shellStatus))
		}
	}
	var parts []string
	if pkgChanged {
		parts = append(parts, "package="+pkg.Name)
	}
	if newOwner != nil {
		parts = append(parts, "owner="+newOwner.Username)
	}
	if in.ShellAccess != nil {
		parts = append(parts, "shell="+strconv.FormatBool(*in.ShellAccess))
	}
	if in.Shell != "" {
		parts = append(parts, "shell="+in.Shell)
	}
	if in.MaxAddonDomains != nil || in.MaxSubdomains != nil || in.ResetOverrides || len(in.Limits) > 0 {
		parts = append(parts, "custom_limits")
	}
	if in.Email != nil {
		parts = append(parts, "contact_email")
	}
	if in.Lang != nil {
		parts = append(parts, "lang="+*in.Lang)
	}
	if in.CreatedAt != nil {
		parts = append(parts, "start_date")
	}
	if in.MailQuotas {
		parts = append(parts, "mail_quotas")
	}
	if newPrimaryID != 0 {
		parts = append(parts, "primary_domain="+newPrimary)
		s.audit(r, "account.primary_domain", u.Username, u.PrimaryDomain+" -> "+newPrimary, true)
		s.billingEvent(r, "account.primary_domain_changed", u.ID, u.Username, map[string]any{"old": u.PrimaryDomain, "domain": newPrimary})
	}
	s.audit(r, "account.modify", u.Username, strings.Join(parts, " "), true)
	return map[string]any{"ok": true, "warnings": warnings, "ssh": shellStatus}, nil
}

// applySSHJail re-renders the sshd jail file: every hosting account WITHOUT
// shell access is jailed (mode from setting ssh_jail_mode, default sftp).
// Returns the agent status or a reason when it could not be applied.
func (s *Server) applySSHJail(r *http.Request) string {
	st := s.sshJail(r.Context())
	s.audit(r, "isolation.ssh.apply", "", st, st == "applied" || st == "not_installed")
	return st
}

func (s *Server) sshJail(ctx context.Context) string {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT u.username FROM users u LEFT JOIN account_overrides o ON o.user_id=u.id
		WHERE u.system_user=1 AND u.role IN ('user','reseller') AND u.status NOT IN ('provisioning','terminating') AND COALESCE(o.shell_access,0)=0 ORDER BY u.username`)
	if err != nil {
		return "db_error"
	}
	var users []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			users = append(users, n)
		}
	}
	rows.Close()
	if users == nil {
		users = []string{}
	}
	mode := s.Store.Get("ssh_jail_mode", "sftp")
	if mode != "cage" {
		mode = "sftp"
	}
	shell, cage := []string{}, []string{}
	if rows, err := s.Store.DB.QueryContext(ctx, `SELECT u.username, o.shell_jailed FROM users u JOIN account_overrides o ON o.user_id=u.id
		WHERE u.system_user=1 AND u.role IN ('user','reseller') AND u.status NOT IN ('provisioning','terminating') AND o.shell_access=1 ORDER BY u.username`); err == nil {
		for rows.Next() {
			var n string
			var jailed bool
			if rows.Scan(&n, &jailed) == nil {
				if jailed {
					cage = append(cage, n)
				} else {
					shell = append(shell, n)
				}
			}
		}
		rows.Close()
	}
	var res rpc.IsolationSSHResult
	if err := s.Agent.Call(ctx, rpc.MIsolationSSHApply, rpc.IsolationSSHApply{Users: users, Mode: mode, Shell: shell, Cage: cage}, &res); err != nil {
		var re *rpc.Error
		if errors.As(err, &re) {
			return re.Code
		}
		return "agent_error"
	}
	if res.Status == "" {
		return "applied"
	}
	return res.Status
}

// ---- Change Contact Email (user realm) ------------------------------------------

type ContactEmailReq struct {
	Email string `json:"email"`
}

func maskEmail(e string) string {
	l, d, ok := strings.Cut(e, "@")
	if !ok || l == "" {
		return "(none)"
	}
	return l[:1] + "***@" + d
}

// ---- Edit Reseller: limits ---------------------------------------------------------

type ResellerLimitsReq struct {
	MaxAccounts   *int64           `json:"max_accounts,omitempty"` // -1 unlimited
	DiskMB        *int64           `json:"disk_mb,omitempty"`      // -1 no limit
	DiskOver      *bool            `json:"disk_over,omitempty"`    // count what is used, not what the accounts may use
	BandwidthMB   *int64           `json:"bandwidth_mb,omitempty"` // -1 no limit
	BandwidthOver *bool            `json:"bandwidth_over,omitempty"`
	PackagesOn    *bool            `json:"packages_on,omitempty"`    // only the packages of package_counts
	PackageCounts map[string]int64 `json:"package_counts,omitempty"` // package id -> accounts that may use it, -1 any number
	Privs         *[]string        `json:"privs,omitempty"`
	Nameservers   *[]string        `json:"nameservers,omitempty"` // [] = those of the server
	IPsOn         *bool            `json:"ips_on,omitempty"`      // dedicated addresses only from ips
	IPs           *[]string        `json:"ips,omitempty"`
	MainIP        *string          `json:"main_ip,omitempty"` // shared address of new accounts, "" = the server's
}

type resellerLimits struct {
	MaxAccounts   int64            `json:"max_accounts"`
	DiskMB        int64            `json:"disk_mb"`
	DiskOver      bool             `json:"disk_over"`
	BandwidthMB   int64            `json:"bandwidth_mb"`
	BandwidthOver bool             `json:"bandwidth_over"`
	PackagesOn    bool             `json:"packages_on"`
	PackageCounts map[string]int64 `json:"package_counts"`
	Privs         []string         `json:"privs"`
	Nameservers   []string         `json:"nameservers"`
	IPsOn         bool             `json:"ips_on"`
	IPs           []string         `json:"ips"`
	MainIP        string           `json:"main_ip"`
}

func (s *Server) resellerLimitsOf(ctx context.Context, q rowQuerier, u *store.User) resellerLimits {
	l := resellerLimits{MaxAccounts: u.MaxAccounts, DiskMB: u.ResellerDiskMB, BandwidthMB: Unlimited, PackageCounts: map[string]int64{}, Nameservers: []string{}, IPs: []string{}}
	var old, counts, ips, ns string
	if err := q.QueryRowContext(ctx, `SELECT bandwidth_mb, allowed_packages, disk_over, bandwidth_over, packages_on, package_counts, ips_on, ips, main_ip, nameservers FROM reseller_limits WHERE user_id=?`, u.ID).
		Scan(&l.BandwidthMB, &old, &l.DiskOver, &l.BandwidthOver, &l.PackagesOn, &counts, &l.IPsOn, &ips, &l.MainIP, &ns); err == nil {
		var ids []int64 // chosen before a number could be set
		_ = json.Unmarshal([]byte(old), &ids)
		for _, id := range ids {
			l.PackageCounts[strconv.FormatInt(id, 10)] = Unlimited
		}
		_ = json.Unmarshal([]byte(counts), &l.PackageCounts)
		_ = json.Unmarshal([]byte(ips), &l.IPs)
		l.Nameservers = strings.Fields(ns)
	}
	l.Privs = s.privsOf(ctx, q, u.ID)
	return l
}

func (s *Server) resellerByParam(r *http.Request) (store.User, error) {
	u, err := s.userByID(r.Context(), idParam(r, "id"))
	if err != nil || u.Role != "reseller" {
		return u, notFound()
	}
	return u, nil
}

// resellerPackage is a package in the table of Edit Reseller.
type resellerPackage struct {
	ID          int64  `db:"id" json:"id"`
	Name        string `db:"name" json:"name"`
	Own         bool   `db:"own" json:"own"`
	Used        int64  `db:"used" json:"used"` // accounts of the reseller that have it
	DiskMB      int64  `db:"disk_mb" json:"disk_mb"`
	BandwidthMB int64  `db:"bandwidth_mb" json:"bandwidth_mb"`
}

func (s *Server) getResellerLimits(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	u, err := s.resellerByParam(r)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	use := map[string]int64{"accounts": s.count(`SELECT COUNT(*) FROM users WHERE owner_id=?`, u.ID)}
	for k, q := range resellerUse {
		var n int64
		if err := s.Store.R.QueryRowContext(ctx, q, u.ID, 0, s.Now().UTC().Format("2006-01")).Scan(&n); err != nil {
			return nil, err
		}
		use[k] = n
	}
	pkgs, err := store.Select[resellerPackage](ctx, s.Store.R, `SELECT p.id, p.name, COALESCE(p.owner_id=?1,0) AS own, p.disk_mb, p.bandwidth_mb,
		(SELECT COUNT(*) FROM users c WHERE c.package_id=p.id AND c.owner_id=?1) AS used FROM packages p
		LEFT JOIN users o ON o.id=p.owner_id WHERE p.owner_id IS NULL OR p.owner_id=?1 OR o.role='admin' ORDER BY p.name`, u.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": u.ID, "username": u.Username, "limits": s.resellerLimitsOf(ctx, s.Store.R, &u), "packages": pkgs, "used": use, "server_ip": s.serverIP(), "server_nameservers": s.nameservers()}, nil
}

func (s *Server) putResellerLimits(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	var in ResellerLimitsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.resellerByParam(r)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	l := s.resellerLimitsOf(ctx, s.Store.DB, &u)
	for _, x := range []struct {
		v     *int64
		field string
		dst   *int64
	}{{in.MaxAccounts, "max_accounts", &l.MaxAccounts}, {in.DiskMB, "disk_mb", &l.DiskMB}, {in.BandwidthMB, "bandwidth_mb", &l.BandwidthMB}} {
		if x.v == nil {
			continue
		}
		if *x.v < -1 || *x.v == 0 && x.field != "max_accounts" || *x.v > maxSizeMB {
			return nil, &apiError{Status: 400, Code: "invalid_limit", Field: x.field, Max: maxSizeMB}
		}
		*x.dst = *x.v
	}
	for v, dst := range map[*bool]*bool{in.DiskOver: &l.DiskOver, in.BandwidthOver: &l.BandwidthOver, in.PackagesOn: &l.PackagesOn, in.IPsOn: &l.IPsOn} {
		if v != nil {
			*dst = *v
		}
	}
	if in.PackageCounts != nil {
		l.PackageCounts = map[string]int64{}
		for k, n := range in.PackageCounts {
			id, err := strconv.ParseInt(k, 10, 64)
			var ok int
			if err == nil {
				err = s.Store.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM packages p LEFT JOIN users o ON o.id=p.owner_id WHERE p.id=? AND (p.owner_id IS NULL OR p.owner_id=? OR o.role='admin')`, id, u.ID).Scan(&ok)
			}
			if err != nil || ok == 0 {
				return nil, badField("invalid_package", "package_counts")
			}
			if n < -1 || n > maxCountLimit {
				return nil, &apiError{Status: 400, Code: "invalid_limit", Field: "package_counts", Max: maxCountLimit}
			}
			l.PackageCounts[strconv.FormatInt(id, 10)] = n
		}
	}
	if in.Privs != nil {
		if l.Privs, err = tidyPrivs(*in.Privs); err != nil {
			return nil, err
		}
	}
	if in.Nameservers != nil {
		if l.Nameservers, err = tidyNS(*in.Nameservers); err != nil {
			return nil, err
		}
	}
	if in.IPs != nil {
		if l.IPs, err = tidyIPs(*in.IPs); err != nil {
			return nil, err
		}
	}
	if in.IPs != nil || in.MainIP != nil && *in.MainIP != "" {
		var nets rpc.NetIPsResult
		if err := s.agentCall(r, rpc.MNetIPs, struct{}{}, &nets); err != nil {
			return nil, err
		}
		here := map[string]bool{s.serverIP(): true}
		for _, ifc := range nets.Interfaces {
			for _, ad := range ifc.Addrs {
				here[ad.IP] = true
			}
		}
		want := slices.Clone(l.IPs)
		if in.MainIP != nil && *in.MainIP != "" {
			want = append(want, *in.MainIP)
		}
		for _, ip := range want {
			if !here[ip] {
				return nil, badMsg("ip_not_configured", ip+" is not configured on this server (IP Functions)")
			}
		}
	}
	if in.MainIP != nil {
		if ip := *in.MainIP; ip != "" && ip != s.serverIP() && ip != l.MainIP {
			if s.count(`SELECT COUNT(*) FROM account_ips WHERE ip=? AND shared=0`, ip) > 0 {
				return nil, conflict("ip_in_use")
			}
			if s.ipReserved(ctx, ip) {
				return nil, conflict("ip_reserved")
			}
		}
		l.MainIP = *in.MainIP
	}
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET max_accounts=?, reseller_disk_mb=?, version=version+1 WHERE id=?`, l.MaxAccounts, l.DiskMB, u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO reseller_limits(user_id,bandwidth_mb,disk_over,bandwidth_over,packages_on,package_counts,privs,nameservers,ips_on,ips,main_ip,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET bandwidth_mb=excluded.bandwidth_mb, disk_over=excluded.disk_over, bandwidth_over=excluded.bandwidth_over, packages_on=excluded.packages_on,
			package_counts=excluded.package_counts, allowed_packages='[]', privs=excluded.privs, nameservers=excluded.nameservers, ips_on=excluded.ips_on, ips=excluded.ips, main_ip=excluded.main_ip, updated_at=excluded.updated_at`,
			u.ID, l.BandwidthMB, l.DiskOver, l.BandwidthOver, l.PackagesOn, js(l.PackageCounts), js(l.Privs), strings.Join(l.Nameservers, " "), l.IPsOn, js(l.IPs), l.MainIP, s.Now().Unix())
		return err
	}); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(l)
	s.audit(r, "reseller.limits", u.Username, string(b), true)
	return map[string]any{"ok": true, "limits": l}, nil
}

// resellerUse: what the accounts of reseller ?1 (without account ?2) may use
// together, and what they use (?3 = this month).
var resellerUse = map[string]string{
	"disk_mb": `SELECT COALESCE(SUM(MAX(COALESCE(o.disk_mb,p.disk_mb),0)),0) FROM users u LEFT JOIN packages p ON p.id=u.package_id
		LEFT JOIN account_overrides o ON o.user_id=u.id WHERE u.owner_id=?1 AND u.id<>?2 AND ?3=?3`,
	"disk_real_mb": `SELECT COALESCE(SUM(a.disk_bytes),0)/1048576 FROM account_usage a JOIN users u ON u.id=a.user_id WHERE u.owner_id=?1 AND u.id<>?2 AND ?3=?3`,
	"bandwidth_mb": `SELECT COALESCE(SUM(MAX(COALESCE(o.bandwidth_mb,p.bandwidth_mb),0)),0) FROM users u LEFT JOIN packages p ON p.id=u.package_id
		LEFT JOIN account_overrides o ON o.user_id=u.id WHERE u.owner_id=?1 AND u.id<>?2 AND ?3=?3`,
	"bandwidth_real_mb": `SELECT COALESCE(SUM(b.bytes),0)/1048576 FROM bw_daily b JOIN domains d ON d.name=b.domain JOIN users u ON u.id=d.user_id WHERE u.owner_id=?1 AND u.id<>?2 AND b.day LIKE ?3||'%'`,
}

// resellerPackageAllowed: which packages a reseller may give to an account.
// With a list only those of the list, otherwise its own ones, and the
// server's with the privilege for them.
func (s *Server) resellerPackageAllowed(ctx context.Context, reseller *store.User, pkg store.Package) error {
	if reseller == nil || reseller.Role != "reseller" {
		return nil
	}
	l := s.resellerLimitsOf(ctx, s.Store.DB, reseller)
	own := pkg.OwnerID != nil && *pkg.OwnerID == reseller.ID
	if l.PackagesOn {
		if _, ok := l.PackageCounts[strconv.FormatInt(pkg.ID, 10)]; !ok {
			return &apiError{Status: 403, Code: "package_not_allowed", Field: "package_id"}
		}
		if own || s.serverPackage(ctx, pkg) {
			return nil
		}
	}
	if own || s.serverPackage(ctx, pkg) && s.may(ctx, reseller, "viewglobalpackages") {
		return nil
	}
	return &apiError{Status: 403, Code: "package_not_owned", Field: "package_id"}
}

// serverPackage: a package of the server, not of a reseller.
func (s *Server) serverPackage(ctx context.Context, pkg store.Package) bool {
	if pkg.OwnerID == nil {
		return true
	}
	o, err := s.userByID(ctx, *pkg.OwnerID)
	return err == nil && o.Role == "admin"
}

// ---- Update Preferences -----------------------------------------------------------

type UpdatePrefs struct {
	Policy     string `json:"policy"`      // security | all | manual
	AutoReboot string `json:"auto_reboot"` // never | when_required
	Hour       int    `json:"hour"`        // of the server's clock, when the updates start
}

func (s *Server) updatePrefs() UpdatePrefs {
	return UpdatePrefs{Policy: s.Store.Get("update_policy", "manual"), AutoReboot: s.Store.Get("update_auto_reboot", "never"), Hour: s.settingInt("update_hour", 3)}
}

func (s *Server) getUpdatePrefs(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	return map[string]any{"prefs": s.updatePrefs(), "last_job": s.Store.Get("update_last_job", "")}, nil
}

func (s *Server) putUpdatePrefs(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	in := UpdatePrefs{Hour: s.settingInt("update_hour", 3)}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Hour < 0 || in.Hour > 23 {
		return nil, badField("invalid_update_policy", "hour")
	}
	switch in.Policy {
	case "security", "all", "manual":
	default:
		return nil, badField("invalid_update_policy", "policy")
	}
	switch in.AutoReboot {
	case "never", "when_required":
	default:
		return nil, badField("invalid_update_policy", "auto_reboot")
	}
	if err := s.Store.Set("update_policy", in.Policy); err != nil {
		return nil, err
	}
	if err := s.Store.Set("update_auto_reboot", in.AutoReboot); err != nil {
		return nil, err
	}
	if in.Hour != s.settingInt("update_hour", 3) {
		if err := s.Store.Set("update_cron", ""); err != nil {
			return nil, err
		}
	}
	if err := s.Store.Set("update_hour", strconv.Itoa(in.Hour)); err != nil {
		return nil, err
	}
	s.audit(r, "server.update_prefs", "", in.Policy+" reboot="+in.AutoReboot, true)
	return map[string]any{"ok": true, "prefs": in}, nil
}

func (s *Server) getUpdatesStatus(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), updatesStatusTimeout)
	defer cancel()
	var st rpc.UpdatesStatus
	if err := s.Agent.Call(ctx, rpc.MUpdatesStatus, rpc.UpdatesStatusReq{SecurityOnly: s.updatePrefs().Policy == "security"}, &st); err != nil {
		var re *rpc.Error
		if errors.As(err, &re) && re.Code == "unknown_method" {
			return rpc.UpdatesStatus{Status: "unsupported", Reason: "agent does not support update status (upgrade xpanel-agent)"}, nil
		}
		return nil, err
	}
	if st.Status == "" {
		st.Status = "unsupported"
		st.Reason = "agent returned no status"
	}
	return st, nil
}

type updatesApplyPayload struct {
	SecurityOnly bool  `json:"security_only"`
	AutoReboot   bool  `json:"auto_reboot"`
	NoKernel     bool  `json:"no_kernel"`
	Services     bool  `json:"services"`
	ActorID      int64 `json:"actor_id"`
}

func (s *Server) postUpdatesApply(w http.ResponseWriter, r *http.Request) (any, error) {
	if err := adminOnly(r); err != nil {
		return nil, err
	}
	p := s.updatePrefs()
	pl := updatesApplyPayload{SecurityOnly: p.Policy == "security", AutoReboot: p.AutoReboot == "when_required", ActorID: userOf(r).ID}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobUpdatesApply, ActorID: userOf(r).ID, Payload: pl})
	if err != nil {
		return nil, err
	}
	_ = s.Store.Set("update_last_job", id)
	s.audit(r, "server.updates_apply", id, "security_only="+strconv.FormatBool(pl.SecurityOnly)+" auto_reboot="+strconv.FormatBool(pl.AutoReboot), true)
	return map[string]any{"job_id": id}, nil
}

// updatesTick installs the updates once a day, unless the policy is manual.
func (s *Server) updatesTick(ctx context.Context, now time.Time) {
	p := s.updatePrefs()
	if p.Policy == "manual" {
		return
	}
	slot := validate.CronPrev(strings.Fields(s.updateTimes()), now, nil)
	done, _ := strconv.ParseInt(s.Store.Get("update_auto_slot", "0"), 10, 64)
	if slot.IsZero() || now.Sub(slot) >= time.Hour || slot.Unix() <= done {
		return
	}
	id, err := s.Jobs().Enqueue(ctx, jobs.Spec{Kind: jobUpdatesApply, Payload: updatesApplyPayload{SecurityOnly: p.Policy == "security", AutoReboot: p.AutoReboot == "when_required"}})
	if err != nil {
		s.Log.Warn("automatic updates", "err", err)
		return
	}
	_ = s.setAll([]string{"update_auto_slot", "update_last_job"}, map[string]string{"update_auto_slot": strconv.FormatInt(slot.Unix(), 10), "update_last_job": id})
}

func (s *Server) runUpdatesApply(ctx context.Context, j *jobs.Job) (any, error) {
	var pl updatesApplyPayload
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, updatesApplyTimeout)
	defer cancel()
	var res rpc.UpdatesApplyResult
	err := s.Agent.Call(cctx, rpc.MUpdatesApply, rpc.UpdatesApply{SecurityOnly: pl.SecurityOnly, AutoReboot: pl.AutoReboot, NoKernel: pl.NoKernel, Services: pl.Services}, &res)
	ok := err == nil && res.Status == "applied"
	detail := res.Status
	if err != nil {
		var re *rpc.Error
		if errors.As(err, &re) {
			detail = re.Code
		} else {
			detail = "agent_error"
		}
	}
	s.auditSystem("server.updates_applied", j.ID, detail, ok)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ---- User Manager (user realm) ------------------------------------------------------
