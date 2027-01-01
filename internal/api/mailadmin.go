// SPDX-License-Identifier: Apache-2.0

package api

// Server-wide mail tools (reports, permissions, spam scanner processes) and
// the Background Process Killer.

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/mailstat"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

const jobMailPerms = "mail.permissions"

// ProcKinds are the programs the process killer knows, in the order of the page.
var ProcKinds = []string{"BitchX", "bnc", "eggdrop", "generic-sniffers", "guardservices", "ircd", "psyBNC", "ptlink", "services"}

// reSysUser is a name useradd takes.
var reSysUser = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

type ProcKiller struct {
	Kinds   []string `json:"kinds"`
	Trusted []string `json:"trusted"`
}

func (s *Server) mountMailAdmin(r chi.Router) {
	const tg = "mail"
	s.opPerm(r, rbac.MailQueueRead, "GET", "/admin/mail-stats", tg, "Figures from the mail log between two times (?from=&to= in seconds)", nil, s.h(s.mailStats))
	s.opPerm(r, rbac.MailQueueWrite, "POST", "/admin/mail-permissions", tg, "Give all mailboxes back to their accounts (background job)", nil, s.h(s.mailPermsStart))
	s.opPerm(r, rbac.MailQueueRead, "GET", "/admin/mailbox-conversion", tg, "How the mailboxes of each account are stored (maildir, mdbox)", nil, s.h(s.mailConvertGet))
	s.opPerm(r, rbac.MailQueueWrite, "POST", "/admin/mailbox-conversion", tg, "Convert mailboxes to maildir or mdbox (background job)", MailConvertReq{}, s.h(s.mailConvertStart))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/spamd", tg, "Limits of the spam scanner's processes", nil, s.h(s.spamdGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/spamd", tg, "Set the limits of the spam scanner's processes (0 = default)", rpc.SpamdConf{}, s.h(s.spamdPut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/process-killer", "server", "Background Process Killer: programs and trusted users", nil, s.h(s.killerGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/process-killer", "server", "Choose the programs that are ended, and who is trusted", ProcKiller{}, s.h(s.killerPut))
}

type mailSender struct {
	mailstat.Sender
	Account string `json:"account"`
}

func (s *Server) mailStats(_ http.ResponseWriter, r *http.Request) (any, error) {
	from, err1 := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	to, err2 := strconv.ParseInt(r.URL.Query().Get("to"), 10, 64)
	if err1 != nil || err2 != nil || from < 0 || to <= from || to-from > 400*86400 {
		return nil, badField("invalid_time_range", "from")
	}
	var rep mailstat.Report
	if err := s.agentCall(r, rpc.MMailStats, rpc.MailStatsReq{From: from, To: to}, &rep); err != nil {
		return nil, err
	}
	rows, err := store.Select[struct {
		Name string `db:"name"`
		User string `db:"username"`
		Kind string `db:"kind"`
	}](r.Context(), s.Store.R, `SELECT d.name, d.kind, u.username FROM domains d JOIN users u ON u.id=d.user_id`)
	if err != nil {
		return nil, err
	}
	owner, main := map[string]string{}, map[string]string{}
	for _, d := range rows {
		owner[d.Name] = d.User
		if d.Kind == "main" {
			main[d.User] = d.Name
		}
	}
	type key struct{ domain, account string }
	sum, order := map[key]*mailSender{}, []key{}
	for _, x := range rep.Sent {
		k := key{}
		switch {
		case x.Remote:
			k.account = "-remote-"
		case x.User != "" && main[x.User] != "":
			k = key{main[x.User], x.User}
		case x.User != "":
			k.account = x.User
		default:
			if _, d, ok := strings.Cut(x.Login, "@"); ok {
				x.Domain = d
			}
			if k = (key{x.Domain, owner[x.Domain]}); k.account == "" {
				k.account = "-system-"
			}
		}
		o := sum[k]
		if o == nil {
			o = &mailSender{Account: k.account}
			o.Domain, o.Remote = k.domain, x.Remote
			sum[k] = o
			order = append(order, k)
		}
		o.OK += x.OK
		o.Deferred += x.Deferred
		o.Failed += x.Failed
		o.Messages += x.Messages
		o.Bytes += x.Bytes
		o.OutOK += x.OutOK
		o.OutBytes += x.OutBytes
	}
	sent := []mailSender{}
	for _, k := range order {
		sent = append(sent, *sum[k])
	}
	rep.Sent = nil
	return map[string]any{"report": rep, "sent": sent, "steps": mailstat.QueueSteps}, nil
}

func (s *Server) mailPermsStart(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobMailPerms, ActorID: userOf(r).ID, Payload: map[string]any{}})
	if err != nil {
		return nil, err
	}
	s.audit(r, "mail.permissions", "", "", true)
	return map[string]any{"job_id": id}, nil
}

