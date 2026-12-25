# Installed by "xpanel compat on". Starts a program without a shell and keeps
# what it writes.
package Cpanel::SafeRun::Object;
use strict;
use warnings;
use IO::Select ();
use POSIX      ();

sub new {
    my ( $class, %o ) = @_;
    my $s = bless { program => $o{program}, out => '', err => '', status => 0, timed_out => 0 }, $class;
    pipe( my $or, my $ow ) && pipe( my $er, my $ew ) or die "pipe: $!\n";
    my $in = $o{stdin};
    my ( $ir, $iw );
    if ( defined $in && !ref $in ) { pipe( $ir, $iw ) or die "pipe: $!\n" }
    elsif ( ref $in ) { $ir = $in }
    else              { open $ir, '<', '/dev/null' or die "/dev/null: $!\n" }
    my $pid = fork;
    die "fork: $!\n" if !defined $pid;
    if ( !$pid ) {
        open STDIN,  '<&', $ir or POSIX::_exit(126);
        open STDOUT, '>&', $ow or POSIX::_exit(126);
        open STDERR, '>&', $ew or POSIX::_exit(126);
        close $iw if $iw;
        $o{before_exec}->() if $o{before_exec};
        if ( !$o{keep_env} ) { %ENV = map { $_ => $ENV{$_} } grep { defined $ENV{$_} } qw(PATH HOME USER LANG REMOTE_USER) }
        my $p = $o{program};
        no warnings 'exec';
        exec {$p} $p, @{ $o{args} || [] } or do { print STDERR "$p: $!\n"; POSIX::_exit(127) };
    }
    close $ow;
    close $ew;
    close $ir if $iw;
    if ($iw) {
        local $SIG{PIPE} = 'IGNORE';
        print {$iw} $in;
        close $iw;
    }
    my $end = $o{timeout} ? time + $o{timeout} : 0;
    my $sel = IO::Select->new( $or, $er );
    while ( $sel->count ) {
        my @r = $sel->can_read( $end ? ( $end > time ? $end - time : 0 ) : undef );
        if ( !@r ) {
            next if !$end || time < $end;    # a signal
            $s->{timed_out} = 1;
            kill 'TERM', $pid;
            last;
        }
        for my $h (@r) {
            my $n = sysread $h, my $b, 65536;
            if ( !$n ) { $sel->remove($h); next }
            my ( $key, $to ) = $h == $or ? ( 'out', $o{stdout} ) : ( 'err', $o{stderr} );
            if    ( ref $to eq 'CODE' ) { $to->($b) }
            elsif ( defined $to )       { print {$to} $b }
            else                        { $s->{$key} .= $b }
        }
    }
    waitpid $pid, 0;
    $s->{status} = $?;
    return $s;
}

sub new_or_die { my $s = shift->new(@_); return $s->die_if_error }
sub stdout      { return $_[0]{out} }
sub stderr      { return $_[0]{err} }
sub stdout_r    { return \$_[0]{out} }
sub stderr_r    { return \$_[0]{err} }
sub program     { return $_[0]{program} }
sub timed_out   { return $_[0]{timed_out} }
sub CHILD_ERROR { return $_[0]{status} }
sub error_code  { return $_[0]{status} >> 8 || undef }
sub signal_code { return $_[0]{status} & 127 || undef }

sub die_if_error {
    my $s = shift;
    die "$s->{program} ended with " . ( $s->{status} >> 8 ) . ": $s->{err}\n" if $s->{status};
    return $s;
}

1;
