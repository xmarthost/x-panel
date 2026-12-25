# Installed by "xpanel compat on". Asked by web servers that take the place of Apache.
package Cpanel::Config::Httpd::Perms;
use strict;
use warnings;

# PHP runs as the account (PHP-FPM), Apache itself does not.
sub webserver_runs_as_user { return 0 }

1;
