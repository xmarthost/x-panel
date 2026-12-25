# Installed by "xpanel compat on". Loading it takes relative folders out of the search path.
package Cpanel::CleanINC;
use strict;
use warnings;

BEGIN { @INC = grep { ref || m{^/} } @INC }

1;
