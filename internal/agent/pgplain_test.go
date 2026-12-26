// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"strings"
	"testing"
)

func TestPGPlainSQL(t *testing.T) {
	in := "SET statement_timeout = 0;\nSET transaction_timeout = 0;\n\\restrict abc\nDROP DATABASE x;\nCREATE DATABASE x;\nALTER DATABASE x OWNER TO \"a\";\n\\connect x\n" +
		"CREATE TABLE public.t (\n    a integer\n);\nALTER TABLE public.t OWNER TO x;\nCOPY public.t (a) FROM stdin;\n\\.\nCOPY public.t (a) FROM '$$PATH$$/3310.dat';\n" +
		"ALTER TABLE ONLY public.t ADD CONSTRAINT p PRIMARY KEY (a);\nGRANT ALL ON TABLE public.t TO y;\nCOPY public.t FROM '$$PATH$$/../../etc/passwd';\n"
	var b strings.Builder
	if err := pgPlainSQL(strings.NewReader(in), &b, "/tmp/d"); err != nil {
		t.Fatal(err)
	}
	want := "SET statement_timeout = 0;\nCREATE TABLE public.t (\n    a integer\n);\n\\copy public.t (a) FROM '/tmp/d/3310.dat'\nALTER TABLE ONLY public.t ADD CONSTRAINT p PRIMARY KEY (a);\nCOPY public.t FROM '$$PATH$$/../../etc/passwd';\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
