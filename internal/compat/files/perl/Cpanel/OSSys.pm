# Installed by "xpanel compat on".
package Cpanel::OSSys;
use strict;
use warnings;
use POSIX ();

sub uname { return POSIX::uname() }

1;
