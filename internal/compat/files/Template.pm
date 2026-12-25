# Installed by "xpanel compat on". Shows a page of a plugin that is written for
# the Template Toolkit. The frame of the page is xPanel's own.
package Cpanel::Template;
use strict;
use warnings;

# the packages below are in this file, not in files of their own
$INC{"Cpanel/Template/$_.pm"} = __FILE__ for qw(XPanelFiles XPanelJSON);

my $root = '/usr/local/cpanel/whostmgr/docroot';

sub process_template {
    my ( $service, $in ) = @_;
    my $out = '';
    my $ok  = eval {
        require Template;
        my $t = Template->new(
            INCLUDE_PATH => "$root/templates",
            ENCODING     => 'utf8',
            PLUGINS      => { Whostmgr => 'Cpanel::Template::XPanelFiles', JSON => 'Cpanel::Template::XPanelJSON' },
        ) or die Template->error() . "\n";
        my %v = ( locale => bless( {}, 'Cpanel::Template::XPanelLocale' ), %{ $in->{data} || {} } );
        $t->process( $in->{template_file}, { cp_security_token => $ENV{cp_security_token} || '', %$in, %v }, \$out ) or die $t->error() . "\n";
        1;
    };
    if ( !$ok ) {
        my $e = $@ || 'unknown error';
        $e = 'perl-Template-Toolkit is not installed. Run: dnf install perl-Template-Toolkit' if $e =~ /Can't locate Template\.pm/;
        $e =~ s/([&<>])/'&#' . ord($1) . ';'/ge;
        $out = "<p>This page of the plugin could not be shown: $e</p>\n";
    }
    utf8::encode($out) if utf8::is_utf8($out);
    return $ok ? ( 1, \$out ) : ( 0, $out ) if !$in->{print};
    print $out;
    return $ok ? 1 : 0;
}

package Cpanel::Template::XPanelLocale;

sub get_html_dir_attr { return 'ltr' }
sub get_language_tag  { return 'en' }
sub get_language_tag_character_orientation { return 'left-to-right' }

# maketext fills [_1], [_2] ... and leaves the rest of the text as it is.
sub maketext {
    my ( undef, $s, @a ) = @_;
    $s =~ s/\[_(\d+)\]/$a[ $1 - 1 ] \/\/ ''/ge;
    return $s;
}

package Cpanel::Template::XPanelFiles;

sub load { return shift }
sub new  { return bless {}, shift }

# find_file_url gives the address back when the file is there.
sub find_file_url {
    my ( undef, $u ) = @_;
    return defined $u && $u =~ m{^/cgi/} && $u !~ m{\.\.} && -f $root . $u ? $u : '';
}

package Cpanel::Template::XPanelJSON;

sub load { return shift }

sub new {
    my ( $class, $context ) = @_;
    require JSON::PP;
    my $j = JSON::PP->new->allow_nonref->canonical;
    my $f = sub { ( my $s = $j->encode( ref $_[0] eq 'ARRAY' && @_ > 1 ? [@_] : $_[0] ) ) =~ s{</}{<\\/}g; return $s };
    $context->define_vmethod( $_ => json => $f ) for qw(hash list scalar);
    return bless { j => $j }, $class;
}
sub json { my ( $self, $v ) = @_; return $self->{j}->encode($v) }

1;
