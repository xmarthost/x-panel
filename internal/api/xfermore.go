// SPDX-License-Identifier: Apache-2.0

package api

// Account transfers, second part: everything besides files and mailboxes
// (passwords, database users, FTP, cron, certificates, packages), uploads of
// archives and transfers straight from another server.

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/dnsx"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
	"github.com/xmarthost/x-panel/internal/xfer"
)

const (
	jobXferCopy     = "xfer.copy"
	jobXferConvert  = "xfer.convert"
	xferUploadPart  = 8 << 20
	xferMaxAccounts = 200
)

// XferRemoteReq names a cPanel server; root is needed there.
type XferRemoteReq struct {
	ServerID     int64  `json:"server_id,omitempty"` // a linked server; the rest is not used then
	Host         string `json:"host"`
	Port         int    `json:"port"`
	User         string `json:"user"`
	Auth         string `json:"auth"`   // key | password
	Secret       string `json:"secret"` // kept in the secret store until the transfer ends
	AllowPrivate bool   `json:"allow_private"`
}

type XferCopyReq struct {
	Server   XferRemoteReq `json:"server"`
	Accounts []string      `json:"accounts"`
	Options  XferImportReq `json:"options"` // without the archive
}

func (s *Server) mountXferMore(r chi.Router) {
	s.opPerm(r, rbac.XferWrite, "POST", "/admin/xfer/remote/accounts", "transfer", "Transfer Tool: list the accounts of another cPanel server", XferRemoteReq{}, s.h(s.xferRemoteAccounts))
	s.opPerm(r, rbac.XferWrite, "POST", "/admin/xfer/remote/copy", "transfer", "Transfer Tool: copy accounts from another cPanel server (one job each)", XferCopyReq{}, s.h(s.xferCopy))
	s.opPerm(r, rbac.XferWrite, "POST", "/admin/xfer/archives", "transfer", "Transfer Tool: upload a part of an archive (?name=&offset=&done=1, body = bytes, at most 8 MiB)", nil, s.h(s.xferUpload))
	s.opPerm(r, rbac.XferRead, "GET", "/admin/xfer/addons", "transfer", "Convert Addon Domain to Account: the addon domains of the server", nil, s.h(s.xferAddons))
	s.opPermReauth(r, rbac.XferWrite, "POST", "/admin/xfer/convert", "transfer", "Convert Addon Domain to Account: make an addon domain an account of its own (job)", XferConvertReq{}, s.h(s.xferConvert))
	s.mountXferPush(r)
	s.mountXferSessions(r)
	s.Jobs().Register(jobXferCopy, s.runXferCopy)
	s.Jobs().Register(jobXferConvert, s.runXferConvert)
}

func (q XferRemoteReq) remote() (xfer.Remote, error) {
	r := xfer.Remote{Host: q.Host, Port: q.Port, User: q.User, RemotePath: "/none.tar.gz", Auth: q.Auth}
	if err := r.Validate(); err != nil {
		return r, bad("xfer_remote_invalid")
	}
	if strings.TrimSpace(q.Secret) == "" || len(q.Secret) > 16<<10 {
		return r, badField("xfer_remote_invalid", "secret")
	}
	return r, nil
}

func (s *Server) xferRemoteAccounts(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferRemoteReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	rem, err := s.xferServerOf(r.Context(), &in)
	if err != nil {
		return nil, err
	}
	var res xfer.RemoteInfo
	err = s.agentCall(r, rpc.MXferRemote, rpc.XferRemote{Remote: rem, Secret: in.Secret, AllowPrivate: in.AllowPrivate}, &res)
	s.audit(r, "xfer.remote_list", rem.User+"@"+rem.Host, "", err == nil)
	if err != nil {
		return nil, err
	}
	type row struct {
		xfer.RemoteAccount
		Exists bool `json:"exists"` // the user name or the domain is taken here
	}
	out := make([]row, 0, len(res.Accounts))
	for _, a := range res.Accounts {
		n := s.count(`SELECT (SELECT COUNT(*) FROM users WHERE username=?)+(SELECT COUNT(*) FROM domains WHERE name=?)`, a.Username, a.Domain)
		out = append(out, row{a, n > 0})
	}
	return map[string]any{"accounts": out}, nil
}

type xferCopyPayload struct {
	Remote       xfer.Remote   `json:"remote"`
	SecretName   string        `json:"secret_name"`
	AllowPrivate bool          `json:"allow_private"`
	Account      string        `json:"account"`
	Archive      string        `json:"archive"`
	Options      XferImportReq `json:"options"`
}

