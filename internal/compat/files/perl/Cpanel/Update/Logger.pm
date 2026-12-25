# Installed by "xpanel compat on". Writes messages to a file, and to the screen when asked.
package Cpanel::Update::Logger;
use strict;
use warnings;

use IO::Handle ();

my %n = ( debug => 0, info => 25, warning => 50, error => 75, fatal => 100 );

sub new {
    my ( $c, $o ) = @_;
    my $s = bless { stdout => 1, log_level => 'info', %{ $o || {} } }, $c;
    if ( defined $s->{logfile} ) {
        open $s->{fh}, '>>', $s->{logfile} or die "$s->{logfile}: $!\n";
        $s->{fh}->autoflush(1);
    }
    return $s;
}

sub _say {
    my ( $s, $l, $m ) = @_;
    return if $n{$l} < ( $n{ $s->{log_level} } // 25 );
    $m = sprintf "%s [%s] %s\n", scalar localtime, uc $l, $m // '';
    print { $s->{fh} } $m if $s->{fh};
    print $m if $s->{stdout};
    return 1;
}

sub debug   { return $_[0]->_say( 'debug',   $_[1] ) }
sub info    { return $_[0]->_say( 'info',    $_[1] ) }
sub warning { return $_[0]->_say( 'warning', $_[1] ) }
sub error   { return $_[0]->_say( 'error',   $_[1] ) }
sub fatal   { return $_[0]->_say( 'fatal',   $_[1] ) }
*warn = \&warning;

1;
