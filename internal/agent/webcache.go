// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// NGINX keeps copies of the pages of chosen accounts. Every account has its
// own zone and folder. The sites include xpanel-cache.d/<user>.inc when that
// file exists, so switching needs no change of the site files.

var (
	webCacheConf = "/etc/nginx/conf.d/xpanel-cache.conf"
	webCacheInc  = "/etc/nginx/xpanel-cache.d"
	webCacheDir  = "/var/cache/nginx/xpanel"
	reNginxVer   = regexp.MustCompile(`nginx/([0-9.]+)`)
)

func init() {
	gateExempt[rpc.MWebCacheApply] = "server (existing accounts, generated files, config test before use)"
	gateExempt[rpc.MWebCacheClear] = "server (only below the cache folder)"
	gateExempt[rpc.MWebCacheInfo] = "server (read-only)"
}

func (a *Agent) webCacheRoutes() map[string]handler {
	return map[string]handler{
		rpc.MWebCacheApply: bind(a.webCacheApply), rpc.MWebCacheClear: bind(a.webCacheClear), rpc.MWebCacheInfo: bind(a.webCacheInfo),
	}
}

// Visitors with a login, a cart or any cookie that is not one of the usual
// counters get their own page and never fill the cache.
const webCacheMaps = `# Managed by xPanel (NGINX Manager): changes are overwritten.
map $http_cookie $xp_cookie {
    default 1;
    "" 0;
    "~*^(\s*(_ga|_gid|_gat|_gcl|_fbp|_fbc|_hj|__utm|_clck|_clsk|cookieconsent|cookie_notice)[^;]*(;|$))+$" 0;
}
map $request_uri $xp_private {
    default 0;
    "~*/(wp-admin|wp-login\.php|wp-cron\.php|xmlrpc\.php|administrator|cart|checkout|my-account|login|logout)(/|\?|$)" 1;
}
`

func webCacheZone(user string) string { return "xpc_" + strings.ReplaceAll(user, "-", "_m") }

func webCacheRender(p rpc.WebCacheApplyReq) (conf string, inc map[string]string) {
	var b strings.Builder
	b.WriteString(webCacheMaps)
	inc = map[string]string{}
	for _, u := range p.Users {
		k := "proxy"
		if u.FastCGI {
			k = "fastcgi"
		}
		z := webCacheZone(u.User)
		fmt.Fprintf(&b, "%s_cache_path %s levels=1:2 keys_zone=%s:1m max_size=256m inactive=60m use_temp_path=off;\n", k, filepath.Join(webCacheDir, u.User), z)
		var i strings.Builder
		i.WriteString("# Managed by xPanel (NGINX Manager): changes are overwritten.\n")
		fmt.Fprintf(&i, "%s_cache %s;\n%s_cache_key $scheme$request_method$host$request_uri;\n", k, z, k)
		fmt.Fprintf(&i, "%s_cache_valid 200 301 302 %dm;\n%s_cache_valid 404 1m;\n", k, p.Minutes, k)
		fmt.Fprintf(&i, "%s_cache_bypass $xp_cookie $xp_private $http_authorization;\n%s_no_cache $xp_cookie $xp_private $http_authorization;\n", k, k)
		fmt.Fprintf(&i, "%s_cache_lock on;\n%s_cache_use_stale error timeout updating http_502 http_503;\n", k, k)
		if !u.FastCGI {
			i.WriteString("proxy_next_upstream off;\n")
		}
		inc[u.User+".inc"] = i.String()
	}
	return b.String(), inc
}

