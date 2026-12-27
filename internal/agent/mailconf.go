// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/mailconf"
	"github.com/xmarthost/x-panel/internal/mailx"
)

// The mail server's configuration: rendered by internal/mailconf, checked by
// Postfix and Rspamd themselves, and taken back as a whole when they refuse.

func init() {
	gateExempt[rpc.MMailConfApply] = "server (typed mail settings; admin-only API, checked and rolled back)"
	gateExempt[rpc.MMailConfStatus] = "server (read-only)"
	gateExempt[rpc.MMailRefused] = "server (read-only)"
}

func (a *Agent) mailConfRoutes() map[string]handler {
	return map[string]handler{rpc.MMailConfApply: bind(a.mailConfApply), rpc.MMailConfStatus: bind(a.mailConfStatus), rpc.MMailRefused: bind(a.mailRefused)}
}

// mailState is what the agent remembers of the last configuration.
type mailState struct {
	SRS    string   `json:"srs"` // domain of rewritten senders, "" = off
	Params []string `json:"params"`
	// Before: values that own parameters replaced, "" = it was not set.
	Before map[string]string `json:"before,omitempty"`
}

func (a *Agent) mailStateFile() string {
	return filepath.Join(filepath.Dir(a.Cfg.ACMEDir), "mailconf.json")
}

