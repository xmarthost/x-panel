// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// /scripts/pkgacct and /scripts/restorepkg: other servers run them over SSH
// to fetch an account from here or to bring one.

const xferFolder = "/var/lib/xpanel/xfer"

var rePkgFile = regexp.MustCompile(`^(?:cpmove-|backup-[0-9.]{8,10}_[0-9-]{8}_)([a-z][a-z0-9_]{0,31})\.tar\.gz$`)

func compatWait(fn string, args url.Values, each func(start map[string]any)) (map[string]any, map[string]any, error) {
	data := func(m map[string]any, err error) (map[string]any, error) {
		if err != nil {
			return nil, err
		}
		if md, _ := m["metadata"].(map[string]any); md != nil && fmt.Sprint(md["result"]) != "1" {
			return nil, fmt.Errorf("%v", md["reason"])
		}
		d, _ := m["data"].(map[string]any)
		return d, nil
	}
	start, err := data(compatAsk("whm", "", fn, "", args))
	if err != nil {
		return nil, nil, err
	}
	for {
		st, err := data(compatAsk("whm", "", "xpanel_job", "", url.Values{"job": {fmt.Sprint(start["job"])}}))
		if err != nil {
			return start, nil, err
		}
		if each != nil {
			each(start)
		}
		switch st["status"] {
		case "queued", "running":
			time.Sleep(time.Second)
			continue
		}
		rep, _ := st["report"].(map[string]any)
		if rep == nil {
			rep = map[string]any{}
		}
		if st["status"] != "done" {
			steps, _ := rep["steps"].([]any)
			printSteps(steps)
			if l, _ := rep["conflicts"].([]any); len(l) > 0 {
				var w []string
				for _, x := range l {
					c, _ := x.(map[string]any)
					w = append(w, fmt.Sprintf("%v %v", c["kind"], c["value"]))
				}
				return start, rep, fmt.Errorf("already on this server: %s (--force overwrites the account)", strings.Join(w, ", "))
			}
			if rep["error"] != nil {
				return start, rep, fmt.Errorf("failed: %v", rep["error"])
			}
			return start, rep, errors.New("failed; see Review Transfers and Restores in the panel")
		}
		return start, rep, nil
	}
}

func printSteps(l []any) (failed int) {
	for _, x := range l {
		s, _ := x.(map[string]any)
		txt := func(k string) string {
			if v, ok := s[k].(string); ok {
				return v
			}
			return ""
		}
		if txt("status") == "failed" {
			failed++
		}
		fmt.Println(strings.TrimRight(fmt.Sprintf("[%s] %s %s: %s", txt("status"), txt("part"), txt("item"), txt("detail")), ": "))
	}
	return failed
}

func moveFile(from, to string) error {
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from) // another disk
	if err != nil {
		return err
	}
	defer in.Close()
	if err := copyNew(in, to); err != nil {
		return err
	}
	return os.Remove(from)
}

func copyNew(in io.Reader, to string) error {
	tmp := to + ".part"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, in)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, to)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// pkgacctArgs: the words are the account and the folder.
func pkgacctArgs(args []string) (words []string, skip string, version bool) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--get_version" || a == "--get-version":
			version = true
		case a == "--skiphomedir":
			skip = "1"
		case a == "--mysql": // the version of the other database server: the dumps fit every version
			i++
		case !strings.HasPrefix(a, "-") && a != "":
			words = append(words, a)
		}
	}
	return words, skip, version
}

func archiveSum(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New() // finds a broken copy; the format is theirs
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

// compatPkgacct: pkgacct [options] USER [FOLDER]; writes FOLDER/cpmove-USER.tar.gz.
// --skiphomedir leaves the files out. The other options that leave parts out
// are accepted, but those parts are small and always in the archive.
func compatPkgacct(args []string) int {
	words, skip, version := pkgacctArgs(args)
	if version {
		fmt.Println(pkgacctVersion)
		return 0
	}
	if len(words) == 0 || len(words) > 3 {
		fmt.Fprintln(os.Stderr, "Usage: pkgacct [--skiplogs --skipbwdata ...] USER [FOLDER]")
		return 2
	}
	user, dir := words[0], "/home"
	if len(words) > 1 {
		dir = words[1]
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		fmt.Fprintln(os.Stderr, dir, "is not a folder")
		return 1
	}
	var off int64
	logFile := ""
	start, _, err := compatWait("xpanel_pkgacct", url.Values{"user": {user}, "skiphomedir": {skip}, "log": {"1"}}, func(start map[string]any) {
		logFile = filepath.Join(xferFolder, ".log-"+filepath.Base(fmt.Sprint(start["archive"])))
		if f, err := os.Open(logFile); err == nil {
			if _, err := f.Seek(off, io.SeekStart); err == nil {
				n, _ := io.Copy(os.Stdout, f)
				off += n
			}
			f.Close()
		}
	})
	if logFile != "" {
		_ = os.Remove(logFile)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pkgacct:", err)
		return 1
	}
	to := filepath.Join(dir, "cpmove-"+user+".tar.gz")
	if err := moveFile(filepath.Join(xferFolder, filepath.Base(fmt.Sprint(start["archive"]))), to); err != nil {
		fmt.Fprintln(os.Stderr, "pkgacct:", err)
		return 1
	}
	sum, err := archiveSum(to)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pkgacct:", err)
		return 1
	}
	// a WHM server finds the archive by these lines and checks what it has fetched
	fmt.Printf("[%s] pkgacctfile is: %s\n[%[1]s] md5sum is: %[3]s\n", now(), to, sum)
	fmt.Printf("[%s] pkgacct completed\n", now())
	return 0
}

// compatRestorepkg: restorepkg [--force] FILE|USER
func compatRestorepkg(args []string) int {
	file, force := "", ""
	for _, a := range args {
		if a == "--force" {
			force = "1"
		} else if !strings.HasPrefix(a, "-") {
			file = a
		}
	}
	fail := func(err error) int { fmt.Fprintln(os.Stderr, "restorepkg:", err); return 1 }
	if file == "" {
		fmt.Fprintln(os.Stderr, "Usage: restorepkg [--force] FILE|USER")
		return 2
	}
	if !strings.Contains(file, "/") && !strings.HasSuffix(file, ".tar.gz") {
		file = "/home/cpmove-" + file + ".tar.gz"
	}
	m := rePkgFile.FindStringSubmatch(filepath.Base(file))
	if m == nil {
		return fail(errors.New("the file is called cpmove-USER.tar.gz or backup-DATE_TIME_USER.tar.gz"))
	}
	in, err := os.Open(file)
	if err != nil {
		return fail(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "restore-" + hex.EncodeToString(b) + "-" + m[1] + ".tar.gz"
	err = copyNew(in, filepath.Join(xferFolder, name))
	in.Close()
	if err != nil {
		return fail(err)
	}
	defer os.Remove(filepath.Join(xferFolder, name))
	fmt.Println("Restoring the account", m[1], "...")
	_, rep, err := compatWait("xpanel_restorepkg", url.Values{"archive": {name}, "force": {force}}, nil)
	if err != nil {
		return fail(err)
	}
	steps, _ := rep["steps"].([]any)
	if n := printSteps(steps); n > 0 {
		fmt.Println(n, "parts could not be restored")
	}
	fmt.Println("Account restored.")
	return 0
}
