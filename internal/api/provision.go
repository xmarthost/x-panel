package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
	"github.com/xmarthost/x-panel/templates"
)

func (s *Server) agentCall(r *http.Request, method string, params any, out any) error {
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	if err := s.preBackupCall(ctx, method, params); err != nil { // v0.4 backup_secrets.go
		return err
	}
	err := s.Agent.Call(ctx, method, params, out)
	s.obsxAgent(method, err) // v0.4 obsx.go metrics
	if err == nil && method == rpc.MDBUserPassword {
		s.dbxAfterDBChange(r, method) // v0.4 dbx.go: re-copy the hash to remote mirrors
	}
	return err
}

// undoCtx gives a compensation its own bounded context that survives the
// cancellation of the request that triggered it (CODE-14).
func undoCtx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), 2*time.Minute)
}

func (s *Server) nameservers() []string {
	ns := strings.Fields(s.Store.Get("nameservers", ""))
	if len(ns) == 0 {
		h := s.Cfg.Hostname
		if h == "" {
			h = "server.example.com"
		}
		parent := h
		if i := strings.Index(h, "."); i > 0 && strings.Count(h, ".") >= 2 {
			parent = h[i+1:]
		}
		ns = []string{"ns1." + parent, "ns2." + parent}
	}
	return ns
}

func (s *Server) serverIP() string {
	if ip := s.Store.Get("server_ip", ""); ip != "" {
		return ip
	}
	if s.Cfg.ServerIP != "" {
		return s.Cfg.ServerIP
	}
	return "127.0.0.1"
}

// zoneTemplate returns the default records for a new zone (main/addon/alias
// domains), from the template of Edit Zone Templates (v12_zones.go).
func (s *Server) zoneTemplate(domain, dkim string) []rpc.DNSRecord {
	return s.zoneTemplateIP(tplShared, domain, s.serverIP(), dkim)
}

// unlimitedPackage is what an account without a package may use (G1: the
// zero Package would now mean "none" for every count limit).
func unlimitedPackage() store.Package {
	return store.Package{DiskMB: Unlimited, BandwidthMB: Unlimited, MaxDomains: Unlimited, MaxSubdomains: Unlimited,
		MaxAliases: Unlimited, MaxEmail: Unlimited, MaxDB: Unlimited, MaxFTP: Unlimited, MaxLists: Unlimited, MaxTeam: Unlimited, MailQuotaMB: Unlimited,
		CPUPercent: Unlimited, MemoryMB: Unlimited, MaxTasks: Unlimited}
}

func (s *Server) packageOf(ctx context.Context, u *store.User) store.Package {
	p := unlimitedPackage()
	if u.PackageID != nil {
		got, err := store.One[store.Package](ctx, s.Store.R, `SELECT * FROM packages WHERE id=?`, *u.PackageID)
		switch {
		case err == nil:
			p = got
		case !errors.Is(err, sql.ErrNoRows):
			s.Log.Warn("package lookup", "user", u.Username, "err", err)
		}
	}
	s.applyAccountOverrides(ctx, u, &p) // v0.4 adminx.go (Modify Account overrides)
	return p
}

func (s *Server) domainsOf(ctx context.Context, uid int64) ([]store.Domain, error) {
	return store.Select[store.Domain](ctx, s.Store.DB, `SELECT d.*, COALESCE(p.name,'') AS parent_name FROM domains d
		LEFT JOIN domains p ON p.id=d.parent_id WHERE d.user_id=? ORDER BY CASE d.kind WHEN 'main' THEN 0 WHEN 'addon' THEN 1 WHEN 'sub' THEN 2 ELSE 3 END, d.name`, uid)
}

func (s *Server) phpFor(u *store.User, d store.Domain) string {
	if d.PHPVersion != "" {
		return d.PHPVersion
	}
	if u.PHPVersion != "" {
		return u.PHPVersion
	}
	return s.Store.Get("default_php", "8.3")
}

// stepFunc records a completed (or possibly completed) provisioning step.
type stepFunc func(step, arg string, call func() error) error

func noRecord(_, _ string, call func() error) error { return call() }

// applyWeb regenerates PHP pools and vhosts for every site of an account.
func (s *Server) applyWeb(ctx context.Context, u *store.User) error {
	return s.applyWebRec(ctx, u, noRecord)
}

