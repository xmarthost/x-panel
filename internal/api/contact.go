// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Contact Information: where an account gets its notices and which ones.

// noticeKinds in the order of the form. A kind "x_off" reports that notice x
// was switched off; it goes out even though x is off by then.
var noticeKinds = []string{"contact", "contact_off", "quota", "bandwidth", "ssl", "password", "password_off", "login", "login_all", "login_off"}

var toastPlaces = []string{"", "top-left", "top-center", "bottom-left", "bottom-center", "bottom-right"} // "" = top right

type ContactReq struct {
	Email    *string          `json:"email"`
	Email2   *string          `json:"email2"`
	Password string           `json:"password"` // needed to change an address
	Push     *string          `json:"push"`     // Pushbullet access token; "" removes it
	Notices  *map[string]bool `json:"notices"`
	Toast    *string          `json:"toast"` // where messages appear on the screen
}

type contactRow struct {
	Email2 string
	Off    []string
	Push   bool
	Toast  string
}

func (s *Server) contactRoutes(r chi.Router) {
	s.op(r, "GET", "/user/contact", "account", "Contact addresses and notices of the account", nil, s.h(s.getContact))
	s.op(r, "PUT", "/user/contact", "account", "Change them (omitted fields keep their value; a new address needs the password)", ContactReq{}, s.h(s.putContact))
}

