package distro

import (
	"slices"
	"testing"
)

func TestAltPHP(t *testing.T) {
	l := &Layout{Family: RHEL, DefaultPHP: "8.3"}
	l.UseEA4("8.3")
	p := l.PHPFor("alt-7.4")
	if p.Unit != "alt-php74-fpm" || p.PoolDir != "/opt/alt/php74/etc/php-fpm.d" || p.Socket("u") != "/opt/alt/php74/var/run/xpanel-u.sock" || p.LSPHP != "/opt/alt/php74/usr/bin/lsphp" {
		t.Fatalf("%+v", p)
	}
	if n := EAName("alt-7.4"); n != "alt-php74" || PHPVersionOf(n) != "alt-7.4" || PHPVersionOf("ea-php83") != "8.3" || PHPVersionOf("ea-php8") != "" {
		t.Fatal(n)
	}
	if !slices.Contains(AllPHP, "alt-5.2") || !slices.Contains(AllPHP, "7.4") || slices.Contains(AllPHP, "5.2") || slices.Contains(KnownPHP, "7.4") {
		t.Fatal(AllPHP)
	}
}
