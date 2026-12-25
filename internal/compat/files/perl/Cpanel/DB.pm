# Installed by "xpanel compat on".
package Cpanel::DB;
use strict;
use warnings;
use Cpanel::DB::Map ();

sub get_map { return Cpanel::DB::Map->new( $_[0] ) }

1;
