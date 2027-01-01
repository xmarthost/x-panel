package api

// The compatibility API. Software for hosting servers calls documented
// functions such as listaccts or Mysql::create_database, over HTTPS
// (/json-api/, /execute/) or with the commands whmapi1, uapi and cpapi2 on
// the server. Every function here is a translation to requests of the
// panel's own API, sent through its router: the permissions, limits and
// checks are those of the panel. A function that does not exist answers with
// an error and is written to the log, so that a missing one is found.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/store"
)

const (
	CompatVersion = compat.Version
	CompatSocket  = compat.Socket // for the commands on the server; who calls is read from the socket itself
)

type kCompat struct{}

// compatCall is one function call.
type compatCall struct {
	s     *Server
	r     *http.Request // of the caller, already identified
	user  *store.User   // uapi: the account
	admin bool          // the caller works on accounts, e.g. root
	args  url.Values
	meta  map[string]any // whm: extra entries of "metadata"
}

func (c *compatCall) arg(names ...string) string {
	for _, n := range names {
		if v := c.args.Get(n); v != "" {
			return v
		}
	}
	return ""
}

func (c *compatCall) on(name string) bool {
	switch strings.ToLower(c.args.Get(name)) {
	case "", "0", "n", "no", "false":
		return false
	}
	return true
}

// list reads name, name-0, name-1, name1 ... in order.
func (c *compatCall) list(name string) []string {
	out := slices.Clone(c.args[name])
	keys := []string{}
	for k := range c.args {
		if strings.HasPrefix(k, name+"-") {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return len(keys[i]) < len(keys[j]) || len(keys[i]) == len(keys[j]) && keys[i] < keys[j]
	})
	for _, k := range keys {
		out = append(out, c.args[k]...)
	}
	return out
}

type compatErr string

func (e compatErr) Error() string { return string(e) }

func needArg(name string) error {
	return compatErr("The parameter “" + name + "” is required.")
}

// compatWriter collects the answer of an inner request.
type compatWriter struct {
	h    http.Header
	code int
	b    bytes.Buffer
}

func (w *compatWriter) Header() http.Header { return w.h }
func (w *compatWriter) WriteHeader(c int) {
	if w.code == 0 {
		w.code = c
	}
}
func (w *compatWriter) Write(b []byte) (int, error) {
	w.WriteHeader(200)
	return w.b.Write(b)
}

