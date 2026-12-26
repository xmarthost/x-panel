// SPDX-License-Identifier: Apache-2.0

package main

import (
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

func compatWait(fn string, args url.Values) (map[string]any, map[string]any, error) {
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

// compatPkgacct: pkgacct [options] USER [FOLDER]; writes FOLDER/cpmove-USER.tar.gz.
// The options that leave parts out are accepted; the archive is always complete.
func compatPkgacct(args []string) int {
	var words []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") && a != "" {
			words = append(words, a)
		}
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
	fmt.Println("Packing the account", user, "...")
	start, _, err := compatWait("xpanel_pkgacct", url.Values{"user": {user}})
	if err != nil {
		fmt.Fprintln(os.Stderr, "pkgacct:", err)
		return 1
	}
	to := filepath.Join(dir, "cpmove-"+user+".tar.gz")
	if err := moveFile(filepath.Join(xferFolder, filepath.Base(fmt.Sprint(start["archive"]))), to); err != nil {
		fmt.Fprintln(os.Stderr, "pkgacct:", err)
		return 1
	}
	fmt.Println("pkgacctfile is:", to)
	fmt.Println("pkgacct completed")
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
	_, rep, err := compatWait("xpanel_restorepkg", url.Values{"archive": {name}, "force": {force}})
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
