# Installed by "xpanel compat on". For the pages of plugins that are opened by
# an account. They run as this account; the panel shows its own frame around.
package Cpanel::LiveAPI;
use strict;
use warnings;
use Cpanel::JSON            ();
use Cpanel::Encoder::Tiny   ();
use Cpanel::SafeRun::Errors ();

sub new { return bless {}, shift }
sub end { return 1 }

sub header {
    my ( undef, $title ) = @_;
    $title = Cpanel::Encoder::Tiny::safe_html_encode_str( $title // '' );
    return "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>$title</title>\n"
      . "<style>body { font: 13px/1.5 \"Open Sans\", \"Helvetica Neue\", Arial, sans-serif; color: #333; background: #fff; margin: 0; padding: 0 15px; }</style>\n</head>\n<body>\n";
}
sub footer { return "</body>\n</html>\n" }

sub _call {
    my ( $tool, $m, $f, $a ) = @_;
    my @a = ref $a eq 'HASH' ? map { my $v = $a->{$_} // ''; $v =~ s/([^A-Za-z0-9_.\/-])/sprintf '%%%02X', ord $1/ge; "$_=$v" } sort keys %$a : ();
    my $r = eval { Cpanel::JSON::Load( scalar Cpanel::SafeRun::Errors::saferunnoerror( "/usr/local/cpanel/bin/$tool", '--output=json', $m, $f, @a ) ) };
    return ref $r eq 'HASH' ? $r : {};
}
sub uapi { my ( undef, @a ) = @_; my $r = _call( 'uapi',   @a ); return { cpanelresult => { %$r, result => $r->{result} } } }
sub api2 { my ( undef, @a ) = @_; return _call( 'cpapi2', @a ) }

1;
