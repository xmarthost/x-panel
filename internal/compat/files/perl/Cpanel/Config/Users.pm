# Installed by "xpanel compat on". The accounts of the server.
package Cpanel::Config::Users;
use strict;
use warnings;

sub getcpusers {
    opendir my $d, '/var/cpanel/users' or return;
    my @l = sort grep { /^[a-z][a-z0-9]{0,31}\z/ && defined CORE::getpwnam($_) } readdir $d;
    return wantarray ? @l : \@l;
}

1;
