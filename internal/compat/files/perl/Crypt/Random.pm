# Installed by "xpanel compat on". Random numbers from the kernel.
package Crypt::Random;
use strict;
use warnings;
use Exporter 'import';
our @EXPORT_OK = qw(makerandom makerandom_octet);

sub makerandom_octet {
    my %o = @_;
    open my $f, '<:raw', '/dev/urandom' or die "/dev/urandom: $!\n";
    read( $f, my $b, $o{Length} || 16 ) or die "/dev/urandom: $!\n";
    return $b;
}

# a decimal number of the wanted size in bits
sub makerandom {
    my %o = @_;
    require Math::BigInt;
    my $bits = $o{Size} || 128;
    my $n = Math::BigInt->new( '0x' . unpack 'H*', makerandom_octet( Length => int( ( $bits + 7 ) / 8 ) ) );
    $n->bmod( Math::BigInt->new(2)->bpow($bits) );
    return "$n";
}

1;
