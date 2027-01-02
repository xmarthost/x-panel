// SPDX-License-Identifier: Apache-2.0

package agent

// Plugins of the compatibility layer. A page for administrators runs as root
// and therefore only when root has registered it; a page for accounts always
// runs as the account.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/textproto"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/ea4"
)

const (
	compatMaxPage = 20 << 20
	compatMaxMail = 64 << 20 // webmail programs: attachments, sent in parts
	compatPart    = 16 << 20
)

// compatRest is what is still to be sent of a large answer. The file has no
// name any more, so it is gone when it is closed.
type compatRest struct {
	f             *os.File
	user, mailbox string
}

var (
	compatRestMu   sync.Mutex
	compatRests    = map[string]compatRest{}
	compatRestLife = 2 * time.Minute
)

// compatKeep keeps b for later calls and returns its number, "" when b is empty.
func compatKeep(user, mailbox string, b []byte) (string, error) {
	if len(b) == 0 {
		return "", nil
	}
	f, err := os.CreateTemp("", "xpanel-part-*")
	if err != nil {
		return "", err
	}
	_ = os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return "", err
	}
	return compatPut(compatRest{f, user, mailbox})
}

func compatPut(x compatRest) (string, error) {
	compatRestMu.Lock()
	defer compatRestMu.Unlock()
	if len(compatRests) >= 32 {
		x.f.Close()
		return "", errf("action_failed", "too many large files are being opened, try again in a moment")
	}
	id := rand.Text()
	compatRests[id] = x
	time.AfterFunc(compatRestLife, func() { // nobody came for it
		if x, ok := compatTake(id); ok {
			x.f.Close()
		}
	})
	return id, nil
}

func compatTake(id string) (compatRest, bool) {
	compatRestMu.Lock()
	defer compatRestMu.Unlock()
	x, ok := compatRests[id]
	delete(compatRests, id)
	return x, ok
}

// compatNext sends the next part. Every part has a new number.
func compatNext(in rpc.CompatRun) (rpc.CompatPage, error) {
	x, ok := compatTake(in.Rest)
	if !ok {
		return rpc.CompatPage{}, errf("not_found", "part")
	}
	if x.user != in.User || x.mailbox != in.Mailbox {
		x.f.Close()
		return rpc.CompatPage{}, errf("forbidden", "part")
	}
	b, err := io.ReadAll(io.LimitReader(x.f, compatPart))
	if err != nil || len(b) < compatPart {
		x.f.Close()
		return rpc.CompatPage{Body: b}, err
	}
	id, err := compatPut(x)
	return rpc.CompatPage{Body: b, Rest: id}, err
}

func init() {
	gateExempt[rpc.MCompatSync] = "server (fixed files, written from the panel's database)"
	gateExempt[rpc.MCompatHook] = "server (commands root has registered; the caller only names the event)"
	gateExempt[rpc.MCompatRun] = "root plugins: only registered by root; account plugins: run as the account"
	gateExempt[rpc.MCompatMod] = "runs as the account; the file belongs to root"
	gateExempt[rpc.MCompatWrap] = "server (programs root has installed in bin/admin; the caller only names function and data)"
}

func (a *Agent) compatRoutes() map[string]handler {
	return map[string]handler{rpc.MCompatSync: bind(a.compatSync), rpc.MCompatRun: bind(a.compatRun), rpc.MCompatHook: bind(a.compatHook),
		rpc.MCompatMod: bind(a.compatMod), rpc.MCompatWrap: bind(a.compatWrap)}
}

func (a *Agent) compatSync(ctx context.Context, in rpc.CompatSync) (any, error) {
	defer a.lock("compat")()
	if !compat.Active() {
		return rpc.Empty{}, nil
	}
	if err := compat.Write(in.Accounts); err != nil {
		return nil, errf("action_failed", "%v", err)
	}
	if err := compat.WriteIPs(in.Accounts, in.Server.IP); err != nil {
		return nil, errf("action_failed", "%v", err)
	}
	in.Server.DB = dbVersion(ctx)
	if err := compat.WriteServer(in.Server); err != nil {
		return nil, errf("action_failed", "%v", err)
	}
	defer a.lock("web")()
	if err := ea4.ModSecSync(); err != nil { // security software may have added or removed its rules
		return nil, errf("action_failed", "%v", err)
	}
	return rpc.Empty{}, nil
}

