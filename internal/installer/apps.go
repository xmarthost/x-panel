package installer

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

const (
	appsDir   = "/usr/share/xpanel"
	rcDir     = appsDir + "/roundcube"
	pmaDir    = appsDir + "/phpmyadmin"
	appsState = "/var/lib/xpanel/apps"
)

// AppsDirs are the writable directories of the bundled PHP apps. They live
// under /var/lib/xpanel (0751) and belong to xpanel-apps, the user of the
// apps PHP-FPM pool (SYS-3).
var AppsDirs = []struct {
	Path string
	Mode os.FileMode
}{
	{appsState, 0o750},
	{appsState + "/sessions", 0o700},
	{appsState + "/pma-tmp", 0o700},
	{appsState + "/roundcube", 0o700},
}

// appsOwner may connect to the pool: with EasyApache 4 the panel serves the
// programs itself, elsewhere nginx does (through its group).
func appsOwner(l *distro.Layout) string {
	if l.EA4 {
		return "xpanel"
	}
	return "xpanel-apps"
}

func (in *Installer) appsSocket() string {
	if in.L.Family == distro.Debian {
		return "/run/php/xpanel-apps.sock"
	}
	if in.L.EA4 {
		return in.L.PHPFor(in.L.DefaultPHP).Socket("apps")
	}
	return "/run/php-fpm/xpanel-apps.sock"
}

// extract downloads (checksum-verified, into the root-only cache) and unpacks
// an app archive. Files end up root-owned and read-only for the pool user.
func (in *Installer) extract(ctx context.Context, url, sha, dest string) error {
	if _, err := os.Stat(dest + "/index.php"); err == nil {
		return nil
	}
	tmp := filepath.Join(CacheDir, filepath.Base(url))
	if err := download(ctx, url, tmp, sha); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return in.sh(ctx, "tar", "-xzf", tmp, "-C", dest, "--strip-components=1", "--no-same-owner", "--no-same-permissions")
}

// AppsPool renders the PHP-FPM pool for Roundcube and phpMyAdmin.
func AppsPool(socket, owner string) string {
	return fmt.Sprintf(`; Managed by xPanel — pool for Roundcube and phpMyAdmin
[xpanel-apps]
user = xpanel-apps
group = xpanel-apps
listen = %[1]s
listen.owner = %[4]s
listen.group = xpanel-web
listen.mode = 0660
pm = ondemand
pm.max_children = 10
pm.process_idle_timeout = 30s
env[TMPDIR] = %[2]s/pma-tmp
; the sign-on script of phpMyAdmin asks the panel; EasyApache PHP has this off
php_admin_flag[allow_url_fopen] = on
php_admin_value[upload_max_filesize] = 64M
php_admin_value[post_max_size] = 64M
php_admin_value[session.save_path] = %[2]s/sessions
php_admin_value[session.gc_probability] = 1
php_admin_value[upload_tmp_dir] = %[2]s/pma-tmp
php_admin_value[sys_temp_dir] = %[2]s/pma-tmp
php_admin_value[open_basedir] = %[3]s:%[2]s:/usr/share/php
`, socket, appsState, appsDir, owner)
}

