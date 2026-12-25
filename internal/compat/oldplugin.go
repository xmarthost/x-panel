// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// more are commands with their own arguments.
var more map[string]func([]string, io.Writer) error

func init() {
	more = map[string]func([]string, io.Writer) error{"manage_hooks": manageHooks, "register_hooks": registerHooks, "update_local_rpm_versions": rpmTargets,
		"rebuild_dbmap": func(_ []string, out io.Writer) error {
			fmt.Fprintln(out, "The panel writes the lists of databases itself, within a minute after a change.")
			return nil
		},
		"rebuild_sprites": func(_ []string, out io.Writer) error {
			fmt.Fprintln(out, "Every icon is a file of its own here; there is nothing to rebuild.")
			return nil
		}, "startcpsrvd": func(_ []string, out io.Writer) error {
			fmt.Fprintln(out, "The panel reads the entries of plugins when a page is opened; there is nothing to restart.")
			return nil
		}, "distro_changed_hook": func(_ []string, out io.Writer) error {
			fmt.Fprintln(out, "Nothing about the operating system is kept; there is nothing to renew.")
			return nil
		}, "register_cpanelplugin": oldPlugin(InstallPlugin), "unregister_cpanelplugin": oldPlugin(UninstallPlugin)}
}

// oldPlugin reads the older one-file form of a plugin entry.
func oldPlugin(f func(string) ([]string, error)) func([]string, io.Writer) error {
	return func(args []string, out io.Writer) error {
		if len(args) != 1 {
			return errors.New("Usage: register_cpanelplugin FILE")
		}
		b, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		m := map[string]string{}
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), ":"); ok && !strings.HasPrefix(l, "#") {
				m[k] = v
			}
		}
		dir, err := os.MkdirTemp("", "xpanel-plugin-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		e := PluginEntry{Type: "link", ID: m["name"], Name: orS(m["itemdesc"], m["description"]), Group: m["group"], URI: m["url"], Feature: m["featuremanager"]}
		if img, err := base64.StdEncoding.DecodeString(m["image"]); err == nil && len(img) > 0 {
			e.Icon = "icon.png"
			if err := os.WriteFile(filepath.Join(dir, e.Icon), img, 0o600); err != nil {
				return err
			}
		}
		if b, err = json.Marshal([]PluginEntry{e}); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "install.json"), b, 0o600); err != nil {
			return err
		}
		l, err := f(dir)
		for _, id := range l {
			fmt.Fprintln(out, id)
		}
		return err
	}
}