var (
	reCompatHeader = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,60}$`)
	reCompatToken  = regexp.MustCompile(`^(/cpsess[0-9]{10})?$`)
)

var reDBServer = regexp.MustCompile(`Ver (\d+\.\d+)\.\d+`)

// dbVersion asks the program of the database server, so it also answers while
// the server is stopped.
func dbVersion(ctx context.Context) string {
	for _, bin := range []string{"/usr/sbin/mariadbd", "/usr/libexec/mariadbd", "/usr/sbin/mysqld", "/usr/libexec/mysqld"} {
		if _, err := os.Stat(bin); err != nil {
			continue
		}
		out, err := run(ctx, nil, bin, "--no-defaults", "--version")
		if m := reDBServer.FindStringSubmatch(string(out)); err == nil && m != nil {
			return m[1]
		}
	}
	return ""
}

// compatScript finds the file of an address; the rest is the path info.
func compatScript(path, prefix, dir string) (file, info string, err error) {
	if filepath.Clean(path) != strings.TrimSuffix(path, "/") || !strings.HasPrefix(path, prefix+"/") || strings.ContainsAny(path, "\x00\n\r") {
		return "", "", errf("invalid_params", "path")
	}
	base, err := filepath.EvalSymlinks(compat.Root + dir)
	if err != nil {
		return "", "", errf("not_found", "plugin")
	}
	cur, parts := base, strings.Split(strings.Trim(strings.TrimPrefix(path, prefix), "/"), "/")
	for i, s := range parts {
		cur = filepath.Join(cur, s)
		fi, err := os.Stat(cur)
		if err != nil {
			return "", "", errf("not_found", "plugin")
		}
		if fi.IsDir() {
			continue
		}
		real, err := filepath.EvalSymlinks(cur)
		if err != nil || !fi.Mode().IsRegular() {
			return "", "", errf("not_found", "plugin")
		}
		if rest := parts[i+1:]; len(rest) > 0 {
			info = "/" + strings.Join(rest, "/")
		}
		return real, info, compatTrusted(real)
	}
	return "", "", errf("not_found", "plugin")
}

// compatTrusted: only root may have been able to change the file or a folder above it.
func compatTrusted(file string) error {
	for f := file; ; f = filepath.Dir(f) {
		fi, err := os.Stat(f)
		if err != nil {
			return errf("not_found", "plugin")
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || compatOwner(st.Uid) || fi.Mode().Perm()&0o022 != 0 && fi.Mode()&os.ModeSticky == 0 {
			return errf("forbidden", "%s can be changed by somebody else than root", f)
		}
		if f == "/" || f == compat.Root {
			return nil
		}
	}
}

var compatOwner = func(uid uint32) bool { return uid != 0 } // tests

func (a *Agent) compatRun(ctx context.Context, in rpc.CompatRun) (any, error) {
	if !compat.Active() {
		return nil, errf("not_found", "plugin")
	}
	if in.Rest != "" {
		return compatNext(in)
	}
	if !slices.Contains([]string{"GET", "POST", "HEAD"}, in.Method) || !reCompatToken.MatchString(in.Token) {
		return nil, errf("invalid_params", "request")
	}
	prefix, dir := compat.CGIPath, compat.CGI
	var e passwdEntry
	if in.User != "" {
		prefix, dir = compat.ThemePath, compat.Theme
		var err error
		if e, err = a.managedHome(in.User); err != nil {
			return nil, err
		}
		if in.Mailbox == "" && strings.HasPrefix(in.Path, compat.WebPath+"/") {
			if _, ok := compat.WebmailFor(in.Path); ok {
				return nil, errf("forbidden", "not registered")
			}
			prefix, dir = compat.WebPath, compat.Web
		}
		if in.Mailbox != "" {
			if _, ok := compat.WebmailFor(in.Path); !ok {
				return nil, errf("forbidden", "not registered")
			}
			prefix, dir = compat.WebPath, compat.Web
		}
	} else if _, ok := compat.AppFor("whostmgr", in.Path); !ok || in.Mailbox != "" {
		return nil, errf("forbidden", "not registered")
	}
	file, info, err := compatScript(in.Path, prefix, dir)
	if err != nil {
		return nil, err
	}
	template := in.User != "" && in.Mailbox == "" && strings.HasSuffix(file, ".html.tt")
	if in.User == "" && info == "" && in.Method != "POST" && compat.Static(file) { // some plugins make all their files readable for root only
		fi, err := os.Stat(file)
		if err != nil || fi.Size() > compatMaxPage {
			return nil, errf("not_found", "plugin")
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, errf("not_found", "plugin")
		}
		t := mime.TypeByExtension(strings.ToLower(filepath.Ext(file)))
		if t == "" {
			t = "application/octet-stream"
		}
		return rpc.CompatPage{Status: 200, Header: [][2]string{{"Content-Type", t}, {"Cache-Control", "private, max-age=3600"}}, Body: b}, nil
	}
	argv := []string{compat.Base + "/3rdparty/bin/php-cgi"}
	switch ext := filepath.Ext(file); {
	case ext == ".php" && in.Mailbox != "": // attachments
		argv = append(argv, "-d", "memory_limit=512M", "-d", "post_max_size=64M", "-d", "upload_max_filesize=64M")
	case ext == ".php":
	case ext == ".cgi" || ext == ".pl":
		argv = []string{file}
		if fi, err := os.Stat(file); err == nil && fi.Mode()&0o111 == 0 { // pages that are read, not started
			argv = []string{compat.Root + compat.Base + "/3rdparty/bin/perl", file}
		}
	case template:
		argv = []string{"/usr/bin/perl", "-I" + compat.Root + compat.Base, compat.Root + compat.ModuleRunner, "page", file}
	default:
		return nil, errf("invalid_params", "not a script")
	}
	home := "/root"
	if in.User != "" {
		home = e.home
	}
	env := map[string]string{"PATH": "/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "LANG": "C.UTF-8", "HOME": home, "GATEWAY_INTERFACE": "CGI/1.1", "SERVER_PROTOCOL": "HTTP/1.1", "SERVER_SOFTWARE": "xPanel", "REDIRECT_STATUS": "200", "HTTPS": "on",
		"REQUEST_METHOD": in.Method, "QUERY_STRING": in.Query, "SCRIPT_FILENAME": file, "SCRIPT_NAME": in.Token + strings.TrimSuffix(in.Path, info), "PATH_INFO": info, "DOCUMENT_ROOT": filepath.Dir(dir), "REQUEST_URI": in.Token + in.Path,
		"REMOTE_ADDR": in.IP, "REMOTE_USER": in.Remote, "cp_security_token": in.Token, "CONTENT_LENGTH": strconv.Itoa(len(in.Body)), "WHM50": "1"}
	if u, err := user.Lookup(in.Remote); err == nil { // plugins that serve several people ask for the number
		env["CURRENT_USER_UID"] = u.Uid
	}
	if in.User != "" {
		delete(env, "WHM50")
		env["USER"], env["CPANEL"] = in.User, "active"
	}
	if in.Mailbox != "" {
		// refuses a mailbox of somebody else and one that may not sign in
		l, err := a.webmailLogin(ctx, rpc.MailboxRef{User: in.User, Email: in.Mailbox})
		if err != nil {
			return nil, err
		}
		env["REMOTE_USER"], env["REMOTE_PASSWORD"] = in.Mailbox, l.Password
	}
	if in.Query != "" {
		env["REQUEST_URI"] += "?" + in.Query
	}
	host, port, _ := strings.Cut(in.Host, ":")
	env["SERVER_NAME"], env["HTTP_HOST"], env["SERVER_PORT"] = host, in.Host, port
	if in.User == "" {
		env["HTTP_HOST"] = host // plugins of the administration add the port themselves
	}
	for k, v := range in.Header {
		k = strings.ToUpper(strings.ReplaceAll(k, "-", "_"))
		if !reCompatHeader.MatchString(k) || k == "PROXY" {
			continue
		}
		if k != "CONTENT_TYPE" {
			k = "HTTP_" + k
		}
		env[k] = v
	}
	list := []string{}
	for k, v := range env {
		if strings.ContainsAny(v, "\x00\n\r") {
			return nil, errf("invalid_params", "header")
		}
		list = append(list, k+"="+v)
	}
	var cmd *exec.Cmd
	if in.User != "" {
		cmd = userCmd(ctx, e, argv...)
		cmd.Env, cmd.Dir = list, "/"
		if os.Geteuid() == 0 { // the folder is readable by everybody
			cmd.Dir = filepath.Dir(file)
		}
	} else if cmd, err = compatRoot(ctx, argv, list, filepath.Dir(file)); err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(in.Body)
	if in.Mailbox == "" {
		return compatAnswer(cmd, compatMaxPage)
	}
	page, err := compatAnswer(cmd, compatMaxMail)
	if err == nil && len(page.Body) > compatPart {
		page.Rest, err = compatKeep(in.User, in.Mailbox, page.Body[compatPart:])
		page.Body = page.Body[:compatPart]
	}
	return page, err
}

var reCompatFunc = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,80}$`)

