#!/usr/bin/perl
# Installed by "xpanel compat on". Runs, as the account, what plugins bring
# for accounts: a module with functions (Cpanel::API::*) or a page written for
# the Template Toolkit. The packages below are our own answers to the few
# functions such modules use; nothing here has more rights than the account.
use strict;
use warnings;
no warnings 'once';
use JSON::PP ();

our %off;
my $base = '/usr/local/cpanel';

BEGIN {
    $INC{"Cpanel$_.pm"} = __FILE__ for '', qw(/API /Locale /Logger /Wrap /Wrap/Config /JSON/XS /JSON);
}

sub hasfeature { my $f = shift; return defined $f && !$off{$f} ? 1 : 0 }

package Cpanel;
our ( %CPDATA, %FEATURES, $user, $homedir );
sub hasfeature { return main::hasfeature(@_) }

package Cpanel::Locale;
sub get_handle { return bless {}, shift }
sub maketext { my ( undef, $s, @a ) = @_; $s =~ s/\[_(\d+)\]/$a[ $1 - 1 ] \/\/ ''/ge; return $s }

package Cpanel::Logger;
sub new { return bless {}, shift }
{
    no strict 'refs';
    for my $l (qw(info warn error debug notice die panic)) {
        *$l = sub { print STDERR "$l: $_[1]\n"; CORE::die("$_[1]\n") if $l eq 'die' || $l eq 'panic'; return 1 };
    }
}

package Cpanel::JSON::XS;
sub import { no strict 'refs'; my $to = caller; *{"${to}::$_"} = \&$_ for qw(decode_json encode_json) }
sub decode_json { return JSON::PP::decode_json(shift) }
sub encode_json { return JSON::PP::encode_json(shift) }
sub new         { return JSON::PP->new }

package Cpanel::JSON;
sub Load { return JSON::PP->new->allow_nonref->decode(shift) }
sub Dump { return JSON::PP->new->allow_nonref->canonical->encode(shift) }

package Cpanel::Wrap::Config;
sub safe_hashref_of_allowed_env { return { map { $_ => $ENV{$_} } grep { defined $ENV{$_} } qw(REMOTE_ADDR HTTP_HOST HTTP_USER_AGENT) } }

package Cpanel::Wrap;

