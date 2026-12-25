# Installed by "xpanel compat on". Runs a command and gives back what it writes.
package Cpanel::SafeRun::Errors;
use strict;
use warnings;
use Cpanel::SafeRun::Object ();

sub _run {
    my ( $want, @cmd ) = @_;
    my ( $all, $f ) = ( '', undef );
    $f = sub { $all .= $_[0] };
    my $r = Cpanel::SafeRun::Object->new(
        program  => shift @cmd,
        args     => \@cmd,
        keep_env => 1,
        stdout   => $want eq 'err' ? sub { } : $f,
        stderr   => $want eq 'out' ? sub { } : $f,
    );
    $? = $r->CHILD_ERROR;
    return wantarray ? split( /^/, $all ) : $all;
}

sub saferunallerrors  { return _run( 'all', @_ ) }
sub saferunnoerror    { return _run( 'out', @_ ) }
sub saferunonlyerrors { return _run( 'err', @_ ) }

1;
