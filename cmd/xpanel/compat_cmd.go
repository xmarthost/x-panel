// SPDX-License-Identifier: Apache-2.0

package main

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
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
)

func compatCmd(args []string) int {
	fail := func(err error) int { fmt.Fprintln(os.Stderr, err); return 1 }
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "Usage: xpanel compat on|off|status")
		return 2
	}
	if args[0] != "status" && os.Geteuid() != 0 {
		return fail(errors.New("only root can do this"))
	}
	switch args[0] {
	case "on":
		if compat.Foreign() {
			return fail(errors.New("another control panel is installed in " + compat.Base))
		}
		if l, err := distro.Detect(); err == nil && l.EA4 && !hasIonCube() { // plugins are often encoded with ionCube
			fmt.Println("Installing PHP 8.3 with the ionCube loader for plugins ...")
			c := exec.Command("dnf", "-y", "-q", "install", "ea-php83", "ea-php83-php-cli", "ea-php83-php-mysqlnd", "ea-php83-php-curl", "ea-php83-php-xml", "ea-php83-php-mbstring", "ea-php83-php-gd", "ea-php83-php-zip", "ea-php83-php-posix", "ea-php83-php-iconv", "ea-php83-php-ioncube14")
			c.Stdout, c.Stderr = os.Stdout, os.Stderr
			if err := c.Run(); err != nil {
				fmt.Fprintln(os.Stderr, "warning: not installed, plugins encoded with ionCube will not run:", err)
			}
		}
		for _, n := range []string{"wget", "unzip", "zip"} { // installers of plugins use them without asking
			if _, err := exec.LookPath(n); err != nil {
				argv := []string{"dnf", "-y", "-q", "install", n}
				if _, err := exec.LookPath("dnf"); err != nil {
					argv = []string{"apt-get", "-y", "-q", "install", n}
				}
				if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
					fmt.Fprintf(os.Stderr, "warning: %s is not installed: %v %s\n", n, err, out)
				}
			}
		}
		if argv := compat.MissingInstall(); argv != nil {
			if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
				fmt.Fprintf(os.Stderr, "warning: some plugins will not work: %v %s\n", err, out)
			}
		}
		if err := compat.On(); err != nil {
			return fail(err)
		}
		if _, err := compatAsk("whm", "", "sync_files", "", nil); err != nil {
			fmt.Fprintln(os.Stderr, "warning: the account files are written when the panel runs:", err)
		}
		fmt.Println("on")
	case "off":
		if err := compat.Off(); err != nil {
			return fail(err)
		}
		fmt.Println("off")
	case "status":
		fmt.Println(map[bool]string{true: "on", false: "off"}[compat.Active()])
		if compat.Active() {
			fmt.Println("version:", compat.Version)
			fmt.Println("ionCube for plugins:", map[bool]string{true: "yes", false: "no"}[hasIonCube()])
			_, err := os.Stat(compat.Socket)
			fmt.Println("API socket:", map[bool]string{true: "yes", false: "no"}[err == nil])
			for _, a := range append(compat.Registered("whostmgr"), compat.ThemeItems()...) {
				fmt.Printf("plugin: %s (%s) %s\n", a.Name, a.Service, a.Entry)
			}
		}
	default:
		fmt.Fprintln(os.Stderr, "Usage: xpanel compat on|off|status")
		return 2
	}
	return 0
}

func hasIonCube() bool {
	l, _ := filepath.Glob("/opt/cpanel/ea-php8*/root/etc/php.d/*ioncube*.ini")
	return len(l) > 0
}

// compatAsk sends one call to the panel, which sees who is asking.
func compatAsk(api, module, fn, user string, args url.Values) (map[string]any, error) {
	body, err := json.Marshal(map[string]any{"api": api, "module": module, "func": fn, "user": user, "args": args})
	if err != nil {
		return nil, err
	}
	c := http.Client{Timeout: 10 * time.Minute, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", compat.Socket)
	}}}
	res, err := c.Post("http://localhost/", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	d := json.NewDecoder(io.LimitReader(res.Body, 64<<20))
	d.UseNumber()
	m := map[string]any{}
	if err := d.Decode(&m); err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("refused: %v", m["error"])
	}
	return m, nil
}