// call sends a request of the panel's own API as the caller.
func (c *compatCall) call(method, path string, in, out any) error {
	realm := RealmUser
	if strings.HasPrefix(path, "/admin/") || c.user == nil && strings.HasPrefix(path, "/account/") {
		realm = RealmAdmin
	}
	h := c.s.routers[realm]
	if h == nil {
		return errors.New("router missing")
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	ctx := context.WithValue(c.r.Context(), chi.RouteCtxKey, nil)
	r, err := http.NewRequestWithContext(ctx, method, "http://"+c.s.Cfg.Hostname+"/api/v1"+path, body)
	if err != nil {
		return err
	}
	r.RemoteAddr = c.r.RemoteAddr
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if ss := sessionOf(c.r); ss != nil {
		r.Header.Set("X-CSRF-Token", ss.CSRF)
	}
	w := &compatWriter{h: http.Header{}}
	h.ServeHTTP(w, r)
	if w.code >= 400 {
		e := apiError{Status: w.code}
		if json.Unmarshal(w.b.Bytes(), &e) != nil || e.Code == "" {
			e.Code = "http_" + strconv.Itoa(w.code)
		}
		return &e
	}
	if out == nil || w.b.Len() == 0 {
		return nil
	}
	return json.Unmarshal(w.b.Bytes(), out)
}

// own sends a request for the account of the call: as the account itself, or
// as an administrator who works on it.
func (c *compatCall) own(method, path string, in, out any) error {
	if c.admin {
		return c.call(method, fmt.Sprintf("/admin/as/%d/user%s", c.user.ID, path), in, out)
	}
	return c.call(method, "/user"+path, in, out)
}

func compatReason(err error) string {
	var ae *apiError
	if errors.As(err, &ae) {
		t := strings.ReplaceAll(ae.Code, "_", " ")
		t = strings.ToUpper(t[:1]) + t[1:]
		if ae.Message != "" {
			t += ": " + ae.Message
		}
		if ae.Field != "" {
			t += " (" + ae.Field + ")"
		}
		return t + "."
	}
	return err.Error()
}

func yn(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- the call log ---------------------------------------------------------------

var reCompatSecret = regexp.MustCompile(`(?i)pass|token|secret|key|cert|crt|hash`)

func (c *compatCall) log(kind, fn string, err error) {
	args := map[string]string{}
	for k, v := range c.args {
		if len(args) == 40 {
			break
		}
		x := strings.Join(v, ",")
		if reCompatSecret.MatchString(k) {
			x = "(hidden)"
		} else if len(x) > 200 {
			x = x[:200] + "…"
		}
		args[k] = x
	}
	line := map[string]any{"time": c.s.Now().UTC().Format(time.RFC3339), "api": kind, "function": fn, "args": args, "result": "ok"}
	if u := userOf(c.r); u != nil {
		line["caller"] = u.Username
	}
	if c.user != nil {
		line["account"] = c.user.Username
	}
	if err != nil {
		line["result"] = compatReason(err)
	}
	if c.s.Cfg.Dev {
		return
	}
	name := "/var/log/xpanel/api/compat.log"
	if st, e := os.Stat(name); e == nil && st.Size() > 5<<20 {
		_ = os.Rename(name, name+".1")
	}
	f, e := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if e != nil {
		return
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(line)
}

var compatWrites = map[string]bool{"createacct": true, "removeacct": true, "suspendacct": true, "unsuspendacct": true, "changepackage": true, "php_set_vhost_versions": true,
	"suspend_outgoing_email": true, "unsuspend_outgoing_email": true, "hold_outgoing_email": true, "release_outgoing_email": true}

// ---- answers -----------------------------------------------------------------------

func (c *compatCall) whm(fn string) map[string]any {
	c.meta = map[string]any{}
	var data any
	f, ok := whmFuncs[fn]
	err := error(nil)
	if !ok {
		err = compatErr("The function “" + fn + "” does not exist on this server.")
	} else {
		data, err = f(c)
		if compatWrites[fn] && err == nil { // the caller may read the files next
			if e := c.s.compatFiles(c.r.Context(), false); e != nil {
				c.s.Log.Warn("compatibility files", "err", e)
			}
		}
	}
	c.log("whm", fn, err)
	m := map[string]any{"command": fn, "version": 1, "result": 1, "reason": "OK"}
	for k, v := range c.meta {
		m[k] = v
	}
	out := map[string]any{"metadata": m}
	if err != nil {
		m["result"], m["reason"] = 0, compatReason(err)
		return out
	}
	if data != nil {
		out["data"] = data
	}
	return out
}

func (c *compatCall) uapi(module, fn string) map[string]any {
	var data any
	f, ok := uapiFuncs[module+"::"+fn]
	err := error(nil)
	var mod *rpc.CompatModResult
	switch {
	case c.user == nil || !c.user.SystemUser:
		err = compatErr("The account does not exist or has no hosting.")
	case !ok && compat.Active() && isFile(compat.ModuleFile(module)): // a plugin has brought it
		mod, err = c.plugin(module, fn)
	case !ok:
		err = compatErr("The function “" + module + "::" + fn + "” does not exist on this server.")
	default:
		data, err = f(c)
	}
	c.log("uapi", module+"::"+fn, err)
	out := map[string]any{"data": data, "status": 1, "errors": nil, "messages": nil, "warnings": nil, "metadata": map[string]any{}}
	if mod != nil && err == nil {
		out["data"], out["status"] = mod.Data, mod.Status
		for k, l := range map[string][]string{"errors": mod.Errors, "messages": mod.Messages, "warnings": mod.Warnings} {
			if len(l) > 0 {
				out[k] = l
			}
		}
		if len(mod.Metadata) > 0 {
			out["metadata"] = mod.Metadata
		}
	}
	if err != nil {
		out["data"], out["status"], out["errors"] = nil, 0, []string{compatReason(err)}
	}
	return out
}

func isFile(name string) bool {
	fi, err := os.Stat(name)
	return name != "" && err == nil && fi.Mode().IsRegular()
}

// plugin calls a function of a plugin; it runs as the account.
func (c *compatCall) plugin(module, fn string) (*rpc.CompatModResult, error) {
	off, err := c.s.offOf(c.r.Context(), c.user)
	if err != nil {
		return nil, err
	}
	r := &rpc.CompatModResult{}
	return r, c.s.Agent.Call(c.r.Context(), rpc.MCompatMod, rpc.CompatMod{User: c.user.Username, Module: module, Func: fn, Args: c.args, Off: off}, r)
}

func (c *compatCall) api2(module, fn string) map[string]any {
	res := map[string]any{"apiversion": 2, "module": module, "func": fn, "event": map[string]any{"result": 1}, "data": []any{}}
	f, ok := api2Funcs[strings.ToLower(module+"::"+fn)]
	var data any
	err := error(nil)
	switch {
	case c.user == nil || !c.user.SystemUser:
		err = compatErr("The account does not exist or has no hosting.")
	case !ok:
		err = compatErr("The function “" + module + "::" + fn + "” does not exist on this server.")
	default:
		data, err = f(c)
	}
	c.log("api2", module+"::"+fn, err)
	if err != nil {
		res["event"], res["error"] = map[string]any{"result": 0, "reason": compatReason(err)}, compatReason(err)
	} else if data != nil {
		res["data"] = data
	}
	return map[string]any{"cpanelresult": res}
}

// ---- HTTPS ----------------------------------------------------------------------------

func compatPath(p string) bool {
	return strings.HasPrefix(p, "/json-api/") || strings.HasPrefix(p, "/execute/")
}

// compatAuth lets "Authorization: whm USER:TOKEN" and "cpanel USER:TOKEN" use
// the API tokens of the panel.
func (s *Server) compatAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if compatPath(r.URL.Path) {
			scheme, v, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			want := "whm"
			if realmOf(r) == RealmUser {
				want = "cpanel"
			}
			if user, tok, ok := strings.Cut(strings.TrimSpace(v), ":"); ok && strings.EqualFold(scheme, want) {
				r = r.WithContext(context.WithValue(r.Context(), kCompat{}, user))
				r.Header.Set("Authorization", "Bearer "+tok)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) compatHTTP(w http.ResponseWriter, r *http.Request) (*compatCall, bool) {
	u := userOf(r)
	claimed, _ := r.Context().Value(kCompat{}).(string)
	if u == nil || claimed != "" && claimed != u.Username || realmOf(r) == RealmAdmin && u.Role == "user" {
		writeJSON(w, 403, map[string]any{"cpanelresult": map[string]any{"apiversion": "2", "error": "Access denied", "data": map[string]any{"reason": "Access denied", "result": "0"}, "type": "text"}})
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	args := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var in map[string]any
		if json.NewDecoder(r.Body).Decode(&in) == nil {
			for k, v := range in {
				args.Set(k, fmt.Sprint(v))
			}
		}
		for k, v := range r.URL.Query() {
			args[k] = v
		}
	} else if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if r.ParseMultipartForm(4<<20) == nil {
			args = r.Form
		}
	} else if r.ParseForm() == nil {
		args = r.Form
	}
	return &compatCall{s: s, r: r, admin: realmOf(r) == RealmAdmin, args: args}, true
}

func (s *Server) mountCompat(r chi.Router, realm string) {
	remote := func(c *compatCall) map[string]any { // functions of an account through /json-api/cpanel
		module, fn := c.arg("cpanel_jsonapi_module"), c.arg("cpanel_jsonapi_func")
		v := c.arg("cpanel_jsonapi_apiversion")
		for k := range c.args {
			if strings.HasPrefix(k, "cpanel_jsonapi_") {
				c.args.Del(k)
			}
		}
		c.args.Del("api.version")
		if v == "3" {
			return map[string]any{"apiversion": 3, "module": module, "func": fn, "result": c.uapi(module, fn)}
		}
		return c.api2(module, fn)
	}
	h := func(w http.ResponseWriter, r *http.Request) {
		c, ok := s.compatHTTP(w, r)
		if !ok {
			return
		}
		fn := chi.URLParam(r, "function")
		if fn == "cpanel" || fn == "uapi_cpanel" {
			if realm == RealmUser {
				c.user = userOf(r)
			} else if u, err := s.compatAccount(c, c.arg("cpanel_jsonapi_user", "cpanel.user")); err == nil {
				c.user = u
			}
			if fn == "uapi_cpanel" {
				module, f := c.arg("cpanel.module"), c.arg("cpanel.function")
				writeJSON(w, 200, map[string]any{"metadata": map[string]any{"command": fn, "version": 1, "result": 1, "reason": "OK"}, "data": map[string]any{"uapi": c.uapi(module, f)}})
				return
			}
			writeJSON(w, 200, remote(c))
			return
		}
		if realm == RealmUser {
			writeJSON(w, 404, apiError{Code: "not_found"})
			return
		}
		delete(c.args, "api.version")
		writeJSON(w, 200, c.whm(fn))
	}
	r.Get("/json-api/{function}", h)
	r.Post("/json-api/{function}", h)
	if realm == RealmUser {
		h := func(w http.ResponseWriter, r *http.Request) {
			if c, ok := s.compatHTTP(w, r); ok {
				c.user = userOf(r)
				writeJSON(w, 200, c.uapi(chi.URLParam(r, "module"), chi.URLParam(r, "function")))
			}
		}
		r.Get("/execute/{module}/{function}", h)
		r.Post("/execute/{module}/{function}", h)
	}
}

// compatAccount finds an account the caller may work on.
func (s *Server) compatAccount(c *compatCall, name string) (*store.User, error) {
	if name == "" {
		return nil, needArg("user")
	}
	var l []store.User
	if err := c.call("GET", "/admin/accounts?limit=100000", nil, &l); err != nil {
		return nil, err
	}
	for i := range l {
		if l[i].Username == name {
			return &l[i], nil
		}
	}
	return nil, compatErr("The account “" + name + "” does not exist.")
}

// ---- the socket for commands on the server ---------------------------------------------

type compatPeer struct{}

// CompatRequest is what the commands send; the answer is JSON.
type CompatRequest struct {
	API    string     `json:"api"` // whm | uapi | api2 | wrap | panel
	Module string     `json:"module,omitempty"`
	Func   string     `json:"func"`
	User   string     `json:"user,omitempty"` // root only: the account
	Args   url.Values `json:"args,omitempty"`
}

func (s *Server) compatListen(ctx context.Context) {
	if err := os.MkdirAll(filepath.Dir(CompatSocket), 0o755); err != nil {
		s.Log.Warn("compatibility socket", "err", err)
		return
	}
	_ = os.Remove(CompatSocket)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "unix", CompatSocket)
	if err != nil {
		s.Log.Warn("compatibility socket", "err", err)
		return
	}
	if err := os.Chmod(CompatSocket, 0o666); err != nil { // everybody may ask; the peer decides what for
		s.Log.Warn("compatibility socket", "err", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(s.compatLocal), ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 10 * time.Minute,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			uid := int64(-1)
			if uc, ok := c.(*net.UnixConn); ok {
				if raw, err := uc.SyscallConn(); err == nil {
					_ = raw.Control(func(fd uintptr) {
						if cr, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED); err == nil {
							uid = int64(cr.Uid)
						}
					})
				}
			}
			return context.WithValue(ctx, compatPeer{}, uid)
		}}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.Log.Warn("compatibility socket", "err", err)
	}
}

