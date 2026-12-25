# Installed by "xpanel compat on".
package Cpanel::JSON;
use strict;
use warnings;
use JSON::PP ();

sub Load { return JSON::PP->new->allow_nonref->decode( $_[0] ) }
sub Dump { return JSON::PP->new->allow_nonref->allow_blessed->canonical->encode( $_[0] ) }

sub LoadFile {
    open my $f, '<', ref $_[0] ? $_[0] : "$_[0]" or die "$_[0]: $!\n";
    local $/;
    return Load( scalar <$f> );
}
*SafeDump = \&Dump;

1;
