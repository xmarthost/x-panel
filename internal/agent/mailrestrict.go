// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// Mailbox restrictions:
//
//	/etc/postfix/xpanel/vnorecv   address -> REJECT  (check_recipient_access)
//	/etc/postfix/xpanel/vnosend   SASL user -> REJECT | HOLD  (check_sasl_access)
//	Dovecot passwd-file           mailLoginPrefix before the hash
//
// mailLoginPrefix is a crypt(3) hash that never matches, like mailLockPrefix,
// but its own mark: suspending and unsuspending the whole account adds and
// removes only mailLockPrefix, so the mailbox keeps its restriction.
const mailLoginPrefix = "{CRYPT}*"

const (
	mapNoRecv = "vnorecv"
	mapNoSend = "vnosend"
)

// passwordLocks splits a stored password into its lock marks and the hash.
func passwordLocks(stored string) (account, login bool, hash string) {
	hash, account = strings.CutPrefix(stored, mailLockPrefix)
	hash, login = strings.CutPrefix(hash, mailLoginPrefix)
	return
}

func withLocks(account, login bool, hash string) string {
	if login {
		hash = mailLoginPrefix + hash
	}
	if account {
		hash = mailLockPrefix + hash
	}
	return hash
}

// editMailMap edits one of the two maps; the map is only rewritten (and its
// index rebuilt) when something changed.
func (a *Agent) editMailMap(ctx context.Context, name, key, val string) (changed bool, err error) {
	path := filepath.Join(a.postfixDir(), name)
	m, err := readMap(path, " ")
	if err != nil {
		return false, err
	}
	old := ""
	for _, kv := range m {
		if kv[0] == key {
			old = kv[1]
		}
	}
	if old == val {
		return false, nil
	}
	if val == "" {
		m = remove(func(k string) bool { return k == key })(m)
	} else {
		m = upsert(key, val)(m)
	}
	if err := writeMap(path, " ", m, 0o644); err != nil {
		return false, err
	}
	return true, a.postmap(ctx, name)
}

