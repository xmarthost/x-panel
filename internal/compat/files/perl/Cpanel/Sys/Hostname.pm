# Installed by "xpanel compat on".
package Cpanel::Sys::Hostname;
use strict;
use warnings;
use Sys::Hostname ();

sub gethostname { return lc Sys::Hostname::hostname() }
sub shorthostname { return ( split /\./, gethostname() )[0] }

1;