func (s *Server) xferCopy(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferCopyReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	rem, err := s.xferServerOf(r.Context(), &in.Server)
	if err != nil {
		return nil, err
	}
	slices.Sort(in.Accounts)
	in.Accounts = slices.Compact(in.Accounts)
	if len(in.Accounts) == 0 || len(in.Accounts) > xferMaxAccounts {
		return nil, badField("bad_params", "accounts")
	}
	for _, a := range in.Accounts {
		if _, err := xfer.PackCommand(a, xfer.PackOptions{}); err != nil {
			return nil, badField("invalid_username", "accounts")
		}
	}
	if err := s.xferOptions(r.Context(), &in.Options); err != nil {
		return nil, err
	}
	st, ok := s.secretsUsable()
	if !ok {
		return nil, conflict("secrets_unavailable")
	}
	ids := map[string]string{}
	for _, a := range in.Accounts {
		name := "xfer.fetch." + xferToken(8)
		if err := st.Put(r.Context(), name, []byte(in.Server.Secret)); err != nil {
			return nil, err
		}
		pl := xferCopyPayload{Remote: rem, SecretName: name, AllowPrivate: in.Server.AllowPrivate, Account: a, Options: in.Options,
			Archive: "copy-" + time.Now().UTC().Format("20060102-150405") + "-" + auth.RandomToken(3) + "-" + a + ".tar.gz"}
		id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobXferCopy, ActorID: userOf(r).ID, Payload: pl})
		if err != nil {
			_ = st.Delete(context.WithoutCancel(r.Context()), name)
			return nil, err
		}
		s.xferRecord(r.Context(), "copy", pl.Archive, xfer.FormatCPanel, a, id, userOf(r).ID)
		ids[a] = id
	}
	s.audit(r, "xfer.copy", rem.User+"@"+rem.Host, strings.Join(in.Accounts, ","), true)
	return map[string]any{"jobs": ids}, nil
}

