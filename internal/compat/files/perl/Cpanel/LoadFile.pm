# Installed by "xpanel compat on".
package Cpanel::LoadFile;
use strict;
use warnings;

sub loadfile {
    open my $f, '<', $_[0] or return;
    local $/;
    return scalar <$f>;
}
*load = \&loadfile;

1;
