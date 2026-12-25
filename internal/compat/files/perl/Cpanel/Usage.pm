# Installed by "xpanel compat on". Reads "--name value", "--name=value" and "--name".
package Cpanel::Usage;
use strict;
use warnings;

# wrap_options(\@ARGV, \&usage, \%names): a name leads to a reference to a scalar or an array.
sub wrap_options {
    my ( $args, $usage, $names ) = @_;
    my @rest;
    while (@$args) {
        my $a = shift @$args;
        if ( $a !~ /^--?([A-Za-z][\w-]*)(?:=(.*))?\z/s ) { push @rest, $a; next }
        my ( $k, $v ) = ( $1, $2 );
        if ( !exists $names->{$k} ) { $usage->() if ref $usage eq 'CODE'; return 1 }
        $v = @$args && $args->[0] !~ /^-/ ? shift @$args : 1 if !defined $v;
        my $to = $names->{$k};
        if   ( ref $to eq 'ARRAY' ) { push @$to, $v }
        else                        { $$to = $v }
    }
    @$args = @rest;
    return 0;
}

1;
