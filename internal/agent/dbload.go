package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"io"
	"regexp"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// Loading a dump. The statements run as a login that can touch only the one
// database. Views, triggers, routines and events keep the login that made
// them as their definer and stop working without it, so the login has a fixed
// name per account and stays, locked, while such objects need it.

func loaderName(owner string) string { return owner + "_" + rpc.DBLoaderSuffix }

// dbLoader opens the loading login of owner for db. The returned function
// closes it again; loads of one account wait for each other.
func (a *Agent) dbLoader(ctx context.Context, owner, db string) (string, string, func(), error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", nil, err
	}
	user, pw := loaderName(owner), hex.EncodeToString(b)
	unlock := a.lock("dbload:" + owner)
	conn, err := a.mysql(ctx)
	if err != nil {
		unlock()
		return "", "", nil, err
	}
	done := func() {
		defer unlock()
		defer conn.Close()
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		if err := closeLoader(dctx, conn, user); err != nil {
			a.Log.Warn("close the database loading login", "user", user, "err", err)
		}
	}
	for _, q := range []string{
		"CREATE USER IF NOT EXISTS " + sqlString(user) + "@'localhost' IDENTIFIED BY " + sqlString(pw),
		"ALTER USER " + sqlString(user) + "@'localhost' IDENTIFIED BY " + sqlString(pw) + " ACCOUNT UNLOCK",
		// everything a dump needs on this one database, nothing global
		"GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, INDEX, ALTER, CREATE TEMPORARY TABLES, LOCK TABLES, EXECUTE, CREATE VIEW, SHOW VIEW, CREATE ROUTINE, ALTER ROUTINE, EVENT, TRIGGER, REFERENCES ON " + grantIdent(db) + ".* TO " + sqlString(user) + "@'localhost'",
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			done()
			return "", "", nil, err
		}
	}
	return user, pw, done, nil
}

func closeLoader(ctx context.Context, conn *sql.DB, user string) error {
	var n int
	d := user + "@localhost"
	if err := conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM information_schema.VIEWS WHERE DEFINER=?) + (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE DEFINER=?)
		+ (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE DEFINER=?) + (SELECT COUNT(*) FROM information_schema.EVENTS WHERE DEFINER=?)`, d, d, d, d).Scan(&n); err != nil {
		n = 1 // not known: keep it, locked
	}
	q := "DROP USER IF EXISTS " + sqlString(user) + "@'localhost'"
	if n > 0 {
		q = "ALTER USER " + sqlString(user) + "@'localhost' ACCOUNT LOCK"
	}
	_, err := conn.ExecContext(ctx, q)
	return err
}

var (
	reDefiner   = regexp.MustCompile("DEFINER=`[^`]*`@`[^`]*`")
	dumpObjects = [][]byte{[]byte("/*!5"), []byte("/*M!"), []byte("CREATE ")}
)

// withoutDefiner takes the DEFINER clauses out of a dump, so its objects
// belong to the login that loads them. Only lines that begin a statement of
// their own are looked at; the rows of the tables pass through untouched.
func withoutDefiner(src io.Reader) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		br := bufio.NewReaderSize(src, 64<<10)
		start := true
		for {
			line, err := br.ReadSlice('\n')
			if len(line) > 0 {
				if start {
					for _, p := range dumpObjects {
						if bytes.HasPrefix(line, p) {
							line = reDefiner.ReplaceAll(line, nil)
							break
						}
					}
				}
				if _, werr := pw.Write(line); werr != nil {
					return // the client is gone; it reports why
				}
			}
			start = err != bufio.ErrBufferFull
			if err != nil && err != bufio.ErrBufferFull {
				if err == io.EOF {
					err = nil
				}
				_ = pw.CloseWithError(err)
				return
			}
		}
	}()
	return pr
}