func (s *Server) applyWebRec(ctx context.Context, u *store.User, rec stepFunc) error {
	doms, err := s.domainsOf(ctx, u.ID)
	if err != nil {
		return err
	}
	pkg := s.packageOf(ctx, u)
	versions := map[string]bool{}
	rules, err := s.redirectsOf(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, d := range doms {
		if d.Kind != "alias" {
			versions[s.phpFor(u, d)] = true
		}
	}
	mem := "256M"
	maxChildren := 10
	if pkg.MemoryMB > 0 && pkg.MemoryMB < 512 {
		mem = "128M"
		maxChildren = 5
	}
	for v := range versions {
		if err := rec("pool", v, func() error {
			_, _ = mem, maxChildren // v0.4 usagex: defaults now live in phpPoolSpec (+ saved php_ini settings)
			return s.Agent.Call(ctx, rpc.MPHPPoolApply, s.phpPoolSpec(ctx, u, v, pkg), nil)
		}); err != nil {
			return err
		}
	}
	for _, d := range doms {
		if d.Kind == "alias" {
			continue
		}
		v := s.vhostOf(u, d, doms, rules)
		v.Later = ctx.Value(kLater) != nil
		if err := rec("vhost", d.Name, func() error { return s.Agent.Call(ctx, rpc.MVhostApply, v, nil) }); err != nil {
			return err
		}
		if err := s.webxFollow(ctx, d); err != nil {
			s.Log.Warn("web settings of a new site", "domain", d.Name, "err", err)
		}
	}
	// Drop pools for versions no longer used, so php-fpm never keeps a pool
	// for a version the account left (SYS-9).
	for _, v := range distro.AllPHP {
		if !versions[v] {
			if err := s.Agent.Call(ctx, rpc.MPHPPoolRemove, rpc.PHPPoolRef{User: u.Username, Version: v}, nil); err != nil {
				s.Log.Warn("php pool cleanup", "user", u.Username, "version", v, "err", err)
			}
		}
	}
	return nil
}

type laterKey struct{}

var kLater laterKey

// applyWebOnce writes the web server files of an account and loads them once,
// not once for each site. When the web server refuses them, every site is done
// on its own, which takes back the one that does not work and returns its error.
func (s *Server) applyWebOnce(ctx context.Context, u *store.User) error {
	err := s.applyWeb(context.WithValue(ctx, kLater, true), u)
	if err == nil {
		err = s.Agent.Call(ctx, rpc.MWebReload, rpc.Empty{}, nil)
	}
	if err == nil {
		return nil
	}
	s.Log.Warn("web server files", "user", u.Username, "err", err)
	return s.applyWeb(ctx, u)
}

// applyWebAll writes the web server files of many accounts and loads them once
// at the end. When the web server refuses them, or one account fails, that
// account is done again on its own, which takes back what does not work.
func (s *Server) applyWebAll(ctx context.Context, ids []int64) (done int, failed map[string]string) {
	failed = map[string]string{}
	run := func(ctx context.Context, ids []int64) (bad []int64) {
		for _, id := range ids {
			if ctx.Err() != nil {
				return append(bad, id)
			}
			u, err := s.userByID(ctx, id)
			if err == nil {
				err = s.applyWeb(ctx, &u)
			}
			if err != nil {
				failed[u.Username] = errCode(err)
				s.Log.Warn("web server files", "user", u.Username, "err", err)
				bad = append(bad, id)
			}
		}
		return bad
	}
	again := run(context.WithValue(ctx, kLater, true), ids)
	if err := s.Agent.Call(ctx, rpc.MWebReload, rpc.Empty{}, nil); err != nil {
		s.Log.Warn("web server files", "err", err)
		again = ids
	}
	clear(failed)
	run(ctx, again)
	return len(ids) - len(failed), failed
}

// refreshVhosts writes the web server files of every account again when an
// update brought new templates. It runs once per template version; when one
// account fails, the next start tries again.
func (s *Server) refreshVhosts(ctx context.Context) {
	want := strconv.Itoa(templates.Version)
	if s.Store.Get("web.template_version", "") == want {
		return
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT DISTINCT user_id FROM domains ORDER BY user_id`)
	if err != nil {
		s.Log.Warn("refresh vhosts", "err", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return
	}
	if _, failed := s.applyWebAll(ctx, ids); len(failed) == 0 && ctx.Err() == nil {
		if err := s.Store.Set("web.template_version", want); err != nil {
			s.Log.Warn("refresh vhosts", "err", err)
		}
		s.Log.Info("web server files written again", "accounts", len(ids), "template", want)
	}
}

type CreateAccountReq struct {
	Username  string `json:"username"`
	Domain    string `json:"domain"`
	Password  string `json:"password"`
	Email     string `json:"email"`
	PackageID int64  `json:"package_id"`
	Role      string `json:"role,omitempty"` // user (default) or reseller
	// reseller only (G1): -1/null/absent = unlimited, 0 = none
	MaxAccounts Limit `json:"max_accounts,omitempty"`
	// reseller only: total disk (MB) it may allocate; -1/null/absent = no pool limit; 0 is invalid
	ResellerDiskMB Limit  `json:"reseller_disk_mb,omitempty"`
	Lang           string `json:"lang,omitempty"`
	WebMode        string `json:"web_mode,omitempty"`
	// absent: what the package says
	Shell       string `json:"shell,omitempty"` // none | jailed | normal
	DedicatedIP *bool  `json:"dedicated_ip,omitempty"`
	Digest      bool   `json:"digest,omitempty"` // Web Disk: Digest Authentication (webdigest.go)
	// custom limits instead of the package's (keys as in Modify Account)
	Limits map[string]*int64 `json:"limits,omitempty"`
	// DNS zone
	NoDMARC     bool `json:"no_dmarc,omitempty"`
	RegistrarNS bool `json:"registrar_ns,omitempty"` // use the name servers the domain has now
	ReplaceZone bool `json:"replace_zone,omitempty"` // administrators: replace a zone of the server itself
}

// ---- provisioning steps (saga) ----------------------------------------------

// definitive reports whether an agent error proves the action did not happen
// (validation/refusal, or the agent was never reached). Timeouts and broken
// connections leave the outcome unknown.
func definitive(err error) bool {
	var re *rpc.Error
	if !errors.As(err, &re) {
		return true
	}
	switch re.Code {
	case "agent_io", "agent_timeout", "agent_response_too_large":
		return false
	}
	return true
}

// recorder returns a stepFunc that writes each step to provision_steps
// before running it (intent), and drops the record when the agent
// definitively did not perform it. A crash between the agent call and the
// bookkeeping therefore never leaks an object: reconciliation compensates
// every recorded step, and every compensation is idempotent.
func (s *Server) recorder(ctx context.Context, userID int64) stepFunc {
	return func(step, arg string, call func() error) error {
		var seq int64
		if err := s.Store.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM provision_steps WHERE user_id=?`, userID).Scan(&seq); err != nil {
			return err
		}
		if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO provision_steps(user_id,seq,step,arg,done_at) VALUES(?,?,?,?,?)`,
			userID, seq, step, arg, s.Now().Unix()); err != nil {
			return err
		}
		err := call()
		if err != nil && definitive(err) {
			if _, derr := s.Store.DB.ExecContext(context.WithoutCancel(ctx), `DELETE FROM provision_steps WHERE user_id=? AND seq=?`, userID, seq); derr != nil {
				s.Log.Warn("provision step bookkeeping", "err", derr)
			}
		}
		return err
	}
}

type provStep struct {
	Seq  int64  `db:"seq"`
	Step string `db:"step"`
	Arg  string `db:"arg"`
}

// compensate undoes the recorded steps of an account in reverse order, each
// with its own bounded context, and returns the failures.
func (s *Server) compensate(parent context.Context, userID int64, username string) []string {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 10*time.Minute)
	defer cancel()
	steps, err := store.Select[provStep](ctx, s.Store.DB, `SELECT seq, step, arg FROM provision_steps WHERE user_id=? ORDER BY seq DESC`, userID)
	if err != nil {
		return []string{err.Error()}
	}
	var errs []string
	for _, st := range steps {
		sctx, scancel := undoCtx(ctx)
		var err error
		switch st.Step {
		case "zone":
			err = s.Agent.Call(sctx, rpc.MDNSZoneDelete, rpc.ZoneRef{Owner: username, Zone: st.Arg}, nil)
		case "mail":
			err = s.Agent.Call(sctx, rpc.MMailDomainOff, rpc.MailDomain{User: username, Domain: st.Arg}, nil)
		case "vhost":
			err = s.Agent.Call(sctx, rpc.MVhostRemove, rpc.DomainRef{Owner: username, Domain: st.Arg}, nil)
		case "pool":
			err = s.Agent.Call(sctx, rpc.MPHPPoolRemove, rpc.PHPPoolRef{User: username, Version: st.Arg}, nil)
		case "account":
			// the agent refuses accounts it did not create (ownership marker)
			err = s.Agent.Call(sctx, rpc.MAccountTerminate, rpc.AccountRef{User: username}, nil)
		}
		scancel()
		if err != nil {
			errs = append(errs, st.Step+" "+st.Arg+": "+err.Error())
			continue
		}
		if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM provision_steps WHERE user_id=? AND seq=?`, userID, st.Seq); err != nil {
			errs = append(errs, err.Error())
		}
	}
	return errs
}