func (s *Server) runXferCopy(ctx context.Context, j *jobs.Job) (any, error) {
	var pl xferCopyPayload
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	fail := func(rep *XferReport, part string, err error) (any, error) {
		if rep == nil {
			rep = &XferReport{Format: xfer.FormatCPanel, Username: pl.Account, Steps: []XferStep{}}
		}
		detail := ""
		if part == "fetch" {
			detail = err.Error()
		}
		if detail = trunc(detail, 300); !strings.HasPrefix(detail, errCode(err)) {
			detail = strings.TrimSpace(errCode(err) + " " + detail)
		}
		rep.add(part, pl.Account, "failed", detail)
		s.xferFinish(ctx, j.ID, "failed", rep)
		return rep, err
	}
	st, ok := s.secretsUsable()
	if !ok {
		return fail(nil, "fetch", conflict("secrets_unavailable"))
	}
	defer func() { _ = st.Delete(context.WithoutCancel(ctx), pl.SecretName) }()
	sec, err := st.Get(ctx, pl.SecretName)
	if err != nil {
		return fail(nil, "fetch", err)
	}
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_runs SET status='running' WHERE job_id=?`, j.ID)
	var res rpc.XferFetchResult
	err = s.Agent.Call(ctx, rpc.MXferFetch, rpc.XferFetch{Remote: pl.Remote, Secret: string(sec), Archive: pl.Archive, AllowPrivate: pl.AllowPrivate, MaxBytes: xferMaxFetchBytes, Pack: pl.Account}, &res)
	clear(sec)
	if err != nil {
		return fail(nil, "fetch", err)
	}
	pl.Options.Archive = pl.Archive
	rep, err := s.xferDoImport(ctx, j.OwnerID, pl.Options)
	if err != nil {
		return fail(rep, "import", err)
	}
	if !pl.Options.KeepArchive && !slices.ContainsFunc(rep.Steps, func(x XferStep) bool { return x.Status == "failed" }) {
		if err := s.Agent.Call(ctx, rpc.MXferDelete, rpc.XferArchiveRef{Archive: pl.Archive}, &rpc.Empty{}); err != nil {
			s.Log.Warn("transfer: archive not deleted", "archive", pl.Archive, "err", err)
		}
	}
	s.xferFinish(ctx, j.ID, "done", rep)
	return rep, nil
}

func (s *Server) xferOptions(ctx context.Context, in *XferImportReq) error {
	if in.Merge && !in.Overwrite {
		return badField("bad_params", "merge")
	}
	if in.ARecords != "" && in.ARecords != "all" && in.ARecords != "basic" {
		return badField("bad_params", "a_records")
	}
	return s.xferPackageExists(ctx, in.PackageID)
}

func (s *Server) xferPackageExists(ctx context.Context, id int64) error {
	if id == 0 {
		return nil
	}
	var n int
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM packages WHERE id=?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return badField("not_found", "package_id")
	}
	return nil
}

func (s *Server) xferUpload(w http.ResponseWriter, r *http.Request) (any, error) {
	q := r.URL.Query()
	if err := xferArchiveName(q.Get("name")); err != nil {
		return nil, err
	}
	off, err := strconv.ParseInt(q.Get("offset"), 10, 64)
	if err != nil || off < 0 || off > xferMaxFetchBytes {
		return nil, badField("bad_params", "offset")
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, xferUploadPart))
	if err != nil {
		return nil, badField("bad_params", "body")
	}
	done := q.Get("done") == "1"
	if err := s.agentCall(r, rpc.MXferUpload, rpc.XferUpload{Archive: q.Get("name"), Offset: off, Data: b, Done: done}, nil); err != nil {
		return nil, err
	}
	if done {
		s.audit(r, "xfer.upload", q.Get("name"), "", true)
	}
	return map[string]any{"next": off + int64(len(b))}, nil
}

// ---- DNS zones ----------------------------------------------------------------------

// xferOldIP is the address the account had on the other server.
func xferOldIP(m *xfer.Model) string {
	if ip := net.ParseIP(m.Account.IP); ip != nil {
		return ip.String()
	}
	for _, z := range m.Zones {
		if z.Domain == m.Account.MainDomain {
			if a := dnsx.Find(dnsx.Parse(z.Domain, z.Text).RRSets, z.Domain, "A"); a != nil && len(a.Records) == 1 {
				return a.Records[0]
			}
		}
	}
	return ""
}

// xferZone turns the records of the old server into those wanted here. cur is
// the zone this panel made: its nameservers and its mail key stay.
func xferZone(zone string, cur, old []dnsx.RRSet, oldIP, newIP string, basic bool) []dnsx.RRSet {
	out := []dnsx.RRSet{}
	for _, o := range old {
		if dnsx.Protected(zone, o) || o.Name == "default._domainkey."+zone {
			continue
		}
		o.Records = slices.Clone(o.Records)
		known := slices.ContainsFunc(cur, func(c dnsx.RRSet) bool { return c.Name == o.Name })
		for i, v := range o.Records {
			switch {
			case oldIP == "" || oldIP == newIP:
			case o.Type == "A" && v == oldIP && (known || !basic):
				o.Records[i] = newIP
			case o.Type == "TXT" && strings.Contains(v, "v=spf1"):
				o.Records[i] = replaceIP(v, oldIP, newIP)
			}
		}
		slices.Sort(o.Records)
		o.Records = slices.Compact(o.Records)
		if c := dnsx.Find(cur, zone, "TXT"); o.Type == "TXT" && o.Name == zone && c != nil {
			spf := func(v string) bool { return strings.Contains(v, "v=spf1") }
			if i := slices.IndexFunc(c.Records, spf); i >= 0 && !slices.ContainsFunc(o.Records, spf) {
				o.Records = append(o.Records, c.Records[i])
			}
		}
		out = append(out, o)
	}
	return out
}

// replaceIP replaces an address, but not the beginning of a longer one.
func replaceIP(v, from, to string) string {
	re := regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(from) + `($|[^0-9.])`)
	return re.ReplaceAllString(v, "${1}"+to+"${2}")
}

// xferZoneImport merges the zone of the old server into the one made here.
func (s *Server) xferZoneImport(ctx context.Context, u *store.User, z xfer.Zone, oldIP string, basic bool) error {
	res := dnsx.Parse(z.Domain, z.Text)
	if len(res.Errors) > 0 {
		return badMsg("dnsx_import_invalid", "line "+strconv.Itoa(res.Errors[0].Line)+": "+res.Errors[0].Code)
	}
	r := asUser(ctx, u, nil)
	cur, _, err := s.zoneSets(r, z.Domain)
	if err != nil {
		return err
	}
	want := xferZone(z.Domain, cur, res.RRSets, oldIP, s.accountIP(ctx, u.ID), basic)
	changes := []dnsx.Change{}
	for _, c := range cur { // a CNAME stands alone: the old server's record wins
		for _, w := range want {
			if w.Name == c.Name && w.Type != c.Type && (w.Type == "CNAME" || c.Type == "CNAME") {
				changes = append(changes, dnsx.Change{Name: c.Name, Type: c.Type, Before: &c})
				break
			}
		}
	}
	changes = append(changes, dnsx.Diff(z.Domain, cur, want, "merge")...)
	next := cur
	for _, c := range changes {
		next = dnsx.Apply(next, c.Name, c.Type, c.After)
	}
	for _, f := range dnsx.Check(z.Domain, next) {
		if dnsx.HasErrors([]dnsx.Finding{f}) {
			return badMsg("dnsx_check_failed", f.Code+" "+f.Name)
		}
	}
	for _, c := range changes {
		if err := s.applySet(r, z.Domain, c.Name, c.Type, c.After); err != nil {
			return err
		}
		s.dnsxRecord(r, z.Domain, c.Name, c.Type, "import", c.Before, c.After, 0)
	}
	return nil
}

// ---- parts of an import -------------------------------------------------------------

type xferDB struct {
	id   int64
	name string
}

func (s *Server) xferPHP(ctx context.Context) map[string]bool {
	var res rpc.PHPVersionsResult
	out := map[string]bool{}
	if err := s.Agent.Call(ctx, rpc.MPHPVersions, rpc.Empty{}, &res); err != nil {
		s.Log.Warn("transfer: PHP versions", "err", err)
	}
	for _, v := range res.Versions {
		if v.Installed {
			out[v.Version] = true
		}
	}
	return out
}

// xferPackage makes the package of the source here, if it is missing.
func (s *Server) xferPackage(ctx context.Context, actor *store.User, m *xfer.Model, rep *XferReport) {
	name := strings.TrimSpace(m.Account.Plan)
	if name == "" || name == "undefined" || len(m.Limits) == 0 || s.count(`SELECT COUNT(*) FROM packages WHERE name=?`, name) > 0 {
		return
	}
	l := func(k string, def int64) Limit {
		if v, ok := m.Limits[k]; ok {
			return LimitOf(v)
		}
		return LimitOf(def)
	}
	_, err := s.createPackage(nil, asUser(ctx, actor, PackageReq{Name: name, DiskMB: l("disk_mb", Unlimited), BandwidthMB: l("bandwidth_mb", Unlimited),
		MaxDomains: l("addon", Unlimited), MaxSubdomains: l("sub", Unlimited), MaxAliases: l("parked", Unlimited), MaxEmail: l("email", Unlimited),
		MaxDB: l("db", Unlimited), MaxFTP: l("ftp", Unlimited), MaxLists: l("lists", Unlimited), MailQuotaMB: l("mail_quota_mb", Unlimited),
		HourlyMail: LimitOf(Unlimited), CPUPercent: LimitOf(Unlimited), MemoryMB: LimitOf(Unlimited), MaxTasks: LimitOf(Unlimited)}))
	s.xferStep(rep, "package", name, err)
}

func (s *Server) xferAccountPassword(ctx context.Context, u *store.User, sec xfer.Secrets, rep *XferReport) {
	panel := sec.Panel
	if !strings.HasPrefix(panel, "$argon2id$") {
		panel = ""
		if auth.IsCrypt(sec.Account) {
			panel = sec.Account
		}
	}
	if panel == "" && rep.merge {
		rep.add("account", u.Username, "ok", "keeps the password it has here")
		return
	}
	if panel == "" {
		rep.add("account", u.Username, "action_required", "created with a random password; set a new password for the account")
		return
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, panel, u.ID); err != nil {
		rep.add("account", u.Username, "failed", errCode(err))
		return
	}
	u.PasswordHash = panel
	if err := s.Agent.Call(ctx, rpc.MXferPassword, rpc.XferPassword{User: u.Username, Kind: "account", Hash: sec.Account}, nil); err != nil {
		rep.add("account", u.Username, "action_required", "the panel keeps its password, SSH and FTP do not ("+errCode(err)+"); set a new password")
		return
	}
	rep.add("account", u.Username, "ok", "password kept")
}

func (s *Server) xferMainDomain(ctx context.Context, u *store.User, id int64, root, php string) error {
	in := DomainUpdateReq{}
	if root != "" && root != "public_html" {
		in.DocRoot = &root
	}
	if php != "" {
		in.PHPVersion = &php
	}
	r := asUser(ctx, u, in)
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", strconv.FormatInt(id, 10))
	_, err := s.updateDomain(nil, r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc)))
	return err
}

func (s *Server) xferDBUsers(ctx context.Context, u *store.User, m *xfer.Model, sec xfer.Secrets, dbs map[string]xferDB, rep *XferReport) {
	for _, x := range m.DBUsers {
		r := asUser(ctx, u, nil)
		id, name := s.xferHas(ctx, rep, "db_users", "name", s.prefixed(u, xferShort(m, x.Name)), u.ID)
		err := error(nil)
		if id == 0 {
			id, name, err = s.newDBUser(r, xferShort(m, x.Name), xferPassword())
		}
		if err != nil {
			rep.add("database_user", x.Name, "failed", errCode(err))
			continue
		}
		note := ""
		for _, g := range x.Grants {
			d, ok := dbs[g.DB]
			if !ok {
				continue
			}
			privs, err := grantList(g.Privileges, false)
			if err == nil {
				err = s.doGrant(r, u, d.id, d.name, id, name, privs)
			}
			if err != nil {
				note += "; " + d.name + ": " + errCode(err)
			}
		}
		h := sec.DB[x.Name]
		if h != "" {
			err = s.Agent.Call(ctx, rpc.MXferPassword, rpc.XferPassword{User: u.Username, Kind: "db", Name: name, Hash: h}, nil)
		}
		switch {
		case note != "":
			rep.add("database_user", name, "failed", "rights"+note)
		case h == "" || err != nil:
			rep.add("database_user", name, "action_required", "created with a random password; set the password from the configuration of the site")
		case name != x.Name:
			rep.add("database_user", name, "action_required", "was "+x.Name+"; change it in the configuration of the site")
		default:
			rep.add("database_user", name, "ok", "password kept")
		}
	}
}

func (s *Server) xferFTP(ctx context.Context, u *store.User, m *xfer.Model, sec xfer.Secrets, rep *XferReport) {
	for _, x := range m.FTP {
		local, dom, _ := strings.Cut(x.Login, "@")
		q := LimitOf(Unlimited)
		if x.QuotaMB > 0 {
			q = LimitOf(x.QuotaMB)
		}
		had, _ := s.xferHas(ctx, rep, "ftp_accounts", "login", x.Login, u.ID)
		if had != 0 {
			// only its password is renewed
		} else if _, err := s.createFTP(nil, asUser(ctx, u, FTPReq{Login: local, Domain: dom, Password: xferPassword(), Dir: x.Dir, QuotaMB: q})); err != nil {
			rep.add("ftp", x.Login, "failed", errCode(err))
			continue
		}
		if h := sec.FTP[x.Login]; h != "" && s.Agent.Call(ctx, rpc.MXferPassword, rpc.XferPassword{User: u.Username, Kind: "ftp", Name: x.Login, Hash: h}, nil) == nil {
			rep.add("ftp", x.Login, "ok", "password kept")
		} else if h == "" && had != 0 {
			rep.add("ftp", x.Login, "ok", "keeps the password it has here")
		} else {
			rep.add("ftp", x.Login, "action_required", "created with a random password; set a new password")
		}
	}
}

func (s *Server) xferCron(ctx context.Context, u *store.User, m *xfer.Model, rep *XferReport) {
	for _, c := range m.Cron {
		if rep.merge && s.count(`SELECT COUNT(*) FROM cron_jobs WHERE user_id=? AND command=? AND minute=? AND hour=? AND dom=? AND month=? AND dow=?`, u.ID, c.Command, c.Schedule[0], c.Schedule[1], c.Schedule[2], c.Schedule[3], c.Schedule[4]) > 0 {
			continue
		}
		_, err := s.createCron(nil, asUser(ctx, u, CronReq{Minute: c.Schedule[0], Hour: c.Schedule[1], Dom: c.Schedule[2], Month: c.Schedule[3], Dow: c.Schedule[4], Command: c.Command}))
		s.xferStep(rep, "cron", trunc(c.Command, 80), err)
	}
	if strings.Contains(m.CronEmail, "@") {
		_, err := s.cronEmail(nil, asUser(ctx, u, CronEmailReq{Email: m.CronEmail}))
		s.xferStep(rep, "cron", m.CronEmail, err)
	}
}

// xferCerts installs the certificates of the sites. Free ones are renewed here.
func (s *Server) xferCerts(ctx context.Context, u *store.User, m *xfer.Model, sec xfer.Secrets, rep *XferReport) {
	later, n := context.WithValue(ctx, kLater, true), 0
	for _, c := range m.Certs {
		var key, chain []byte
		for rest := []byte(sec.Certs[c.Domain]); ; {
			var b *pem.Block
			if b, rest = pem.Decode(rest); b == nil {
				break
			}
			if b.Type == "CERTIFICATE" {
				chain = append(chain, pem.EncodeToMemory(b)...)
			} else if strings.HasSuffix(b.Type, "PRIVATE KEY") {
				key = pem.EncodeToMemory(b)
			}
		}
		var id int64
		_ = s.Store.DB.QueryRowContext(ctx, `SELECT id FROM domains WHERE name=? AND user_id=? AND kind<>'alias'`, c.Domain, u.ID).Scan(&id)
		if id == 0 || key == nil || chain == nil {
			rep.add("ssl", c.Domain, "skipped", "no key or no website; AutoSSL issues a certificate")
			continue
		}
		out, err := s.sslInstallOwn(nil, asUser(later, u, SSLInstallReq{DomainID: id, Cert: string(chain), Key: string(key)}))
		if err != nil {
			rep.add("ssl", c.Domain, "skipped", errCode(err)+"; AutoSSL issues a new certificate")
			continue
		}
		if in, ok := out.(rpc.SSLInstalled); ok && freeIssuer(in.Info.Issuer) {
			_, _ = s.Store.DB.ExecContext(ctx, `UPDATE domains SET ssl_own=0 WHERE id=?`, id)
		}
		rep.add("ssl", c.Domain, "ok", "")
		n++
	}
	if n > 0 {
		if err := s.applyWebOnce(ctx, u); err != nil {
			rep.add("ssl", m.Account.MainDomain, "failed", "web server: "+errCode(err))
		}
	}
}

func freeIssuer(n string) bool {
	return slices.ContainsFunc([]string{"Let's Encrypt", "cPanel", "ZeroSSL", "Google Trust Services"}, func(x string) bool { return strings.Contains(n, x) })
}

// xferExportMore adds database users, FTP accounts and cron jobs to an export.
func (s *Server) xferExportMore(ctx context.Context, uid int64, man *xfer.Manifest) error {
	type grant struct {
		User  string `db:"user"`
		DB    string `db:"db"`
		Privs string `db:"privs"`
	}
	gs, err := store.Select[grant](ctx, s.Store.DB, `SELECT du.name AS user, COALESCE(d.name,'') AS db, COALESCE(g.privileges,'') AS privs FROM db_users du
		LEFT JOIN db_grants g ON g.dbuser_id=du.id LEFT JOIN databases d ON d.id=g.db_id WHERE du.user_id=? ORDER BY du.name, d.name`, uid)
	if err != nil {
		return err
	}
	for _, g := range gs {
		n := len(man.DBUsers)
		if n == 0 || man.DBUsers[n-1].Name != g.User {
			man.DBUsers = append(man.DBUsers, xfer.DBUser{Name: g.User, Grants: []xfer.DBGrant{}})
			n++
		}
		if g.DB != "" {
			man.DBUsers[n-1].Grants = append(man.DBUsers[n-1].Grants, xfer.DBGrant{DB: g.DB, Privileges: strings.Split(g.Privs, ",")})
		}
	}
	type ftp struct {
		Login string `db:"login"`
		Dir   string `db:"dir"`
		Quota int64  `db:"quota_mb"`
	}
	fs, err := store.Select[ftp](ctx, s.Store.DB, `SELECT login, dir, quota_mb FROM ftp_accounts WHERE user_id=? ORDER BY login`, uid)
	if err != nil {
		return err
	}
	for _, f := range fs {
		man.FTP = append(man.FTP, xfer.FTPAccount{Login: f.Login, Dir: f.Dir, QuotaMB: max(f.Quota, 0)})
	}
	cs, err := store.Select[store.CronJob](ctx, s.Store.DB, `SELECT * FROM cron_jobs WHERE user_id=? ORDER BY id`, uid)
	if err != nil {
		return err
	}
	for _, c := range cs {
		man.Cron = append(man.Cron, xfer.CronJob{Schedule: [5]string{c.Minute, c.Hour, c.Dom, c.Month, c.Dow}, Command: c.Command})
	}
	return nil
}

// xferOverwrite removes the account an archive replaces. Domains of other
// accounts stay a conflict.
func (s *Server) xferOverwrite(ctx context.Context, actor *store.User, m *xfer.Model, rep *XferReport) error {
	if actor.Role != "admin" {
		return forbidden()
	}
	old, err := store.One[store.User](ctx, s.Store.DB, `SELECT * FROM users WHERE username=?`, m.Account.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if old.Role != "user" && old.Role != "reseller" || !old.SystemUser {
		return conflict("xfer_conflict")
	}
	for _, d := range m.Domains {
		if s.count(`SELECT COUNT(*) FROM domains WHERE name=? AND user_id<>?`, d.Name, old.ID) > 0 {
			rep.Conflicts = append(rep.Conflicts, XferConflict{Kind: "domain", Value: d.Name})
		}
	}
	if len(rep.Conflicts) > 0 {
		return conflict("xfer_conflict")
	}
	if old.Role == "reseller" {
		if err := s.xferKeepOwned(ctx, actor, &old, rep); err != nil {
			return err
		}
	}
	err = s.TerminateAccount(ctx, &old)
	s.auditSystem("account.terminate", old.Username, "replaced by "+m.Format+" archive", err == nil)
	if err != nil {
		rep.add("account", old.Username, "failed", errCode(err))
		return err
	}
	rep.add("account", old.Username, "ok", "the earlier account was removed")
	return nil
}

// ---- Convert Addon Domain to Account ---------------------------------------------------

type XferConvertReq struct {
	DomainID  int64    `json:"domain_id"`
	Username  string   `json:"username"`
	Password  string   `json:"password"`
	Email     string   `json:"email"`
	PackageID int64    `json:"package_id"`
	Databases []string `json:"databases"` // copied with their users
	SkipFiles bool     `json:"skip_files"`
	SkipMail  bool     `json:"skip_mail"`
	SkipDNS   bool     `json:"skip_dns"`
	SkipFTP   bool     `json:"skip_ftp"`
	SkipSSL   bool     `json:"skip_ssl"`
}

type xferConvertPayload struct {
	XferConvertReq
	Hash    string `json:"hash"`
	Archive string `json:"archive"`
}

func (s *Server) xferAddons(_ http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID        int64    `db:"id" json:"id"`
		Name      string   `db:"name" json:"name"`
		DocRoot   string   `db:"docroot" json:"docroot"`
		UserID    int64    `db:"user_id" json:"user_id"`
		Username  string   `db:"username" json:"username"`
		Mailboxes int      `db:"mailboxes" json:"mailboxes"`
		DBs       string   `db:"dbs" json:"-"`
		Databases []string `db:"-" json:"databases"`
	}
	rows, err := store.Select[row](r.Context(), s.Store.R, `SELECT d.id, d.name, d.docroot, d.user_id, u.username,
		(SELECT COUNT(*) FROM mailboxes m WHERE m.domain_id=d.id) AS mailboxes,
		COALESCE((SELECT GROUP_CONCAT(name) FROM databases b WHERE b.user_id=u.id),'') AS dbs
		FROM domains d JOIN users u ON u.id=d.user_id WHERE d.kind='addon' ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Databases = strings.FieldsFunc(rows[i].DBs, func(c rune) bool { return c == ',' })
	}
	return map[string]any{"domains": rows}, nil
}