func (s *Server) runMailPerms(ctx context.Context, _ *jobs.Job) (any, error) {
	users, err := store.Select[store.User](ctx, s.Store.R, userSelect+` WHERE u.system_user=1 ORDER BY u.username`)
	if err != nil {
		return nil, err
	}
	all := rpc.MailPermsResult{Accounts: []rpc.MailPermsAccount{}}
	for _, u := range users {
		n := u.Username
		var out rpc.MailPermsResult
		if err := s.Agent.Call(ctx, rpc.MMailPerms, rpc.MailPermsReq{Users: []string{n}}, &out); err != nil {
			if ctx.Err() != nil {
				return all, err
			}
			out.Accounts = []rpc.MailPermsAccount{{User: n, Error: err.Error()}}
		}
		all.Accounts = append(all.Accounts, out.Accounts...)
	}
	return all, nil
}

func (s *Server) spamdConf() (c rpc.SpamdConf) {
	_ = json.Unmarshal([]byte(s.Store.Get("spamd", "{}")), &c)
	return c
}

func (s *Server) spamdGet(http.ResponseWriter, *http.Request) (any, error) { return s.spamdConf(), nil }

func (s *Server) spamdPut(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.SpamdConf
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	for _, x := range []struct {
		name      string
		v, lo, hi int
	}{{"children", in.Children, 1, 64}, {"per_child", in.PerChild, 1, 1000000}, {"timeout", in.Timeout, 5, 600}, {"child_timeout", in.ChildTimeout, 5, 600}} {
		if x.v != 0 && (x.v < x.lo || x.v > x.hi) {
			return nil, badField("invalid_number", x.name)
		}
	}
	err := s.agentCall(r, rpc.MSpamdSet, in, nil)
	s.audit(r, "mail.spamd", "", mustJSON(in), err == nil)
	if err != nil {
		return nil, err
	}
	return in, s.Store.Set("spamd", mustJSON(in))
}

// ---- Background Process Killer ----------------------------------------------------

func (s *Server) killerConf() (c ProcKiller, saved bool) {
	v := s.Store.Get("process_killer", "")
	saved = v != "" && json.Unmarshal([]byte(v), &c) == nil
	return c, saved
}

func (s *Server) killerGet(http.ResponseWriter, *http.Request) (any, error) {
	c, saved := s.killerConf()
	if !saved { // nothing is ended before the first save; the page proposes all
		c.Kinds = ProcKinds
	}
	return map[string]any{"all": ProcKinds, "kinds": append([]string{}, c.Kinds...), "trusted": append([]string{}, c.Trusted...), "saved": saved}, nil
}

func (s *Server) killerPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ProcKiller
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	out := ProcKiller{Kinds: []string{}, Trusted: []string{}}
	for _, k := range ProcKinds {
		if slices.Contains(in.Kinds, k) {
			out.Kinds = append(out.Kinds, k)
		}
	}
	for _, k := range in.Kinds {
		if !slices.Contains(ProcKinds, k) {
			return nil, badField("invalid_value", "kinds")
		}
	}
	for _, u := range in.Trusted {
		if u = strings.TrimSpace(u); u == "" || slices.Contains(out.Trusted, u) {
			continue
		}
		if !reSysUser.MatchString(u) {
			return nil, &apiError{Status: 400, Code: "invalid_username", Field: "trusted", Message: trunc(u, 64)}
		}
		out.Trusted = append(out.Trusted, u)
	}
	if len(out.Trusted) > 1000 {
		return nil, tooLong("trusted", 1000)
	}
	if err := s.Store.Set("process_killer", mustJSON(out)); err != nil {
		return nil, err
	}
	s.audit(r, "server.process_killer", "", mustJSON(out), true)
	return s.killerGet(w, r)
}

// killerTick looks for the chosen programs and tells the administrator what was ended.
func (s *Server) killerTick(ctx context.Context) {
	c, saved := s.killerConf()
	if !saved || len(c.Kinds) == 0 {
		return
	}
	var out rpc.ProcHuntResult
	if err := s.Agent.Call(ctx, rpc.MProcHunt, rpc.ProcHuntReq{Kinds: c.Kinds, Trusted: append([]string{}, c.Trusted...)}, &out); err != nil {
		s.Log.Warn("process killer", "err", err)
		return
	}
	if len(out.Killed) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("The Background Process Killer ended these programs at " + s.Now().UTC().Format(time.DateTime) + " UTC:\n\n")
	users := []string{}
	for _, k := range out.Killed {
		b.WriteString(k.User + "  " + k.Kind + "  (process " + strconv.Itoa(k.PID) + ")  " + k.Command + "\n")
		if !slices.Contains(users, k.User) {
			users = append(users, k.User)
		}
		s.auditSystem("server.process_kill", k.User, k.Kind+" "+strconv.Itoa(k.PID), true)
	}
	b.WriteString("\nLook at the cron jobs and files of the account if they come back.\n")
	s.noticeServer(ctx, "proc_killer", "Unwanted programs of "+strings.Join(users, ", "), b.String())
}
