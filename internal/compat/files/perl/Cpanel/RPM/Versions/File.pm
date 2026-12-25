# Installed by "xpanel compat on". Tells where a package that is installed can be downloaded.
# Packages come from the repositories of the system, so dnf is asked.
package Cpanel::RPM::Versions::File;
use strict;
use warnings;
use POSIX ();

sub new { my ( $c, $o ) = @_; return bless { %{ $o || {} } }, $c }

# url(NAME, VERSION-RELEASE) is the address, or "" when no repository has it any more.
sub url {
    my ( $s, $name, $version ) = @_;
    return '' if grep { !defined || !/^[A-Za-z0-9][\w.+~:^-]*\z/ } $name, $version;
    my $arch = ( POSIX::uname() )[4];
    for my $cache ( ['-C'], [] ) {    # the lists on this server first, that is quicker
        for my $a ( $arch, 'noarch' ) {
            open my $h, '-|', 'dnf', '-q', @$cache, '--disableexcludes=all', 'repoquery', '--location', "$name-$version.$a" or return '';
            my @l = grep { m{^(?:https?|file)://\S+\.rpm\z} } map { s/\s+\z//r } <$h>;
            close $h;
            return $l[0] if @l;
        }
    }
    return '';
}

1;
