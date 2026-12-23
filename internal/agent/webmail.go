// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// Webmail opens a mailbox without asking for its password again. Roundcube
// still has to sign in to IMAP, so the mailbox gets a second login:
//
//	/etc/dovecot/xpanel/webmail      address:{hash}::::::allow_nets=<loopback>
//
// Dovecot takes it from this server only. The password is derived from a key
// only root can read, so it stays the same for all sessions of the mailbox.
// A line lives as long as the mailbox itself may sign in (pruneWebmail).
const webmailNets = "::::::allow_nets=127.0.0.0/8,::1"

func (a *Agent) dovecotWebmail() string { return filepath.Join(a.L.DovecotDir, "xpanel", "webmail") }

func (a *Agent) webmailPassword(addr string) (string, error) {
	p := a.dovecotWebmail() + ".key"
	key, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err == nil {
			err = writeAtomic(p, key, 0o600, 0, 0)
		}
	}
	if err != nil {
		return "", err
	}
	h := hmac.New(sha256.New, key)
	h.Write([]byte(addr))
	return hex.EncodeToString(h.Sum(nil)), nil
}

// mailLogin is the stored hash of an address that may sign in now.
func (a *Agent) mailLogin(user, addr string) (string, error) {
	m, err := readMap(a.dovecotPasswd(), ":")
	if err != nil {
		return "", err
	}
	e, err := a.home(user)
	if err != nil {
		return "", err
	}
	for _, kv := range m {
		if kv[0] != addr {
			continue
		}
		f := strings.SplitN(kv[1], ":", 3)
		if len(f) < 3 || f[1] != strconv.Itoa(e.uid) {
			break
		}
		if hash, account := strings.CutPrefix(f[0], mailLockPrefix); account || strings.HasPrefix(hash, mailLoginPrefix) {
			return "", errf("mailbox_login_off", "%s", addr)
		}
		return f[0], nil
	}
	return "", errf("not_found", "%s", addr)
}

// webmailLogin returns the login Roundcube uses for a mailbox.
func (a *Agent) webmailLogin(_ context.Context, p rpc.MailboxRef) (rpc.WebmailLogin, error) {
	defer a.lock("mail")()
	var out rpc.WebmailLogin
	if _, err := a.mailLogin(p.User, p.Email); err != nil {
		return out, err
	}
	pw, err := a.webmailPassword(p.Email)
	if err != nil {
		return out, err
	}
	out.Password = pw
	m, err := readMap(a.dovecotWebmail(), ":")
	if err != nil {
		return out, err
	}
	for _, kv := range m {
		if kv[0] == p.Email {
			return out, nil
		}
	}
	sum := sha256.Sum256([]byte(pw))
	return out, a.writeWebmail(upsert(p.Email, "{SHA256.HEX}"+hex.EncodeToString(sum[:])+webmailNets)(m))
}

func (a *Agent) writeWebmail(m [][2]string) error {
	if err := writeMap(a.dovecotWebmail(), ":", m, 0o640); err != nil {
		return err
	}
	a.ownDovecotFile(a.dovecotWebmail())
	dovecotSettle(a.dovecotWebmail())
	return nil
}

// pruneWebmail runs after every edit of the logins: a mailbox that is gone or
// may not sign in loses its webmail login as well.
func (a *Agent) pruneWebmail() {
	web, err := readMap(a.dovecotWebmail(), ":")
	if err != nil || len(web) == 0 {
		return
	}
	m, err := readMap(a.dovecotPasswd(), ":")
	if err != nil {
		return
	}
	ok := map[string]bool{}
	for _, kv := range m {
		ok[kv[0]] = !strings.HasPrefix(kv[1], mailLockPrefix) && !strings.HasPrefix(kv[1], mailLoginPrefix)
	}
	n := len(web)
	if web = remove(func(k string) bool { return !ok[k] })(web); len(web) != n {
		if err := a.writeWebmail(web); err != nil {
			a.Log.Warn("webmail logins", "err", err)
		}
	}
}

// imapAddr is a variable for tests.
var imapAddr = "127.0.0.1:143"

// mailboxVerify checks the password of a mailbox for the webmail login page.
// It asks Dovecot, which knows every kind of hash an imported mailbox can have.
func (a *Agent) mailboxVerify(ctx context.Context, p rpc.Mailbox) (rpc.MailboxVerifyResult, error) {
	var out rpc.MailboxVerifyResult
	if _, err := a.mailLogin(p.User, p.Email); err != nil {
		return out, err
	}
	if p.Password == "" || len(p.Password) > 1024 || strings.ContainsAny(p.Password, "\x00\r\n") {
		return out, nil
	}
	c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", imapAddr)
	if err != nil {
		return out, errf("action_failed", "the mail server does not answer")
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	q := strings.NewReplacer("\\", "\\\\", "\"", "\\\"")
	r := bufio.NewReader(io.LimitReader(c, 64<<10))
	if _, err := r.ReadString('\n'); err != nil {
		return out, errf("action_failed", "the mail server does not answer")
	}
	if _, err := fmt.Fprintf(c, "a LOGIN \"%s\" {%d+}\r\n%s\r\nb LOGOUT\r\n", q.Replace(p.Email), len(p.Password), p.Password); err != nil {
		return out, errf("action_failed", "the mail server does not answer")
	}
	for {
		l, err := r.ReadString('\n')
		if err != nil {
			return out, errf("action_failed", "the mail server does not answer")
		}
		if strings.HasPrefix(l, "a ") {
			out.OK = strings.HasPrefix(l, "a OK")
			return out, nil
		}
	}
}
