package agent

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// SELinux labels inside hosting homes (AlmaLinux). useradd creates the home as
// user_home_t and new folders inherit that type, so PHP (httpd_t) could read
// but not write website files. restorecon cannot be used here: it takes paths,
// which the tenant can swap for a symlink. Labels are therefore set on file
// descriptors opened through an os.Root on the home.

const (
	webLabel  = "system_u:object_r:httpd_user_rw_content_t:s0"
	mailLabel = "system_u:object_r:mail_home_rw_t:s0"
	sshLabel  = "system_u:object_r:ssh_home_t:s0" // sshd reads authorized_keys only with it
	seXattr   = "security.selinux"
)

// selinuxOn reports whether the kernel runs SELinux (swapped in tests).
var selinuxOn = func() bool {
	_, err := os.Stat("/sys/fs/selinux/enforce")
	return err == nil
}

var (
	getLabel = func(f *os.File) string {
		b := make([]byte, 256)
		n, err := unix.Fgetxattr(int(f.Fd()), seXattr, b)
		if err != nil {
			return ""
		}
		return strings.TrimRight(string(b[:n]), "\x00")
	}
	setLabel = func(f *os.File, label string) error {
		return unix.Fsetxattr(int(f.Fd()), seXattr, append([]byte(label), 0), 0)
	}
)

func seType(label string) string {
	if p := strings.Split(label, ":"); len(p) >= 3 {
		return p[2]
	}
	return ""
}

// labelTree gives rel and everything below it the label. It does nothing when
// SELinux is off or rel already has the type (new files inherit it from there).
// Entries that do not belong to the account are left alone.
func labelTree(root *os.Root, rel, label string, uid int) error {
	if !selinuxOn() {
		return nil
	}
	rel, err := cleanRel(rel)
	if err != nil {
		return err
	}
	if rel == "." {
		return errf("invalid_path", "refusing to label the home itself")
	}
	if err := checkNoSymlinks(root, rel); err != nil {
		return err
	}
	return labelEntry(root, rel, label, uid, true)
}

func labelEntry(root *os.Root, rel, label string, uid int, top bool) error {
	// NONBLOCK: a FIFO must not hang the agent
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if !top {
			return nil // vanished, a symlink or a socket: nothing to label
		}
		return mapFSErr(err, rel)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return mapFSErr(err, rel)
	}
	if !st.IsDir() && !st.Mode().IsRegular() {
		return nil
	}
	if s, ok := st.Sys().(*syscall.Stat_t); !ok || int(s.Uid) != uid {
		return nil
	}
	if seType(getLabel(f)) == seType(label) {
		if top {
			return nil
		}
	} else if err := setLabel(f, label); err != nil {
		if errors.Is(err, unix.ENOTSUP) {
			return nil // file system without labels
		}
		return errf("label_failed", "%s: %v", rel, err)
	}
	if !st.IsDir() {
		return nil
	}
	names, err := f.Readdirnames(-1)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return mapFSErr(err, rel)
	}
	for _, n := range names {
		if err := labelEntry(root, path.Join(rel, n), label, uid, false); err != nil {
			return err
		}
	}
	return nil
}
