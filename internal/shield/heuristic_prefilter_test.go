package shield

import (
	"bytes"
	"io/fs"
	"math/rand"
	"path/filepath"
	"regexp"
	"testing"

	"os"
)

// The literal check must never hide a match of the full rule.
func TestPrefilterNeverHidesAMatch(t *testing.T) {
	frag := []string{"eval", "ASSERT", "(", ")", " ", "\n", "@", "base64_decode", "GzInflate", "str_rot13", "strrev", "hex2bin", "$_GET", "$_POST[x]", "$_REQUEST['c']",
		"$_COOKIE", "$x = ", "$x", "system", "Exec", "shell_exec", "`", "preg_replace", "'/.*/e'", ",", ";", "chr(65).", "CHR ( 65 ) . ", "create_function", "abc", "<?php ", "\xff\xc3"}
	rnd := rand.New(rand.NewSource(1))
	hits := map[string]int{}
	try := func(d []byte, name string) {
		ft, low := DetectType(head(d), name), asciiLower(d)
		for _, r := range HeuristicRules {
			if r.Match(d, name, ft) {
				hits[r.ID]++
				if !r.possible(low) {
					t.Fatalf("%s matches %q but the literal check hides it", r.ID, d)
				}
			}
		}
	}
	for i := 0; i < 60000; i++ {
		var b bytes.Buffer
		for n := 2 + rnd.Intn(14); n > 0; n-- {
			b.WriteString(frag[rnd.Intn(len(frag))])
		}
		try(b.Bytes(), "x.php")
	}
	for _, s := range []string{"<?php eval(base64_decode('x'));", "gzinflate(base64_decode($x))", "Assert($_GET['a'])", "preg_replace('/x/e', $a, $b)", "system($_GET['c'])",
		"$v = $_POST['c']; system($v)", "$_GET['f']($x)", "$o = `ls $_GET[x]`", "chr(1).chr(2).chr(3).chr(4).chr(5).chr(6).chr(7).chr(8)."} {
		try([]byte(s), "x.php")
	}
	for _, r := range HeuristicRules {
		if len(r.Any) > 0 && hits[r.ID] == 0 {
			t.Errorf("%s was never exercised", r.ID)
		}
	}
	_ = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if b, err := os.ReadFile(p); err == nil {
				try(b, p)
			}
		}
		return nil
	})
}

func TestBase64RunsLikeRegexp(t *testing.T) {
	re := regexp.MustCompile(`[A-Za-z0-9+/]{256,}={0,2}`)
	rnd := rand.New(rand.NewSource(2))
	for i := 0; i < 400; i++ {
		var b bytes.Buffer
		for n := rnd.Intn(6); n >= 0; n-- {
			b.Write(bytes.Repeat([]byte{"aZ9+/"[rnd.Intn(5)]}, 250+rnd.Intn(12)))
			b.WriteString([]string{"", "=", "==", "===", " ", "\n-"}[rnd.Intn(6)])
		}
		got, want := base64Runs(b.Bytes(), 3), re.FindAll(b.Bytes(), 3)
		if len(got) != len(want) {
			t.Fatalf("%d runs, want %d in %q", len(got), len(want), b.Bytes())
		}
		for j := range got {
			if !bytes.Equal(got[j], want[j]) {
				t.Fatalf("run %d differs", j)
			}
		}
	}
}
