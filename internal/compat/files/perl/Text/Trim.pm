# Installed by "xpanel compat on". Removes the spaces around a text.
package Text::Trim;
use strict;
use warnings;
use Exporter 'import';
our @EXPORT    = qw(trim ltrim rtrim);
our @EXPORT_OK = @EXPORT;

sub _do {
    my ( $f, @a ) = @_;
    if ( !@a ) { $f->($_) if defined; return $_ }
    for (@a) { $f->($_) if defined }
    return wantarray ? @a : @a == 1 ? $a[0] : join '', @a;
}
sub trim  { return _do( sub { $_[0] =~ s/\A\s+//; $_[0] =~ s/\s+\z// }, @_ ) }
sub ltrim { return _do( sub { $_[0] =~ s/\A\s+// }, @_ ) }
sub rtrim { return _do( sub { $_[0] =~ s/\s+\z// }, @_ ) }

1;
