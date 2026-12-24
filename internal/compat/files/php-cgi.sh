#!/bin/sh
# Installed by "xpanel compat on": the PHP that plugins are run with. The
# websites have their own versions and settings. Plugins read $_ENV, so it is filled.
# Messages of PHP go to the log, not into the page.
for v in 83 82 84 81 80; do
	f=/opt/cpanel/ea-php$v/root/usr/bin/php-cgi
	[ -x "$f" ] && ls /opt/cpanel/ea-php$v/root/etc/php.d/*ioncube* >/dev/null 2>&1 && exec "$f" -d variables_order=EGPCS -d display_errors=0 -d log_errors=1 "$@"
done
for f in /opt/cpanel/ea-php83/root/usr/bin/php-cgi /opt/cpanel/ea-php84/root/usr/bin/php-cgi /usr/bin/php-cgi; do
	[ -x "$f" ] && exec "$f" -d variables_order=EGPCS -d display_errors=0 -d log_errors=1 "$@"
done
echo "PHP is not installed" >&2
exit 127
