// SPDX-License-Identifier: Apache-2.0

package api

import (
	"strconv"
	"sync"

	"github.com/xmarthost/x-panel/internal/auth"
)

// pmaLogin is the MariaDB login of phpMyAdmin for one account. Its password
// stays the same while the panel runs, so a second tab or a double click does
// not end the first one. It is only in memory, never in the database (SEC-8).
type pmaLogin struct {
	mu  sync.Mutex // held while the login is made
	pw  string
	dbs map[string]bool // databases it was given rights on
}

// pmaLoginOf returns the login, locked. The id is part of the key: a new
// account with the name of a deleted one gets a password of its own.
func (s *Server) pmaLoginOf(uid int64, name string) *pmaLogin {
	v, _ := s.pmaLogins.LoadOrStore(strconv.FormatInt(uid, 10)+" "+name, &pmaLogin{})
	l := v.(*pmaLogin)
	l.mu.Lock()
	return l
}

// keep reports whether the login can go on with these databases. It cannot
// when one of its databases is gone: rights on it must not stay behind.
func (l *pmaLogin) keep(dbs []string) bool {
	now := map[string]bool{}
	for _, d := range dbs {
		now[d] = true
	}
	ok := l.pw != ""
	for d := range l.dbs {
		ok = ok && now[d]
	}
	if !ok {
		l.pw = auth.RandomPassword(24)
	}
	l.dbs = now
	return ok
}
