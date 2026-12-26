package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/store"
)

// Calendars and contacts (Radicale behind /dav/). A mailbox signs in with its
// mail password and the account with its own: the proxy checks it and passes
// the request on with a random secret only the panel knows.

type DavCollectionReq struct {
	Account     string `json:"account"` // "" = the account itself
	Type        string `json:"type"`    // calendar | contacts
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
}

type DavShareReq struct {
	Owner      string `json:"owner"`
	Collection string `json:"collection"`
	With       string `json:"with"`
	Write      bool   `json:"write"`
}

type davCollection struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Path        string `json:"path"`
	URL         string `json:"url"`
}

func (s *Server) mountDav(r chi.Router) {
	s.op(r, "GET", "/user/calendars", "email", "Calendars & contacts (CalDAV/CardDAV): status, server address and logins", nil, s.h(s.davInfo))
	s.op(r, "GET", "/user/calendars/collections", "email", "Calendars and address books of one login (?account=)", nil, s.h(s.davCollections))
	s.op(r, "POST", "/user/calendars/collections", "email", "Create a calendar or address book", DavCollectionReq{}, s.h(s.davCreate))
	s.op(r, "PUT", "/user/calendars/collections/{id}", "email", "Change name, description and colour", DavCollectionReq{}, s.h(s.davUpdate))
	s.op(r, "DELETE", "/user/calendars/collections/{id}", "email", "Delete a calendar or address book with its entries (?account=)", nil, s.h(s.davDeleteCollection))
	s.op(r, "GET", "/user/calendars/shares", "email", "Shared calendars and address books", nil, s.h(s.davShares))
	s.op(r, "POST", "/user/calendars/shares", "email", "Share a collection with another login of the account", DavShareReq{}, s.h(s.davShareAdd))
	s.op(r, "DELETE", "/user/calendars/shares/{id}", "email", "Stop sharing", nil, s.h(s.davShareDelete))
}

func (s *Server) davURL() string {
	h := s.Cfg.Hostname
	if h == "" {
		h = "localhost"
	}
	port := s.Cfg.UserPort
	if port == 0 {
		port = 2083
	}
	return "https://" + h + ":" + strconv.Itoa(port) + "/dav/"
}

func (s *Server) davUpstream() string {
	if s.Cfg.DavUpstream != "" {
		return s.Cfg.DavUpstream
	}
	return "http://127.0.0.1:5232"
}

// ---- logins ----

