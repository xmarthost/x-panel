# Installed by "xpanel compat on". Texts stay in English; [_1] is filled in.
package Cpanel::Locale;
use strict;
use warnings;

sub get_handle { return bless {}, shift }

sub maketext {
    my ( undef, $s, @a ) = @_;
    $s =~ s/\[_(\d+)\]/$a[ $1 - 1 ] \/\/ ''/ge;
    return $s;
}
*makevar = \&maketext;

sub lextext { my @a = @_; return $a[-1] }
sub get_language_tag { return 'en' }

1;
