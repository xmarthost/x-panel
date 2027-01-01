package svcctl

import (
	"os"
	"os/exec"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

// Have reports whether a unit is installed.
func Have(u string) bool {
	name := u
	if i := strings.Index(u, "@"); i > 0 {
		name = u[:i+1]
	}
	for _, d := range []string{"/etc/systemd/system/", "/usr/lib/systemd/system/", "/lib/systemd/system/"} {
		if _, err := os.Stat(d + name + ".service"); err == nil {
			return true
		}
	}
	return false
}

// Units are the services behind a name of cPanel servers; none when
// the service is not installed here.
func Units(name, httpd string) ([]string, error) {
	l, err := distro.Detect()
	if err != nil {
		return nil, err
	}
	first := func(us ...string) []string {
		for _, u := range us {
			if u != "" && Have(u) {
				return []string{u}
			}
		}
		return nil
	}
	switch name {
	case "httpd", "apache":
		return []string{httpd}, nil
	case "apache_php_fpm":
		out, err := exec.Command("systemctl", "list-units", "--plain", "--no-legend", "--all", "--type=service", "*php*fpm*").Output()
		if err != nil {
			return nil, err
		}
		var us []string
		for _, x := range strings.Split(string(out), "\n") {
			if f := strings.Fields(x); len(f) > 2 && (f[2] == "active" || f[2] == "failed") {
				us = append(us, strings.TrimSuffix(f[0], ".service"))
			}
		}
		return us, nil
	case "bind", "named", "pdns", "powerdns":
		return first(l.PDNSUnit, "named", "bind9"), nil
	case "cpsrvd", "cpanel", "cpdavd", "cphulkd", "chkservd", "tailwatch", "tailwatchd", "cpanellogd", "queueprocd", "dnsadmin": // one program does their work here
		return first("xpanel-api"), nil
	case "clamd":
		return first("clamd@scan", "clamav-daemon"), nil
	case "crond":
		return first("crond", "cron"), nil
	case "dovecot", "imap", "pop", "pop3", "lmtp":
		return first("dovecot"), nil
	case "exim":
		return first("postfix", "exim"), nil
	case "ftpd", "ftpmagic", "ftpserver", "pureftpd":
		return first(l.FTPUnit), nil
	case "proftpd":
		return first("proftpd"), nil
	case "mysql", "mysqld":
		return first(l.MariaDBUnit), nil
	case "postgres", "postgresql":
		return first("postgresql"), nil
	case "nscd":
		return first("nscd"), nil
	case "rsyslog", "rsyslogd":
		return first("rsyslog"), nil
	case "spamd", "cpgreylistd":
		return first(l.RspamdUnit), nil
	case "sshd", "openssh":
		return first(l.SSHUnit, "sshd", "ssh"), nil
	}
	return nil, nil
}