func compatTool(args []string) int {
	if len(args) == 0 {
		return 2
	}
	name, args := args[0], args[1:]
	fail := func(err error) int { fmt.Fprintln(os.Stderr, err); return 1 }
	sys := func(argv ...string) int {
		c := exec.Command(argv[0], argv[1:]...)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			return fail(err)
		}
		return 0
	}
	switch name {
	case "whmapi1", "uapi", "cpapi2":
		return compatCall(name, args)
	case "install_plugin", "uninstall_plugin":
		dir := ""
		for i := 0; i < len(args); i++ {
			if args[i] == "--theme" {
				i++
			} else if !strings.HasPrefix(args[i], "-") {
				dir = args[i]
			}
		}
		if dir == "" {
			return fail(errors.New("Usage: " + name + " FOLDER|ARCHIVE [--theme jupiter]"))
		}
		if fi, err := os.Stat(dir); err != nil {
			return fail(err)
		} else if !fi.IsDir() {
			tmp, err := os.MkdirTemp("", "xpanel-plugin-")
			if err != nil {
				return fail(err)
			}
			defer os.RemoveAll(tmp)
			if c := sys("tar", "--no-same-owner", "-xf", dir, "-C", tmp); c != 0 {
				return c
			}
			dir = tmp
			if _, err := os.Stat(filepath.Join(dir, "install.json")); err != nil { // one folder inside
				if l, _ := filepath.Glob(filepath.Join(tmp, "*", "install.json")); len(l) == 1 {
					dir = filepath.Dir(l[0])
				}
			}
		}
		f, word := compat.InstallPlugin, "installed"
		if name == "uninstall_plugin" {
			f, word = compat.UninstallPlugin, "removed"
		}
		l, err := f(dir)
		for _, id := range l {
			fmt.Println(id, word)
		}
		if err != nil {
			return fail(err)
		}
		return 0
	case "pkgacct":
		return compatPkgacct(args)
	case "restorepkg":
		return compatRestorepkg(args)
	case "rebuild_phpconf":
		return compatPHPConf(args)
	case "rebuildhttpdconf":
		if l, err := distro.Detect(); err == nil && l.EA4 {
			return ea4Rebuild()
		}
		return sys("systemctl", "reload", httpdUnit())
	case "set_hostname":
		if len(args) != 1 || strings.HasPrefix(args[0], "-") {
			return fail(errors.New("Usage: set_hostname server.example.com"))
		}
		d, err := compatWHM("sethostname", url.Values{"hostname": args})
		if err != nil {
			return fail(err)
		}
		fmt.Printf("The hostname is now %v. The panel starts again and then gets its certificate.\n", d["hostname"])
		return 0
	case "checkallsslcerts":
		d, err := compatWHM("xpanel_hostname_ssl", nil)
		if err != nil {
			return fail(err)
		}
		c, _ := d["certificate"].(map[string]any)
		fmt.Printf("The certificate of %v is valid until %v.\n", d["hostname"], c["not_after"])
		return 0
	case "suspendacct", "unsuspendacct":
		return compatSuspend(name, args)
	case "restartsrv_httpd":
		if slices.Contains(args, "--status") {
			return sys("systemctl", "status", "--no-pager", "--lines=0", httpdUnit())
		}
		if err := ea4.ModSecSync(); err != nil {
			return fail(err)
		}
		test := sys("/usr/sbin/"+httpdTest(), "-t")
		switch {
		case slices.Contains(args, "--check"): // looks at the configuration only
			return test
		case test != 0:
			return fail(errors.New("the configuration is not valid; the web server was not restarted"))
		case slices.Contains(args, "--graceful"):
			return sys("systemctl", "reload", httpdUnit())
		}
		return sys("systemctl", "restart", httpdUnit())
	case "restartsrv_mysql":
		l, err := distro.Detect()
		if err != nil {
			return fail(err)
		}
		return sys("systemctl", "restart", l.MariaDBUnit)
	case "restartsrv_apache_php_fpm":
		out, err := exec.Command("systemctl", "list-units", "--plain", "--no-legend", "--state=active", "*php*fpm*").Output()
		if err != nil {
			return fail(err)
		}
		argv := []string{"systemctl", "restart"}
		for _, l := range strings.Split(string(out), "\n") {
			if f := strings.Fields(l); len(f) > 0 && strings.HasSuffix(f[0], ".service") {
				argv = append(argv, f[0])
			}
		}
		if len(argv) == 2 {
			return fail(errors.New("PHP-FPM is not running"))
		}
		return sys(argv...)
	case "update_apachectl":
		fmt.Println("apachectl belongs to the Apache package here; there is nothing to update.")
		return 0
	}
	if c, ok := compat.Tool(name, args, os.Stdout); ok {
		return c
	}
	return fail(errors.New("unknown command " + name))
}

