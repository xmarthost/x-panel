# Installed by "xpanel compat on". Makes text safe inside of HTML.
package Cpanel::Encoder::Tiny;
use strict;
use warnings;

my %to = ( '&' => '&amp;', '<' => '&lt;', '>' => '&gt;', '"' => '&quot;', "'" => '&#39;' );
my %from = ( reverse(%to), '&#39;' => "'" );

sub safe_html_encode_str { my $s = join '', map { $_ // '' } @_; $s =~ s/([&<>"'])/$to{$1}/g; return $s }
sub angle_bracket_encode { my $s = shift // ''; $s =~ s/([<>])/$to{$1}/g; return $s }
sub safe_html_decode_str { my $s = shift // ''; $s =~ s/(&(?:amp|lt|gt|quot|#39);)/$from{$1}/g; return $s }

1;
