# Installed by "xpanel compat on". Plugins ask with it which Apache is used.
package Cpanel::Config::Httpd;
use strict;
use warnings;

sub is_ea4 { return -d '/etc/apache2/conf.d' ? 1 : 0; }

1;