// compatMod calls a function of a plugin as the account.
func (a *Agent) compatMod(ctx context.Context, in rpc.CompatMod) (any, error) {
	file := compat.ModuleFile(in.Module)
	if !compat.Active() || file == "" || !reCompatFunc.MatchString(in.Func) {
		return nil, errf("not_found", "function")
	}
	for _, f := range []string{file, compat.Root + compat.ModuleRunner} {
		if err := compatTrusted(f); err != nil {
			return nil, err
		}
	}
	e, err := a.managedHome(in.User)
	if err != nil {
		return nil, err
	}
	if in.Args == nil {
		in.Args = map[string][]string{}
	}
	body, err := json.Marshal(in.Args)
	if err != nil {
		return nil, err
	}
	off := strings.Join(in.Off, ",")
	if strings.ContainsAny(off, "\x00\n") {
		return nil, errf("invalid_params", "features")
	}
	cmd := userCmd(ctx, e, "/usr/bin/perl", "-I"+compat.Root+compat.Base, compat.Root+compat.ModuleRunner, "call", in.Module, in.Func)
	cmd.Env = append(cmd.Env, "USER="+in.User, "XPANEL_OFF="+off)
	out, errb := &compatBuf{max: compatMaxPage}, &compatBuf{max: 8 << 10}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(body), out, errb
	runErr := cmd.Run()
	var r rpc.CompatModResult
	if out.full || json.Unmarshal(out.b.Bytes(), &r) != nil {
		return nil, errf("action_failed", "the function of the plugin gave no answer: %v: %s", runErr, strings.TrimSpace(errb.b.String()))
	}
	return r, nil
}