func (a *Agent) webCacheApply(ctx context.Context, p rpc.WebCacheApplyReq) (rpc.Empty, error) {
	if !a.nginxFront() {
		return rpc.Empty{}, nil // written again when nginx comes back
	}
	if p.Minutes < 1 || p.Minutes > 1440 || len(p.Users) > 20000 {
		return rpc.Empty{}, errf("bad_params", "minutes")
	}
	users, on := p.Users[:0:0], map[string]bool{}
	for _, u := range p.Users {
		if !reUserdirUser.MatchString(u.User) || on[u.User] {
			return rpc.Empty{}, errf("bad_params", "%q", u.User)
		}
		if _, err := a.home(u.User); err != nil {
			continue // removed in the meantime
		}
		on[u.User] = true
		users = append(users, u)
	}
	p.Users = users
	conf, inc := webCacheRender(p)
	defer a.lock("web")()
	for _, d := range []string{wp(webCacheInc), wp(webCacheDir)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return rpc.Empty{}, err
		}
	}
	old, err := filepath.Glob(filepath.Join(wp(webCacheInc), "*.inc"))
	if err != nil {
		return rpc.Empty{}, err
	}
	tx := newTx()
	fail := func(err error) (rpc.Empty, error) { tx.rollback(); return rpc.Empty{}, err }
	if len(users) == 0 {
		err = tx.remove(wp(webCacheConf))
	} else {
		err = tx.write(wp(webCacheConf), []byte(conf), 0o644)
	}
	if err != nil {
		return fail(err)
	}
	for _, f := range old {
		if _, ok := inc[filepath.Base(f)]; !ok {
			if err := tx.remove(f); err != nil {
				return fail(err)
			}
		}
	}
	for n, c := range inc {
		if err := tx.write(filepath.Join(wp(webCacheInc), n), []byte(c), 0o644); err != nil {
			return fail(err)
		}
	}
	if err := a.configTest(ctx, a.L.NginxUnit); err != nil {
		return fail(errf("nginx_config_invalid", "%v", err))
	}
	if err := a.systemctl(ctx, "reload", a.L.NginxUnit); err != nil {
		return fail(err)
	}
	dirs, _ := os.ReadDir(wp(webCacheDir))
	for _, d := range dirs { // copies of accounts that are not cached any more
		p := filepath.Join(wp(webCacheDir), d.Name())
		if on[d.Name()] {
			continue
		}
		if _, err := a.home(d.Name()); err != nil {
			_ = os.RemoveAll(p)
		} else {
			webCacheEmpty(p)
		}
	}
	return rpc.Empty{}, nil
}

// webCacheEmpty removes the copies and leaves the folders: a worker of NGINX
// may be writing into them, and would fail the visitor's request without them.
func webCacheEmpty(dir string) {
	_ = filepath.WalkDir(dir, func(f string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			_ = os.Remove(f)
		}
		return nil
	})
}

func (a *Agent) webCacheClear(_ context.Context, p rpc.WebCacheClearReq) (rpc.Empty, error) {
	users := p.Users
	if len(users) == 0 {
		dirs, _ := os.ReadDir(wp(webCacheDir))
		for _, d := range dirs {
			users = append(users, d.Name())
		}
	}
	for _, u := range users {
		if !reUserdirUser.MatchString(u) {
			return rpc.Empty{}, errf("bad_params", "%q", u)
		}
		webCacheEmpty(filepath.Join(wp(webCacheDir), u))
	}
	return rpc.Empty{}, nil
}

func (a *Agent) webCacheInfo(ctx context.Context, _ rpc.Empty) (rpc.WebCacheResult, error) {
	res := rpc.WebCacheResult{Bytes: map[string]int64{}}
	if out, err := updCombined(ctx, "nginx", "-v"); err == nil && a.nginxFront() {
		if m := reNginxVer.FindStringSubmatch(out); m != nil {
			res.NGINX = m[1]
		}
	}
	dirs, _ := os.ReadDir(wp(webCacheDir))
	for _, d := range dirs {
		var n int64
		_ = filepath.WalkDir(filepath.Join(wp(webCacheDir), d.Name()), func(_ string, e fs.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				if fi, err := e.Info(); err == nil {
					n += fi.Size()
				}
			}
			return nil
		})
		res.Bytes[d.Name()] = n
	}
	return res, nil
}