# The part of a plugin that needs root is started by the panel, for the
# account it sees on the other side of the connection.
sub send_cpwrapd_request {
    my %o = @_;
    my $data = $o{data};
    $data = JSON::PP->new->canonical->encode($data) if ref $data;
    my $fail = sub { return { status => 0, error => 1, statusmsg => shift, exit_code => 1, data => '' } };
    require IO::Socket::UNIX;
    my $s = IO::Socket::UNIX->new( Peer => '/run/xpanel-compat/api.sock' ) or return $fail->('The panel does not answer.');
    my $b = JSON::PP->new->latin1->encode( { api => 'wrap', module => "$o{namespace}/$o{module}", func => "$o{function}", args => { data => [ defined $data ? "$data" : '' ] } } );
    print $s "POST / HTTP/1.0\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: " . length($b) . "\r\n\r\n$b";
    my $r = do { local $/; <$s> };
    my $d = eval { JSON::PP->new->utf8->decode( ( split /\r\n\r\n/, $r // '', 2 )[1] ) };
    return $fail->('The answer of the panel cannot be read.') if ref $d ne 'HASH';
    return $fail->( ref $d->{error} ? 'error' : $d->{error} ) if $d->{error};
    return { status => 1, error => 0, statusmsg => '', exit_code => 0, data => $d->{data} };
}

package XPanel::Args;
sub get { my ( $s, @k ) = @_; my @v = map { ( $s->{$_} || [] )->[0] } @k; return wantarray ? @v : $v[0] }
sub get_length_required { my ( $s, $k ) = @_; my $v = $s->get($k); die "The parameter \"$k\" is required.\n" if !length( $v // '' ); return $v }
*get_required = \&get_length_required;
sub exists       { return exists $_[0]{ $_[1] } }
sub get_multiple { return @{ $_[0]{ $_[1] } || [] } }
sub keys         { return CORE::keys %{ $_[0] } }

package XPanel::Result;
sub data { my $s = shift; $s->{data} = shift if @_; return $s->{data} }
sub status { my $s = shift; $s->{status} = shift if @_; return $s->{status} }
sub error   { my $s = shift; push @{ $s->{errors} },   Cpanel::Locale->maketext(@_); return 1 }
sub message { my $s = shift; push @{ $s->{messages} }, Cpanel::Locale->maketext(@_); return 1 }
sub warning { my $s = shift; push @{ $s->{warnings} }, Cpanel::Locale->maketext(@_); return 1 }
sub metadata { my ( $s, $k, $v ) = @_; $s->{metadata}{$k} = $v; return 1 }
*raw_error   = \&error;
*raw_message = \&message;
*raw_warning = \&warning;

package XPanel::Page;

# CPANEL.feature('x'), CPANEL.ENV.item('x') and CPANEL.CPVAR in pages
sub feature               { return main::hasfeature( $_[1] ) }
sub is_debug_mode_enabled { return 0 }
sub ENV                   { return $_[0]{ENV} }
sub CPVAR                 { return $_[0]{CPVAR} }
sub CPDATA                { return $_[0]{CPDATA} }

package XPanel::Env;
sub item { return $ENV{ $_[1] } }

package XPanel::Api2;

# "USE Api2" in pages
BEGIN { $INC{'XPanel/Api2.pm'} = __FILE__ }
sub load { return __PACKAGE__ }
sub new  { return bless {}, __PACKAGE__ }

# Api2.exec('Module', 'function', {...}) in pages: the function of a plugin
# itself, else the panel's own.
sub exec {
    my ( undef, $m, $f, $a ) = @_;
    return [] if $m !~ /^[A-Za-z][A-Za-z0-9_]{0,60}\z/ || $f !~ /^[A-Za-z][A-Za-z0-9_]{0,80}\z/;
    if ( -f "$base/Cpanel/$m.pm" ) {
        my @r = eval {
            require Cpanel::LoadFile;    # modules use these without asking for them
            require Cpanel::PwCache;
            require "Cpanel/$m.pm";
            my $spec = "Cpanel::$m"->can('api2') ? "Cpanel::$m"->can('api2')->($f) : undef;
            my $do = "Cpanel::$m"->can( ref $spec eq 'HASH' && $spec->{func} ? $spec->{func} : "api2_$f" ) or die "no function ${m}::$f\n";
            $do->( %{ $a || {} } );
        };
        print STDERR $@ if $@;
        return @r == 1 && ref $r[0] eq 'ARRAY' ? $r[0] : \@r;
    }
    my $d = main::tool( 'cpapi2', $m, $f, $a );
    return $d->{cpanelresult}{data} || [];
}

package main;

# tool asks the panel with one of its commands.
sub tool {
    my ( $t, $m, $f, $a ) = @_;
    my @a = map { my $v = $a->{$_} // ''; $v =~ s/([^A-Za-z0-9_.\/-])/sprintf '%%%02X', ord $1/ge; "$_=$v" } sort keys %{ $a || {} };
    open my $h, '-|', "$base/bin/$t", '--output=json', $m, $f, @a or return {};
    my $d = eval { JSON::PP->new->utf8->decode( do { local $/; <$h> } // '' ) };
    return ref $d eq 'HASH' ? $d : {};
}

# execute('Module', 'function', {...}) in pages
sub page_uapi {
    my ( $m, $f, $a ) = @_;
    return { status => 1, data => { locale => 'en', name => 'English', direction => 'ltr', encoding => 'utf-8' } } if $m eq 'Locale' && $f eq 'get_attributes';
    return tool( 'uapi', $m, $f, $a )->{result} || { status => 0, errors => ['The panel does not answer.'] };
}

# page_url is the address of a file of the theme or of a shared folder.
sub page_url {
    my $u = shift // '';
    return $u if $u =~ m{^(?:[a-z]+:)?//}i;
    return ( $ENV{cp_security_token} || '' ) . ( $u =~ m{^/3rdparty/} ? $u : "/frontend/jupiter/$u" ) =~ s{(?<!:)//+}{/}gr;
}

my ( $what, $name, $func ) = @ARGV;
$Cpanel::user = $ENV{USER} || ( getpwuid $< )[0];
$Cpanel::homedir = $ENV{HOME};
$off{$_} = 1 for split /,/, $ENV{XPANEL_OFF} || '';

if ( $what eq 'page' ) {
    require Template;
    require Template::Plugin;
    my $out = '';
    my $t = Template->new( ABSOLUTE => 1, ENCODING => 'utf8', INCLUDE_PATH => [ "$base/base/frontend/jupiter", $name =~ s{/[^/]*\z}{}r ], PLUGIN_BASE => 'Cpanel::Template::Plugin', PLUGINS => { Api2 => 'XPanel::Api2' } );
    my %data;
    if ( open my $h, '<', "/var/cpanel/users/$Cpanel::user" ) {
        while (<$h>) { chomp; $data{$1} = $2 if /^([A-Z0-9_]+)=(.*)/ }
        $data{DOMAIN} = $data{DNS};
    }
    %Cpanel::CPDATA = %data;
    my $page = bless { ENV => bless( {%ENV}, 'XPanel::Env' ), CPVAR => {}, CPDATA => \%data }, 'XPanel::Page';
    $| = 1;
    $t->process( $name, { CPANEL => $page, locale => bless( {}, 'Cpanel::Locale' ), Api2 => bless( {}, 'XPanel::Api2' ), execute => \&page_uapi, theme_magic_url => \&page_url }, \$out ) or do { print STDERR $t->error() . "\n"; exit 1 };
    utf8::encode($out) if utf8::is_utf8($out);
    print "Content-Type: text/html; charset=utf-8\r\n\r\n$out";
    exit;
}

die "module\n" if $what ne 'call' || $name !~ /^[A-Za-z][A-Za-z0-9_]{0,60}\z/ || $func !~ /^[A-Za-z][A-Za-z0-9_]{0,80}\z/;
my $args = bless JSON::PP::decode_json( do { local $/; <STDIN> } || '{}' ), 'XPanel::Args';
open my $answer, '>&', \*STDOUT or die "$!\n";    # what the module prints does not disturb the answer
open STDOUT, '>&', \*STDERR or die "$!\n";
my $res = bless { data => undef, errors => [], messages => [], warnings => [], metadata => {} }, 'XPanel::Result';
my $ok = eval {
    require "Cpanel/API/$name.pm";
    my $f = "Cpanel::API::$name"->can($func) or die "The function \"${name}::$func\" does not exist on this server.\n";
    $f->( $args, $res );
};
if ( my $e = $@ ) {
    chomp $e;
    print STDERR "$e\n";
    push @{ $res->{errors} }, $e if !@{ $res->{errors} };
    $ok = 0;
}
$ok = $res->{status} if defined $res->{status};
$res->{status} = $ok ? 1 : 0;
print $answer JSON::PP->new->ascii->allow_blessed->allow_nonref->canonical->encode( {%$res} );