func (s *Server) contactOf(ctx context.Context, uid int64) contactRow {
	c := contactRow{Off: []string{"login", "login_all"}}
	var off string
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT email2,off,push,toast FROM user_contact WHERE user_id=?`, uid).Scan(&c.Email2, &off, &c.Push, &c.Toast); err == nil {
		c.Off = nil
		_ = json.Unmarshal([]byte(off), &c.Off)
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.Log.Warn("contact", "err", err)
	}
	return c
}

func pushSecret(uid int64) string { return "push/" + strconv.FormatInt(uid, 10) }

func (s *Server) getContact(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.contactView(r.Context(), userOf(r).ID, userOf(r).Email), nil
}

func (s *Server) contactView(ctx context.Context, uid int64, email string) map[string]any {
	c := s.contactOf(ctx, uid)
	on := map[string]bool{}
	for _, k := range noticeKinds {
		on[k] = !slices.Contains(c.Off, k)
	}
	return map[string]any{"email": email, "email2": c.Email2, "push": c.Push, "notices": on, "kinds": noticeKinds, "toast": c.Toast}
}

// ownHands: the account itself does this, not an administrator for it.
func ownHands(r *http.Request) bool {
	ss := sessionOf(r)
	return ss == nil || ss.ImpersonatorID == 0 && ss.UserID == userOf(r).ID
}

func (s *Server) putContact(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ContactReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx, u := r.Context(), userOf(r)
	c := s.contactOf(ctx, u.ID)
	email, old := u.Email, c
	if in.Email != nil {
		if email = strings.TrimSpace(*in.Email); email != "" {
			if err := validContactEmail(email); err != nil {
				return nil, err
			}
		}
	}
	if in.Email2 != nil {
		if c.Email2 = strings.TrimSpace(*in.Email2); c.Email2 != "" && validate.Email(c.Email2) != nil {
			return nil, badField("invalid_email", "email2")
		}
	}
	moved := email != u.Email || c.Email2 != old.Email2
	if moved && ownHands(r) {
		ok := false
		var err error
		if in.Password != "" && len(in.Password) <= 1024 {
			if ok, err = s.verifyPassword(ctx, u, in.Password); err != nil {
				return nil, err
			}
		}
		if !ok {
			s.audit(r, "account.contact_email", u.Username, "wrong password", false)
			return nil, &apiError{Status: 400, Code: "wrong_current_password", Field: "password"}
		}
	}
	if in.Toast != nil {
		if !slices.Contains(toastPlaces, *in.Toast) {
			return nil, badField("invalid_value", "toast")
		}
		c.Toast = *in.Toast
	}
	if in.Notices != nil {
		off := slices.Clone(c.Off)
		for k, on := range *in.Notices {
			if !slices.Contains(noticeKinds, k) {
				return nil, badField("invalid_value", "notices")
			}
			off = slices.DeleteFunc(off, func(x string) bool { return x == k })
			if !on {
				off = append(off, k)
			}
		}
		slices.Sort(off)
		c.Off = off
	}
	if in.Push != nil {
		tok := strings.TrimSpace(*in.Push)
		st, usable := s.secretsUsable()
		if tok != "" {
			if len(tok) > 200 || strings.ContainsFunc(tok, func(x rune) bool { return x <= ' ' || x > '~' }) {
				return nil, badField("invalid_value", "push")
			}
			if !usable {
				return nil, &apiError{Status: 503, Code: "secrets_unavailable"}
			}
			if err := s.sendPush(ctx, tok, "xPanel", "Notices of "+u.Username+" on "+s.Cfg.Hostname+" arrive here."); err != nil {
				return nil, &apiError{Status: 422, Code: "push_refused", Field: "push", Message: err.Error()}
			}
			if err := st.Put(ctx, pushSecret(u.ID), []byte(tok)); err != nil {
				return nil, err
			}
		} else if usable && c.Push {
			if err := st.Delete(ctx, pushSecret(u.ID)); err != nil {
				s.Log.Warn("push token", "err", err)
			}
		}
		c.Push = tok != ""
	}
	off, err := json.Marshal(append([]string{}, c.Off...))
	if err != nil {
		return nil, err
	}
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if email != u.Email {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET email=?, version=version+1 WHERE id=?`, email, u.ID); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO user_contact(user_id,email2,off,push,toast) VALUES(?,?,?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET email2=excluded.email2, off=excluded.off, push=excluded.push, toast=excluded.toast`, u.ID, c.Email2, string(off), c.Push, c.Toast)
		return err
	}); err != nil {
		return nil, err
	}
	if moved {
		s.audit(r, "account.contact_email", u.Username, "from "+maskEmail(u.Email), true)
		if !slices.Contains(old.Off, "contact") {
			to := []string{u.Email, old.Email2, email, c.Email2}
			go s.noticeTo(to, c.Push, u, "The contact addresses changed", fmt.Sprintf("The contact addresses of the account changed.\n\nFirst address:  %s\nSecond address: %s\n\nThe request came from %s.", dash(email), dash(c.Email2), s.clientIP(r)))
		}
	}
	if in.Notices != nil {
		s.audit(r, "account.notices", u.Username, strings.Join(c.Off, " "), true)
		for _, k := range []string{"contact", "password", "login"} {
			if slices.Contains(c.Off, k) && !slices.Contains(old.Off, k) && !slices.Contains(c.Off, k+"_off") {
				go s.noticeTo([]string{email, c.Email2}, c.Push, u, "A notice was turned off", fmt.Sprintf("You will no longer hear from the server when %s.\n\nThe request came from %s.", offText[k], s.clientIP(r)))
			}
		}
	}
	return s.contactView(ctx, u.ID, email), nil
}

var offText = map[string]string{"contact": "a contact address of the account changes", "password": "the password of the account changes", "login": "somebody logs in to the account"}

func dash(v string) string {
	if v == "" {
		return "(none)"
	}
	return v
}

// notify sends a notice of one kind to the account unless it is turned off.
func (s *Server) notify(ctx context.Context, u *store.User, kind, subject, text string) {
	c := s.contactOf(ctx, u.ID)
	if u.Role != "user" && u.Role != "reseller" || slices.Contains(c.Off, kind) {
		return
	}
	s.noticeTo([]string{u.Email, c.Email2}, c.Push, u, subject, text)
}

func (s *Server) noticeTo(to []string, push bool, u *store.User, subject, text string) {
	subject = "[" + s.Cfg.Hostname + "] " + u.Username + ": " + subject
	text = "Account: " + u.Username + "\n" + "Server:  " + s.Cfg.Hostname + "\n\n" + text
	sent := map[string]bool{"": true}
	for _, a := range to {
		if k := strings.ToLower(a); !sent[k] && validate.Email(a) == nil {
			sent[k] = true
			if err := s.panelMail(a, subject, text+"\n\nChoose your notices: "+s.userPanelURL("/contact")+"\n"); err != nil {
				s.Log.Warn("notice", "user", u.Username, "err", err)
			}
		}
	}
	if !push {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if st, ok := s.secretsUsable(); ok {
		tok, err := st.Get(ctx, pushSecret(u.ID))
		if err == nil {
			err = s.sendPush(ctx, string(tok), subject, text)
		}
		if err != nil {
			s.Log.Warn("push notice", "user", u.Username, "err", err)
		}
	}
}

// pushURL is a variable for tests.
var pushURL = "https://api.pushbullet.com/v2/pushes"

func (s *Server) sendPush(ctx context.Context, token, title, body string) error {
	b, err := json.Marshal(map[string]string{"type": "note", "title": title, "body": body})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pushURL, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Access-Token", token)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return errors.New("the push service cannot be reached")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the push service answered %d", res.StatusCode)
	}
	return nil
}

// ---- causes -----------------------------------------------------------------------

// noticeLogin runs after the account itself logged in.
func (s *Server) noticeLogin(u *store.User, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	network := ip
	if a, err := netip.ParseAddr(ip); err == nil {
		bits := 24
		if a = a.Unmap(); a.Is6() {
			bits = 64
		}
		if p, err := a.Prefix(bits); err == nil {
			network = p.String()
		}
	}
	known := s.count(`SELECT COUNT(*) FROM login_networks WHERE user_id=? AND net=?`, u.ID, network) > 0
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO login_networks(user_id,net,at) VALUES(?,?,?) ON CONFLICT(user_id,net) DO UPDATE SET at=excluded.at`, u.ID, network, s.Now().Unix()); err != nil {
		s.Log.Warn("login networks", "err", err)
	}
	if known && slices.Contains(s.contactOf(ctx, u.ID).Off, "login_all") {
		return
	}
	s.notify(ctx, u, "login", "Somebody logged in", fmt.Sprintf("Somebody logged in to the control panel from %s at %s.\n\nIf it was not you, change the password now.", ip, s.Now().UTC().Format("2006-01-02 15:04 UTC")))
}

