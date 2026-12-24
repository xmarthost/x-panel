package shield

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Looking for malware inside an uploaded archive. The backup of a real site has
// tens of thousands of files, links and large media, none of which is a sign of
// malware, so they do not reject it here as they do in WalkArchive. Unpacking is
// guarded separately: fileops writes through os.Root as the account and leaves
// links out. Still rejected: paths that leave the folder, decompression bombs,
// deep nesting and archives that cannot be read.

// ScanArchiveLimits: MaxEntry is the largest member whose content is examined.
func ScanArchiveLimits() ArchiveLimits {
	return ArchiveLimits{MaxTotal: 32 << 30, MaxEntry: 32 << 20, MaxRatio: 200, MaxEntries: 1000000, MaxDepth: 3, MinRatioBase: 256 << 20}
}

// VisitArchive hands every regular member up to MaxEntry bytes to fn, nested
// archives included. It reads the archive as a stream.
func VisitArchive(p string, lim ArchiveLimits, fn func(e ArchiveEntry, data []byte) error) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%w: not a regular file", ErrArchiveFormat)
	}
	v := &visitor{walker{lim: lim, compressed: st.Size(), fn: fn}}
	return v.visit(f, st.Size(), "", 1)
}

type visitor struct{ walker }

type readerAt interface {
	io.Reader
	io.ReaderAt
}

func (v *visitor) visit(r readerAt, size int64, prefix string, depth int) error {
	if v.lim.MaxDepth > 0 && depth > v.lim.MaxDepth {
		return ErrArchiveDepth
	}
	hd := make([]byte, 1024)
	n, err := r.ReadAt(hd, 0)
	if err != nil && err != io.EOF {
		return err
	}
	switch DetectType(hd[:n], prefix).Kind {
	case "zip":
		return v.zip(r, size, prefix, depth)
	case "gzip":
		zr, err := gzip.NewReader(r)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrArchiveFormat, err)
		}
		br := bufio.NewReaderSize(zr, 64<<10)
		h, _ := br.Peek(1024)
		if DetectType(h, "").Kind == "tar" {
			return v.tar(br, prefix, depth)
		}
		name := strings.TrimSuffix(path.Base(strings.ReplaceAll(prefix, "!", "/")), ".gz")
		if name == "" || name == "." || name == "/" {
			name = "data"
		}
		return v.one(br, prefix, name, depth)
	case "tar":
		return v.tar(r, prefix, depth)
	}
	return ErrArchiveFormat
}

func (v *visitor) zip(r io.ReaderAt, size int64, prefix string, depth int) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrArchiveFormat, err)
	}
	for _, f := range zr.File {
		if rootEntry(f.Name) {
			continue
		}
		m := f.Mode()
		if m.IsDir() || strings.HasSuffix(f.Name, "/") || m&(fs.ModeSymlink|fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeCharDevice) != 0 {
			if _, err := v.entry(prefix, f.Name, depth); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrArchiveFormat, err)
		}
		err = v.one(rc, prefix, f.Name, depth)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (v *visitor) tar(r io.Reader, prefix string, depth int) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrArchiveFormat, err)
		}
		if rootEntry(h.Name) || h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == tar.TypeXHeader {
			continue
		}
		if h.Typeflag != tar.TypeReg {
			if _, err := v.entry(prefix, h.Name, depth); err != nil {
				return err
			}
			continue
		}
		if err := v.one(tr, prefix, h.Name, depth); err != nil {
			return err
		}
	}
}

// one reads a member. What is larger than MaxEntry is counted, not kept.
func (v *visitor) one(r io.Reader, prefix, name string, depth int) error {
	full, err := v.entry(prefix, name, depth)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	kept := true
	chunk := make([]byte, 32<<10)
	for {
		n, err := r.Read(chunk)
		if n > 0 {
			if aerr := v.account(int64(n)); aerr != nil {
				return aerr
			}
			if kept && int64(buf.Len()+n) > v.lim.MaxEntry {
				kept, buf = false, bytes.Buffer{}
			}
			if kept {
				buf.Write(chunk[:n])
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrArchiveFormat, err)
		}
	}
	if !kept {
		return nil
	}
	data := buf.Bytes()
	if err := v.fn(ArchiveEntry{Name: full, Size: int64(len(data)), Depth: depth}, data); err != nil {
		return err
	}
	switch DetectType(head(data), full).Kind {
	case "zip", "gzip", "tar":
		// a damaged archive inside another one cannot be unpacked either
		if err := v.visit(bytes.NewReader(data), int64(len(data)), full, depth+1); err != nil && !errors.Is(err, ErrArchiveFormat) {
			return err
		}
	}
	return nil
}
