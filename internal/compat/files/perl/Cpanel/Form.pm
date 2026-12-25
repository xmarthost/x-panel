# Installed by "xpanel compat on". The values of a request. The body can be
# read once only: a second call gives what is in the address.
package Cpanel::Form;
use strict;
use warnings;
use File::Temp ();

our $dir;

sub _add {
    my ( $f, $k, $v ) = @_;
    if ( exists $f->{$k} ) {    # more than one value: name, name-1, name-2 ...
        my $n = 1;
        $n++ while exists $f->{"$k-$n"};
        $k = "$k-$n";
    }
    $f->{$k} = $v;
    return;
}

sub _pairs {
    my ( $f, $s ) = @_;
    for ( split /[&;]/, $s ) {
        my ( $k, $v ) = map { my $x = $_ // ''; $x =~ tr/+/ /; $x =~ s/%([0-9A-Fa-f]{2})/chr hex $1/ge; $x } ( split /=/, $_, 2 )[ 0, 1 ];
        _add( $f, $k, $v ) if length $k;
    }
    return;
}

# parts of a form with files. A file is written to a folder that is removed
# at the end: file-NAME is where it is, file-NAME-key the name of the field.
sub _parts {
    my ( $f, $b, $mark ) = @_;
    for ( split /(?:^|\r\n)--\Q$mark\E(?:--)?(?:\r\n|\z)/, $b ) {
        my ( $h, $v ) = split /\r\n\r\n/, $_, 2;
        next if !defined $v || $h !~ /\bname="([^"]*)"/i;
        my $k = $1;
        if ( $h !~ /\bfilename="([^"]*)"/i ) { _add( $f, $k, $v ); next }
        my $n = $1;
        next if $n eq '';
        $n =~ s{.*[/\\]}{};
        $dir ||= File::Temp->newdir( 'xpanel-form-XXXXXXXX', TMPDIR => 1 );
        my ( $h2, $path );
        do { $path = "$dir/Cpanel_Form_file.upload." . join '', map { ( 'a' .. 'z', 0 .. 9 )[ rand 36 ] } 1 .. 10 } while -e $path;
        open $h2, '>', $path or die "$path: $!\n";
        binmode $h2;
        print {$h2} $v;
        close $h2;
        $f->{"file-$n"} = $path;
        $f->{"file-$n-key"} = $k;
    }
    return;
}

sub parseform {
    my $both = $_[3];
    my ( %f, $rest );
    _pairs( \%f, $ENV{QUERY_STRING} // '' );
    if ( ( $ENV{REQUEST_METHOD} // '' ) eq 'POST' ) {
        my $b = '';
        my $left = $ENV{CONTENT_LENGTH} || 0;
        binmode STDIN;
        while ( $left > 0 ) {
            my $n = read STDIN, $b, $left, length $b;
            last if !$n;
            $left -= $n;
        }
        my $t = $ENV{CONTENT_TYPE} // '';
        if ( $t =~ m{^multipart/form-data\b.*?boundary="?([^";,]+)}i ) { _parts( \%f, $b, $1 ) }
        elsif ( $t eq '' || $t =~ m{^application/x-www-form-urlencoded}i ) { _pairs( \%f, $b ) }
        else                                                              { $rest = $b }
    }
    return ( \%f, $rest // '' ) if $both;
    return wantarray ? %f : \%f;
}

1;
