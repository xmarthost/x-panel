# Installed by "xpanel compat on". Files and folders that are removed at the end.
package Cpanel::TempFile;
use strict;
use warnings;
use File::Temp ();

sub new { return bless { keep => [] }, shift }

sub file {
    my $s = shift;
    my $f = File::Temp->new( 'xpanel-XXXXXXXX', TMPDIR => 1 );
    push @{ $s->{keep} }, $f;
    return wantarray ? ( "$f", $f ) : "$f";
}

sub dir {
    my $s = shift;
    my $d = File::Temp->newdir( 'xpanel-XXXXXXXX', TMPDIR => 1 );
    push @{ $s->{keep} }, $d;
    return "$d";
}

1;
