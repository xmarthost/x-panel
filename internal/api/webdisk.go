package api

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/net/webdav"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/fileops"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Web Disk: the account's files as a network drive (WebDAV over HTTPS, port
// 2078). Every file operation goes through the agent's file helper, which
// runs as the account.

const maxWebDisks = 200

type WebDiskReq struct {
	Login    string `json:"login"`
	Domain   string `json:"domain"`
	Password string `json:"password"`
	Dir      string `json:"dir"`
	ReadOnly bool   `json:"readonly"`
	Digest   bool   `json:"digest"` // see webdigest.go
}

type WebDiskChange struct {
	Password *string `json:"password"`
	Dir      *string `json:"dir"`
	ReadOnly *bool   `json:"readonly"`
	Enabled  *bool   `json:"enabled"`
}

type webDisk struct {
	ID       int64  `db:"id" json:"id"`
	UserID   int64  `db:"user_id" json:"-"`
	Login    string `db:"login" json:"login"`
	Dir      string `db:"dir" json:"dir"`
	ReadOnly bool   `db:"readonly" json:"readonly"`
	Enabled  bool   `db:"enabled" json:"enabled"`
	Hash     string `db:"hash" json:"-"`
	Created  int64  `db:"created_at" json:"created_at"`
	Digest   bool   `db:"-" json:"digest"`
}

func (s *Server) mountWebDisk(r chi.Router) {
	s.op(r, "GET", "/user/webdisk", "files", "Web Disk: server address and the additional logins", nil, s.h(s.webDiskList))
	s.op(r, "POST", "/user/webdisk", "files", "Create an additional Web Disk login for one folder", WebDiskReq{}, s.h(s.webDiskCreate))
	s.op(r, "PUT", "/user/webdisk/{id}", "files", "Change password, folder, permission or state (omitted fields keep their value)", WebDiskChange{}, s.h(s.webDiskUpdate))
	s.op(r, "PUT", "/user/webdisk/main/digest", "files", "Digest Authentication of the account itself (port without SSL)", WebDiskDigestReq{}, s.h(s.webDiskDigest))
	s.op(r, "PUT", "/user/webdisk/{id}/digest", "files", "Digest Authentication of a login (port without SSL)", WebDiskDigestReq{}, s.h(s.webDiskDigest))
	s.op(r, "DELETE", "/user/webdisk/{id}", "files", "Delete a Web Disk login (?files=1 also deletes its folder)", nil, s.h(s.webDiskDelete))
}

func (s *Server) webDiskURL() string {
	h := s.Cfg.Hostname
	if h == "" {
		h = "localhost"
	}
	return "https://" + h + ":" + strconv.Itoa(s.Cfg.WebDiskPort) + "/"
}

func (s *Server) webDiskList(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	l, err := store.Select[webDisk](r.Context(), s.Store.DB, `SELECT * FROM webdisk_accounts WHERE user_id=? ORDER BY login`, u.ID)
	if err != nil {
		return nil, err
	}
	if l == nil {
		l = []webDisk{}
	}
	for i := range l {
		l[i].Digest = s.digestOn(l[i].Login, l[i].Hash)
	}
	return map[string]any{"accounts": l, "main_digest": s.digestOn(u.Username, u.PasswordHash), "http_port": s.Cfg.WebDiskHTTPPort, "main": u.Username, "home": u.Home, "server": s.Cfg.Hostname, "port": s.Cfg.WebDiskPort, "url": s.webDiskURL()}, nil
}

func (s *Server) webDiskCreate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebDiskReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	d, err := s.ownDomainByName(r, in.Domain)
	if err != nil {
		return nil, bad("invalid_domain")
	}
	local := strings.ToLower(strings.TrimSpace(in.Login))
	if err := maxLen("login", local, 32); err != nil {
		return nil, err
	}
	if validate.FTPLocal(local) != nil {
		return nil, badField("invalid_ftp_login", "login")
	}
	dir, hash, err := s.webDiskCheck(in.Dir, in.Password)
	if err != nil {
		return nil, err
	}
	login := local + "@" + d.Name
	id, err := s.insertLimited(r.Context(), maxWebDisks, "webdisk_accounts", `SELECT COUNT(*) FROM webdisk_accounts WHERE user_id=?`, []any{u.ID},
		`SELECT COUNT(*) FROM webdisk_accounts WHERE login=?`, []any{login},
		`INSERT INTO webdisk_accounts(user_id,login,dir,readonly,hash,created_at) VALUES(?,?,?,?,?,?)`, u.ID, login, dir, in.ReadOnly, hash, s.Now().Unix())
	if err != nil {
		return nil, err
	}
	if dir != "" {
		if err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: u.Username, Op: "mkdir", Path: dir}, nil); err != nil && agentCode(err) != "already_exists" {
			s.deleteRow(r.Context(), "webdisk_accounts", id)
			return nil, err
		}
	}
	if in.Digest {
		if err := s.digestSet(r.Context(), u.ID, login, hash, in.Password); err != nil {
			return nil, err
		}
	}
	s.audit(r, "webdisk.create", login, dir, true)
	return map[string]any{"id": id, "login": login}, nil
}

