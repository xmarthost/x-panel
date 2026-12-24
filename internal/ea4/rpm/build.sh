#!/bin/sh
# Builds the package on AlmaLinux 9 (needs rpm-build): build.sh OUTPUT-DIR
set -eu
here=$(cd "$(dirname "$0")" && pwd); tmp=$(mktemp -d)
rpmbuild -bb --define "_topdir $tmp" --define "_binary_payload w9.gzdio" --define "dist %{nil}" "$here/xpanel-ea4-config.spec" >/dev/null
cp "$tmp"/RPMS/noarch/xpanel-ea4-config-*.noarch.rpm "$1/xpanel-ea4-config.rpm"
rm -rf "$tmp"
