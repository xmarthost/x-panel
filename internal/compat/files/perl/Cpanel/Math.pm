# Installed by "xpanel compat on".
package Cpanel::Math;
use strict;
use warnings;
use POSIX ();

sub ceil  { return POSIX::ceil( $_[0] ) }
sub floor { return POSIX::floor( $_[0] ) }

1;