// dropRestrictions forgets deleted mailboxes, so a new one of the same name
// starts without restrictions.
func (a *Agent) dropRestrictions(ctx context.Context, pred func(string) bool) error {
	for _, n := range []string{mapNoRecv, mapNoSend} {
		path := filepath.Join(a.postfixDir(), n)
		m, err := readMap(path, " ")
		if err != nil {
			return err
		}
		had := len(m)
		if m = remove(pred)(m); len(m) == had {
			continue
		}
		if err := writeMap(path, " ", m, 0o644); err != nil {
			return err
		}
		if err := a.postmap(ctx, n); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) mailboxRestrict(ctx context.Context, p rpc.MailRestrict) (rpc.MailRestrictResult, error) {
	var res rpc.MailRestrictResult
	local, domain, err := splitEmail(p.Email)
	if err != nil {
		return res, err
	}
	if err := a.mustOwn(kindMail, domain, p.User); err != nil {
		return res, err
	}
	addr := local + "@" + domain
	send := ""
	switch p.Outgoing {
	case "", "allow":
	case "suspend":
		send = "REJECT 5.7.1 This mailbox may not send mail"
	case "hold":
		send = "HOLD outgoing mail of this mailbox is on hold"
	default:
		return res, errf("invalid_value", "outgoing")
	}
	recv := ""
	if p.StopIncoming {
		recv = "REJECT 5.2.1 This mailbox does not accept mail"
	}
	defer a.lock("mail")()
	if !a.hasMailbox(addr) {
		return res, errf("not_found", "%s", addr)
	}
	r1, err := a.editMailMap(ctx, mapNoRecv, addr, recv)
	if err != nil {
		return res, err
	}
	r2, err := a.editMailMap(ctx, mapNoSend, addr, send)
	if err != nil {
		return res, err
	}
	kick := false
	if err := a.updatePasswd(addr, func(f []string) []string {
		acct, login, hash := passwordLocks(f[0])
		kick = p.StopLogin && !login
		f[0] = withLocks(acct, p.StopLogin, hash)
		return f
	}); err != nil {
		return res, err
	}
	a.fixDovecotPerms()
	if r1 || r2 {
		if err := a.reloadPostfix(ctx); err != nil {
			return res, err
		}
	}
	if kick && have("doveadm") { // open sessions end too; exit 68 = none was open
		_, _ = run(ctx, nil, "doveadm", "kick", addr)
	}
	if r2 && send == "" {
		res.Released = a.releaseHeld(ctx, func(env string) bool { return sentBy(env, addr) })
	}
	return res, nil
}

// mailUnhold sends what waits from the mailboxes and programs of an account.
func (a *Agent) mailUnhold(ctx context.Context, p rpc.MailUnhold) (rpc.MailRestrictResult, error) {
	if _, err := a.managedHome(p.User); err != nil {
		return rpc.MailRestrictResult{}, err
	}
	p.Domains = slices.DeleteFunc(slices.Clone(p.Domains), func(d string) bool { return a.mustOwn(kindMail, d, p.User) != nil }) // without mail, or not theirs
	defer a.lock("mail")()
	boxes, err := readMap(filepath.Join(a.postfixDir(), mapNoSend), " ")
	if err != nil {
		return rpc.MailRestrictResult{}, err
	}
	return rpc.MailRestrictResult{Released: a.releaseHeld(ctx, func(env string) bool {
		return sentByAccount(env, p) && !slices.ContainsFunc(boxes, func(kv [2]string) bool { return sentBy(env, kv[0]) }) // a mailbox on hold keeps waiting
	})}, nil
}

// sentByAccount compares the login or, without one, the sender.
func sentByAccount(envelope string, p rpc.MailUnhold) bool {
	login, from := "", ""
	for _, l := range strings.Split(envelope, "\n") {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, "named_attribute: sasl_username="); ok {
			login = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(l, "sender: "); ok {
			from = strings.TrimSpace(v)
		}
	}
	if login == "" {
		login = from
	}
	local, d, _ := strings.Cut(strings.ToLower(login), "@")
	return local == p.User && (d == "" || d == strings.ToLower(p.Hostname)) || slices.Contains(p.Domains, d)
}

// releaseHeld puts messages that wait back in the queue.
func (a *Agent) releaseHeld(ctx context.Context, mine func(envelope string) bool) int {
	if !have("postqueue") || !have("postcat") || !have("postsuper") {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := run(ctx, nil, "postqueue", "-j")
	if err != nil {
		a.Log.Warn("held mail", "err", err)
		return 0
	}
	n := 0
	for _, id := range heldIDs([]byte(out)) {
		env, err := run(ctx, nil, "postcat", "-qe", id)
		if err != nil || !mine(env) {
			continue
		}
		if _, err := run(ctx, nil, "postsuper", "-H", id); err != nil {
			a.Log.Warn("held mail", "id", id, "err", err)
			continue
		}
		n++
	}
	return n
}

// heldIDs reads the queue ids in the hold queue from `postqueue -j`.
func heldIDs(b []byte) []string {
	var ids []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var q struct {
			Queue string `json:"queue_name"`
			ID    string `json:"queue_id"`
		}
		if json.Unmarshal(sc.Bytes(), &q) != nil || q.Queue != "hold" || q.ID == "" || strings.Trim(q.ID, "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz") != "" {
			continue
		}
		ids = append(ids, q.ID)
	}
	return ids
}

// sentBy looks for the login name in the envelope records of a message.
func sentBy(envelope string, addr string) bool {
	for _, l := range strings.Split(envelope, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "named_attribute: sasl_username="); ok && strings.EqualFold(strings.TrimSpace(v), addr) {
			return true
		}
	}
	return false
}