// rollbackAccount compensates a failed CreateAccount and removes its rows
// once every step is undone.
func (s *Server) rollbackAccount(ctx context.Context, userID int64, username string) {
	errs := s.compensate(ctx, userID, username)
	if len(errs) > 0 {
		s.Log.Error("account rollback incomplete; will retry", "user", username, "errors", strings.Join(errs, "; "))
		return // the row stays in 'provisioning'; reconcileProvisioning retries
	}
	dctx, cancel := undoCtx(ctx)
	defer cancel()
	if _, err := s.Store.DB.ExecContext(dctx, `DELETE FROM users WHERE id=?`, userID); err != nil {
		s.Log.Error("account rollback: delete row", "user", username, "err", err)
	}
}

// reconcileStartup rolls back every account left in 'provisioning' by an
// earlier process (killed mid-create) and resumes interrupted terminations
// right at start instead of after the 30-minute grace period: re-creating
// the same account used to fail with 409 for half an hour (R2-PERF-5).
// Rows created by this process are never touched.
func (s *Server) reconcileStartup(ctx context.Context) {
	// an account is only busy while its move/rename job exists (accountsx.go)
	if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM account_relocations WHERE job_id NOT IN (SELECT id FROM jobs WHERE status IN ('queued','running'))`); err != nil {
		s.Log.Warn("reconcile relocations", "err", err)
	}
	s.reconcileBefore(ctx, s.startedAt.Unix())
}

// reconcileProvisioning finishes work interrupted by a crash: accounts stuck
// in 'provisioning' are rolled back, accounts in 'terminating' are terminated.
func (s *Server) reconcileProvisioning(ctx context.Context, olderThan time.Duration) {
	s.reconcileBefore(ctx, s.Now().Add(-olderThan).Unix())
}

func (s *Server) reconcileBefore(ctx context.Context, cut int64) {
	users, err := store.Select[store.User](ctx, s.Store.DB, userSelect+` WHERE (u.status='provisioning' AND u.created_at<?) OR u.status='terminating'`, cut)
	if err != nil {
		s.Log.Warn("reconcile", "err", err)
		return
	}
	for _, u := range users {
		if ctx.Err() != nil {
			return
		}
		if u.Status == "provisioning" {
			s.Log.Warn("rolling back interrupted account creation", "user", u.Username)
			s.rollbackAccount(ctx, u.ID, u.Username)
			continue
		}
		s.Log.Warn("resuming interrupted account termination", "user", u.Username)
		if err := s.TerminateAccount(ctx, &u); err != nil {
			s.Log.Warn("terminate retry", "user", u.Username, "err", err)
		}
	}
}

// ---- domain ownership --------------------------------------------------------

// reservedNames are the server's own hostnames (panel hostname, nameservers).
func (s *Server) reservedNames() []string {
	reserved := []string{}
	if h := strings.ToLower(strings.TrimSuffix(s.Cfg.Hostname, ".")); h != "" {
		reserved = append(reserved, h)
	}
	for _, ns := range s.nameservers() {
		reserved = append(reserved, strings.ToLower(strings.TrimSuffix(ns, ".")))
	}
	return reserved
}

func isSubdomainOf(name, parent string) bool {
	return parent != "" && strings.HasSuffix(name, "."+parent)
}

// checkDomainClaim refuses names a tenant must not own (SEC-6 / CODE-4):
//   - the panel hostname, the nameserver hosts and anything below them;
//   - a parent of those names (that zone would be authoritative for them),
//     unless an administrator creates it (the operator's own domain);
//   - any name below, or above, a domain owned by another account.
//
// reserved comes from reservedNames(), computed before any transaction
// (the store has a single connection: no s.Store.DB use inside a Tx).
func (s *Server) checkDomainClaim(ctx context.Context, q store.Querier, reserved []string, ownerID int64, name string, isAdmin bool) error {
	for _, r := range reserved {
		if name == r || isSubdomainOf(name, r) && !s.tweakOn("hostname_subdomains") {
			return &apiError{Status: 403, Code: "domain_reserved", Message: "this name belongs to the server itself"}
		}
		if isSubdomainOf(r, name) && !isAdmin {
			return &apiError{Status: 403, Code: "domain_reserved", Message: "this domain contains the server's own hostnames"}
		}
	}
	if s.tweakOn("domains_across_accounts") {
		return nil
	}
	var parents []any
	labels := strings.Split(name, ".")
	for i := 1; i < len(labels)-1; i++ {
		parents = append(parents, strings.Join(labels[i:], "."))
	}
	query := `SELECT COUNT(*) FROM domains WHERE user_id<>? AND (name LIKE ?`
	args := []any{ownerID, "%." + name}
	if len(parents) > 0 {
		query += ` OR name IN (?` + strings.Repeat(",?", len(parents)-1) + `)`
		args = append(args, parents...)
	}
	query += `)`
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if n > 0 {
		return conflict("domain_owned_by_another_account")
	}
	return nil
}

// ---- reseller limits (CODE-9) ------------------------------------------------

// resellerPackageOK checks a package a reseller defines: which limits it may
// leave open, and that one account fits into its disk space.
func (s *Server) resellerPackageOK(ctx context.Context, p store.Package, reseller *store.User) error {
	open := s.unlimitedOK(ctx, s.Store.R, reseller)
	for _, l := range []struct {
		k string
		v int64
	}{{"disk_mb", p.DiskMB}, {"max_domains", p.MaxDomains}, {"max_subdomains", p.MaxSubdomains},
		{"max_aliases", p.MaxAliases}, {"max_email", p.MaxEmail}, {"max_db", p.MaxDB}, {"max_ftp", p.MaxFTP},
		{"cpu_percent", p.CPUPercent}, {"memory_mb", p.MemoryMB}, {"max_tasks", p.MaxTasks}} {
		if !limited(l.v) && !open(l.k) {
			return &apiError{Status: 403, Code: "reseller_unlimited_not_allowed", Message: l.k, Field: l.k}
		}
	}
	if limited(reseller.ResellerDiskMB) && p.DiskMB > reseller.ResellerDiskMB && !s.resellerLimitsOf(ctx, s.Store.R, reseller).DiskOver {
		return &apiError{Status: 409, Code: "limit_reached", Message: "reseller_disk", Field: "disk_mb", Max: reseller.ResellerDiskMB}
	}
	return s.packagePrivs(ctx, reseller, p)
}

// checkResellerAllocation enforces the limits of a reseller inside the
// caller's transaction: number of accounts (when adding), accounts of the
// package, disk space and traffic. excludeUser is the account being changed.
func (s *Server) checkResellerAllocation(ctx context.Context, tx *sql.Tx, reseller *store.User, pkg store.Package, excludeUser int64, adding bool) error {
	l := s.resellerLimitsOf(ctx, tx, reseller)
	if adding && limited(l.MaxAccounts) {
		n, err := txCount(ctx, tx, `SELECT COUNT(*) FROM users WHERE owner_id=?`, reseller.ID)
		if err != nil {
			return err
		}
		if int64(n) >= l.MaxAccounts {
			return limitReached("accounts")
		}
	}
	if max, ok := l.PackageCounts[strconv.FormatInt(pkg.ID, 10)]; ok && l.PackagesOn && limited(max) {
		n, err := txCount(ctx, tx, `SELECT COUNT(*) FROM users WHERE owner_id=? AND package_id=? AND id<>?`, reseller.ID, pkg.ID, excludeUser)
		if err != nil {
			return err
		}
		if int64(n) >= max {
			return limitReached("package_accounts")
		}
	}
	for _, x := range []struct {
		max, add   int64
		over       bool
		key, label string
	}{{l.DiskMB, pkg.DiskMB, l.DiskOver, "disk", "reseller_disk"}, {l.BandwidthMB, pkg.BandwidthMB, l.BandwidthOver, "bandwidth", "reseller_bandwidth"}} {
		if !limited(x.max) {
			continue
		}
		q, add := resellerUse[x.key+"_mb"], x.add
		if x.over {
			q, add = resellerUse[x.key+"_real_mb"], 1 // room for something at least
		} else if !limited(x.add) {
			return &apiError{Status: 403, Code: "reseller_unlimited_not_allowed", Message: x.key + "_mb", Field: x.key + "_mb"}
		}
		var used int64
		if err := tx.QueryRowContext(ctx, q, reseller.ID, excludeUser, s.Now().UTC().Format("2006-01")).Scan(&used); err != nil {
			return err
		}
		if used+add > x.max {
			return &apiError{Status: 409, Code: "limit_reached", Message: x.label, Field: x.key + "_mb", Max: x.max}
		}
	}
	return nil
}

// ---- create ------------------------------------------------------------------

// CreateAccount provisions a full hosting account. owner is the creating
// admin/reseller. It runs as a saga (CODE-5): the user and main domain rows
// are inserted in one transaction with status 'provisioning', every agent
// side effect is recorded in provision_steps, and on any failure the
// recorded steps are compensated in reverse order before the rows go.
func (s *Server) CreateAccount(ctx context.Context, owner *store.User, in CreateAccountReq) (*store.User, []Warning, error) {
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	if err := maxLen("username", in.Username, 16); err != nil {
		return nil, nil, err
	}
	if err := validate.Username(in.Username); err != nil {
		return nil, nil, badField(err.Error(), "username")
	}
	dom, err := validate.NormalizeDomain(in.Domain)
	if err != nil {
		return nil, nil, fieldErr(err, "domain", validate.MaxDomain)
	}
	in.Domain = dom
	if err := s.passwordErr("createacct", in.Password, "password"); err != nil {
		return nil, nil, err
	}
	if err := maxLen("email", in.Email, 254); err != nil {
		return nil, nil, err
	}
	if in.Email != "" && validate.Email(in.Email) != nil {
		return nil, nil, badField("invalid_email", "email")
	}
	if in.Lang != "" && validate.Lang(in.Lang) != nil {
		return nil, nil, badField("invalid_language", "lang")
	}
	maxAccounts, resellerDisk := in.MaxAccounts.or(Unlimited), in.ResellerDiskMB.or(Unlimited)
	if err := checkCount("max_accounts", maxAccounts); err != nil {
		return nil, nil, err
	}
	if err := checkSize("reseller_disk_mb", resellerDisk, maxSizeMB); err != nil {
		return nil, nil, err
	}
	role := "user"
	switch in.Role {
	case "reseller":
		if owner.Role != "admin" {
			// R2-UX-02: a clear code instead of the generic forbidden
			return nil, nil, &apiError{Status: 403, Code: "reseller_cannot_create_reseller", Field: "role"}
		}
		role = "reseller"
	case "", "user":
		maxAccounts, resellerDisk = Unlimited, Unlimited
	default:
		return nil, nil, badField("invalid_role", "role")
	}
	explicitMode := in.WebMode
	if in.WebMode == "" {
		in.WebMode = s.Store.Get("web_mode", "nginx-apache")
	}
	if explicitMode == "nginx-apache" && !s.featureOn("apache") {
		// asked for explicitly on a server without Apache (R2-SYS-16)
		return nil, nil, &apiError{Status: 409, Code: "feature_disabled", Field: "apache", Message: "apache is not installed on this server (install profile)"}
	}
	if in.WebMode != "nginx" || !s.featureOn("apache") {
		if !s.featureOn("apache") {
			in.WebMode = "nginx" // minimal profile (SYS-5 / H-2)
		} else {
			in.WebMode = "nginx-apache"
		}
	}
	pkg, err := store.One[store.Package](ctx, s.Store.DB, `SELECT * FROM packages WHERE id=?`, in.PackageID)
	if err != nil {
		return nil, nil, badField("invalid_package", "package_id")
	}
	if in.Shell == "" {
		in.Shell = pkg.Shell
	}
	switch in.Shell {
	case "none", "jailed", "normal":
	default:
		return nil, nil, badField("invalid_shell", "shell")
	}
	if in.Lang == "" {
		in.Lang = pkg.Lang
	}
	if err := s.checkLimitOverrides(ctx, withoutDomainLimits(in.Limits), owner); err != nil {
		return nil, nil, err
	}
	for _, k := range domainLimits {
		if err := validOverride(in.Limits[k], k); err != nil {
			return nil, nil, err
		}
	}
	if err := s.resellerPackageAllowed(ctx, owner, pkg); err != nil { // R2-UX-03
		return nil, nil, err
	}
	if in.Shell != "none" {
		if err := s.mustMay(ctx, owner, "shell", "allow-shell"); err != nil {
			return nil, nil, err
		}
	}
	if len(in.Limits) > 0 {
		if err := s.mustMay(ctx, owner, "limits", "edit-account"); err != nil {
			return nil, nil, err
		}
	}
	custom := map[string]int64{}
	for k, v := range withoutDomainLimits(in.Limits) {
		if v != nil {
			custom[k] = *v
		}
	}
	setLimits(&pkg, custom)
	// never adopt an existing Linux account (SEC-5): ask the agent first
	var ex rpc.AccountExistsResult
	if err := s.Agent.Call(ctx, rpc.MAccountExists, rpc.AccountRef{User: in.Username}, &ex); err != nil {
		return nil, nil, err
	}
	// An account the panel itself created (ownership marker) whose panel row
	// is gone - the API or agent was killed mid-create - is adopted by the
	// agent instead of blocking the name forever (R2-PERF-15). The username
	// check in the transaction below still refuses a name a panel row uses.
	if ex.Exists && !ex.Managed {
		return nil, nil, conflict("username_taken_on_server")
	}
	hash, err := s.hashPassword(ctx, in.Password)
	if err != nil {
		return nil, nil, err
	}
	ownIP, sharedIP := "", false
	if (in.DedicatedIP == nil && pkg.DedicatedIP) || (in.DedicatedIP != nil && *in.DedicatedIP) {
		if ownIP, err = s.freeIP(ctx, owner); err != nil {
			return nil, nil, err
		}
	} else if ownIP = s.resellerMainIP(ctx, owner); ownIP != "" {
		sharedIP = true
	}
	if in.ReplaceZone && owner.Role == "admin" {
		if err := s.dropServerZone(ctx, in.Domain); err != nil {
			return nil, nil, err
		}
	}
	now := s.Now().Unix()
	reserved := s.reservedNames()
	var uid int64
	theme := s.defaultTheme("user")
	err = s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if owner.Role == "reseller" {
			if err := s.checkResellerAllocation(ctx, tx, owner, pkg, 0, true); err != nil {
				return err
			}
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username=?`, in.Username).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return conflict("username_taken")
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM domains WHERE name=?`, in.Domain).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return conflict("domain_taken")
		}
		if err := s.checkDomainClaim(ctx, tx, reserved, 0, in.Domain, owner.Role == "admin"); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO users(username,role,owner_id,package_id,email,password_hash,lang,theme,status,system_user,home,primary_domain,php_version,web_mode,max_accounts,reseller_disk_mb,created_at)
			VALUES(?,?,?,?,?,?,?,?,'provisioning',1,?,?,?,?,?,?,?)`, in.Username, role, owner.ID, pkg.ID, in.Email, hash, in.Lang, theme,
			"/home/"+in.Username, in.Domain, pkg.PHPVersion, in.WebMode, maxAccounts, resellerDisk, now)
		if err != nil {
			return err
		}
		if uid, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO domains(user_id,name,kind,docroot,created_at) VALUES(?,?,'main','public_html',?)`, uid, in.Domain, now); err != nil {
			return err
		}
		if ownIP != "" {
			if n, err := txCount(ctx, tx, `SELECT COUNT(*) FROM account_ips WHERE ip=? AND NOT (shared=1 AND ?)`, ownIP, sharedIP); err != nil {
				return err
			} else if n > 0 {
				return conflict("ip_in_use")
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO account_ips(user_id,ip,shared,updated_at) VALUES(?,?,?,?)`, uid, ownIP, sharedIP, now); err != nil {
				return err
			}
		}
		if in.Shell == "none" && len(in.Limits) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO account_overrides(user_id,shell_access,shell_jailed,max_addon_domains,max_subdomains,updated_at) VALUES(?,?,?,?,?,?)`,
			uid, in.Shell != "none", in.Shell == "jailed", in.Limits["max_addon_domains"], in.Limits["max_subdomains"], now); err != nil {
			return err
		}
		return saveLimitOverrides(ctx, tx, uid, custom)
	})
	if err != nil {
		return nil, nil, err
	}
	steps := []string{}
	record := s.recorder(ctx, uid)
	rec := func(step, arg string, call func() error) error {
		err := record(step, arg, call)
		if err == nil {
			steps = append(steps, step)
		}
		return err
	}
	fail := func(err error) (*store.User, []Warning, error) {
		s.rollbackAccount(ctx, uid, in.Username)
		return nil, nil, err
	}
	var cr rpc.AccountCreateResult
	if err := rec("account", in.Username, func() error {
		return s.Agent.Call(ctx, rpc.MAccountCreate, rpc.AccountCreate{Base: s.newHome(ctx), User: in.Username, Password: in.Password, QuotaMB: agentLimit(pkg.DiskMB),
			CPUQuota: int(agentLimit(pkg.CPUPercent)), MemoryMB: agentLimit(pkg.MemoryMB), MaxTasks: int(agentLimit(pkg.MaxTasks)), ShellSFTP: true, Adopt: ex.Managed}, &cr)
	}); err != nil {
		return fail(err)
	}
	home := cr.Home
	if home == "" {
		home = "/home/" + in.Username
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET uid=?, home=? WHERE id=?`, cr.UID, home, uid); err != nil {
		return fail(err)
	}
	u, err := s.userByID(ctx, uid)
	if err != nil {
		return fail(err)
	}
	if err := s.applyWebRec(ctx, &u, rec); err != nil {
		return fail(err)
	}
	ns := s.nameserversFor(ctx, &u)
	if in.RegistrarNS {
		if got := registrarNS(ctx, in.Domain); len(got) > 0 {
			ns = got
		}
	}
	dkim := ""
	if s.Store.Get("feature_mail", "1") == "1" {
		var md rpc.MailDomainResult
		if err := rec("mail", in.Domain, func() error {
			return s.Agent.Call(ctx, rpc.MMailDomainOn, rpc.MailDomain{User: u.Username, Domain: in.Domain}, &md)
		}); err != nil {
			return fail(err)
		}
		dkim = md.DKIMRecord
	}
	if s.Store.Get("feature_dns", "1") == "1" {
		if err := rec("zone", in.Domain, func() error {
			return s.Agent.Call(ctx, rpc.MDNSZoneCreate, rpc.DNSZone{Owner: u.Username, Zone: in.Domain, Records: s.accountZone(in, s.accountIP(ctx, uid), dkim, ns)}, nil)
		}); err != nil {
			return fail(err)
		}
	}
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET status='active' WHERE id=?`, uid); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM provision_steps WHERE user_id=?`, uid)
		return err
	}); err != nil {
		return fail(err)
	}
	var warnings []Warning
	if ownIP != "" {
		steps = append(steps, "ip")
	}
	if in.Shell != "none" {
		if st := s.sshJail(ctx); st != "applied" {
			warnings = append(warnings, warn(WarnSSHJailNotApplied, "ssh", st))
		} else {
			steps = append(steps, "shell")
		}
	}
	if in.Digest {
		if err := s.digestSet(ctx, uid, in.Username, hash, in.Password); err != nil {
			s.Log.Warn("web disk: digest", "err", err)
		}
	}
	u.Status, u.Steps, u.NS, u.Shell = "active", steps, ns, in.Shell
	s.autoSSLSoon(ctx, uid)
	return &u, warnings, nil
}