func (s *Server) compatLocal(w http.ResponseWriter, r *http.Request) {
	uid, ok := r.Context().Value(compatPeer{}).(int64)
	if !ok || uid < 0 || r.Method != "POST" {
		writeJSON(w, 403, apiError{Code: "forbidden"})
		return
	}
	u, err := store.One[store.User](r.Context(), s.Store.R, `SELECT * FROM users WHERE system_user=1 AND uid=? AND status='active'`, uid)
	if uid == 0 {
		u, err = s.userByName(r.Context(), rootUser)
	}
	if err != nil {
		writeJSON(w, 403, apiError{Code: "forbidden"})
		return
	}
	var in CompatRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&in); err != nil {
		writeJSON(w, 400, apiError{Code: "bad_json"})
		return
	}
	c := s.compatLocalCall(r, &u, in.Args)
	if in.API == "whm" {
		if uid != 0 {
			writeJSON(w, 403, apiError{Code: "forbidden"})
			return
		}
		writeJSON(w, 200, c.whm(in.Func))
		return
	}
	if in.API == "panel" { // a request of the panel's own API, for the commands of root
		if uid != 0 {
			writeJSON(w, 403, apiError{Code: "forbidden"})
			return
		}
		var body, out any
		if b := in.Args.Get("body"); b != "" {
			body = json.RawMessage(b)
		}
		err := c.call(in.Module, in.Func, body, &out)
		c.args = url.Values{}
		c.log("panel", in.Module+" "+in.Func, err)
		if err != nil {
			writeJSON(w, 200, map[string]any{"error": compatReason(err)})
			return
		}
		writeJSON(w, 200, map[string]any{"data": out})
		return
	}
	if uid != 0 {
		c.user = &u
	} else if a, err := s.compatAccount(c, in.User); err == nil {
		c.user = a
	}
	if in.API == "wrap" { // the root part of a plugin, for the account on the other side only
		var out []byte
		err := error(compatErr("The account does not exist or has no hosting."))
		if uid != 0 {
			err = s.Agent.Call(r.Context(), rpc.MCompatWrap, rpc.CompatWrap{User: u.Username, Name: in.Module, Func: in.Func, Data: in.Args.Get("data")}, &out)
		}
		c.args = nil // may hold secrets of the plugin
		c.log("wrap", in.Module+"::"+in.Func, err)
		if err != nil {
			writeJSON(w, 200, map[string]string{"error": compatReason(err)})
			return
		}
		writeJSON(w, 200, map[string]string{"data": string(out)})
		return
	}
	if in.API == "api2" {
		writeJSON(w, 200, c.api2(in.Module, in.Func))
		return
	}
	writeJSON(w, 200, map[string]any{"apiversion": 3, "module": in.Module, "func": in.Func, "result": c.uapi(in.Module, in.Func)})
}

// compatLocalCall is a call by a user of the server, without a login.
func (s *Server) compatLocalCall(r *http.Request, u *store.User, args url.Values) *compatCall {
	now := time.Now().Unix()
	ss := &store.Session{IDHash: "local", UserID: u.ID, IP: "127.0.0.1", UserAgent: "command", CSRF: auth.RandomToken(16), CreatedAt: now, ReauthAt: now, ExpiresAt: now + 60, LastSeen: now, Realm: RealmUser}
	if u.Role == "admin" {
		ss.Realm = RealmAdmin
	}
	r = r.WithContext(context.WithValue(context.WithValue(r.Context(), kSession, ss), kUser, u))
	r.RemoteAddr = "127.0.0.1:0"
	if args == nil {
		args = url.Values{}
	}
	return &compatCall{s: s, r: r, admin: u.Role == "admin", args: args}
}
