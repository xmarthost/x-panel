// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// homeLayout counts the versions of the standard folders. Accounts made by an
// older one get the missing folders once; what a user deletes later stays away.
const homeLayout = "1"

// homeFolders are the folders the tools of the account work in: SSH keys, the
// trash of the File Manager, the certificate store and files for FTP visitors.
var homeFolders = []struct {
	name string
	mode os.FileMode
}{
	{".ssh", 0o700}, {".trash", 0o700}, {"ssl", 0o700}, {"ssl/certs", 0o700}, {"ssl/keys", 0o700}, {"ssl/csrs", 0o700},
	{"public_ftp", 0o750}, {"public_ftp/incoming", 0o700},
}

func addHomeFolders(root *os.Root, e passwdEntry) error {
	for _, d := range homeFolders {
		if err := mkdirOwned(root, d.name, d.mode, e.uid, e.gid, false); err != nil {
			return err
		}
	}
	return labelTree(root, ".ssh", sshLabel, e.uid)
}

// mailFolders are the folders mail programs expect (Maildir++ names).
var mailFolders = []string{"Archive", "Drafts", "Junk", "Sent", "Trash"}

// addMailFolders makes them in one mailbox and subscribes a new one to them.
func addMailFolders(root *os.Root, box string, e passwdEntry) error {
	exists := func(err error) bool {
		var re *rpc.Error
		return errors.As(err, &re) && re.Code == "already_exists"
	}
	list := ""
	for _, f := range mailFolders {
		list += f + "\n"
		dir := box + "/." + f
		if _, err := root.Lstat(dir); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return mapFSErr(err, dir)
		}
		for _, d := range []string{"", "/cur", "/new", "/tmp"} {
			if err := mkdirOwned(root, dir+d, 0o700, e.uid, e.gid, false); err != nil {
				return err
			}
		}
		if err := createFileOwned(root, dir+"/maildirfolder", nil, 0o600, e.uid, e.gid); err != nil && !exists(err) {
			return err
		}
	}
	ents, _ := fs.ReadDir(root.FS(), box) // folders the user already has
	for _, d := range ents {
		if n := strings.TrimPrefix(d.Name(), "."); d.IsDir() && n != d.Name() && !slices.Contains(mailFolders, n) {
			list += n + "\n"
		}
	}
	if err := createFileOwned(root, box+"/subscriptions", []byte(list), 0o600, e.uid, e.gid); err != nil && !exists(err) {
		return err
	}
	return nil
}

// upgradeHome gives an account of an older version the folders it lacks.
func (a *Agent) upgradeHome(e passwdEntry) error {
	root, err := openHome(e)
	if err != nil {
		return err
	}
	defer root.Close()
	errs := []error{addHomeFolders(root, e)}
	defer a.lock("mail")()
	isBox := func(dir string) bool {
		st, err := root.Lstat(dir + "/cur")
		return err == nil && st.IsDir() && !isMdbox(root, dir)
	}
	if isBox("mail") {
		errs = append(errs, addMailFolders(root, "mail", e))
	}
	doms, _ := fs.ReadDir(root.FS(), "mail")
	for _, d := range doms {
		if !d.IsDir() || d.Name()[0] == '.' || checkNoSymlinks(root, "mail/"+d.Name()) != nil {
			continue
		}
		boxes, _ := fs.ReadDir(root.FS(), "mail/"+d.Name())
		for _, b := range boxes {
			if p := "mail/" + d.Name() + "/" + b.Name(); b.IsDir() && isBox(p) {
				errs = append(errs, addMailFolders(root, p, e))
			}
		}
	}
	return errors.Join(errs...)
}

func (a *Agent) homeLayoutFile() string {
	return filepath.Join(filepath.Dir(filepath.Clean(a.Cfg.AccountsDir)), "home-layout")
}

// upgradeHomes runs once after an update that changed homeLayout.
func (a *Agent) upgradeHomes() {
	if b, _ := os.ReadFile(a.homeLayoutFile()); string(b) == homeLayout {
		return
	}
	ents, err := readPasswd()
	if err != nil {
		return
	}
	for _, e := range ents {
		if a.inHomeBase(e.home) && e.uid >= 1000 && e.uid < 60000 && a.isManaged(e) {
			if err := a.upgradeHome(e); err != nil {
				a.Log.Warn("standard folders", "user", e.name, "err", err)
			}
		}
	}
	if err := writeAtomic(a.homeLayoutFile(), []byte(homeLayout), 0o600, -1, -1); err != nil {
		a.Log.Warn("standard folders", "err", err)
	}
}