func (s *Server) xferConvert(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in XferConvertReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	d, err := store.One[store.Domain](r.Context(), s.Store.DB, `SELECT *, '' AS parent_name FROM domains WHERE id=? AND kind='addon'`, in.DomainID)
	if err != nil {
		return nil, notFound()
	}
	if err := validate.Username(in.Username); err != nil {
		return nil, badField(err.Error(), "username")
	}
	if slices.Contains(s.reservedNames(), in.Username) || s.count(`SELECT COUNT(*) FROM users WHERE username=?`, in.Username) > 0 {
		return nil, &apiError{Status: 409, Code: "username_taken", Field: "username"}
	}
	if err := s.passwordErr("account", in.Password, "password"); err != nil {
		return nil, err
	}
	if in.Email != "" {
		if err := validate.Email(in.Email); err != nil {
			return nil, badField("invalid_email", "email")
		}
	}
	if err := s.xferPackageExists(r.Context(), in.PackageID); err != nil {
		return nil, err
	}
	for _, n := range in.Databases {
		if s.count(`SELECT COUNT(*) FROM databases WHERE name=? AND user_id=?`, n, d.UserID) == 0 {
			return nil, badField("not_found", "databases")
		}
	}
	pl := xferConvertPayload{XferConvertReq: in, Hash: auth.CryptPassword(in.Password),
		Archive: "convert-" + time.Now().UTC().Format("20060102-150405") + "-" + auth.RandomToken(3) + "-" + in.Username + ".tar.gz"}
	pl.Password = ""
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobXferConvert, ActorID: userOf(r).ID, Payload: pl})
	if err != nil {
		return nil, err
	}
	s.xferRecord(r.Context(), "convert", pl.Archive, xfer.FormatXPanel, in.Username, id, userOf(r).ID)
	s.audit(r, "xfer.convert", d.Name, in.Username, true)
	return map[string]any{"job_id": id}, nil
}

