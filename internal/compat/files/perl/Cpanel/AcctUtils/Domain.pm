# Installed by "xpanel compat on". The main domain of an account.
package Cpanel::AcctUtils::Domain;
use strict;
use warnings;

sub getdomain {
    my $u = shift // '';
    return '' if $u !~ /^[a-z][a-z0-9]{0,31}\z/ || !open my $f, '<', "/var/cpanel/users/$u";
    while (<$f>) { return $1 if /^DNS=(\S+)/ }
    return '';
}

1;
