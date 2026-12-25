# Installed by "xpanel compat on". The top and the end of a page of a plugin.
# The panel shows its own frame around; the page has none.
package Whostmgr::HTMLInterface;
use strict;
use warnings;
use Cpanel::Encoder::Tiny ();

# an address of this server is behind the session token
sub _url {
    my $u = shift // '';
    $u = ( $ENV{cp_security_token} // '' ) . $u if $u =~ m{^/(?!/|cpsess)};
    return Cpanel::Encoder::Tiny::safe_html_encode_str($u);
}

sub defheader {
    my $title = Cpanel::Encoder::Tiny::safe_html_encode_str( $_[0] // '' );
    print "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>$title</title>\n",
      "<style>body { font: 13px/1.5 \"Open Sans\", \"Helvetica Neue\", Arial, sans-serif; color: #333; background: #fff; margin: 0; padding: 0 15px; }</style>\n",
      "</head>\n<body>\n<div id=\"pageheader\"><h1>$title</h1></div>\n";
    return;
}
sub simpleheader { return defheader(@_) }
sub deffooter    { print "</body>\n</html>\n"; return }
sub load_css     { print '<link rel="stylesheet" href="', _url($_), "\">\n" for ref $_[0] ? @{ $_[0] } : $_[0]; return }
sub load_js      { print '<script src="', _url($_), "\"></script>\n" for ref $_[0] ? @{ $_[0] } : $_[0]; return }

1;