func (s *Server) runXferConvert(ctx context.Context, j *jobs.Job) (any, error) {
	var pl xferConvertPayload
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	rep, err := s.xferDoConvert(ctx, j, pl)
	status := "done"
	if err != nil {
		status = "failed"
		rep.add("import", "", "failed", errCode(err))
	}
	s.xferFinish(ctx, j.ID, status, rep)
	return rep, err
}

// below says whether p is dir or lies in it.
func below(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }

func (s *Server) xferDoConvert(ctx context.Context, j *jobs.Job, pl xferConvertPayload) (*XferReport, error) {
	rep := &XferReport{Format: xfer.FormatXPanel, Username: pl.Username, Steps: []XferStep{}}
	_, _ = s.Store.DB.ExecContext(ctx, `UPDATE xfer_runs SET status='running' WHERE job_id=?`, j.ID)
	d, err := store.One[store.Domain](ctx, s.Store.DB, `SELECT *, '' AS parent_name FROM domains WHERE id=? AND kind='addon'`, pl.DomainID)
	if err != nil {
		return rep, notFound()
	}
	old, err := s.userByID(ctx, d.UserID)
	if err != nil {
		return rep, err
	}
	all, err := s.xferCollect(ctx, old)
	if err != nil {
		return rep, err
	}
	kids, err := store.Select[store.Domain](ctx, s.Store.DB, `SELECT *, '' AS parent_name FROM domains WHERE parent_id=?`, d.ID)
	if err != nil {
		return rep, err
	}
	names := map[string]bool{d.Name: true}
	for _, k := range kids {
		names[k.Name] = true
	}

	// the archive of the new account
	paths := []rpc.XferPath{{From: d.DocRoot, To: "public_html"}}
	// place is where a directory of the old home lies in the new one.
	place := func(dir string) (string, bool) {
		for _, p := range paths {
			if below(dir, p.From) {
				return p.To + strings.TrimPrefix(dir, p.From), true
			}
		}
		return "", false
	}
	p := &xferParts{man: xfer.Manifest{XPanelVersion: s.Version, Account: xfer.Account{Username: pl.Username, Email: pl.Email,
		MainDomain: d.Name, Was: old.Username, IP: all.man.Account.IP}}}
	for _, x := range all.man.Domains {
		if !names[x.Name] {
			continue
		}
		if x.Name == d.Name {
			x.Kind, x.DocRoot = "main", "public_html"
		} else if x.Kind != "parked" && x.DocRoot != "" {
			to, ok := place(x.DocRoot)
			if !ok {
				if to = x.DocRoot; below(to, "public_html") {
					to = x.Name
				}
				paths = append(paths, rpc.XferPath{From: x.DocRoot, To: to})
			}
			x.DocRoot = to
		}
		p.man.Domains = append(p.man.Domains, x)
	}
	for _, z := range all.man.Zones {
		if names[z.Domain] {
			p.man.Zones = append(p.man.Zones, z)
			for _, b := range all.blobs {
				if b.Name == z.Member {
					p.blobs = append(p.blobs, b)
				}
			}
		}
	}
	domainOf := func(a string) bool { _, n, _ := strings.Cut(a, "@"); return names[n] }
	if !pl.SkipMail {
		for _, b := range all.boxes {
			if domainOf(b.Address) {
				p.boxes = append(p.boxes, b)
			}
		}
		for _, f := range all.man.Forwarders {
			if domainOf(f.From) {
				p.man.Forwarders = append(p.man.Forwarders, f)
			}
		}
		for _, x := range all.man.Autoresponders {
			if domainOf(x.Address) {
				p.man.Autoresponders = append(p.man.Autoresponders, x)
			}
		}
		for _, f := range all.man.Filters {
			if f.Mailbox != "" && domainOf(f.Mailbox) {
				p.man.Filters = append(p.man.Filters, f)
			}
		}
		for _, l := range all.man.Lists {
			if domainOf(l.Address) {
				p.man.Lists = append(p.man.Lists, l)
			}
		}
	}
	for _, f := range all.man.FTP {
		if to, ok := place(f.Dir); ok && domainOf(f.Login) {
			f.Dir = to
			p.man.FTP = append(p.man.FTP, f)
		}
	}
	for _, b := range all.man.Databases {
		if slices.Contains(pl.Databases, b.Name) {
			p.dbs, p.man.Databases = append(p.dbs, b.Name), append(p.man.Databases, b)
		}
	}
	for _, x := range all.man.DBUsers {
		x.Grants = slices.DeleteFunc(slices.Clone(x.Grants), func(g xfer.DBGrant) bool { return !slices.Contains(pl.Databases, g.DB) })
		if len(x.Grants) > 0 {
			p.man.DBUsers = append(p.man.DBUsers, x)
		}
	}
	if pl.SkipFiles {
		paths = nil
	}
	if len(p.boxes) > 0 {
		for n := range names {
			paths = append(paths, rpc.XferPath{From: "mail/" + n, To: "mail/" + n})
		}
	}
	if len(paths) == 0 { // an archive without files still names a directory
		paths = []rpc.XferPath{{From: "public_html/.none", To: "public_html/.none"}}
	}
	if _, err := s.xferPack(ctx, &old, p, rpc.XferExport{Archive: pl.Archive, PanelHash: pl.Hash, Paths: paths}); err != nil {
		return rep, err
	}

	// from here on the archive holds everything: free the domain
	kept := func(err error) (*XferReport, error) {
		rep.add("archive", pl.Archive, "action_required", "kept; it can be restored with Transfer or Restore an Account")
		return rep, err
	}
	as := func(id int64) *http.Request {
		r := asUser(ctx, &old, nil)
		rc := chi.NewRouteContext()
		rc.URLParams.Add("id", strconv.FormatInt(id, 10))
		return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
	}
	boxes, err := store.Select[store.Mailbox](ctx, s.Store.DB, `SELECT * FROM mailboxes WHERE user_id=?`, old.ID)
	if err != nil {
		return rep, err
	}
	if pl.SkipMail && slices.ContainsFunc(boxes, func(b store.Mailbox) bool { return domainOf(b.Email) }) {
		_ = s.Agent.Call(ctx, rpc.MXferDelete, rpc.XferArchiveRef{Archive: pl.Archive}, &rpc.Empty{})
		return rep, conflict("domain_has_mailboxes") // deleting them would lose the mail
	}
	for _, b := range boxes {
		if domainOf(b.Email) {
			if _, err := s.deleteMailbox(nil, as(b.ID)); err != nil {
				rep.add("mailbox", b.Email, "failed", errCode(err))
				return kept(err)
			}
		}
	}
	if _, err := s.deleteDomain(nil, as(d.ID)); err != nil {
		rep.add("domain", d.Name, "failed", errCode(err))
		return kept(err)
	}
	rep.add("domain", d.Name, "ok", "removed from "+old.Username+"; its files and databases stay there until you delete them")
	got, err := s.xferDoImport(ctx, j.OwnerID, XferImportReq{Archive: pl.Archive, PackageID: pl.PackageID, SkipHome: pl.SkipFiles && len(p.boxes) == 0,
		SkipDNS: pl.SkipDNS, SkipMail: pl.SkipMail, SkipFTP: pl.SkipFTP, SkipSSL: pl.SkipSSL})
	if got != nil {
		rep.AccountID, rep.Conflicts, rep.Warnings = got.AccountID, got.Conflicts, got.Warnings
		rep.Steps = append(rep.Steps, got.Steps...)
	}
	if err != nil || slices.ContainsFunc(rep.Steps, func(x XferStep) bool { return x.Status == "failed" }) {
		return kept(err)
	}
	_ = s.Agent.Call(ctx, rpc.MXferDelete, rpc.XferArchiveRef{Archive: pl.Archive}, &rpc.Empty{})
	return rep, nil
}
