package fileops

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Deleted files go to ~/.trash and can be put back. The index in the trash
// folder remembers where each one came from; it belongs to the account, so
// nothing in it is trusted: every path is checked again and stays in the root.

const (
	TrashDir       = ".trash"
	trashIndex     = ".trash/.origins.json"
	maxTrashIndex  = 4 << 20
	MaxSearchHits  = 500
	maxSearchVisit = 200000
)

func readOrigins(root *os.Root) map[string]string {
	m := map[string]string{}
	st, err := root.Lstat(trashIndex)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxTrashIndex {
		return m
	}
	if b, err := root.ReadFile(trashIndex); err == nil {
		_ = json.Unmarshal(b, &m) // a damaged index only loses the way back
	}
	if m == nil {
		m = map[string]string{}
	}
	return m
}

func writeOrigins(root *os.Root, m map[string]string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return root.WriteFile(trashIndex, b, 0o600)
}

func inTrash(p string) bool { return p == TrashDir || strings.HasPrefix(p, TrashDir+"/") }

func cleanList(op rpc.FileOp) ([]string, error) {
	in := op.Paths
	if len(in) == 0 {
		in = []string{op.Path}
	}
	var out []string
	for _, q := range in {
		r, err := rel(q)
		if err != nil || r == "." {
			return nil, fail("refused")
		}
		out = append(out, r)
	}
	return out, nil
}

func moveToTrash(root *os.Root, targets []string) error {
	for _, t := range targets {
		if inTrash(t) {
			return fail("refused")
		}
	}
	if err := root.MkdirAll(TrashDir, 0o700); err != nil {
		return err
	}
	idx := readOrigins(root)
	for _, t := range targets {
		base, name := path.Base(t), path.Base(t)
		for i := 1; ; i++ {
			if _, err := root.Lstat(path.Join(TrashDir, name)); errors.Is(err, fs.ErrNotExist) && path.Join(TrashDir, name) != trashIndex {
				break
			}
			name = base + "." + strconv.Itoa(i)
		}
		if err := root.Rename(t, path.Join(TrashDir, name)); err != nil {
			_ = writeOrigins(root, idx)
			return err
		}
		idx[name] = t
	}
	return writeOrigins(root, idx)
}

func restoreFromTrash(root *os.Root, targets []string) error {
	idx := readOrigins(root)
	for _, t := range targets {
		name := strings.TrimPrefix(t, TrashDir+"/")
		if !inTrash(t) || name == "" || strings.Contains(name, "/") || t == TrashDir {
			return fail("refused")
		}
		dst, err := rel(idx[name])
		if err != nil || dst == "." || inTrash(dst) {
			dst = name // origin unknown: into the home directory
		}
		if _, err := root.Lstat(dst); err == nil {
			_ = writeOrigins(root, idx)
			return fail("already_exists")
		}
		if d := path.Dir(dst); d != "." {
			if err := root.MkdirAll(d, 0o755); err != nil {
				return err
			}
		}
		if err := root.Rename(t, dst); err != nil {
			return err
		}
		delete(idx, name)
	}
	return writeOrigins(root, idx)
}

// search lists entries below p whose name contains q (case-insensitive).
func search(root *os.Root, p, q string) ([]rpc.FileEntry, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" || len(q) > 255 {
		return nil, fail("invalid_path")
	}
	hits := []rpc.FileEntry{}
	seen := 0
	err := fs.WalkDir(root.FS(), p, func(f string, d fs.DirEntry, err error) error {
		if err != nil {
			if f == p {
				return err
			}
			return nil // unreadable folder: skip it
		}
		if seen++; seen > maxSearchVisit || len(hits) >= MaxSearchHits {
			return fs.SkipAll
		}
		if f == p || !strings.Contains(strings.ToLower(d.Name()), q) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		hits = append(hits, rpc.FileEntry{Name: f, Size: info.Size(), Mode: info.Mode().String(), Perm: uint32(info.Mode().Perm()),
			IsDir: info.IsDir(), IsLink: info.Mode()&fs.ModeSymlink != 0, ModUnix: info.ModTime().Unix()})
		return nil
	})
	return hits, err
}

