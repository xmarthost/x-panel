// SPDX-License-Identifier: Apache-2.0

package auth

import "testing"

// Vectors made with OpenSSL and the public SHA-crypt specification.
func TestCrypt(t *testing.T) {
	for _, x := range []struct{ hash, pw string }{
		{"$6$saltstring$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjl/O817G3uBnIFNjnQJuesI68u4OTLiBFdcbYEdFCoEOfaS35inz1", "Hello world!"},
		{"$5$saltstring$5B8vYYiY.CVt1RlTTf8KbXBH3hsxY/GNooZaBBGWEc5", "Hello world!"},
		{"$5$abc$o6M/j4Jn6Pb8coK0.4gZ3aKxrbxx8vte0394kppgI6.", "p"},
		{"$6$rounds=1400$anotherlongsaltstring$POfYwTEok97VWcjxIiSOjiykti.o/pQs.wPvMxQ6Fm7I6IoYN3CmLs66x9t0oSwbtEW7o7UmJEiDwGqd8p4ur1", "a very much longer text to encrypt.  This one even stretches over morethan one line."},
	} {
		if !CheckPassword(x.hash, x.pw) {
			t.Errorf("%s refused", x.hash[:16])
		}
		if CheckPassword(x.hash, x.pw+"x") {
			t.Errorf("%s: wrong password accepted", x.hash[:16])
		}
	}
	for _, h := range []string{"", "$6$a$b", "$1$abc$def", "$6$rounds=999999999$abc$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjlO/O817G3uBnIFNjnQJuesI68OTLiBFdcbYEdFCoEOfaS35inz1", "*"} {
		if CheckPassword(h, "Hello world!") || IsCrypt(h) {
			t.Errorf("%q accepted", h)
		}
	}
}
