# Installed by "xpanel compat on".
package Cpanel::LoadModule;
use strict;
use warnings;

sub load_perl_module {
    my $m = shift // '';
    die "The name of the module is not valid.\n" if $m !~ /^[A-Za-z_]\w*(?:::\w+)*\z/;
    ( my $f = "$m.pm" ) =~ s{::}{/}g;
    require $f;
    return $m;
}

sub module_is_loaded { ( my $f = "$_[0].pm" ) =~ s{::}{/}g; return $INC{$f} ? 1 : 0 }

1;