func archiveKind(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".zip"):
		return "zip"
	case strings.HasSuffix(n, ".tar.gz"), strings.HasSuffix(n, ".tgz"):
		return "tgz"
	case strings.HasSuffix(n, ".tar.bz2"), strings.HasSuffix(n, ".tbz2"):
		return "tbz2"
	case strings.HasSuffix(n, ".tar"):
		return "tar"
	}
	return ""
}

// tarTo packs srcs like zipTo; symlinks and special files are left out.
func tarTo(root *os.Root, srcs []string, dst string, gz bool) (err error) {
	out, err := root.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	var w io.Writer = out
	var zw *gzip.Writer
	if gz {
		zw = gzip.NewWriter(out)
		w = zw
	}
	tw := tar.NewWriter(w)
	for _, s := range srcs {
		r, err := rel(s)
		if err != nil || r == "." {
			return fail("invalid_path")
		}
		base := path.Dir(r)
		err = fs.WalkDir(root.FS(), r, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if p == dst || (!d.IsDir() && !d.Type().IsRegular()) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			hdr := &tar.Header{Name: strings.TrimPrefix(strings.TrimPrefix(p, base), "/"), Mode: int64(info.Mode().Perm()), ModTime: info.ModTime(), Typeflag: tar.TypeReg, Size: info.Size()}
			if d.IsDir() {
				hdr.Name, hdr.Typeflag, hdr.Size = hdr.Name+"/", tar.TypeDir, 0
				return tw.WriteHeader(hdr)
			}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			f, err := root.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.CopyN(tw, f, info.Size())
			return err
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if zw != nil {
		return zw.Close()
	}
	return nil
}

// unpackTo opens a file for unpacking. A read-only file of the account (as Git
// and Dovecot make them) is replaced.
func unpackTo(root *os.Root, target string, mode os.FileMode) (*os.File, error) {
	const flags = os.O_CREATE | os.O_TRUNC | os.O_WRONLY
	out, err := root.OpenFile(target, flags, mode)
	if errors.Is(err, os.ErrPermission) {
		if st, serr := root.Lstat(target); serr == nil && st.Mode().IsRegular() && root.Remove(target) == nil {
			return root.OpenFile(target, flags, mode)
		}
	}
	return out, err
}

func untar(root *os.Root, src, dst, kind string) error {
	f, err := root.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = f
	switch kind {
	case "tgz":
		zr, err := gzip.NewReader(f)
		if err != nil {
			return fail("bad_archive")
		}
		defer zr.Close()
		r = zr
	case "tbz2":
		r = bzip2.NewReader(f)
	}
	budget := int64(MaxUnzipBytes)
	tr := tar.NewReader(r)
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fail("bad_archive")
		}
		if n > MaxUnzipEntries {
			return fail("zip_too_large")
		}
		name, err := validate.FilePath(h.Name)
		if err != nil {
			return fail("bad_zip_entry")
		}
		if name == "" || name == "." {
			continue
		}
		target := path.Join(dst, name)
		if h.Typeflag == tar.TypeDir {
			if err := root.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if h.Typeflag != tar.TypeReg {
			continue // links and devices are never created
		}
		if h.Size > budget {
			return fail("zip_too_large")
		}
		if err := root.MkdirAll(path.Dir(target), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(h.Mode) & 0o755
		if mode == 0 {
			mode = 0o644
		}
		out, err := unpackTo(root, target, mode)
		if err != nil {
			return err
		}
		w, err := io.Copy(out, tr)
		if cerr := out.Close(); cerr != nil {
			return cerr
		}
		if err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, tar.ErrHeader) {
				return fail("bad_archive")
			}
			return err
		}
		budget -= w
	}
}

// expireTrash deletes what was moved to the trash more than days ago. The
// time of the move is the change time of the entry.
func expireTrash(root *os.Root, days int64) error {
	if days < 1 {
		return fail("bad_params")
	}
	d, err := root.Open(TrashDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	list, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return err
	}
	idx := readOrigins(root)
	limit := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	for _, e := range list {
		p := path.Join(TrashDir, e.Name())
		if p == trashIndex {
			continue
		}
		st, err := root.Lstat(p)
		if err != nil {
			continue
		}
		if sys, ok := st.Sys().(*syscall.Stat_t); !ok || time.Unix(sys.Ctim.Unix()).After(limit) {
			continue
		}
		if err := root.RemoveAll(p); err != nil {
			return err
		}
		delete(idx, e.Name())
	}
	return writeOrigins(root, idx)
}
