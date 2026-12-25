// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
)

// WebFront puts nginx before Apache or takes it away again (NGINX Manager).
// Both kinds of site files are always there, so the change is: packages, the
// addresses Apache answers on, a test, and a restart of the two services.
// What does not answer afterwards is taken back.
func WebFront(ctx context.Context, nginx bool, version string, out io.Writer) (result string) {
	say := func(f string, a ...any) { fmt.Fprintf(out, f+"\n", a...) }
	fail := func(r string, err error) string { say("error: %v", err); return r }
	in, err := New(Options{}, version)
	if err != nil {
		return fail("failed", err)
	}
	if !in.L.EA4 || !in.installed() {
		return fail("failed", errors.New("this server does not use EasyApache 4"))
	}
	if in.S.Profile != "" {
		in.O.Profile = in.S.Profile
	}
	for i := 0; ; i++ { // after an update the panel is still writing them
		if err = webFrontFiles(in.L); err == nil {
			break
		}
		if i == 0 {
			say("== Waiting for the files of the websites")
		}
		if i >= 180 || ctx.Err() != nil {
			return fail("failed", err)
		}
		time.Sleep(time.Second)
	}
	was := in.L.NginxFront()
	if nginx {
		say("== Installing NGINX")
		if err := in.frontShow(ctx, out, "dnf", "-y", "module", "enable", "nginx:1.26"); err != nil {
			return fail("failed", err)
		}
		if err := in.frontShow(ctx, out, "dnf", "-y", "install", "nginx"); err != nil {
			return fail("failed", err)
		}
		if err := in.sh(ctx, "usermod", "-aG", "xpanel-web", "nginx"); err != nil {
			return fail("failed", err)
		}
		if err := in.nginxFiles(); err != nil {
			return fail("failed", err)
		}
		if o, err := in.shOut(ctx, nil, "nginx", "-t"); err != nil {
			return fail("failed", fmt.Errorf("%w\n%s", err, o))
		}
	}
	say("== Changing the web server on the public ports")
	if err = in.frontSwitch(ctx, nginx); err == nil {
		say("== Checking that websites answer")
		err = frontProbe(ctx, nginx)
	}
	if err != nil {
		say("error: %v", err)
		say("== Going back")
		if err := in.frontSwitch(ctx, was); err != nil {
			return fail("failed", err)
		}
		if err := frontProbe(ctx, was); err != nil {
			return fail("failed", err)
		}
		return "rolled_back"
	}
	if !nginx {
		say("== Removing NGINX")
		if err := in.frontShow(ctx, out, "dnf", "-y", "remove", "nginx"); err != nil {
			say("the package stays, NGINX is switched off: %v", err)
		}
	}
	return "ok"
}

// webFrontFiles makes sure that every site has the files of both kinds.
func webFrontFiles(l *distro.Layout) error {
	have := func(dir string) (out []string) {
		m, _ := filepath.Glob(filepath.Join(dir, "*.conf")) //nolint:errcheck
		for _, f := range m {
			if n := filepath.Base(f); n != filepath.Base(ea4.DefaultSite) {
				out = append(out, n)
			}
		}
		return out
	}
	a, b := have(l.NginxVhosts), have(l.DirectVhosts())
	for _, n := range append(slices.Clone(a), b...) {
		if !slices.Contains(a, n) || !slices.Contains(b, n) {
			return fmt.Errorf("the files of %s are not complete yet: rebuild the configuration and try again", strings.TrimSuffix(n, ".conf"))
		}
	}
	return nil
}

func (in *Installer) frontShow(ctx context.Context, out io.Writer, argv ...string) error {
	o, err := in.shOut(ctx, nil, argv...)
	fmt.Fprintln(out, strings.TrimSpace(o))
	return err
}

func (in *Installer) frontSwitch(ctx context.Context, nginx bool) error {
	if err := distro.SetNginxFront(nginx); err != nil {
		return err
	}
	if err := ea4.Configure(); err != nil {
		return err
	}
	if o, err := in.shOut(ctx, nil, "/usr/sbin/httpd", "-t"); err != nil {
		return fmt.Errorf("%w\n%s", err, o)
	}
	if _, err := os.Stat("/usr/sbin/nginx"); err == nil && !nginx {
		if err := in.systemctl(ctx, "disable", "--now", in.L.NginxUnit); err != nil {
			return err
		}
	}
	if err := in.systemctl(ctx, "restart", in.L.ApacheUnit); err != nil {
		return err
	}
	if !nginx {
		return nil
	}
	if err := in.systemctl(ctx, "enable", in.L.NginxUnit); err != nil {
		return err
	}
	return in.systemctl(ctx, "restart", in.L.NginxUnit)
}

// frontProbe asks for a page until the right web server answers.
func frontProbe(ctx context.Context, nginx bool) error {
	ips := []string{}
	if b, err := os.ReadFile(ea4.ListenFile); err == nil {
		_ = json.Unmarshal(b, &ips)
	}
	if len(ips) == 0 {
		ips = []string{"127.0.0.1"}
	}
	tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} // #nosec G402 -- this server, only "does it answer"
	hc := &http.Client{Timeout: 5 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var last error
	for range 30 {
		last = nil
		for _, ip := range ips {
			for _, u := range []string{"http://" + net.JoinHostPort(ip, "80") + "/", "https://" + net.JoinHostPort(ip, "443") + "/"} {
				if nginx && strings.HasPrefix(u, "https") {
					continue // nginx has no site there before the first certificate
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
				if err != nil {
					return err
				}
				r, err := hc.Do(req)
				if err != nil {
					last = err
					continue
				}
				_ = r.Body.Close()
				if got := strings.Contains(strings.ToLower(r.Header.Get("Server")), "nginx"); got != nginx {
					last = fmt.Errorf("%s is answered by %q", u, r.Header.Get("Server"))
				} else if r.StatusCode >= 500 {
					last = fmt.Errorf("%s: HTTP %d", u, r.StatusCode)
				}
			}
		}
		if last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return last
}