func (s *Server) noticePassword(r *http.Request, u *store.User) {
	ip, c := s.clientIP(r), *u
	go s.notify(context.WithoutCancel(r.Context()), &c, "password", "The password changed", fmt.Sprintf("The password of the account was changed from %s.\n\nIf it was not you, reset it with \"Reset Password\" on the login page.", ip))
}

// noticeLoop looks at limits and certificates once an hour.
func (s *Server) noticeLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.noticeSweep(ctx)
			if s.Now().Hour() == 3 {
				s.trashSweep(ctx)
			}
		}
	}
}

func (s *Server) noticeSweep(ctx context.Context) {
	users, err := store.Select[store.User](ctx, s.Store.R, userSelect+` WHERE u.system_user=1 AND u.status='active'`)
	if err != nil {
		s.Log.Warn("notices", "err", err)
		return
	}
	now := s.Now().UTC()
	month := now.Format("2006-01")
	if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM login_networks WHERE at<?`, now.AddDate(-1, 0, 0).Unix()); err != nil {
		s.Log.Warn("notices", "err", err)
	}
	for i := range users {
		if ctx.Err() != nil {
			return
		}
		u := &users[i]
		pkg := s.packageOf(ctx, u)
		var disk, bw int64
		_ = s.Store.DB.QueryRowContext(ctx, `SELECT disk_bytes FROM account_usage WHERE user_id=?`, u.ID).Scan(&disk)
		_ = s.Store.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(b.bytes),0) FROM bw_daily b JOIN domains d ON d.name=b.domain WHERE d.user_id=? AND substr(b.day,1,7)=?`, u.ID, month).Scan(&bw)
		if s.tweakOn("notify_quota") {
			s.limitNotice(ctx, u, "quota", "", "disk space", disk, pkg.DiskMB, s.quotaLevels())
		}
		if s.tweakOn("notify_bandwidth") {
			s.limitNotice(ctx, u, "bandwidth", month, "traffic of this month", bw, pkg.BandwidthMB, s.bandwidthLevels())
		}
		if s.tweakOn("notify_certificates") {
			s.certNotices(ctx, u, now)
		}
	}
}

