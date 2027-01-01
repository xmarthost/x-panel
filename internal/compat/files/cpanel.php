<?php
// Installed by "xpanel compat on". The class that plugin pages for accounts
// use to call functions and to draw the top and the bottom of a page. Written
// for xPanel; every call goes to the panel, which reads from the connection
// which account is asking.

class CPANEL
{
    public $connected = 1;
    private $info = null;
    private $ended = false;

    public function __construct() {}

    private function call($api, $module, $func, $args)
    {
        $flat = [];
        foreach ((array) $args as $k => $v) {
            $flat[(string) $k] = array_map('strval', is_array($v) ? array_values($v) : [$v]);
        }
        $body = json_encode(['api' => $api, 'module' => (string) $module, 'func' => (string) $func, 'args' => (object) $flat], JSON_INVALID_UTF8_SUBSTITUTE);
        $s = @stream_socket_client('unix:///run/xpanel-compat/api.sock', $no, $err, 10);
        if (!$s) {
            return ['error' => 'The panel does not answer: ' . $err];
        }
        stream_set_timeout($s, 600);
        fwrite($s, "POST / HTTP/1.0\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: " . strlen($body) . "\r\n\r\n" . $body);
        $r = stream_get_contents($s);
        fclose($s);
        $p = strpos((string) $r, "\r\n\r\n");
        $d = $p === false ? null : json_decode(substr($r, $p + 4), true);
        return is_array($d) ? $d : ['error' => 'The answer of the panel cannot be read.'];
    }

    public function uapi($module, $func, $args = [])
    {
        $d = $this->call('uapi', $module, $func, $args);
        if (!isset($d['result'])) {
            $d = ['module' => $module, 'func' => $func, 'apiversion' => 3, 'result' => ['status' => 0, 'data' => null, 'messages' => null, 'metadata' => [], 'errors' => [$d['error'] ?? 'Access denied']]];
        }
        return ['cpanelresult' => $d + ['event' => ['result' => $d['result']['status']]]];
    }

    public function api2($module, $func, $args = [])
    {
        $d = $this->call('api2', $module, $func, $args);
        if (isset($d['cpanelresult'])) {
            return $d;
        }
        $e = $d['error'] ?? 'Access denied';
        return ['cpanelresult' => ['apiversion' => 2, 'module' => $module, 'func' => $func, 'data' => [], 'error' => $e, 'event' => ['result' => 0, 'reason' => $e]]];
    }

    // The oldest form does not exist here; the answer says so.
    public function api1($module, $func, $args = [])
    {
        $e = 'The function "' . $module . '::' . $func . '" does not exist on this server.';
        return ['cpanelresult' => ['apiversion' => 1, 'module' => $module, 'func' => $func, 'data' => ['result' => ''], 'error' => $e, 'event' => ['result' => 0, 'reason' => $e]]];
    }

    public function api($type, $version, $module, $func, $args = [])
    {
        switch ((string) $version) {
            case '3':
            case 'uapi':
                return $this->uapi($module, $func, $args);
            case '2':
                return $this->api2($module, $func, $args);
        }
        return $this->api1($module, $func, $args);
    }

    private function user()
    {
        if ($this->info === null) {
            $r = $this->uapi('Variables', 'get_user_information');
            $this->info = $r['cpanelresult']['result']['data'] ?? [];
        }
        return $this->info;
    }

    // Values of the account: $user, $homedir, $CPDATA{'DNS'} and so on.
    public function fetch($name)
    {
        $u = $this->user();
        $m = ['user' => 'user', 'authuser' => 'user', 'homedir' => 'home', 'abshomedir' => 'home', 'domain' => 'domain', 'theme' => 'theme', 'ip' => 'ip', 'lang' => 'locale'];
        $c = ['DNS' => 'domain', 'DOMAIN' => 'domain', 'USER' => 'user', 'RS' => 'theme', 'IP' => 'ip', 'PLAN' => 'plan', 'OWNER' => 'owner', 'CONTACTEMAIL' => 'contact_email', 'LOCALE' => 'locale', 'STARTDATE' => 'created', 'MAXSQL' => 'maximum_databases', 'MAXPOP' => 'maximum_mail_accounts', 'MAXADDON' => 'maximum_addon_domains', 'MAXSUB' => 'maximum_subdomains', 'MAXPARK' => 'maximum_parked_domains', 'MAXFTP' => 'maximum_ftp_accounts'];
        $v = '';
        if (preg_match('/^\$?CPDATA\{[\'"]?(\w+)[\'"]?\}$/', $name, $x)) {
            $v = $u[$c[$x[1]] ?? ''] ?? '';
        } elseif (preg_match('/^\$?(\w+)$/', $name, $x)) {
            $v = $u[$m[$x[1]] ?? ''] ?? '';
        }
        return ['cpanelresult' => ['apiversion' => '1', 'data' => ['result' => (string) $v], 'event' => ['result' => 1]]];
    }

    public function cpanelprint($name)
    {
        return $this->fetch($name)['cpanelresult']['data']['result'];
    }

    public function cpanelif($code)
    {
        return $this->cpanelprint($code) ? 1 : 0;
    }

    public function cpanelfeature($name)
    {
        return 1;
    }

    public function get_debug_level() { return 0; }
    public function set_debug($level) {}

    public function header($title = '', $app = '')
    {
        return xpanel_page_top($title);
    }

    public function footer()
    {
        return "\n</main></body></html>\n";
    }

    public function end()
    {
        $this->ended = true;
        return '';
    }
}

if (!function_exists('xpanel_page_top')) {
    function xpanel_page_top($title)
    {
        $t = htmlspecialchars((string) $title, ENT_QUOTES);
        return '<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>' . $t . '</title>'
            . '<style>body{margin:0;font:14px/1.5 "Open Sans",Roboto,Helvetica,Arial,sans-serif;color:#2b2b2b;background:#fafafa}main{padding:0 0 16px}h1{font-size:36px;font-weight:300;line-height:40px;margin:0 0 20px}a{color:#1b6fb3}</style></head><body><main>'
            . ($t === '' ? '' : '<h1>' . $t . '</h1>');
    }
}