// compatPHPConf shows the PHP versions; they are changed in the panel.
func compatPHPConf(args []string) int {
	if len(args) != 1 || args[0] != "--current" && args[0] != "--available" {
		fmt.Fprintln(os.Stderr, "Usage: rebuild_phpconf --current|--available\nThe default version is changed in the panel (MultiPHP Manager).")
		return 1
	}
	ask := func(fn, key string) any {
		m, err := compatAsk("whm", "", fn, "", nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return nil
		}
		d, _ := m["data"].(map[string]any)
		return d[key]
	}
	list, _ := ask("php_get_installed_versions", "versions").([]any)
	if len(list) == 0 {
		return 1
	}
	if args[0] == "--current" {
		fmt.Println("DEFAULT PHP:", ask("php_get_system_default_version", "version"))
	}
	for _, v := range list {
		fmt.Printf("%v SAPI: fcgi\n", v)
	}
	return 0
}

// compatSuspend: USER [REASON] [1], where 1 lets only an administrator end it.
// compatWHM calls a function that answers with its data.
func compatWHM(fn string, in url.Values) (map[string]any, error) {
	m, err := compatAsk("whm", "", fn, "", in)
	if err != nil {
		return nil, err
	}
	if md, _ := m["metadata"].(map[string]any); md == nil || fmt.Sprint(md["result"]) != "1" {
		return nil, fmt.Errorf("%v", md["reason"])
	}
	d, _ := m["data"].(map[string]any)
	return d, nil
}