// limitNotice writes once per level (Tweak Settings) and again only
// after the usage went below that level.
func (s *Server) limitNotice(ctx context.Context, u *store.User, kind, period, what string, used, limitMB int64, levels []noticeLevel) {
	pct := int64(0)
	if limitMB > 0 {
		pct = used / (limitMB << 20 / 100)
	}
	level, admin := int64(0), false
	for _, l := range levels {
		if pct >= l.percent {
			level, admin = l.percent, l.admin
		}
	}
	keep := []any{u.ID, kind, period + ":" + strconv.FormatInt(level, 10)}
	var last int64
	var ref string
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT ref FROM user_notices WHERE user_id=? AND kind=?`, u.ID, kind).Scan(&ref); err == nil {
		if p, l, ok := strings.Cut(ref, ":"); ok && p == period {
			last, _ = strconv.ParseInt(l, 10, 64)
		}
	}
	if level == last && ref != "" || level == 0 && ref == "" {
		return
	}
	if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM user_notices WHERE user_id=? AND kind=?`, u.ID, kind); err != nil {
		return
	}
	if level > 0 {
		if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO user_notices(user_id,kind,ref,at) VALUES(?,?,?,?)`, append(keep, s.Now().Unix())...); err != nil {
			return
		}
	}
	if level > last {
		subject, text := fmt.Sprintf("%d%% of the %s is used", pct, what), fmt.Sprintf("The account uses %d MB of %d MB %s (%d%%).", used>>20, limitMB, what, pct)
		s.notify(ctx, u, kind, subject, text)
		if admin {
			s.noticeAdmin(ctx, u, kind, subject, text)
		}
	}
}

// certNotices: only certificates the account brought itself; the others are renewed by the server.
func (s *Server) certNotices(ctx context.Context, u *store.User, now time.Time) {
	doms, err := store.Select[store.Domain](ctx, s.Store.R, `SELECT * FROM domains WHERE user_id=? AND ssl_own=1 AND ssl_status='active'`, u.ID)
	if err != nil {
		return
	}
	for _, d := range doms {
		exp, err := time.Parse(time.RFC3339, d.SSLExpires)
		left := exp.Sub(now)
		if err != nil || left > 21*24*time.Hour {
			continue
		}
		stage := "21"
		if left < 7*24*time.Hour {
			stage = "7"
		}
		if left < 0 {
			stage = "0"
		}
		res, err := s.Store.DB.ExecContext(ctx, `INSERT OR IGNORE INTO user_notices(user_id,kind,ref,at) VALUES(?,'ssl',?,?)`, u.ID, d.Name+" "+d.SSLExpires+" "+stage, now.Unix())
		if err != nil {
			continue
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			continue
		}
		state := "ends on " + exp.UTC().Format("2006-01-02")
		if stage == "0" {
			state = "ended on " + exp.UTC().Format("2006-01-02")
		}
		s.notify(ctx, u, "ssl", "The certificate of "+d.Name+" "+state, "You installed the certificate of "+d.Name+" yourself, so the server does not renew it. It "+state+".\n\nInstall a new one under SSL/TLS Certificates.")
	}
}