// cfgApps installs Roundcube (served internally on 127.0.0.1:2091,
// reached through the webmail on 2096) and phpMyAdmin (127.0.0.1:2090, reached through the user panel with SSO).
func (in *Installer) cfgApps(ctx context.Context) error {
	ph := in.L.PHPFor(in.L.DefaultPHP)
	for _, d := range AppsDirs {
		if err := os.MkdirAll(d.Path, d.Mode); err != nil {
			return err
		}
		if err := os.Chmod(d.Path, d.Mode); err != nil {
			return err
		}
	}
	if err := in.writeFile(filepath.Join(ph.PoolDir, "xpanel-apps.conf"), AppsPool(in.appsSocket(), appsOwner(in.L)), 0o644); err != nil {
		return err
	}
	nginx := AppsNginx(AppsNginxOpts{Socket: in.appsSocket(), PMADir: pmaDir, RCDir: rcDir, Cert: panelCert, Key: panelKey,
		Webmail: in.full()})

	if err := in.extract(ctx, PMAURL, PMASHA, pmaDir); err != nil {
		return fmt.Errorf("phpMyAdmin: %w", err)
	}
	blowfish, err := secret("pma-blowfish")
	if err != nil {
		return err
	}
	if err := in.writeFile(pmaDir+"/config.inc.php", fmt.Sprintf(`<?php
// Managed by xPanel — single sign-on from the user panel.
$cfg['blowfish_secret'] = '%s';
$i = 1;
$cfg['Servers'][$i]['auth_type'] = 'signon';
$cfg['Servers'][$i]['SignonSession'] = 'XPPMA';
$cfg['Servers'][$i]['SignonURL'] = '/3rdparty/phpMyAdmin/xpanel-signon.php';
$cfg['Servers'][$i]['LogoutURL'] = '/';
$cfg['Servers'][$i]['host'] = 'localhost';
$cfg['Servers'][$i]['AllowNoPassword'] = false;
$cfg['TempDir'] = '%s/pma-tmp';
$cfg['VersionCheck'] = false;
$cfg['ShowDatabasesNavigationAsTree'] = true;
`, blowfish[:32], appsState), 0o640); err != nil {
		return err
	}
	// R2-E2E-8: the token endpoint is on the configured user-panel port.
	userPort := apiConfig().UserPort
	if userPort <= 0 || userPort > 65535 {
		userPort = 2083
	}
	if err := in.writeFile(pmaDir+"/xpanel-signon.php", strings.Replace(`<?php
// Managed by xPanel: exchanges a one-time panel token for DB credentials.
$t = isset($_GET['token']) ? $_GET['token'] : '';
if (!preg_match('/^[a-f0-9]{48}$/', $t)) {
    // phpMyAdmin itself comes here when its login has ended
    http_response_code(403);
    exit('<!DOCTYPE html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>phpMyAdmin</title>'
        . '<body style="font:16px/1.5 sans-serif;max-width:34em;margin:4em auto;padding:0 1em"><h1 style="font-size:1.4em">Your phpMyAdmin login has ended</h1>'
        . '<p>Go back to the panel and open phpMyAdmin again.</p><p><a href="/">Open the panel</a></p></body></html>');
}
$ctx = stream_context_create(['ssl' => ['verify_peer' => false, 'verify_peer_name' => false], 'http' => ['timeout' => 5]]);
$r = @file_get_contents('https://127.0.0.1:@@PORT@@/internal/pma-token/' . $t, false, $ctx);
$d = json_decode((string)$r, true);
if (!is_array($d) || empty($d['user'])) { http_response_code(403); exit('This link has expired. Open phpMyAdmin again from the panel.'); }
session_set_cookie_params(['path' => '/3rdparty/phpMyAdmin/', 'secure' => true, 'httponly' => true, 'samesite' => 'Strict']);
session_name('XPPMA');
session_start();
$_SESSION['PMA_single_signon_user'] = $d['user'];
$_SESSION['PMA_single_signon_password'] = $d['password'];
$_SESSION['PMA_single_signon_host'] = isset($d['host']) ? $d['host'] : 'localhost';
$_SESSION['PMA_single_signon_port'] = isset($d['port']) ? (string)$d['port'] : '';
session_write_close();
header('Location: index.php');
`, "@@PORT@@", strconv.Itoa(userPort), 1), 0o644); err != nil {
		return err
	}
	if err := in.sh(ctx, "chown", "root:xpanel-apps", pmaDir+"/config.inc.php"); err != nil {
		return err
	}

	if in.full() {
		if err := in.extract(ctx, RoundcubeURL, RoundcubeSHA, rcDir); err != nil {
			return fmt.Errorf("roundcube: %w", err)
		}
		des, err := secret("roundcube-des")
		if err != nil {
			return err
		}
		lang := "en_US"
		if in.O.Lang == "tr" {
			lang = "tr_TR"
		}
		if err := in.writeFile(rcDir+"/config/config.inc.php", fmt.Sprintf(`<?php
// Managed by xPanel
$config = [];
$config['db_dsnw'] = 'sqlite:///%[1]s/roundcube/roundcube.db?mode=0640';
$config['imap_host'] = 'localhost:143';
$config['smtp_host'] = 'tls://localhost:587';
$config['smtp_user'] = '%%u';
$config['smtp_pass'] = '%%p';
$config['smtp_conn_options'] = ['ssl' => ['verify_peer' => false, 'verify_peer_name' => false]];
$config['support_url'] = '';
$config['product_name'] = 'xPanel Webmail';
%[4]s$config['des_key'] = '%[2]s';
$config['plugins'] = ['xpanel_signon', 'archive', 'zipdownload', 'managesieve', 'markasjunk'];
$config['session_path'] = '/3rdparty/roundcube/';
$config['managesieve_host'] = 'localhost';
$config['language'] = '%[3]s';
$config['skin'] = 'elastic';
$config['temp_dir'] = '%[1]s/roundcube/';
// Logs go to the journal (SYSLOG_IDENTIFIER=roundcube) where the
// fail2ban roundcube-auth jail reads failed logins.
$config['log_driver'] = 'syslog';
$config['syslog_id'] = 'roundcube';
$config['log_logins'] = true;
$config['enable_installer'] = false;
$config['use_https'] = true;
`, appsState, des[:24], lang, roundcubeLogos()), 0o640); err != nil {
			return err
		}
		if err := os.MkdirAll(rcDir+"/plugins/xpanel_signon", 0o755); err != nil {
			return err
		}
		if err := in.writeFile(rcDir+"/plugins/xpanel_signon/xpanel_signon.php", strings.Replace(roundcubeSignon, "@@PORT@@", strconv.Itoa(userPort), 1), 0o644); err != nil {
			return err
		}
		if err := in.sh(ctx, "chown", "root:xpanel-apps", rcDir+"/config/config.inc.php"); err != nil {
			return err
		}
		if err := os.RemoveAll(rcDir + "/installer"); err != nil {
			return err
		}
		if err := in.sh(ctx, "chown", "-R", "xpanel-apps:xpanel-apps", appsState); err != nil {
			return err
		}
		if err := in.roundcubeSchema(ctx); err != nil {
			in.warn("Roundcube database init: " + err.Error())
		}
	}
	if err := in.sh(ctx, "chown", "-R", "xpanel-apps:xpanel-apps", appsState); err != nil {
		return err
	}
	if in.L.EA4 {
		if err := os.Remove("/etc/nginx/xpanel-apps.d/apps.conf"); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else if err := in.writeFile("/etc/nginx/xpanel-apps.d/apps.conf", nginx, 0o644); err != nil {
		return err
	}
	if err := in.sh(ctx, ph.Binary, "-t"); err != nil {
		return err
	}
	if err := in.systemctl(ctx, "restart", ph.Unit); err != nil {
		return err
	}
	if !in.L.NginxFront() {
		return nil
	}
	if err := in.sh(ctx, "nginx", "-t"); err != nil {
		return err
	}
	return in.systemctl(ctx, "reload", "nginx")
}

// rcDB is Roundcube's SQLite database.
const rcDB = appsState + "/roundcube/roundcube.db"

// rcSchemaReady reports whether Roundcube's schema exists (its users table).
func (in *Installer) rcSchemaReady(ctx context.Context) bool {
	if _, err := os.Stat(rcDB); err != nil {
		return false
	}
	out, err := in.shOut(ctx, nil, "sqlite3", rcDB, "SELECT name FROM sqlite_master WHERE type='table' AND name='users';")
	return err == nil && strings.TrimSpace(out) == "users"
}

// roundcubeSchema creates the Roundcube schema once (R2-SYS-12 / R2-E2E-5).
// Roundcube's SQLite driver creates the schema itself when it first opens a
// new database file, so initdb.sh then fails with "table users already
// exists [FAILED]" although everything is in place. The step is skipped when
// the schema is present, and an initdb.sh error only counts when the schema
// is still missing afterwards.
func (in *Installer) roundcubeSchema(ctx context.Context) error {
	if in.rcSchemaReady(ctx) {
		return nil
	}
	php := "php"
	if in.L.Family == distro.Debian {
		php = "php" + in.L.DefaultPHP
	}
	_, err := in.shOut(ctx, nil, "runuser", "-u", "xpanel-apps", "--", php, rcDir+"/bin/initdb.sh", "--dir="+rcDir+"/SQL")
	if in.rcSchemaReady(ctx) {
		return nil
	}
	if err == nil {
		err = fmt.Errorf("schema not found in %s after initdb.sh", rcDB)
	}
	return err
}

//go:embed brand/logo.svg
var brandLogo []byte

//go:embed brand/icon.svg
var brandIcon []byte

// roundcubeLogos replaces Roundcube's own logo in the webmail. The images are
// data URIs, so a Roundcube update cannot remove them.
func roundcubeLogos() string {
	uri := func(b []byte) string { return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(b) }
	return fmt.Sprintf("$config['skin_logo'] = [\n    'login' => '%[1]s',\n    '*' => '%[2]s',\n    '[favicon]' => '%[2]s',\n];\n",
		uri(brandLogo), uri(brandIcon))
}

// roundcubeSignon signs in with a one-time token of the panel's webmail page
// and sends everybody without a session back to that page.
const roundcubeSignon = `<?php
// Managed by xPanel: opens the mailbox chosen on the webmail page.
class xpanel_signon extends rcube_plugin
{
    private $login;

    function init()
    {
        $this->add_hook('startup', [$this, 'startup']);
        $this->add_hook('authenticate', [$this, 'authenticate']);
        $this->add_hook('unauthenticated', [$this, 'home']);
        $this->add_hook('logout_after', [$this, 'home']);
    }

    function startup($args)
    {
        $t = isset($_GET['_xp']) ? $_GET['_xp'] : '';
        if (!is_string($t) || !preg_match('/^[a-f0-9]{48}$/', $t)) {
            if ($args['task'] == 'login' && $_SERVER['REQUEST_METHOD'] == 'GET' && empty($_SESSION['user_id'])) {
                $this->home($args);
            }
            return $args;
        }
        if (!empty($_SESSION['user_id']) && empty($_GET['_r'])) { // another mailbox was open
            rcmail::get_instance()->kill_session();
            header('Location: ./?_r=1&_xp=' . $t);
            exit;
        }
        $ctx = stream_context_create(['ssl' => ['verify_peer' => false, 'verify_peer_name' => false], 'http' => ['timeout' => 5]]);
        $r = @file_get_contents('https://127.0.0.1:@@PORT@@/internal/webmail-token/' . $t, false, $ctx);
        $d = json_decode((string) $r, true);
        if (!is_array($d) || empty($d['user'])) {
            $this->home($args);
        }
        $this->login = $d;
        $args['task'] = 'login';
        $args['action'] = 'login';
        return $args;
    }

    function authenticate($args)
    {
        if ($this->login) {
            $args['user'] = $this->login['user'];
            $args['pass'] = $this->login['password'];
            $args['cookiecheck'] = false;
            $args['valid'] = true;
        }
        return $args;
    }

    function home($args)
    {
        if (rcmail::get_instance()->output && rcmail::get_instance()->output->type == 'js') {
            return $args; // a background request: the page itself comes here next
        }
        header('Location: /');
        exit;
    }
}
`
