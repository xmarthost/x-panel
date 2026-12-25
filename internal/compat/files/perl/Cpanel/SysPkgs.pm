# Installed by "xpanel compat on". Installs packages of the operating system.
package Cpanel::SysPkgs;
use strict;
use warnings;

sub new { my ( $c, %o ) = @_; return bless {%o}, $c }

sub install {
    my ( $s, %o ) = @_;
    my @l = @{ $o{packages} || $o{pkglist} || [] };
    return 1 if !@l;
    die "The name of a package is not valid.\n" if grep { !/^[A-Za-z0-9][\w.+:~*-]*\z/ } @l;
    my @c = -x '/usr/bin/dnf' ? qw(dnf -y install) : qw(apt-get -y install);
    return system( @c, @l ) == 0 ? 1 : 0;
}
*ensure = \&install;

1;
