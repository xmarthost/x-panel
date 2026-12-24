package installer

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
)

// What the installer does is shown while it happens: every command, every line
// it prints, with the time. The same lines are in the log file.

const liveTime = "2006-01-02 15:04:05"

var (
	liveSecret = regexp.MustCompile(`(?i)passw|secret|token|private|apikey|credential`)
	liveNoise  = regexp.MustCompile(`^[\s.=\-*#]*$|^(Preparing|Verifying) +:.*\d+/\d+|\[=*\s*\]`)
)

// live writes finished lines to the screen. Lines that may hold a secret are
// left out there; they are in the log, which only root can read.
type live struct {
	mu   sync.Mutex
	out  io.Writer
	part []byte
	last time.Time
}

func (l *live) line(s string) {
	s = strings.TrimSpace(stripANSI.ReplaceAllString(s, ""))
	if liveNoise.MatchString(s) || liveSecret.MatchString(s) {
		return
	}
	if r := []rune(s); len(r) > 220 {
		s = string(r[:220]) + "…"
	}
	l.last = time.Now()
	fmt.Fprintf(l.out, "[%s]   %s\n", l.last.Format(liveTime), s)
}

var stripANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func (l *live) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.part = append(l.part, p...)
	for {
		i := bytes.IndexAny(l.part, "\r\n")
		if i < 0 {
			break
		}
		l.line(string(l.part[:i]))
		l.part = l.part[i+1:]
	}
	if len(l.part) > 64<<10 { // no line end in sight
		l.part = nil
	}
	return len(p), nil
}

// follow says that a silent command is still running, until stop is called.
func (l *live) follow(name string) (stop func()) {
	start, quit, over := time.Now(), make(chan struct{}), make(chan struct{})
	l.last = start
	go func() {
		defer close(over)
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				l.mu.Lock()
				if time.Since(l.last) >= 20*time.Second {
					l.line(fmt.Sprintf("… %s (%s)", name, time.Since(start).Round(time.Second)))
				}
				l.mu.Unlock()
			}
		}
	}()
	return func() {
		close(quit)
		<-over
		l.mu.Lock()
		if len(l.part) > 0 {
			l.line(string(l.part))
			l.part = nil
		}
		l.mu.Unlock()
	}
}
