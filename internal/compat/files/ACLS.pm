# Installed by "xpanel compat on". Plugins ask with it what the person who
# opened the page may do; the panel has checked the login before.
package Whostmgr::ACLS;
use strict;
use warnings;

our %ACL;

sub init_acls {
    my $u = $ENV{REMOTE_USER} // '';
    %ACL = ();
    if ( $u eq 'root' && $> == 0 ) { %ACL = ( all => 1 ) }
    elsif ( $u ne '' && open my $f, '<', '/var/cpanel/resellers' ) {
        while (<$f>) {
            chomp;
            my ( $n, $l ) = split /:/, $_, 2;
            $ACL{$_} = 1 for $n eq $u ? grep { $_ ne '' && $_ ne 'all' } split /,/, $l // '' : ();
        }
    }
    return 1;
}

sub hasroot { return $ACL{all} ? 1 : 0 }

sub checkacl { return $ACL{all} || $ACL{ $_[0] // '' } ? 1 : 0 }

1;