// domainLimits are the custom limits stored in their own columns.
var domainLimits = []string{"max_addon_domains", "max_subdomains"}

func withoutDomainLimits(in map[string]*int64) map[string]*int64 {
	out := map[string]*int64{}
	for k, v := range in {
		if k != domainLimits[0] && k != domainLimits[1] {
			out[k] = v
		}
	}
	return out
}

// freeIP is an address of this server no account uses, that is not a shared
// one, and that the owner of the new account may give away.
func (s *Server) freeIP(ctx context.Context, owner *store.User) (string, error) {
	allowed := s.delegatedIPs(ctx, owner)
	var nets rpc.NetIPsResult
	if err := s.Agent.Call(ctx, rpc.MNetIPs, struct{}{}, &nets); err != nil {
		return "", err
	}
	for _, ifc := range nets.Interfaces {
		for _, ad := range ifc.Addrs {
			a, err := netip.ParseAddr(ad.IP)
			if err != nil || !a.Is4() || a.IsLoopback() || a.IsLinkLocalUnicast() || ad.IP == s.serverIP() || !allowed(ad.IP) {
				continue
			}
			var n int
			if s.Store.DB.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM account_ips WHERE ip=?1)+(SELECT COUNT(*) FROM reseller_limits WHERE main_ip=?1)`, ad.IP).Scan(&n) == nil && n == 0 && !s.ipReserved(ctx, ad.IP) {
				return ad.IP, nil
			}
		}
	}
	return "", &apiError{Status: 409, Code: "no_free_ip", Field: "dedicated_ip"}
}

// dropServerZone removes a zone that belongs to the server itself, so that a
// new account can have the domain. Zones of accounts are never touched.
func (s *Server) dropServerZone(ctx context.Context, name string) error {
	var id int64
	err := s.Store.DB.QueryRowContext(ctx, `SELECT d.id FROM domains d JOIN users u ON u.id=d.user_id WHERE d.name=? AND u.username=?`, name, rootUser).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.Agent.Call(ctx, rpc.MDNSZoneDelete, rpc.ZoneRef{Owner: rootUser, Zone: name}, nil); err != nil {
		return err
	}
	_, err = s.Store.DB.ExecContext(ctx, `DELETE FROM domains WHERE id=?`, id)
	return err
}

// registrarNS asks DNS which name servers the domain has now.
func registrarNS(ctx context.Context, domain string) []string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	found, err := devxNetResolver.LookupNS(ctx, domain)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, n := range found {
		if h := strings.ToLower(strings.TrimSuffix(n.Host, ".")); validate.Domain(h) == nil {
			out = append(out, h)
		}
	}
	return out
}

// accountZone is the zone of a new account: the zone template with the DNS
// choices of the form.
func (s *Server) accountZone(in CreateAccountReq, ip, dkim string, ns []string) []rpc.DNSRecord {
	kind := tplStandard
	if ip == s.serverIP() {
		kind = tplShared
	}
	return s.newZoneRecords(in.Domain, s.zoneTemplateNS(kind, in.Domain, ip, dkim, ns), !in.NoDMARC)
}

// ---- terminate ---------------------------------------------------------------

// TerminateAccount removes everything an account owns, then the account
// (CODE-16). The row is marked 'terminating' first; every step is idempotent;
// if any step fails the row stays (and the error is returned), so a retry
// (admin or reconcileProvisioning) finishes the job instead of orphaning
// resources.
func (s *Server) TerminateAccount(ctx context.Context, u *store.User) error {
	s.compatBefore("Whostmgr", "Accounts::Remove", s.compatAbout(ctx, u.Username))
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET status='terminating' WHERE id=?`, u.ID); err != nil {
		return err
	}
	if err := s.forgetMoved(ctx, u.ID); err != nil {
		return err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, u.ID); err != nil {
		return err
	}
	doms, err := s.domainsOf(ctx, u.ID)
	if err != nil {
		return err
	}
	dbs, err := store.Select[store.Database](ctx, s.Store.DB, `SELECT *, '' AS users FROM databases WHERE user_id=?`, u.ID)
	if err != nil {
		return err
	}
	dbu, err := store.Select[store.DBUser](ctx, s.Store.DB, `SELECT *, '' AS dbs FROM db_users WHERE user_id=?`, u.ID)
	if err != nil {
		return err
	}
	ftps, err := store.Select[store.FTPAccount](ctx, s.Store.DB, `SELECT * FROM ftp_accounts WHERE user_id=?`, u.ID)
	if err != nil {
		return err
	}
	fwds, err := store.Select[store.Forwarder](ctx, s.Store.DB, `SELECT * FROM forwarders WHERE user_id=?`, u.ID)
	if err != nil {
		return err
	}
	var errs []string
	call := func(method string, params any) {
		if err := s.Agent.Call(ctx, method, params, nil); err != nil {
			if agentCode(err) == "no_such_user" {
				return // the Linux account is already gone (retry after a crash): nothing left to remove
			}
			errs = append(errs, method+": "+err.Error())
		}
	}
	for _, f := range ftps {
		call(rpc.MFTPDelete, rpc.FTPRef{Owner: u.Username, Login: f.Login})
	}
	for _, d := range dbs {
		call(rpc.MDBDrop, rpc.DBRef{Owner: u.Username, Name: d.Name})
	}
	for _, d := range dbu {
		call(rpc.MDBUserDrop, rpc.DBUserRef{Owner: u.Username, User: d.Name})
	}
	call(rpc.MPGPurge, rpc.PGSizesReq{Owner: u.Username})
	// phpMyAdmin SSO user (never in db_users) keeps grants otherwise
	call(rpc.MDBUserDrop, rpc.DBUserRef{Owner: u.Username, User: pmaUserName(u.Username)})
	call(rpc.MDBUserDrop, rpc.DBUserRef{Owner: u.Username, User: u.Username + "_" + rpc.DBLoaderSuffix})
	seen := map[string]bool{}
	for _, f := range fwds {
		if !seen[f.Source] {
			seen[f.Source] = true
			call(rpc.MMailForwardDel, rpc.MailForwardRef{Owner: u.Username, Source: f.Source})
		}
	}
	for _, d := range doms {
		if d.Kind != "alias" {
			call(rpc.MVhostRemove, rpc.DomainRef{Owner: u.Username, Domain: d.Name})
		}
		if d.Kind != "sub" {
			call(rpc.MMailDomainOff, rpc.MailDomain{User: u.Username, Domain: d.Name})
			call(rpc.MDNSZoneDelete, rpc.ZoneRef{Owner: u.Username, Zone: d.Name})
		}
	}
	for _, v := range distro.AllPHP {
		call(rpc.MPHPPoolRemove, rpc.PHPPoolRef{User: u.Username, Version: v})
	}
	if len(errs) > 0 {
		return fmt.Errorf("terminate %s incomplete (will be retried): %s", u.Username, strings.Join(errs, "; "))
	}
	if u.SystemUser {
		if err := s.Agent.Call(ctx, rpc.MAccountTerminate, rpc.AccountRef{User: u.Username}, nil); err != nil {
			return err
		}
	}
	if err := s.dropIP6(ctx, u); err != nil {
		s.Log.Warn("terminate: ipv6 address", "user", u.Username, "err", err)
	}
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM pma_users WHERE owner_id=?`, u.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM provision_steps WHERE user_id=?`, u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id=?`, u.ID)
		return err
	}); err != nil {
		return err
	}
	s.restoreZones(ctx, u.ID) // keepdns.go: only when it was asked for
	return nil
}

// SetSuspended suspends or unsuspends an account (system login + all vhosts).
func (s *Server) SetSuspended(ctx context.Context, u *store.User, suspend bool, reason string) error {
	if u.SystemUser {
		if err := s.Agent.Call(ctx, rpc.MAccountSuspend, rpc.AccountSuspend{User: u.Username, Suspend: suspend}, nil); err != nil {
			return err
		}
	}
	status, at := "active", int64(0)
	if suspend {
		status, at = "suspended", s.Now().Unix()
		if u.Status == "suspended" && u.SuspendedAt > 0 {
			at = u.SuspendedAt // only the reason or the lock changed
		}
	} else {
		reason, u.SuspendLocked = "", false
		if err := s.forgetMoved(ctx, u.ID); err != nil { // all logins work again
			return err
		}
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET status=?, suspend_reason=?, suspended_at=?, suspend_locked=?, version=version+1 WHERE id=?`, status, reason, at, u.SuspendLocked, u.ID); err != nil {
		// keep OS state and panel state in agreement (CODE-15)
		uctx, cancel := undoCtx(ctx)
		defer cancel()
		if u.SystemUser {
			if rerr := s.Agent.Call(uctx, rpc.MAccountSuspend, rpc.AccountSuspend{User: u.Username, Suspend: !suspend}, nil); rerr != nil {
				s.Log.Error("suspend: could not revert system state", "user", u.Username, "err", rerr)
			}
		}
		return err
	}
	u.Status = status
	s.mailSoon(ctx)
	if suspend {
		if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, u.ID); err != nil {
			return err
		}
	}
	if !u.SystemUser {
		return nil
	}
	if err := s.applyWeb(ctx, u); err != nil {
		return err
	}
	if err := s.userdirSync(ctx); err != nil { // a suspended account is not reachable as /~user either
		s.Log.Warn("user directories", "err", err) // tried again every ten minutes
	}
	return nil
}