func (s *Server) webDiskCheck(dir, pw string) (string, string, error) {
	if err := s.passwordErr("virtual", pw, "password"); err != nil {
		return "", "", err
	}
	d, err := webDiskDir(dir)
	if err != nil {
		return "", "", err
	}
	h, err := auth.HashPassword(pw)
	return d, h, err
}

func webDiskDir(dir string) (string, error) {
	d, err := validate.FTPDir(strings.TrimSpace(dir)) // never ~/mail, ~/etc, ...
	if err != nil {
		return "", fieldErr(err, "dir", 255)
	}
	return d, nil
}

func (s *Server) ownWebDisk(r *http.Request) (webDisk, error) {
	x, err := store.One[webDisk](r.Context(), s.Store.DB, `SELECT * FROM webdisk_accounts WHERE id=? AND user_id=?`, idParam(r, "id"), userOf(r).ID)
	if err != nil {
		return x, notFound()
	}
	return x, nil
}

func (s *Server) webDiskUpdate(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebDiskChange
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	x, err := s.ownWebDisk(r)
	if err != nil {
		return nil, err
	}
	if in.Password != nil {
		if err := s.passwordErr("virtual", *in.Password, "password"); err != nil {
			return nil, err
		}
		if x.Hash, err = auth.HashPassword(*in.Password); err != nil {
			return nil, err
		}
	}
	if in.Dir != nil {
		if x.Dir, err = webDiskDir(*in.Dir); err != nil {
			return nil, err
		}
		if x.Dir != "" {
			if err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "mkdir", Path: x.Dir}, nil); err != nil && agentCode(err) != "already_exists" {
				return nil, err
			}
		}
	}
	if in.ReadOnly != nil {
		x.ReadOnly = *in.ReadOnly
	}
	if in.Enabled != nil {
		x.Enabled = *in.Enabled
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE webdisk_accounts SET hash=?, dir=?, readonly=?, enabled=? WHERE id=?`, x.Hash, x.Dir, x.ReadOnly, x.Enabled, x.ID); err != nil {
		return nil, err
	}
	s.audit(r, "webdisk.update", x.Login, x.Dir, true)
	if in.Password != nil {
		s.digestFollow(r.Context(), x.Login, x.Hash, *in.Password)
		if err := s.subFollows(r, x.Login, *in.Password); err != nil {
			return nil, err
		}
	}
	return x, nil
}

func (s *Server) webDiskDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	x, err := s.ownWebDisk(r)
	if err != nil {
		return nil, err
	}
	files := r.URL.Query().Get("files") == "1"
	if files {
		// the same care as for an FTP login: never the home, a site or a
		// folder somebody else uses
		if err := s.ftpDirFree(r, store.FTPAccount{UserID: x.UserID, Dir: x.Dir}, x.ID); err != nil {
			return nil, err
		}
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM webdisk_accounts WHERE id=?`, x.ID); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM webdisk_digest WHERE login=?`, x.Login); err != nil {
		return nil, err
	}
	s.audit(r, "webdisk.delete", x.Login, "", true)
	if files {
		return nil, s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "delete", Path: x.Dir}, nil)
	}
	return nil, nil
}

// ---- WebDAV ----

type webDiskLogin struct {
	u        store.User
	dir      string
	readonly bool
}

// webDiskLogin finds a login and its password hash.
func (s *Server) webDiskLogin(ctx context.Context, name string) (*webDiskLogin, string, error) {
	l := &webDiskLogin{}
	var err error
	if strings.Contains(name, "@") {
		x, err := store.One[webDisk](ctx, s.Store.DB, `SELECT * FROM webdisk_accounts WHERE login=? AND enabled=1`, name)
		if err != nil {
			return l, "", err
		}
		l.dir, l.readonly = x.Dir, x.ReadOnly
		l.u, err = s.userByID(ctx, x.UserID)
		return l, x.Hash, err
	}
	if l.u, err = s.userByName(ctx, name); err == nil && !l.u.SystemUser {
		err = errDavLogin
	}
	return l, l.u.PasswordHash, err
}

func (s *Server) webDiskAuth(r *http.Request, seen *davSeen, name, pw string) (*webDiskLogin, error) {
	if name == "" || pw == "" || len(name) > 254 || len(pw) > 1024 {
		return nil, errDavLogin
	}
	l, hash, err := s.webDiskLogin(r.Context(), name)
	// the stored hash is part of the key: a new password counts at once
	k := seen.key(name, hash+"\x00"+pw)
	hit, known := seen.get(k)
	if !known {
		ip := s.clientIP(r)
		byUser, ferr := s.loginGate(r.Context(), ip, name)
		if errors.Is(ferr, errTooMany) {
			return nil, errDavLogin
		}
		if ferr != nil {
			return nil, ferr
		}
		softDelay(byUser)
		if err != nil {
			hash = dummyHash
		}
		ok, cerr := s.checkPassword(r.Context(), hash, pw)
		if cerr != nil {
			return nil, cerr
		}
		hit.ok = ok && err == nil
		seen.put(k, hit.ok)
		if !hit.ok {
			s.recordFailure(r, ip, name)
			s.authFailure(r, name, ip, "webdisk")
		}
	}
	if !hit.ok || err != nil || l.u.Status != "active" {
		return nil, errDavLogin
	}
	return l, nil
}

// WebDiskHandler serves port 2078.
func (s *Server) WebDiskHandler() http.Handler { return s.webDiskHandler(nil) }

// webDiskPlain serves port 2077: the logins with Digest Authentication; as
// long as there is none it only shows the way to the port with SSL.
func (s *Server) webDiskPlain() http.Handler {
	disk, to := s.webDiskHandler(newDigests()), redirectHandler(s.Cfg.Hostname, s.Cfg.WebDiskPort)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.count(`SELECT COUNT(*) FROM webdisk_digest`) == 0 {
			to.ServeHTTP(w, r)
			return
		}
		disk.ServeHTTP(w, r)
	})
}

func (s *Server) webDiskHandler(dg *digests) http.Handler {
	seen := &davSeen{salt: auth.RandomToken(16), m: map[[32]byte]davHit{}}
	var mu sync.Mutex
	locks := map[string]webdav.LockSystem{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox") // a page of the account must not run on the panel's host
		var l *webDiskLogin
		var err error
		stale := false
		if dg != nil {
			l, stale, err = s.digestAuth(r, dg)
		} else {
			name, pw, _ := r.BasicAuth()
			l, err = s.webDiskAuth(r, seen, strings.ToLower(strings.TrimSpace(name)), pw)
		}
		if err == errDavLogin && dg != nil {
			dg.challenge(w, stale)
			return
		}
		if err == errDavLogin {
			w.Header().Set("WWW-Authenticate", `Basic realm="Web Disk", charset="UTF-8"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		if err != nil {
			s.Log.Warn("web disk: login", "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		switch r.Method {
		case "GET", "HEAD", "OPTIONS", "PROPFIND":
		default:
			if l.readonly {
				http.Error(w, "read-only", http.StatusForbidden)
				return
			}
		}
		if d := r.Header.Get("Depth"); r.Method == "PROPFIND" && d != "0" && d != "1" {
			// a whole home in one answer would be endless
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?><D:error xmlns:D="DAV:"><D:propfind-finite-depth/></D:error>`)
			return
		}
		if p := path.Clean("/" + r.URL.Path); p == "/" && (r.Method == "DELETE" || r.Method == "MOVE") {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(30 * time.Minute))
		_ = rc.SetWriteDeadline(time.Now().Add(60 * time.Minute))
		if r.Method == "PUT" {
			release, ok := s.uploadGate.acquire(r.Context(), 0)
			if !ok {
				w.Header().Set("Retry-After", "5")
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			defer release()
			r.Body = http.MaxBytesReader(w, r.Body, fileops.MaxUploadBytes)
		}
		key := strconv.FormatInt(l.u.ID, 10) + ":" + l.dir
		mu.Lock()
		ls := locks[key]
		if ls == nil {
			ls = webdav.NewMemLS()
			locks[key] = ls
		}
		mu.Unlock()
		body := &davBody{ReadCloser: r.Body}
		r.Body = body
		d := &diskFS{s: s, r: r, u: &l.u, root: l.dir, body: body, dirs: map[string][]rpc.FileEntry{}}
		(&webdav.Handler{FileSystem: d, LockSystem: ls, Logger: func(r *http.Request, err error) {
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				s.Log.Info("web disk", "method", r.Method, "user", l.u.Username, "err", err)
			}
		}}).ServeHTTP(w, r)
	})
}

// davBody remembers that an upload broke off.
type davBody struct {
	io.ReadCloser
	err error
}

func (b *davBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		b.err = err
	}
	return n, err
}

// diskFS is the account's files during one request.
type diskFS struct {
	s    *Server
	r    *http.Request
	u    *store.User
	root string
	body *davBody
	dirs map[string][]rpc.FileEntry
}

func (d *diskFS) rel(name string) string { return path.Join(d.root, path.Clean("/"+name)) }

func (d *diskFS) op(o rpc.FileOp) (rpc.FileResult, error) {
	o.User = d.u.Username
	var res rpc.FileResult
	err := d.s.agentCall(d.r, rpc.MFiles, o, &res)
	switch agentCode(err) {
	case "":
		return res, err
	case "not_found", "not_a_directory":
		return res, fs.ErrNotExist
	case "already_exists":
		return res, fs.ErrExist
	case "permission_denied":
		return res, fs.ErrPermission
	}
	return res, err
}

func (d *diskFS) list(rel string) ([]rpc.FileEntry, error) {
	if l, ok := d.dirs[rel]; ok {
		return l, nil
	}
	res, err := d.op(rpc.FileOp{Op: "list", Path: rel})
	if err == nil {
		// a link cannot be read through the agent, so it is not shown
		res.Entries = slices.DeleteFunc(res.Entries, func(e rpc.FileEntry) bool { return e.IsLink })
		d.dirs[rel] = res.Entries
	}
	return res.Entries, err
}

func (d *diskFS) Stat(_ context.Context, name string) (os.FileInfo, error) {
	p := d.rel(name)
	if p == d.root { // the home or the folder of this login
		if _, err := d.list(p); err != nil {
			return nil, err
		}
		return diskInfo{rpc.FileEntry{Name: "/", IsDir: true, Perm: 0o755}}, nil
	}
	l, err := d.list(strings.TrimPrefix(path.Dir(p), "."))
	if err != nil {
		return nil, err
	}
	for _, e := range l {
		if e.Name == path.Base(p) {
			return diskInfo{e}, nil
		}
	}
	return nil, fs.ErrNotExist
}

func (d *diskFS) Mkdir(ctx context.Context, name string, _ os.FileMode) error {
	if _, err := d.Stat(ctx, name); err == nil {
		return fs.ErrExist
	}
	if _, err := d.Stat(ctx, path.Dir(path.Clean("/"+name))); err != nil {
		return err
	}
	clear(d.dirs)
	_, err := d.op(rpc.FileOp{Op: "mkdir", Path: d.rel(name)})
	return err
}

func (d *diskFS) RemoveAll(_ context.Context, name string) error {
	p := d.rel(name)
	if p == d.root {
		return fs.ErrPermission
	}
	clear(d.dirs)
	_, err := d.op(rpc.FileOp{Op: "delete", Path: p})
	return err
}

func (d *diskFS) Rename(_ context.Context, from, to string) error {
	a, b := d.rel(from), d.rel(to)
	if a == d.root || b == d.root {
		return fs.ErrPermission
	}
	clear(d.dirs)
	_, err := d.op(rpc.FileOp{Op: "rename", Path: a, Dest: b})
	return err
}

func (d *diskFS) OpenFile(ctx context.Context, name string, flag int, _ os.FileMode) (webdav.File, error) {
	fi, err := d.Stat(ctx, name)
	if flag&(os.O_WRONLY|os.O_RDWR) == 0 {
		if err != nil {
			return nil, err
		}
		return &diskFile{d: d, ctx: ctx, rel: d.rel(name), name: name, fi: fi}, nil
	}
	if err == nil && fi.IsDir() {
		return nil, fs.ErrExist
	}
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if up, err := d.Stat(ctx, path.Dir(path.Clean("/"+name))); err != nil || !up.IsDir() {
			return nil, fs.ErrNotExist
		}
	}
	f := &diskFile{d: d, ctx: ctx, rel: d.rel(name), name: name, done: make(chan error, 1)}
	pr, pw := io.Pipe()
	f.w = pw
	go func() {
		bufp := getChunk(fileops.MaxChunkBytes)
		defer putChunk(bufp)
		err := d.s.uploadOne(d.r, d.u, f.rel, pr, *bufp)
		_ = pr.CloseWithError(errors.Join(err, io.ErrClosedPipe))
		f.done <- err
	}()
	return f, nil
}

// diskFile reads in chunks, or sends what is written through the same checks
// as an upload in the File Manager.
type diskFile struct {
	d    *diskFS
	ctx  context.Context
	rel  string
	name string
	fi   os.FileInfo
	pos  int64
	buf  []byte
	at   int64 // where buf starts
	big  bool  // the second read of a file takes a whole chunk
	read int   // entries handed out

	w    *io.PipeWriter
	done chan error
	werr error
}

func (f *diskFile) finish() error {
	if f.w != nil {
		if f.d.body.err != nil {
			_ = f.w.CloseWithError(f.d.body.err) // never keep half a file
		} else {
			_ = f.w.Close()
		}
		f.w, f.werr = nil, <-f.done
		clear(f.d.dirs)
	}
	return f.werr
}

func (f *diskFile) Close() error { return f.finish() }

func (f *diskFile) Write(p []byte) (int, error) {
	if f.w == nil {
		return 0, fs.ErrClosed
	}
	return f.w.Write(p)
}

func (f *diskFile) Stat() (os.FileInfo, error) {
	if f.done == nil {
		return f.fi, nil
	}
	if err := f.finish(); err != nil {
		return nil, err
	}
	return f.d.Stat(f.ctx, f.name)
}

func (f *diskFile) Seek(off int64, whence int) (int64, error) {
	if f.fi == nil {
		return 0, fs.ErrInvalid
	}
	switch whence {
	case io.SeekCurrent:
		off += f.pos
	case io.SeekEnd:
		off += f.fi.Size()
	}
	if off < 0 {
		return 0, fs.ErrInvalid
	}
	f.pos = off
	return off, nil
}

func (f *diskFile) Read(p []byte) (int, error) {
	if f.fi == nil || f.fi.IsDir() {
		return 0, fs.ErrInvalid
	}
	if f.pos >= f.fi.Size() {
		return 0, io.EOF
	}
	if f.pos < f.at || f.pos >= f.at+int64(len(f.buf)) {
		n := int64(256 << 10)
		if f.big {
			n = fileops.MaxChunkBytes
		}
		f.big = true
		res, err := f.d.op(rpc.FileOp{Op: "read_chunk", Path: f.rel, Offset: f.pos, Length: n})
		if err != nil {
			return 0, err
		}
		if f.buf, err = base64.StdEncoding.DecodeString(res.Content); err != nil {
			return 0, err
		}
		f.at = f.pos
		if len(f.buf) == 0 {
			return 0, io.ErrUnexpectedEOF // shorter than it was
		}
	}
	n := copy(p, f.buf[f.pos-f.at:])
	f.pos += int64(n)
	return n, nil
}

func (f *diskFile) Readdir(count int) ([]os.FileInfo, error) {
	l, err := f.d.list(f.rel)
	if err != nil {
		return nil, err
	}
	out := []os.FileInfo{}
	for ; f.read < len(l) && (count <= 0 || len(out) < count); f.read++ {
		out = append(out, diskInfo{l[f.read]})
	}
	if count > 0 && len(out) == 0 {
		return nil, io.EOF
	}
	return out, nil
}

type diskInfo struct{ e rpc.FileEntry }

func (i diskInfo) Name() string       { return i.e.Name }
func (i diskInfo) Size() int64        { return i.e.Size }
func (i diskInfo) ModTime() time.Time { return time.Unix(i.e.ModUnix, 0) }
func (i diskInfo) IsDir() bool        { return i.e.IsDir }
func (i diskInfo) Sys() any           { return nil }
func (i diskInfo) Mode() os.FileMode {
	m := os.FileMode(i.e.Perm)
	if i.e.IsDir {
		m |= os.ModeDir
	}
	return m
}

// ContentType spares reading every file of a listing.
func (i diskInfo) ContentType(context.Context) (string, error) {
	if t := mime.TypeByExtension(path.Ext(i.e.Name)); t != "" {
		return t, nil
	}
	return "application/octet-stream", nil
}

// ETag changes with size and time.
func (i diskInfo) ETag(context.Context) (string, error) {
	return fmt.Sprintf(`"%x-%x"`, i.e.ModUnix, i.e.Size), nil
}
