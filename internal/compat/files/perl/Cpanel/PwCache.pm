# Installed by "xpanel compat on".
package Cpanel::PwCache;
use strict;
use warnings;

sub getpwnam    { return CORE::getpwnam( $_[0] ) }
sub getpwuid    { return CORE::getpwuid( $_[0] ) }
sub getusername { return scalar CORE::getpwuid( @_ && defined $_[0] ? $_[0] : $> ) }
sub gethomedir  { return ( @_ && defined $_[0] ? ( $_[0] =~ /^\d+\z/ ? CORE::getpwuid( $_[0] ) : CORE::getpwnam( $_[0] ) ) : CORE::getpwuid($>) )[7] }

1;
