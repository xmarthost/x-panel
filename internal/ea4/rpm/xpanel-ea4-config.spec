# Built with internal/ea4/rpm/build.sh; the result is embedded in the binaries.
Name:           xpanel-ea4-config
Version:        1.1
Release:        1
Summary:        Connects the EasyApache 4 packages with xPanel
License:        Apache-2.0
BuildArch:      noarch
# The packages that only work on, or are licensed for, another panel.
Provides:       ea-apache24-config = 1000.0
Provides:       ea-apache24-config-runtime = 1000.0
Provides:       ea-cpanel-tools = 1000.0
Provides:       ea-webserver
Provides:       ea-apache24-mod_bwlimited = 1000.0
Provides:       ea-php-cli = 1000.0
Provides:       ea-php-cli-lsphp = 1000.0
# Passenger itself is free software; it asks for this one by name only.
Provides:       ea-passenger-runtime = 1000.0
# Statistics programs of the distribution ask for a web server of this name.
Provides:       httpd = 2.4.1000
Provides:       webserver
Conflicts:      httpd-core php-cli php-common

%description
Takes the place of the EasyApache 4 packages that belong to another panel.
xPanel writes the Apache configuration itself.

%install
mkdir -p %{buildroot}/usr/bin %{buildroot}/usr/local/bin
cat > %{buildroot}/usr/bin/php <<'X'
#!/bin/sh
# xPanel: runs the server's default PHP version (/etc/cpanel/ea4/php.conf).
v=$(sed -n "s/^default:[ ']*\(ea-php[0-9][0-9]*\).*/\1/p" /etc/cpanel/ea4/php.conf 2>/dev/null)
exec "/opt/cpanel/${v:-ea-php83}/root/usr/bin/${0##*/}" "$@"
X
for n in php-cgi lsphp pear pecl; do ln -s php %{buildroot}/usr/bin/$n; done
ln -s /usr/bin/php %{buildroot}/usr/local/bin/php

%files
%attr(0755,root,root) /usr/bin/php
/usr/bin/php-cgi
/usr/bin/lsphp
/usr/bin/pear
/usr/bin/pecl
/usr/local/bin/php