func compatSuspend(name string, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		if name == "suspendacct" {
			name += " USER [REASON] [1]\nWith 1 only an administrator can unsuspend the account"
		} else {
			name += " USER"
		}
		fmt.Fprintln(os.Stderr, "Usage: "+name)
		return 1
	}
	in, word := url.Values{"user": {args[0]}}, "active again"
	if name == "suspendacct" {
		word = "suspended"
		if len(args) > 1 {
			in.Set("reason", args[1])
		}
		if len(args) > 2 && args[2] == "1" {
			in.Set("disallowun", "1")
		}
	}
	m, err := compatAsk("whm", "", name, "", in)
	if err == nil {
		if md, _ := m["metadata"].(map[string]any); md == nil || fmt.Sprint(md["result"]) != "1" {
			err = fmt.Errorf("%v", md["reason"])
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(args[0], "is", word)
	return 0
}

func httpdTest() string {
	if httpdUnit() == "apache2" {
		return "apache2ctl"
	}
	return "httpd"
}

func httpdUnit() string {
	if _, err := os.Stat("/etc/apache2/envvars"); err == nil {
		return "apache2"
	}
	return "httpd"
}

// jsonArgs adds the arguments of a JSON object, for "--input=json". A list
// becomes the same argument several times.
func jsonArgs(r io.Reader, to url.Values) error {
	d := json.NewDecoder(r)
	d.UseNumber()
	m := map[string]any{}
	if err := d.Decode(&m); err != nil {
		if errors.Is(err, io.EOF) {
			return nil // nothing was sent
		}
		return err
	}
	for k, v := range m {
		l, ok := v.([]any)
		if !ok {
			l = []any{v}
		}
		for _, x := range l {
			switch x := x.(type) {
			case nil:
			case bool:
				to.Add(k, map[bool]string{true: "1", false: "0"}[x])
			case string:
				to.Add(k, x)
			case json.Number:
				to.Add(k, x.String())
			default:
				b, err := json.Marshal(x)
				if err != nil {
					return err
				}
				to.Add(k, string(b))
			}
		}
	}
	return nil
}

func compatCall(name string, in []string) int {
	format, user, words := "yaml", "", []string{}
	args := url.Values{}
	for i := 0; i < len(in); i++ {
		a := in[i]
		if (a == "--output" || a == "--user") && i+1 < len(in) { // "--output json" is written too
			i++
			a += "=" + in[i]
		}
		switch {
		case strings.HasPrefix(a, "--output="):
			format = a[len("--output="):]
		case strings.HasPrefix(a, "--user="):
			user = a[len("--user="):]
		case a == "--input=json":
			if err := jsonArgs(io.LimitReader(os.Stdin, 32<<20), args); err != nil {
				fmt.Fprintln(os.Stderr, "the input is not a JSON object:", err)
				return 2
			}
		case strings.HasPrefix(a, "--"):
			fmt.Fprintln(os.Stderr, "unknown option", a)
			return 2
		default:
			if k, v, ok := strings.Cut(a, "="); ok {
				if d, err := url.PathUnescape(v); err == nil { // values are sent encoded
					v = d
				}
				if k == "user" && name != "whmapi1" && len(words) == 0 {
					user = v
				} else {
					args.Add(k, v)
				}
			} else {
				words = append(words, a)
			}
		}
	}
	api, need := map[string]string{"whmapi1": "whm", "uapi": "uapi", "cpapi2": "api2"}[name], 2
	if name == "whmapi1" {
		need = 1
	}
	if len(words) != need {
		fmt.Fprintln(os.Stderr, "Usage: whmapi1 [--output=json] FUNCTION key=value ...\n       uapi|cpapi2 [--user=NAME] [--output=json] MODULE FUNCTION key=value ...")
		return 2
	}
	module, fn := "", words[0]
	if need == 2 {
		module, fn = words[0], words[1]
	}
	m, err := compatAsk(api, module, fn, user, args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	switch format {
	case "json":
		b, _ := json.Marshal(m)
		fmt.Println(string(b))
	case "jsonpretty":
		b, _ := json.MarshalIndent(m, "", "   ")
		fmt.Println(string(b))
	default:
		b := &strings.Builder{}
		b.WriteString("---")
		writeYAML(b, m, 0)
		fmt.Print(b.String() + "\n")
	}
	return 0
}

// writeYAML prints a decoded JSON value.
func writeYAML(b *strings.Builder, v any, depth int) {
	pad := "\n" + strings.Repeat("  ", depth)
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			b.WriteString(" {}")
			return
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString(pad + yamlText(k) + ":")
			writeYAML(b, x[k], depth+1)
		}
	case []any:
		if len(x) == 0 {
			b.WriteString(" []")
			return
		}
		for _, e := range x {
			b.WriteString(pad + "-")
			writeYAML(b, e, depth+1)
		}
	case nil:
		b.WriteString(" ~")
	case string:
		b.WriteString(" " + yamlText(x))
	default:
		fmt.Fprintf(b, " %v", x)
	}
}

func yamlText(s string) string {
	plain := s != ""
	for i, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && (r >= '0' && r <= '9' || r == '_' || r == '.' || r == '/' || r == '-')) && !(r == '/' && i == 0) {
			plain = false
		}
	}
	switch strings.ToLower(s) {
	case "null", "true", "false", "yes", "no", "on", "off", "y", "n":
		plain = false
	}
	if plain {
		return s
	}
	return strconv.Quote(s)
}