// compatWrap starts a program that root has put into bin/admin. It gets the
// number of the account as its argument and "function data" on its input.
func (a *Agent) compatWrap(ctx context.Context, in rpc.CompatWrap) (any, error) {
	file := compat.WrapFile(in.Name)
	if !compat.Active() || file == "" || !reCompatFunc.MatchString(in.Func) || strings.ContainsAny(in.Data, "\x00\r\n") {
		return nil, errf("not_found", "function")
	}
	if err := compatTrusted(file); err != nil {
		return nil, err
	}
	e, err := a.managedHome(in.User)
	if err != nil {
		return nil, err
	}
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "LANG=C.UTF-8", "HOME=/root", "REMOTE_USER=" + in.User}
	cmd, err := compatRoot(ctx, []string{file, strconv.Itoa(e.uid)}, env, filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	out, errb := &compatBuf{max: compatMaxPage}, &compatBuf{max: 8 << 10}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in.Func+" "+in.Data+"\n"), out, errb
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) || out.full {
		return nil, errf("action_failed", "the plugin did not answer: %v: %s", err, strings.TrimSpace(errb.b.String()))
	}
	return out.b.Bytes(), nil
}

// compatRoot starts a plugin outside the restrictions of the agent. The
// values go through a file only root can read, not through the command line.
var compatRoot = func(ctx context.Context, argv, env []string, dir string) (*exec.Cmd, error) {
	f, err := os.CreateTemp("/run/xpanel", "plugin-*.env")
	if err != nil {
		return nil, err
	}
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`)
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if _, err := fmt.Fprintf(f, "%s=\"%s\"\n", k, q.Replace(v)); err != nil {
			f.Close()
			return nil, err
		}
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { _ = os.Remove(name) }) // the call is over
	cmd := exec.CommandContext(ctx, "systemd-run", append(append(pluginUnit(), "-p", "EnvironmentFile="+name, "-p", "WorkingDirectory="+dir,
		"/bin/sh", "-c", `exec "$0" "$@"`), argv...)...) // the shell first: SELinux lets systemd not start files labelled as website scripts
	cmd.WaitDelay = 2 * time.Second // a program left in the background may keep the output open
	return cmd, nil
}

// pluginUnit: a plugin may start work that goes on after its answer, such as
// an installation. Without KillMode systemd ends that together with the page.
func pluginUnit() []string {
	return []string{"--quiet", "--pipe", "--wait", "--collect", "-p", "RuntimeMaxSec=600", "-p", "KillMode=process"}
}

func compatAnswer(cmd *exec.Cmd, most int) (rpc.CompatPage, error) {
	out, errb := &compatBuf{max: most}, &compatBuf{max: 8 << 10}
	cmd.Stdout, cmd.Stderr = out, errb
	runErr := cmd.Run()
	if out.full {
		return rpc.CompatPage{}, errf("action_failed", "the page of the plugin is larger than %d MB", most>>20)
	}
	page := rpc.CompatPage{Status: 200}
	r := bufio.NewReader(bytes.NewReader(out.b.Bytes()))
	if b, _ := r.Peek(5); string(b) == "HTTP/" { // some write the first line of the answer themselves
		line, _ := r.ReadString('\n')
		if f := strings.Fields(line); len(f) > 1 {
			if n, err := strconv.Atoi(f[1]); err == nil && n >= 200 && n < 600 {
				page.Status = n
			}
		}
	}
	h, err := textproto.NewReader(r).ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) || len(h) == 0 {
		why := strings.TrimSpace(errb.b.String())
		if runErr != nil {
			why = runErr.Error() + ": " + why
		}
		return page, errf("action_failed", "the plugin gave no page: %s", why)
	}
	for k, v := range h {
		if k == "Status" {
			if n, err := strconv.Atoi(strings.Fields(v[0] + " ")[0]); err == nil && n >= 200 && n < 600 {
				page.Status = n
			}
			continue
		}
		if k == "Location" && page.Status == 200 {
			page.Status = 302
		}
		for _, x := range v {
			page.Header = append(page.Header, [2]string{k, x})
		}
	}
	page.Body, _ = io.ReadAll(r)
	return page, nil
}

type compatBuf struct {
	b    bytes.Buffer
	max  int
	full bool
}

func (w *compatBuf) Write(p []byte) (int, error) {
	if n := w.max - w.b.Len(); n < len(p) {
		w.full = true
		w.b.Write(p[:n])
	} else {
		w.b.Write(p)
	}
	return len(p), nil
}

var compatHookRun = func(ctx context.Context, line string, in []byte) error {
	cmd := exec.CommandContext(ctx, "systemd-run", append(pluginUnit(), "/bin/sh", "-c", line)...)
	out := &compatBuf{max: 8 << 10}
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = bytes.NewReader(in), out, out, 2*time.Second
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(out.b.String()))
	}
	return nil
}

// compatHook runs the registered commands of an event one after the other. A
// failing one does not stop the others.
func (a *Agent) compatHook(ctx context.Context, in rpc.CompatHook) (any, error) {
	if !compat.Active() || !slices.Contains(compat.HookEvents, in.Category+" "+in.Event+" "+in.Stage) {
		return rpc.Empty{}, nil
	}
	body, err := json.Marshal(map[string]any{"context": map[string]string{"category": in.Category, "event": in.Event, "stage": in.Stage, "point": "main"}, "data": in.Data, "hook": map[string]string{"stage": in.Stage}})
	if err != nil {
		return nil, err
	}
	failed := []string{}
	for _, cmd := range compat.HooksFor(in.Category, in.Event, in.Stage) {
		if err := compatHookRun(ctx, cmd, body); err != nil {
			failed = append(failed, cmd+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		return nil, errf("action_failed", "%s", strings.Join(failed, "; "))
	}
	return rpc.Empty{}, nil
}
