# Installed by "xpanel compat on". Runs a command and gives back what it writes.
package Cpanel::SafeRun::Simple;
use strict;
use warnings;
use Cpanel::SafeRun::Errors ();

sub saferun { return Cpanel::SafeRun::Errors::saferunnoerror(@_) }

1;
