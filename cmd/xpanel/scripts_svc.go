package main

// The commands restartsrv_*: the same names, options and answers that people
// and programs know from hosting servers, for the services of this server.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/svcctl"
)

func haveUnit(u string) bool { return svcctl.Have(u) }

func serviceUnits(name string) ([]string, error) { return svcctl.Units(name, httpdUnit()) }

// serviceTest looks at the configuration before a service is stopped for it.
func serviceTest(name, unit string) error {
	var argv []string
	switch name {
	case "httpd", "apache":
		if err := ea4.ModSecSync(); err != nil {
			return err
		}
		argv = []string{"/usr/sbin/" + httpdTest(), "-t"}
	case "sshd", "openssh":
		argv = []string{"/usr/sbin/sshd", "-t"}
	case "dovecot", "imap", "pop", "pop3", "lmtp":
		argv = []string{"doveconf", "-n"}
	case "exim":
		if unit == "postfix" {
			argv = []string{"postfix", "check"}
		}
	}
	if argv == nil {
		return nil
	}
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("the configuration is not valid, the service was not touched:\n%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// dotted runs f and prints dots while it lasts.
func dotted(f func() error) error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	fmt.Print("…")
	for {
		select {
		case err := <-done:
			return err
		case <-t.C:
			fmt.Print("…")
		}
	}
}

func restartUsage(name string) string {
	return "Usage: restartsrv_" + name + " [--restart|--hard|--graceful|--reload|--start|--stop|--status|--check] [--notconfigured-ok]"
}

// restartService is restartsrv_NAME.
func restartService(name string, args []string) int {
	do, missingOK := "restart", false
	for _, a := range args {
		switch strings.TrimLeft(a, "-") {
		case "restart":
		case "hard":
			do = "hard"
		case "graceful", "reload", "start", "stop", "status", "check":
			if do != "hard" {
				do = strings.TrimLeft(a, "-")
			}
		case "notconfigured-ok":
			missingOK = true
		case "verbose", "debug", "background", "wait", "html", "force":
		case "help", "h":
			fmt.Println(restartUsage(name))
			return 0
		default:
			fmt.Fprintln(os.Stderr, "unknown option", a)
			fmt.Fprintln(os.Stderr, restartUsage(name))
			return 2
		}
	}
	if name == "cpipv6" || name == "ipaliases" {
		fmt.Println("The operating system sets the addresses of this server when it starts; there is no service to restart.")
		return map[bool]int{true: 0, false: 1}[missingOK]
	}
	if !slices.Contains(compat.Services, name) {
		fmt.Fprintf(os.Stderr, "The service “%s” is not known.\n", name)
		return 1
	}
	us, err := serviceUnits(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if len(us) == 0 {
		fmt.Fprintf(os.Stderr, "The service “%s” is not configured on this server.\n", name)
		return map[bool]int{true: 0, false: 1}[missingOK]
	}
	code := 0
	for _, u := range us {
		show := name
		if len(us) > 1 {
			show = u
		}
		code = max(code, oneService(show, name, u, do))
	}
	return code
}

func oneService(show, name, unit, do string) int {
	ctx := context.Background()
	if do == "check" && (name == "httpd" || name == "apache") { // never touches the service
		if err := serviceTest(name, unit); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if do == "status" || do == "check" {
		r := svcctl.Inspect(ctx, show, unit)
		switch {
		case do == "status":
			fmt.Println(r.Status)
		case r.Running:
			fmt.Printf("The '%s' service passed the check: %s\n", show, r.Status)
		default:
			fmt.Printf("The '%s' service failed the check: %s\n", show, r.Status)
		}
		return map[bool]int{true: 0, false: 1}[r.Running]
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "only root can do this")
		return 1
	}
	if do != "stop" {
		if err := serviceTest(name, unit); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	argv, past := []string{"systemctl", "restart", unit}, "restarted"
	switch do {
	case "graceful", "reload":
		argv[1] = "reload-or-restart"
	case "start", "stop":
		argv[1], past = do, map[string]string{"start": "started", "stop": "stopped"}[do]
	}
	word := map[bool]string{true: do, false: "restart"}[do == "start" || do == "stop"]
	fmt.Printf("Waiting for “%s” to %s ", show, word)
	err := dotted(func() error {
		if do == "hard" {
			if out, err := exec.Command("systemctl", "stop", unit).CombinedOutput(); err != nil {
				return fmt.Errorf("%w: %s", err, out)
			}
		}
		if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
			return errors.New(strings.TrimSpace(string(out)))
		}
		return nil
	})
	if do == "stop" {
		fmt.Print("finished.\n\n")
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s has failed to stop: %v\n", show, err)
			return 1
		}
		fmt.Printf("%s %s successfully.\n", show, past)
		return 0
	}
	fmt.Printf("waiting for “%s” to initialize ", show)
	_ = dotted(func() error { svcctl.Settle(ctx, unit, time.Minute); return nil })
	fmt.Print("finished.\n\n")
	r := svcctl.Inspect(ctx, show, unit)
	fmt.Printf("Service Status\n\t%s\n\nStartup Log\n", r.Status)
	for _, l := range r.Log {
		fmt.Println("\t" + l)
	}
	fmt.Println()
	if err != nil || !r.Running {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		fmt.Fprintf(os.Stderr, "%s has failed. Look at its configuration and at the log above.\n", show)
		return 1
	}
	fmt.Printf("%s %s successfully.\n", show, past)
	return 0
}
