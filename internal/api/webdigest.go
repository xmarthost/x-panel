// SPDX-License-Identifier: Apache-2.0

package api

// Digest Authentication of the Web Disk (RFC 2617, MD5: Windows knows no
// other). It is for the port without SSL, where a password must never be sent
// as it is; the port with SSL asks for the password in the usual way. A login
// has to switch it on, because the server keeps a digest of the password then.

import (
	"context"
	"crypto/hmac"
	"crypto/md5" //nolint:gosec // the protocol says so
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/store"
)

const (
	digestRealm = "Web Disk"
	digestLife  = 5 * time.Minute
)

type WebDiskDigestReq struct {
	Enabled  bool   `json:"enabled"`
	Password string `json:"password"` // the password of the login, only to switch it on
}

func md5hex(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) } //nolint:gosec // see above

func (s *Server) digestSet(ctx context.Context, uid int64, login, hash, pw string) error {
	_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO webdisk_digest(login,user_id,ha1,hash) VALUES(?,?,?,?)
		ON CONFLICT(login) DO UPDATE SET user_id=excluded.user_id, ha1=excluded.ha1, hash=excluded.hash`, login, uid, md5hex(login+":"+digestRealm+":"+pw), hash)
	return err
}

// digestFollow keeps the digest of a login that has one after a new password.
func (s *Server) digestFollow(ctx context.Context, login, hash, pw string) {
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE webdisk_digest SET ha1=?, hash=? WHERE login=?`, md5hex(login+":"+digestRealm+":"+pw), hash, login); err != nil {
		s.Log.Warn("web disk: digest", "err", err)
	}
}

func (s *Server) digestOn(login, hash string) bool {
	return s.count(`SELECT COUNT(*) FROM webdisk_digest WHERE login=? AND hash=?`, login, hash) > 0
}

// webDiskDigest switches it on or off; without {id} for the account itself.
func (s *Server) webDiskDigest(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in WebDiskDigestReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	login, hash := u.Username, u.PasswordHash
	if strings.Contains(r.URL.Path, "/webdisk/main/") {
		if !u.SystemUser {
			return nil, notFound()
		}
	} else {
		x, err := s.ownWebDisk(r)
		if err != nil {
			return nil, err
		}
		login, hash = x.Login, x.Hash
	}
	if !in.Enabled {
		if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM webdisk_digest WHERE login=? AND user_id=?`, login, u.ID); err != nil {
			return nil, err
		}
		s.audit(r, "webdisk.digest", login, "off", true)
		return map[string]any{"ok": true}, nil
	}
	if in.Password == "" || len(in.Password) > 1024 {
		return nil, badField("wrong_current_password", "password")
	}
	ip := s.clientIP(r)
	if _, err := s.loginGate(r.Context(), ip, login); err != nil {
		return nil, err
	}
	ok, err := s.checkPassword(r.Context(), hash, in.Password)
	if err != nil {
		return nil, err
	}
	if !ok {
		s.recordFailure(r, ip, login)
		return nil, badField("wrong_current_password", "password")
	}
	if err := s.digestSet(r.Context(), u.ID, login, hash, in.Password); err != nil {
		return nil, err
	}
	s.audit(r, "webdisk.digest", login, "on", true)
	return map[string]any{"ok": true}, nil
}

// digests makes the challenges and remembers which answers were used.
type digests struct {
	key  []byte
	mu   sync.Mutex
	used map[string]time.Time
}

func newDigests() *digests {
	return &digests{key: []byte(auth.RandomToken(32)), used: map[string]time.Time{}}
}

func (d *digests) sign(ts string) string {
	m := hmac.New(sha256.New, d.key)
	m.Write([]byte(ts))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

func (d *digests) nonce(now time.Time) string {
	ts := strconv.FormatInt(now.UnixNano(), 16) + "." + auth.RandomToken(6)
	return ts + "." + d.sign(ts)
}

// check says whether a nonce is ours, and whether it is still fresh.
func (d *digests) check(nonce string, now time.Time) (ours, fresh bool) {
	i := strings.LastIndexByte(nonce, '.')
	if i < 0 || subtle.ConstantTimeCompare([]byte(d.sign(nonce[:i])), []byte(nonce[i+1:])) != 1 {
		return false, false
	}
	ts, _, _ := strings.Cut(nonce, ".")
	n, err := strconv.ParseInt(ts, 16, 64)
	return err == nil, err == nil && now.Sub(time.Unix(0, n)) < digestLife
}

// once is false for an answer that was used before.
func (d *digests) once(k string, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.used) > 50000 {
		for x, t := range d.used {
			if now.After(t) {
				delete(d.used, x)
			}
		}
		if len(d.used) > 50000 { // rather ask again than accept something twice
			return false
		}
	}
	if _, ok := d.used[k]; ok {
		return false
	}
	d.used[k] = now.Add(digestLife)
	return true
}

func (d *digests) challenge(w http.ResponseWriter, stale bool) {
	v := `Digest realm="` + digestRealm + `", qop="auth", algorithm=MD5, nonce="` + d.nonce(time.Now()) + `"`
	if stale {
		v += `, stale=true`
	}
	w.Header().Set("WWW-Authenticate", v)
	http.Error(w, "sign in", http.StatusUnauthorized)
}

// digestParams reads name=value and name="value", divided by commas.
func digestParams(s string) map[string]string {
	out := map[string]string{}
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimLeft(s, ", \t") {
		k, rest, ok := strings.Cut(s, "=")
		if !ok {
			break
		}
		var v strings.Builder
		if strings.HasPrefix(rest, `"`) {
			i := 1
			for ; i < len(rest) && rest[i] != '"'; i++ {
				if rest[i] == '\\' && i+1 < len(rest) {
					i++
				}
				v.WriteByte(rest[i])
			}
			s = rest[min(i+1, len(rest)):]
		} else {
			x, more, _ := strings.Cut(rest, ",")
			v.WriteString(strings.TrimSpace(x))
			s = more
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if _, twice := out[k]; twice {
			return nil
		}
		out[k] = v.String()
	}
	return out
}

