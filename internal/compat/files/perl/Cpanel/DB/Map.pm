# Installed by "xpanel compat on". Which databases and database users belong to an account.
package Cpanel::DB::Map;
use strict;
use warnings;
use JSON::PP ();

sub new {
    my ( $c, $o ) = @_;
    my $u = $o->{cpuser} // $o->{name} // '';
    die "The name of the account is not valid.\n" if $u !~ /^[a-z][a-z0-9]{0,31}\z/;
    my $m = {};
    if ( open my $h, '<', "/var/cpanel/databases/$u.json" ) { # an account without databases has no file
        local $/;
        $m = JSON::PP->new->utf8->decode(<$h>);
    }
    $m->{$_} ||= {} for qw(MYSQL PGSQL);
    for ( @{$m}{qw(MYSQL PGSQL)} ) { $_->{dbs} ||= {}; $_->{dbusers} ||= {}; $_->{owner} //= $u }
    return bless { cpuser => $u, db => $o->{db} // 'MYSQL', stash => $m }, $c;
}

sub get_databases { my $s = shift; my @l = sort keys %{ $s->{stash}{ $s->{db} }{dbs} }; return @l }
sub get_dbusers { my $s = shift; my @l = sort keys %{ $s->{stash}{ $s->{db} }{dbusers} }; return @l }

1;
