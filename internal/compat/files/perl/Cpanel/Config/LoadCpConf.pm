# Installed by "xpanel compat on". The settings in /var/cpanel/cpanel.config.
package Cpanel::Config::LoadCpConf;
use strict;
use warnings;

sub loadcpconf {
    my %c;
    if ( open my $h, '<', '/var/cpanel/cpanel.config' ) {
        while (<$h>) {
            s/\s+\z//;
            next if /^\s*#/;
            my ( $k, $v ) = split /=/, $_, 2;
            $c{$k} = $v if length( $k // '' );
        }
    }
    return wantarray ? %c : \%c;
}
*loadcpconf_not_copy = sub { return scalar loadcpconf() };

1;
