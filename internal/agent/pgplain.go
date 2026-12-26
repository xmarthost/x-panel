// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"archive/tar"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A dump in the tar format has the same content as plain SQL (restore.sql and
// a file with the rows of every table). That is what an older server can read
// when pg_restore refuses the version of the dump.

var (
	rePGData = regexp.MustCompile(`^[0-9]{1,10}\.dat$`)
	rePGCopy = regexp.MustCompile(`^COPY (.+) FROM '\$\$PATH\$\$/([0-9]{1,10}\.dat)';$`)
	// statements about the database itself, its owner and rights; settings and
	// commands an older server or psql does not know
	rePGSkip = regexp.MustCompile(`^(?:(?:CREATE|DROP|ALTER) DATABASE |\\connect|\\restrict|\\unrestrict|ALTER .* OWNER TO [^;]*;$|GRANT |REVOKE |ALTER DEFAULT PRIVILEGES |SET (?:transaction_timeout|default_toast_compression|default_table_access_method) |(?:CREATE|DROP|ALTER) SCHEMA (?:IF EXISTS )?public;|COMMENT ON SCHEMA public )`)
)

// pgPlainSQL rewrites restore.sql so that psql reads the rows from dir.
func pgPlainSQL(in io.Reader, out io.Writer, dir string) error {
	r, inCopy := bufio.NewReaderSize(in, 1<<20), false
	for {
		l, err := r.ReadString('\n')
		t := strings.TrimRight(l, "\r\n")
		switch m := rePGCopy.FindStringSubmatch(t); {
		case m != nil:
			l = `\copy ` + m[1] + " FROM '" + filepath.Join(dir, m[2]) + "'\n"
		case inCopy: // "COPY … FROM stdin;" stands there without rows, for people who edit the file
			inCopy = t != `\.`
			l = ""
		case strings.HasPrefix(t, "COPY ") && strings.HasSuffix(t, " FROM stdin;"):
			inCopy, l = true, ""
		case rePGSkip.MatchString(t):
			l = ""
		}
		if _, werr := io.WriteString(out, l); werr != nil {
			return werr
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (a *Agent) pgPlainRestore(ctx context.Context, e passwdEntry, dump io.Reader, login, pw, db string) (string, error) {
	bin := pgFind("psql")
	if bin == "" {
		return "", errf("pg_not_installed", "psql was not found")
	}
	dir, err := os.MkdirTemp("", "xpanel-pg-")
	if err != nil {
		return "", xferErr(err)
	}
	defer os.RemoveAll(dir)
	file := func(n string) (*os.File, error) {
		f, err := os.OpenFile(filepath.Join(dir, n), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err == nil {
			err = f.Chown(e.uid, e.gid)
		}
		return f, err
	}
	have := false
	tr := tar.NewReader(dump)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil { // not a tar: a dump that only a newer pg_restore reads
			return "", errf("xfer_db_import_failed", "%s: the dump comes from a newer PostgreSQL", db)
		}
		name := h.Name
		if h.Typeflag != tar.TypeReg || name != "restore.sql" && !rePGData.MatchString(name) {
			continue
		}
		f, err := file(name)
		if err != nil {
			return "", xferErr(err)
		}
		if name == "restore.sql" {
			have, err = true, pgPlainSQL(tr, f, dir)
		} else {
			_, err = io.Copy(f, tr)
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", xferErr(err)
		}
	}
	if !have {
		return "", errf("xfer_db_import_failed", "%s: the dump comes from a newer PostgreSQL", db)
	}
	if err := os.Chown(dir, e.uid, e.gid); err != nil {
		return "", xferErr(err)
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()
	cmd := userCmd(cctx, e, bin, "-X", "-q", "-w", "-h", "127.0.0.1", "-U", login, "-d", db, "-f", filepath.Join(dir, "restore.sql"))
	cmd.Env = append(cmd.Env, "PGPASSWORD="+pw)
	out, err := cmd.CombinedOutput()
	text := strings.ReplaceAll(string(out), pw, "***")
	if err != nil {
		return "", errf("xfer_db_import_failed", "%s: %s", db, lastLines(text, 3))
	}
	if n := strings.Count(text, "ERROR:"); n > 0 {
		return fmt.Sprintf("%d statements failed: %s", n, lastLines(text, 6)), nil
	}
	return "", nil
}
