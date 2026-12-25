# Installed by "xpanel compat on".
package Whostmgr::Mysql::Upgrade;
use strict;
use warnings;

# The panel reads the version from the server that is installed, so there is
# nothing to choose here: its list of settings is written anew.
sub set_mysql_version {
    return system( '/usr/local/cpanel/bin/whmapi1', 'sync_files' ) == 0 ? 1 : 0;
}

1;
