package shield

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"
)

func tgz(t *testing.T, fill func(tw *tar.Writer)) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	fill(tw)
	if tw.Close() != nil || gz.Close() != nil {
		t.Fatal("tar")
	}
	return b.Bytes()
}

func add(tw *tar.Writer, name string, body []byte) {
	_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
}

// The backup of a real home: "./" first, links, many files, a large video.
func TestScanSiteBackup(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, 40<<20)
	_, _ = rand.Read(big)
	site := func(extra func(tw *tar.Writer)) []byte {
		return tgz(t, func(tw *tar.Writer) {
			_ = tw.WriteHeader(&tar.Header{Name: "./", Mode: 0o755, Typeflag: tar.TypeDir})
			_ = tw.WriteHeader(&tar.Header{Name: "./www", Linkname: "public_html", Typeflag: tar.TypeSymlink})
			for i := range 12000 {
				add(tw, fmt.Sprintf("./public_html/f%d.txt", i), []byte("x"))
			}
			add(tw, "./public_html/video.mp4", big)
			extra(tw)
		})
	}
	r, err := NewScanner().Scan(context.Background(), write(t, dir, "home.tar.gz", site(func(*tar.Writer) {})))
	if err != nil || r.Outcome != OutClean {
		t.Fatalf("clean backup: %+v %v", r.Detections, err)
	}
	r, _ = NewScanner().Scan(context.Background(), write(t, dir, "bad.tar.gz", site(func(tw *tar.Writer) {
		add(tw, "./public_html/last.php", []byte(webshells["filesman"].body))
	})))
	if r.Outcome != OutInfected {
		t.Fatalf("malware after many files: %+v", r)
	}
	r, _ = NewScanner().Scan(context.Background(), write(t, dir, "slip.tar.gz", tgz(t, func(tw *tar.Writer) { add(tw, "../x.php", []byte("x")) })))
	if r.Outcome != OutSuspicious || r.Decision.Action != ActBlock {
		t.Fatalf("path outside: %+v", r)
	}
	lim := ScanArchiveLimits()
	lim.MinRatioBase = 1 << 20
	bomb := write(t, dir, "bomb.tar.gz", tgz(t, func(tw *tar.Writer) { add(tw, "z", make([]byte, 60<<20)) }))
	if err := VisitArchive(bomb, lim, func(ArchiveEntry, []byte) error { return nil }); !errors.Is(err, ErrArchiveBomb) {
		t.Fatalf("bomb: %v", err)
	}
}
