// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Services are the names of the commands restartsrv_NAME. Each of them exists:
// one whose service is not installed says so.
var Services = []string{"apache", "httpd", "apache_php_fpm", "bind", "named", "pdns", "powerdns", "chkservd", "tailwatch", "tailwatchd", "clamd", "cpanel", "cpsrvd", "cpanellogd", "cpdavd",
	"cpgreylistd", "cphulkd", "cpipv6", "crond", "dnsadmin", "dovecot", "imap", "pop", "pop3", "lmtp", "exim", "ftpd", "ftpmagic", "ftpserver", "pureftpd", "proftpd", "ipaliases", "mysql", "mysqld",
	"nscd", "postgres", "postgresql", "queueprocd", "rsyslog", "rsyslogd", "spamd", "sshd", "openssh"}

// Scripts are the other commands of the folder "scripts", without the ones in
// tools; cmd/xpanel has the code of each.
var Scripts = []string{
	"restartsrv", "addpop", "delpop", "autossl_check", "cpbackup", "check_cpanel_pkgs", "check_cpanel_rpms", "check_security_advice_changes", "check_users_my_cnf", "clean_user_php_sessions", "cleandns",
	"comparecdb", "dumpcdb", "convert_maildir_to_mdbox", "convert_mdbox_to_maildir", "cpanel-onboot", "cpdig", "dovecot_maintenance", "enable_spf_dkim_globally", "find_and_fix_rpm_issues", "find_outdated_services",
	"fix_dns_zone_ttls", "fixquotas", "hook", "installpostgres", "mailperm", "mass_change_php_setting", "modsec_vendor", "modify_accounts", "modify_packages", "php_fpm_config", "realperlinstaller",
	"remove_dovecot_index_files", "removeacct", "killacct", "wwwacct", "rpmup", "runstatsonce", "runweblogs", "securemysql", "setupftpserver", "setupmailserver", "setupnameserver",
	"show_php_settings", "technical_report", "try-later", "upcp", "upcp-running", "update-packages", "update_existing_mail_quotas_for_account", "updateuserdomains", "whmlogin", "whoowns", "editquota", "adddns", "killdns",
	"chpass", "ipusage", "rebuilddnsconfig", "buildeximconf", "builddovecotconf",
	"analyze_config", "dump_databases_and_users", "dumpinodes", "dumpquotas",
}

// BinScripts are commands of the folder "bin".
var BinScripts = []string{"autossl_check", "backup", "cpconftool", "dbmaptool", "dbstoregrants", "empty_user_trash", "is_script_stuck", "spf_installer", "view_transfer", "whmlogin"}

func scriptFiles() map[string]string {
	m := map[string]string{}
	for _, s := range Services {
		m[Base+"/scripts/restartsrv_"+s] = "restartsrv_" + s
	}
	for _, s := range Scripts {
		m[Base+"/scripts/"+s] = s
	}
	for _, s := range BinScripts {
		m[Base+"/bin/"+s] = s
	}
	for _, at := range tools {
		for _, f := range at {
			delete(m, f)
		}
	}
	return m
}

const unitDir = "/etc/systemd/system/"

// aliases let "systemctl restart cpanel" and "service cpanel restart" work:
// one program does the work of all these services here.
var aliases = []string{"cpanel", "cpdavd", "cphulkd", "dnsadmin", "queueprocd", "tailwatchd"}

const aliasOf = "xpanel-api.service"

func setAliases(on bool) {
	if Root != "" {
		return
	}
	changed := false
	if _, err := os.Stat(unitDir + aliasOf); err != nil {
		on = false
	}
	for _, a := range aliases {
		f := unitDir + a + ".service"
		t, err := os.Readlink(f)
		ours := err == nil && strings.HasSuffix(t, aliasOf)
		if _, err := os.Lstat(f); on && os.IsNotExist(err) {
			changed = os.Symlink(unitDir+aliasOf, f) == nil || changed
		} else if !on && ours {
			changed = os.Remove(f) == nil || changed
		}
	}
	if changed {
		_ = exec.Command("systemctl", "daemon-reload").Run()
	}
}

// Known reports whether a command of ours has this name.
func Known(name string) bool {
	return tools[name] != nil || slices.Contains(Scripts, name) || slices.Contains(BinScripts, name) || strings.HasPrefix(name, "restartsrv_") && slices.Contains(Services, name[len("restartsrv_"):])
}