// digestAuth checks a request on the port without SSL. stale: the answer was
// right but its challenge is too old, the client answers a new one by itself.
func (s *Server) digestAuth(r *http.Request, d *digests) (l *webDiskLogin, stale bool, err error) {
	h := r.Header.Get("Authorization")
	if len(h) < 7 || len(h) > 8192 || !strings.EqualFold(h[:7], "digest ") {
		return nil, false, errDavLogin
	}
	p, now := digestParams(h[7:]), time.Now()
	name := strings.ToLower(p["username"])
	if name == "" || len(name) > 254 || p["realm"] != digestRealm || p["qop"] != "auth" || p["uri"] != r.RequestURI || len(p["nc"]) != 8 || p["cnonce"] == "" || len(p["cnonce"]) > 256 {
		return nil, false, errDavLogin
	}
	ours, fresh := d.check(p["nonce"], now)
	if !ours {
		return nil, true, errDavLogin // the panel was restarted: ask again
	}
	l, hash, ferr := s.webDiskLogin(r.Context(), name)
	type row struct {
		HA1 string `db:"ha1"`
	}
	x, derr := store.One[row](r.Context(), s.Store.DB, `SELECT ha1 FROM webdisk_digest WHERE login=? AND hash=?`, name, hash)
	if derr != nil {
		x.HA1 = md5hex(string(d.key)) // take as long as for a login that exists
	}
	want := md5hex(x.HA1 + ":" + p["nonce"] + ":" + p["nc"] + ":" + p["cnonce"] + ":auth:" + md5hex(r.Method+":"+p["uri"]))
	ip := s.clientIP(r)
	if _, err := s.loginGate(r.Context(), ip, name); err != nil {
		return nil, false, errDavLogin
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(p["response"]))) != 1 || derr != nil || ferr != nil {
		s.recordFailure(r, ip, name)
		s.authFailure(r, name, ip, "webdisk")
		return nil, false, errDavLogin
	}
	if !fresh || !d.once(p["nonce"]+p["nc"]+p["cnonce"], now) {
		return nil, true, errDavLogin
	}
	if l.u.Status != "active" {
		return nil, false, errDavLogin
	}
	return l, false, nil
}