func (a *Agent) mailState() (st mailState) {
	if b, err := os.ReadFile(a.mailStateFile()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

// clamdSocket is a variable for tests.
var clamdSocket = func() string {
	for _, p := range []string{"/run/clamd.scan/clamd.sock", "/run/clamav/clamd.ctl", "/run/clamav/clamd.sock", "/var/run/clamav/clamd.ctl"} {
		if c, err := net.DialTimeout("unix", p, 2*time.Second); err == nil {
			_ = c.Close()
			return p
		}
	}
	return ""
}

func (a *Agent) mailConfStatus(ctx context.Context, _ rpc.Empty) (rpc.MailConfStatus, error) {
	st := rpc.MailConfStatus{Params: []rpc.MailParam{}, Known: []rpc.MailParam{}, Clamd: clamdSocket(), Rspamd: lookPathFn("rspamd")}
	if !lookPathFn("postconf") {
		return st, nil
	}
	v, err := run(ctx, nil, "postconf", "-h", "mail_version")
	if err != nil {
		return st, err
	}
	st.Postfix = strings.TrimSpace(v)
	set, err := postconfAll(ctx, "-n")
	if err != nil {
		return st, err
	}
	defs, err := postconfAll(ctx, "-d")
	if err != nil {
		return st, err
	}
	for k, v := range set {
		st.Params = append(st.Params, rpc.MailParam{Name: k, Value: v, Default: defs[k], May: mailconf.PostfixMayChange(k)})
	}
	for k, v := range defs {
		if _, ok := set[k]; !ok && mailconf.PostfixMayChange(k) {
			st.Known = append(st.Known, rpc.MailParam{Name: k, Default: v, May: true})
		}
	}
	for _, l := range [][]rpc.MailParam{st.Params, st.Known} {
		slices.SortFunc(l, func(a, b rpc.MailParam) int { return strings.Compare(a.Name, b.Name) })
	}
	return st, nil
}

// postconfAll reads parameters: -n the ones that are set, -d the built-in values.
func postconfAll(ctx context.Context, which string) (map[string]string, error) {
	out, err := run(ctx, nil, "postconf", which)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, " ="); ok && !strings.HasPrefix(l, "postconf:") {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m, nil
}

func (a *Agent) mailRefused(ctx context.Context, q rpc.MailRefusedReq) (rpc.MailRefusedResult, error) {
	out := rpc.MailRefusedResult{Entries: []mailx.Refused{}}
	lines, _, _ := a.mailLines(ctx)
	for _, l := range slices.Backward(lines) {
		if x, ok := mailx.ParseRefused(l); ok && (x.Delayed || !q.Delayed) {
			if out.Entries = append(out.Entries, x); len(out.Entries) >= 500 {
				break
			}
		}
	}
	return out, nil
}

// kept is a file as it was before.
type kept struct {
	path string
	body []byte
	mode os.FileMode
	had  bool
}

func keep(path string) (kept, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return kept{path: path}, nil
	}
	if err != nil {
		return kept{}, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return kept{}, err
	}
	return kept{path, b, fi.Mode().Perm(), true}, nil
}

func (k kept) back() {
	if k.had {
		_ = writeAtomic(k.path, k.body, k.mode, -1, -1)
	} else {
		_ = os.Remove(k.path)
	}
}

func (a *Agent) mailConfApply(ctx context.Context, c mailconf.Conf) (rpc.MailxStatus, error) {
	var res rpc.MailxStatus
	if c.SRS {
		c.SRSPort = srsPort
	}
	if c.Virus {
		if c.ClamSocket = clamdSocket(); c.ClamSocket == "" {
			return res, errf("clamd_missing", "no running virus scanner")
		}
	}
	if err := c.Check(); err != nil {
		return res, errf("bad_params", "%v", err)
	}
	if !lookPathFn("postconf") || !lookPathFn("postmap") {
		return rpc.MailxStatus{Status: "not_installed", Reason: "postfix is not installed on this server"}, nil
	}
	for _, x := range c.Extra {
		def, err := run(ctx, nil, "postconf", "-dxh", x.Name)
		if err != nil || !mailconf.ValueFits(strings.TrimSpace(lastLines(def, 1)), x.Value) {
			return res, errf("mail_value", "%s", x.Name)
		}
	}
	defer a.lock("mailconf")()
	defer a.lock("rspamd")()
	p := mailconf.Paths{MapType: a.mapType(), Dir: a.postfixDir(), Rspamd: RspamdConfDir, Rules: RspamdXpanelDir, DKIMDir: DKIMDir, DKIMSel: DKIMSelector}
	if t := a.mlmmjTransport(); fileExists(t) {
		p.Lists = t
	}
	out := mailconf.Render(&c, p)
	withRspamd := lookPathFn("rspamd")
	mainCf, masterCf := filepath.Join(a.L.PostfixDir, "main.cf"), filepath.Join(a.L.PostfixDir, "master.cf")
	old := []kept{}
	touched := map[string]bool{} // postfix | rspamd | restart
	undo := func() {
		for _, k := range slices.Backward(old) {
			k.back()
		}
		for _, f := range out.Files {
			if f.Map && fileExists(f.Path) {
				_, _ = run(context.WithoutCancel(ctx), nil, "postmap", p.MapType+":"+f.Path)
			}
		}
	}
	for _, f := range []string{mainCf, masterCf} {
		k, err := keep(f)
		if err != nil {
			return res, err
		}
		old = append(old, k)
	}
	for _, f := range out.Files {
		spam := !strings.HasPrefix(f.Path, p.Dir+"/")
		if spam && !withRspamd {
			continue
		}
		k, err := keep(f.Path)
		if err != nil {
			undo()
			return res, err
		}
		mode := os.FileMode(0o644)
		if f.Secret {
			mode = 0o600
		}
		same := k.had && bytes.Equal(k.body, []byte(f.Body)) && k.mode == mode
		if !same {
			old = append(old, k)
			if err = os.MkdirAll(filepath.Dir(f.Path), 0o755); err == nil {
				err = writeAtomic(f.Path, []byte(f.Body), mode, -1, -1)
			}
			touched[map[bool]string{true: "rspamd", false: "postfix"}[spam]] = true
		}
		if err == nil && f.Map && (!same || !fileExists(f.Path+map[string]string{"lmdb": ".lmdb", "hash": ".db"}[p.MapType])) {
			_, err = run(ctx, nil, "postmap", p.MapType+":"+f.Path)
		}
		if err != nil {
			undo()
			return res, err
		}
	}
	if err := a.writeHeloLocal(ctx); err != nil {
		undo()
		return res, err
	}
	was := a.mailState()
	st := mailState{Before: map[string]string{}}
	now, err := postconfAll(ctx, "-n")
	if err != nil {
		undo()
		return res, err
	}
	for _, x := range c.Extra {
		if v, ok := was.Before[x.Name]; ok {
			st.Before[x.Name] = v
		} else if !slices.Contains(was.Params, x.Name) {
			st.Before[x.Name] = now[x.Name]
		}
	}
	if err := a.setMain(ctx, out, was); err != nil {
		undo()
		return res, err
	}
	if o, err := run(ctx, nil, "postfix", "check"); err != nil {
		undo()
		return res, errf("mail_config_invalid", "%s", strings.TrimSpace(lastLines(o, 3)))
	}
	if withRspamd && touched["rspamd"] && lookPathFn("rspamadm") {
		cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		o, err := run(cctx, nil, "rspamadm", "configtest")
		cancel()
		if err != nil {
			undo()
			return res, errf("rspamd_config_invalid", "%s", strings.TrimSpace(lastLines(o, 3)))
		}
	}
	for i, f := range []string{mainCf, masterCf} {
		if b, err := os.ReadFile(f); err != nil || !bytes.Equal(b, old[i].body) {
			touched["postfix"] = true
		}
	}
	if c.SRS {
		st.SRS = c.Hostname
	}
	for _, x := range c.Extra {
		st.Params = append(st.Params, x.Name)
	}
	b, _ := json.Marshal(st)
	if err := writeAtomic(a.mailStateFile(), b, 0o600, -1, -1); err != nil {
		undo()
		return res, err
	}
	if touched["postfix"] {
		if err := a.reloadPostfix(ctx); err != nil {
			return res, errf("action_failed", "postfix reload failed")
		}
	}
	if withRspamd && touched["rspamd"] {
		// Lua rules and new modules are read at the start only
		if err := a.systemctl(ctx, "restart", a.L.RspamdUnit); err != nil {
			return res, errf("action_failed", "rspamd restart failed")
		}
		milterReady(ctx)
	}
	return rpc.MailxStatus{Status: "active"}, nil
}

var milterWait = 20 * time.Second // tests

// milterReady waits until the mail filter answers again: mail that comes
// before is not checked.
func milterReady(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, milterWait)
	defer cancel()
	d := net.Dialer{Timeout: time.Second}
	for ctx.Err() == nil {
		if c, err := d.DialContext(ctx, "tcp", "127.0.0.1:11332"); err == nil {
			_ = c.Close()
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// setMain writes the parameters and the transports with an address of their own.
func (a *Agent) setMain(ctx context.Context, out mailconf.Out, was mailState) error {
	set, reset := []string{"postconf", "-e"}, []string{"postconf", "-X"}
	named := map[string]bool{}
	for _, x := range out.Params {
		named[x.Name] = true
		if x.Value == "" {
			reset = append(reset, x.Name)
		} else {
			set = append(set, x.Name+"="+x.Value)
		}
	}
	for _, n := range was.Params { // own parameters that were taken out of the editor
		if named[n] || !mailconf.PostfixMayChange(n) {
			continue
		}
		if v := was.Before[n]; v != "" {
			set = append(set, n+"="+v)
		} else {
			reset = append(reset, n)
		}
	}
	for _, args := range [][]string{set, reset} {
		if len(args) > 2 {
			if o, err := run(ctx, nil, args...); err != nil {
				return errf("mail_config_invalid", "%s", strings.TrimSpace(lastLines(o, 3)))
			}
		}
	}
	have, err := run(ctx, nil, "postconf", "-M")
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, v := range out.Services {
		want[v.Name] = true
		line := v.Name + " unix - - n - - smtp -o syslog_name=postfix/" + v.Name
		if strings.Contains(v.IP, ":") {
			line += " -o smtp_bind_address6=" + v.IP
		} else if v.IP != "" {
			line += " -o smtp_bind_address=" + v.IP
		}
		if v.Helo != "" {
			line += " -o smtp_helo_name=" + v.Helo
		}
		if o, err := run(ctx, nil, "postconf", "-M", v.Name+"/unix="+line); err != nil {
			return errf("mail_config_invalid", "%s", strings.TrimSpace(lastLines(o, 3)))
		}
	}
	for _, l := range strings.Split(have, "\n") {
		if f := strings.Fields(l); len(f) > 1 && strings.HasPrefix(f[0], mailconf.ServicePrefix) && !want[f[0]] {
			if _, err := run(ctx, nil, "postconf", "-MX", f[0]+"/"+f[1]); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeHeloLocal lists the hosted mail domains for the check of greetings.
func (a *Agent) writeHeloLocal(ctx context.Context) error {
	m, err := readMap(filepath.Join(a.postfixDir(), "vdomains"), " ")
	if err != nil {
		return err
	}
	out := [][2]string{}
	for _, kv := range m {
		out = append(out, [2]string{kv[0], "REJECT This name belongs to this server"})
	}
	f := filepath.Join(a.postfixDir(), "helo_local")
	k, err := keep(f)
	if err != nil {
		return err
	}
	if err := writeMap(f, " ", out, 0o644); err != nil {
		return err
	}
	if n, err := os.ReadFile(f); err == nil && k.had && bytes.Equal(n, k.body) && fileExists(f+map[string]string{"lmdb": ".lmdb", "hash": ".db"}[a.mapType()]) {
		return nil
	}
	if !have("postmap") {
		return nil
	}
	_, err = run(ctx, nil, "postmap", a.mapType()+":"+f)
	return err
}
