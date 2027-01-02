// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A WHM server can also take accounts from servers with another panel, over
// SSH and without that panel having anything of its own ("Remote Server Type"
// on its Transfer Tool page). It recognizes such a server by a folder, puts a
// program for packing accounts into /scripts, runs it for every chosen
// account and fetches the archive /home/cpmove-USER.tar.gz.
//
// That program reads the files of the other panel, which are not here, and it
// leaves out DNS records, packages and more. So ours is started under its
// name; it writes the whole account in the same format.

const (
	otherPanel = "/usr/local/directadmin"
	otherList  = otherPanel + "/custombuild/versions.txt"
	// the scan searches it for the name of that panel: the first line must not have it
	otherText = "# Written by xPanel, so that a WHM server can take accounts from here.\ndirectadmin:1.680:\n"
)

// otherReal: that panel is really installed.
func otherReal() bool {
	_, err := os.Lstat(p(otherPanel + "/directadmin"))
	return err == nil
}

// brought are the programs of a scan and our commands that do their work.
var brought = map[*regexp.Regexp]string{
	regexp.MustCompile(`^pkgacct\.[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`): "pkgacct",
	regexp.MustCompile(`^updateuserdomains-universal$`):              "updateuserdomains",
}

// TakePackers puts our commands in the place of the programs a WHM server has
// brought. Its scan runs dump_databases_and_users right after bringing them
// and before using them.
func TakePackers() error { return packers(false) }

func packers(remove bool) error {
	if otherReal() {
		return nil
	}
	l, err := os.ReadDir(p(Base + "/scripts"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, e := range l {
		for re, name := range brought {
			if !e.Type().IsRegular() || !re.MatchString(e.Name()) {
				continue
			}
			f, ours := Base+"/scripts/"+e.Name(), fmt.Sprintf(tool, name)
			b, err := os.ReadFile(p(f))
			switch {
			case err != nil:
				return err
			case remove && string(b) == ours:
				err = os.Remove(p(f))
			case !remove && string(b) != ours:
				err = write(f, []byte(ours), 0o755)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// otherOff removes the folder when nothing but our file is in it.
func otherOff() {
	if b, err := os.ReadFile(p(otherList)); err == nil && strings.HasPrefix(string(b), "# Written by xPanel") {
		_ = os.Remove(p(otherList))
	}
	_ = os.Remove(p(filepath.Dir(otherList))) // only when empty
	_ = os.Remove(p(otherPanel))
}
