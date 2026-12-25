# EasyApache 4

A new installation on AlmaLinux takes Apache and PHP from the EasyApache 4 (EA4) package source, so files are where
software for hosting servers expects them. Servers installed before this keep the packages of the distribution; there is
no conversion. Install such a server again to change it.

| What | Where |
|---|---|
| Apache configuration | `/etc/apache2/conf/httpd.conf` (written by xPanel), `/etc/apache2/conf.d/` |
| Own additions | `/etc/apache2/conf.d/includes/{pre_main,pre_virtualhost,post_virtualhost}_global.conf`, `/etc/apache2/conf.d/userdata/` |
| Modules | `/etc/apache2/conf.modules.d/` |
| Paths for other software | `/etc/cpanel/ea4/paths.conf`, links in `/usr/local/apache/` |
| PHP | `/opt/cpanel/ea-phpNN/root/`, one service `ea-phpNN-php-fpm` per version |
| Own profiles | `/etc/cpanel/ea4/profiles/custom/` |
| Last change | `/var/lib/xpanel/ea4/job.json`, `job.log` |

## How a change is made

1. **Review** asks dnf what a change needs, without changing anything.
2. **Provision** runs `xpanel ea4-apply` as its own unit, so it goes on when the page is closed.
3. The packages are changed in one dnf transaction, the configuration is written and tested (`httpd -t`, `php-fpm -t`).
4. If the test fails, the transaction is undone and the old configuration stays loaded.

Packages xPanel itself needs, the default PHP version and versions that sites use cannot be removed.
After `dnf upgrade` a dnf action runs `xpanel ea4-rebuild`, which writes, tests and loads the configuration again.

## PHP handlers

MultiPHP Manager sets how the web server runs a PHP version, for all sites of that version.

| Handler | What runs | Needs |
|---|---|---|
| `none` | PHP-FPM, one pool per account | nothing; the default of `ea-phpNN` |
| `lsapi` | LiteSpeed, or `mod_lsapi` with Apache | LiteSpeed, or CloudLinux with `ea-apache24-mod_lsapi`; the default of `alt-phpNN` |
| `cgi` | `php-cgi` through suexec, started for every request | nothing |
| `suphp` | `php-cgi` through suPHP, started for every request | `ea-apache24-mod_suphp` |

The choice is in `/etc/cpanel/ea4/php.conf`, where other software reads it. xPanel writes `/etc/apache2/conf.d/00-xpanel-php.conf`
from it, tests the configuration and takes the change back if the test fails. PHP settings of the accounts apply with every handler.
LiteSpeed runs PHP itself, whatever is chosen.

## CloudLinux

- The versions in `/opt/alt/phpNN` appear as `alt-phpNN`. EasyApache 4 lists the packages that CloudLinux names in
  `/etc/cpanel/ea4/additional-pkg-prefixes/`.
- The profiles of `ea-profiles-cloudlinux` appear with the label of their maker. They are read from
  `/etc/cpanel/ea4/profiles/vendor/<maker>/*.json`; other packages can bring profiles the same way.
- PHP-FPM of an `alt-phpNN` version runs only while a site uses it. `alt-php52` has none.

## Packages that are not used

Some packages of the source are under a licence of another panel and are excluded in `/etc/yum.repos.d/EA4.repo`:
`ea-apache24-config*`, `ea-php-cli*`, `ea-cpanel-tools`, `mod_bwlimited`, `mod_cpanel`, `ea-passenger-runtime`. The package
`xpanel-ea4-config` (our own, source in `internal/ea4/rpm/`) provides the configuration and the `php` command in their place.