// davSync writes the account's logins and shares to the server.
func (s *Server) davSync(ctx context.Context, u *store.User, drop ...string) (rpc.DavStatusResult, error) {
	p := rpc.DavSyncParams{User: u.Username, Logins: []rpc.DavLogin{}, Drop: drop}
	var st rpc.DavStatusResult
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT name, hash FROM dav_accounts WHERE user_id=? ORDER BY name`, u.ID)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var l rpc.DavLogin
		if err := rows.Scan(&l.Name, &l.Hash); err != nil {
			rows.Close()
			return st, err
		}
		p.Logins = append(p.Logins, l)
	}
	rows.Close()
	rows, err = s.Store.DB.QueryContext(ctx, `SELECT owner, collection, shared_with, can_write FROM dav_shares WHERE user_id=? ORDER BY id`, u.ID)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var x rpc.DavShare
		if err := rows.Scan(&x.Owner, &x.Collection, &x.With, &x.Write); err != nil {
			rows.Close()
			return st, err
		}
		p.Shares = append(p.Shares, x)
	}
	rows.Close()
	err = s.Agent.Call(ctx, rpc.MDavSync, p, &st)
	return st, err
}

var davMu sync.Mutex

// davSecret is the login's secret; the first use creates the login with one
// calendar and one address book.
func (s *Server) davSecret(ctx context.Context, u *store.User, name string) (string, error) {
	var secret string
	get := func() error {
		return s.Store.DB.QueryRowContext(ctx, `SELECT secret FROM dav_accounts WHERE name=? AND user_id=?`, name, u.ID).Scan(&secret)
	}
	if err := get(); err != sql.ErrNoRows {
		return secret, err
	}
	davMu.Lock()
	defer davMu.Unlock()
	if err := get(); err != sql.ErrNoRows {
		return secret, err
	}
	secret = auth.RandomToken(32)
	// a random secret needs no slow hash, and it is checked on every request
	h, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.MinCost)
	if err != nil {
		return "", err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `INSERT INTO dav_accounts(name,user_id,secret,hash) VALUES(?,?,?,?)`, name, u.ID, secret, "$2y$"+strings.TrimPrefix(string(h), "$2a$")); err != nil {
		return "", err
	}
	undo := func() {
		_, _ = s.Store.DB.ExecContext(context.WithoutCancel(ctx), `DELETE FROM dav_accounts WHERE name=?`, name)
	}
	st, err := s.davSync(ctx, u)
	if err != nil {
		undo()
		return "", err
	}
	if st.Status != "active" {
		undo()
		return "", &apiError{Status: 503, Code: "calendars_unavailable"}
	}
	l, err := s.davList(ctx, name, secret)
	if err == nil && len(l) == 0 {
		for _, c := range []DavCollectionReq{{Type: "calendar", Name: "Calendar", Color: "#3a87ad"}, {Type: "contacts", Name: "Contacts", Color: "#468847"}} {
			if err := s.davMake(ctx, name, secret, c.Type, c); err != nil {
				s.Log.Warn("calendars: first collection", "login", name, "err", err)
			}
		}
	}
	return secret, nil
}

// davForget removes a deleted mailbox: its login, shares and calendars.
func (s *Server) davForget(ctx context.Context, u *store.User, name string) {
	res, err := s.Store.DB.ExecContext(ctx, `DELETE FROM dav_accounts WHERE name=? AND user_id=?`, name, u.ID)
	if err != nil {
		s.Log.Warn("calendars: forget", "err", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	_, _ = s.Store.DB.ExecContext(ctx, `DELETE FROM dav_shares WHERE user_id=? AND (owner=? OR shared_with=?)`, u.ID, name, name)
	if _, err := s.davSync(ctx, u, name); err != nil {
		s.Log.Warn("calendars: forget", "err", err)
	}
}

// davRenamed follows a new account name.
func (s *Server) davRenamed(ctx context.Context, u *store.User, old string) error {
	for _, q := range []string{`UPDATE dav_accounts SET name=? WHERE name=? AND user_id=?`, `UPDATE dav_shares SET owner=? WHERE owner=? AND user_id=?`,
		`UPDATE dav_shares SET shared_with=? WHERE shared_with=? AND user_id=?`} {
		if _, err := s.Store.DB.ExecContext(ctx, q, u.Username, old, u.ID); err != nil {
			return err
		}
	}
	if s.count(`SELECT COUNT(*) FROM dav_accounts WHERE user_id=?`, u.ID) == 0 {
		return nil
	}
	_, err := s.davSync(ctx, u)
	return err
}

// ---- Radicale ----

type davProp struct {
	Type struct {
		Calendar *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
		Contacts *struct{} `xml:"urn:ietf:params:xml:ns:carddav addressbook"`
	} `xml:"DAV: resourcetype"`
	Name    string `xml:"DAV: displayname"`
	CalDesc string `xml:"urn:ietf:params:xml:ns:caldav calendar-description"`
	Desc    string `xml:"urn:ietf:params:xml:ns:carddav addressbook-description"`
	CalCol  string `xml:"http://apple.com/ns/ical/ calendar-color"`
	Color   string `xml:"http://inf-it.com/ns/ab/ addressbook-color"`
}

const davNS = ` xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:a="urn:ietf:params:xml:ns:carddav" xmlns:i="http://apple.com/ns/ical/" xmlns:n="http://inf-it.com/ns/ab/"`

func (s *Server) davDo(ctx context.Context, name, secret, method, path, body string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var res *http.Response
	var err error
	// another request may just be adding a login: the service restarts then and
	// needs some seconds until it listens again
	for i := 0; i < 20; i++ {
		var req *http.Request
		if req, err = http.NewRequestWithContext(ctx, method, s.davUpstream()+path, strings.NewReader(body)); err != nil {
			return nil, err
		}
		req.SetBasicAuth(name, secret)
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
		req.Header.Set("Depth", "1")
		if res, err = http.DefaultClient.Do(req); !errors.Is(err, syscall.ECONNREFUSED) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil {
		s.Log.Warn("calendars", "err", err)
		return nil, &apiError{Status: 503, Code: "calendars_unavailable"}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	switch {
	case res.StatusCode == 404:
		return nil, notFound()
	case res.StatusCode >= 300:
		s.Log.Warn("calendars", "method", method, "status", res.StatusCode)
		return nil, &apiError{Status: 502, Code: "calendars_unavailable"}
	}
	return b, nil
}

func (s *Server) davList(ctx context.Context, name, secret string) ([]davCollection, error) {
	b, err := s.davDo(ctx, name, secret, "PROPFIND", "/"+name+"/", `<d:propfind`+davNS+`><d:prop><d:resourcetype/><d:displayname/><c:calendar-description/><a:addressbook-description/><i:calendar-color/><n:addressbook-color/></d:prop></d:propfind>`)
	if err != nil {
		return nil, err
	}
	var ms struct {
		R []struct {
			Href string `xml:"DAV: href"`
			P    []struct {
				Status string  `xml:"DAV: status"`
				Prop   davProp `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	if err := xml.Unmarshal(b, &ms); err != nil {
		return nil, err
	}
	out := []davCollection{}
	for _, r := range ms.R {
		p, err := url.PathUnescape(strings.TrimSuffix(r.Href, "/"))
		if err != nil {
			continue
		}
		id := p[strings.LastIndex(p, "/")+1:]
		for _, ps := range r.P {
			if !strings.Contains(ps.Status, " 200 ") {
				continue
			}
			c := davCollection{ID: id, Name: ps.Prop.Name, Path: "/" + name + "/" + id + "/", URL: s.davURL() + name + "/" + id + "/"}
			switch {
			case ps.Prop.Type.Calendar != nil:
				c.Type, c.Description, c.Color = "calendar", ps.Prop.CalDesc, ps.Prop.CalCol
			case ps.Prop.Type.Contacts != nil:
				c.Type, c.Description, c.Color = "contacts", ps.Prop.Desc, ps.Prop.Color
			default:
				continue
			}
			if len(c.Color) > 7 { // #RRGGBBAA
				c.Color = c.Color[:7]
			}
			if c.Name == "" {
				c.Name = id
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func davProps(kind string, in DavCollectionReq) string {
	esc := func(v string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(v))
		return b.String()
	}
	if kind == "calendar" {
		return "<d:displayname>" + esc(in.Name) + "</d:displayname><c:calendar-description>" + esc(in.Description) + "</c:calendar-description><i:calendar-color>" + esc(in.Color) + "</i:calendar-color>"
	}
	return "<d:displayname>" + esc(in.Name) + "</d:displayname><a:addressbook-description>" + esc(in.Description) + "</a:addressbook-description><n:addressbook-color>" + esc(in.Color) + "</n:addressbook-color>"
}

func (s *Server) davMake(ctx context.Context, name, secret, kind string, in DavCollectionReq) error {
	t := "<c:calendar/>"
	if kind == "contacts" {
		t = "<a:addressbook/>"
	}
	id := kind + "-" + auth.RandomToken(6)
	id = reDavID.ReplaceAllString(id, "x")
	_, err := s.davDo(ctx, name, secret, "MKCOL", "/"+name+"/"+id+"/", `<d:mkcol`+davNS+`><d:set><d:prop><d:resourcetype><d:collection/>`+t+`</d:resourcetype>`+davProps(kind, in)+`</d:prop></d:set></d:mkcol>`)
	return err
}

// ---- API ----

var (
	reDavID    = regexp.MustCompile(`[^A-Za-z0-9-]`)
	reDavPath  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
	reDavColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// davOwn is an own login name and its secret.
func (s *Server) davOwn(r *http.Request, account string) (string, string, error) {
	name, err := s.ownBoxName(r, account)
	if err != nil {
		return "", "", err
	}
	u := userOf(r)
	if name == "" {
		name = u.Username
	}
	secret, err := s.davSecret(r.Context(), u, name)
	return name, secret, err
}

func (s *Server) davInfo(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	var st rpc.DavStatusResult
	if err := s.agentCall(r, rpc.MDavStatus, struct{}{}, &st); err != nil {
		return nil, err
	}
	boxes, err := s.ownBoxes(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	names := []string{u.Username}
	for _, b := range boxes {
		names = append(names, b.Email)
	}
	return map[string]any{"status": st.Status, "reason": st.Reason, "url": s.davURL(), "accounts": names}, nil
}

func (s *Server) davCollections(w http.ResponseWriter, r *http.Request) (any, error) {
	name, secret, err := s.davOwn(r, r.URL.Query().Get("account"))
	if err != nil {
		return nil, err
	}
	l, err := s.davList(r.Context(), name, secret)
	if err != nil {
		return nil, err
	}
	return map[string]any{"account": name, "collections": l}, nil
}

func (in *DavCollectionReq) check() error {
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || strings.ContainsFunc(in.Name, isCtl):
		return badField("invalid_name", "name")
	case utf8.RuneCountInString(in.Description) > 500 || strings.ContainsFunc(in.Description, isCtl):
		return badField("bad_params", "description")
	case !reDavColor.MatchString(in.Color):
		return badField("bad_params", "color")
	}
	return nil
}

func isCtl(r rune) bool { return r < 32 || r == 127 || r == utf8.RuneError }

// davFind is an own collection by id.
func (s *Server) davFind(ctx context.Context, name, secret, id string) (davCollection, error) {
	l, err := s.davList(ctx, name, secret)
	if err != nil {
		return davCollection{}, err
	}
	for _, c := range l {
		if c.ID == id && reDavPath.MatchString(id) {
			return c, nil
		}
	}
	return davCollection{}, notFound()
}

func (s *Server) davCreate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DavCollectionReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Type != "calendar" && in.Type != "contacts" {
		return nil, badField("bad_params", "type")
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	name, secret, err := s.davOwn(r, in.Account)
	if err != nil {
		return nil, err
	}
	if l, err := s.davList(r.Context(), name, secret); err != nil {
		return nil, err
	} else if len(l) >= 100 {
		return nil, conflict("limit_reached")
	}
	err = s.davMake(r.Context(), name, secret, in.Type, in)
	s.audit(r, "dav.create", name, in.Name, err == nil)
	return nil, err
}

func (s *Server) davUpdate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DavCollectionReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	name, secret, err := s.davOwn(r, in.Account)
	if err != nil {
		return nil, err
	}
	c, err := s.davFind(r.Context(), name, secret, chi.URLParam(r, "id"))
	if err != nil {
		return nil, err
	}
	_, err = s.davDo(r.Context(), name, secret, "PROPPATCH", c.Path, `<d:propertyupdate`+davNS+`><d:set><d:prop>`+davProps(c.Type, in)+`</d:prop></d:set></d:propertyupdate>`)
	s.audit(r, "dav.update", name, in.Name, err == nil)
	return nil, err
}

func (s *Server) davDeleteCollection(w http.ResponseWriter, r *http.Request) (any, error) {
	name, secret, err := s.davOwn(r, r.URL.Query().Get("account"))
	if err != nil {
		return nil, err
	}
	c, err := s.davFind(r.Context(), name, secret, chi.URLParam(r, "id"))
	if err != nil {
		return nil, err
	}
	_, err = s.davDo(r.Context(), name, secret, "DELETE", c.Path, "")
	s.audit(r, "dav.delete", name, c.Name, err == nil)
	if err != nil {
		return nil, err
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM dav_shares WHERE user_id=? AND owner=? AND collection=?`, userOf(r).ID, name, c.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		_, err = s.davSync(r.Context(), userOf(r))
	}
	return nil, err
}

func (s *Server) davShares(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	rows, err := s.Store.DB.QueryContext(r.Context(), `SELECT id, owner, collection, shared_with, can_write FROM dav_shares WHERE user_id=? ORDER BY owner, id`, u.ID)
	if err != nil {
		return nil, err
	}
	type share struct {
		ID    int64  `json:"id"`
		Owner string `json:"owner"`
		Name  string `json:"name"`
		Path  string `json:"path"`
		URL   string `json:"url"`
		With  string `json:"with"`
		Write bool   `json:"write"`
		coll  string
	}
	out := []*share{}
	for rows.Next() {
		x := &share{}
		if err := rows.Scan(&x.ID, &x.Owner, &x.coll, &x.With, &x.Write); err != nil {
			rows.Close()
			return nil, err
		}
		x.Name, x.Path, x.URL = x.coll, "/"+x.Owner+"/"+x.coll+"/", s.davURL()+x.Owner+"/"+x.coll+"/"
		out = append(out, x)
	}
	rows.Close()
	names := map[string][]davCollection{}
	for _, x := range out {
		l, ok := names[x.Owner]
		if !ok {
			if secret, err := s.davSecret(r.Context(), u, x.Owner); err == nil {
				l, _ = s.davList(r.Context(), x.Owner, secret)
			}
			names[x.Owner] = l
		}
		for _, c := range l {
			if c.ID == x.coll {
				x.Name = c.Name
			}
		}
	}
	return map[string]any{"shares": out}, nil
}

func (s *Server) davShareAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DavShareReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	owner, secret, err := s.davOwn(r, in.Owner)
	if err != nil {
		return nil, err
	}
	with, _, err := s.davOwn(r, in.With)
	if err != nil {
		return nil, err
	}
	if with == owner {
		return nil, badField("bad_params", "with")
	}
	c, err := s.davFind(r.Context(), owner, secret, in.Collection)
	if err != nil {
		return nil, err
	}
	u := userOf(r)
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO dav_shares(user_id,owner,collection,shared_with,can_write) VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`, u.ID, owner, c.ID, with, boolInt(in.Write))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, conflict("already_shared")
	}
	if _, err := s.davSync(r.Context(), u); err != nil {
		_, _ = s.Store.DB.ExecContext(context.WithoutCancel(r.Context()), `DELETE FROM dav_shares WHERE owner=? AND collection=? AND shared_with=?`, owner, c.ID, with)
		return nil, err
	}
	s.audit(r, "dav.share", owner, c.Name+" -> "+with, true)
	return s.davShares(w, r)
}

func (s *Server) davShareDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	var owner, with string
	err := s.Store.DB.QueryRowContext(r.Context(), `DELETE FROM dav_shares WHERE id=? AND user_id=? RETURNING owner, shared_with`, idParam(r, "id"), u.ID).Scan(&owner, &with)
	if err == sql.ErrNoRows {
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.davSync(r.Context(), u); err != nil {
		return nil, err
	}
	s.audit(r, "dav.unshare", owner, with, true)
	return s.davShares(w, r)
}

// ---- proxy ----

// davSeen remembers checked passwords for a short time: calendar programs
// send the password with every request.
type davSeen struct {
	mu   sync.Mutex
	salt string
	m    map[[32]byte]davHit
}

type davHit struct {
	ok    bool
	until time.Time
}

func (d *davSeen) key(name, pw string) [32]byte {
	return sha256.Sum256([]byte(d.salt + "\x00" + name + "\x00" + pw))
}

func (d *davSeen) get(k [32]byte) (davHit, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	h, ok := d.m[k]
	return h, ok && time.Now().Before(h.until)
}

func (d *davSeen) put(k [32]byte, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.m) > 10000 {
		clear(d.m)
	}
	ttl := time.Minute
	if !ok {
		ttl = 5 * time.Minute // a phone with an old password must not lock its owner out
	}
	d.m[k] = davHit{ok, time.Now().Add(ttl)}
}

var errDavLogin = errors.New("calendar login refused")

// davAuth checks the credentials of a calendar program.
func (s *Server) davAuth(r *http.Request, seen *davSeen, name, pw string) (string, error) {
	if name == "" || pw == "" || len(name) > 254 || len(pw) > 1024 {
		return "", errDavLogin
	}
	u, err := s.webOwner(r.Context(), name)
	k := seen.key(name, pw)
	hit, known := seen.get(k)
	if known && !hit.ok {
		return "", errDavLogin
	}
	if !known {
		ip := s.clientIP(r)
		byUser, ferr := s.loginGate(r.Context(), ip, name)
		if errors.Is(ferr, errTooMany) {
			return "", errDavLogin
		}
		if ferr != nil {
			return "", ferr
		}
		softDelay(byUser)
		ok := false
		switch {
		case err != nil || !u.SystemUser:
			_, _ = s.checkPassword(r.Context(), dummyHash, pw)
		case strings.Contains(name, "@"):
			var res rpc.MailboxVerifyResult
			if verr := s.Agent.Call(r.Context(), rpc.MMailboxVerify, rpc.Mailbox{User: u.Username, Email: name, Password: pw}, &res); verr != nil {
				if c := agentCode(verr); c != "not_found" && c != "mailbox_login_off" {
					return "", verr
				}
			}
			ok = res.OK
		default:
			if ok, err = s.checkPassword(r.Context(), u.PasswordHash, pw); err != nil {
				return "", err
			}
		}
		seen.put(k, ok)
		if !ok {
			s.recordFailure(r, ip, name)
			s.authFailure(r, name, ip, "calendars")
			return "", errDavLogin
		}
	}
	if err != nil || u.Status != "active" {
		return "", errDavLogin
	}
	return s.davSecret(r.Context(), &u, name)
}

// davForeign: a shared collection may be used, not removed or replaced.
func davForeign(name string, r *http.Request) bool {
	switch r.Method {
	case "DELETE", "MOVE", "MKCOL", "MKCALENDAR", "PROPPATCH", "PUT":
	default:
		return false
	}
	seg := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/dav"), "/"), "/")
	return seg[0] != name && len(seg) < 3
}

// davProxy forwards /dav/* (user panel port) to Radicale on 127.0.0.1:5232.
func (s *Server) davProxy() http.Handler {
	u, err := url.Parse(s.davUpstream())
	if err != nil {
		return http.NotFoundHandler()
	}
	seen := &davSeen{salt: auth.RandomToken(16), m: map[[32]byte]davHit{}}
	p := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u)
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, "/dav")
			if pr.Out.URL.Path == "" {
				pr.Out.URL.Path = "/"
			}
			pr.Out.URL.RawPath = ""
			pr.Out.Header.Set("X-Script-Name", "/dav")
			pr.Out.Header.Del("Cookie")
			pr.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "calendar service unavailable", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.featureOn("calendars") || !s.featureOn("mail") {
			http.NotFound(w, r)
			return
		}
		name, pw, _ := r.BasicAuth()
		name = strings.ToLower(strings.TrimSpace(name))
		secret, err := s.davAuth(r, seen, name, pw)
		if err == errDavLogin {
			w.Header().Set("WWW-Authenticate", `Basic realm="Calendars and contacts", charset="UTF-8"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		if err != nil {
			s.Log.Warn("calendars: login", "err", err)
			http.Error(w, "calendar service unavailable", http.StatusServiceUnavailable)
			return
		}
		if davForeign(name, r) {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		r.SetBasicAuth(name, secret)
		r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
		p.ServeHTTP(w, r)
	})
}
