# Installed by "xpanel compat on". Marks a text that can be translated.
package Cpanel::CPAN::Locale::Maketext::Utils::MarkPhrase;
use strict;
use warnings;

sub import {
    no strict 'refs';
    my $to = caller;
    *{"${to}::translatable"} = \&translatable;
    return;
}
sub translatable { return $_[0] }

1;
