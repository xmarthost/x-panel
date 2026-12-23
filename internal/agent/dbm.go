// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"database/sql"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// Database upkeep: check, repair, and new names for databases and users.

func init() {
	for _, m := range []string{rpc.MDBCheck, rpc.MDBRename, rpc.MDBUserRename} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"owner", false}
	}
}

func (a *Agent) dbmRoutes() map[string]handler {
	return map[string]handler{
		rpc.MDBCheck:      bind(a.dbCheck),
		rpc.MDBRename:     bind(a.dbRename),
		rpc.MDBUserRename: bind(a.dbUserRename),
	}
}

func ownedDB(owner, name string) error {
	if err := checkDBName(name); err != nil {
		return err
	}
	return checkOwned(owner, name, "db_prefix_required")
}

func column(ctx context.Context, db *sql.DB, q string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// dbCheck runs CHECK TABLE or REPAIR TABLE on every table and returns the
// last answer of the server for each of them.
func (a *Agent) dbCheck(ctx context.Context, p rpc.DBCheckReq) (rpc.DBCheckResult, error) {
	out := rpc.DBCheckResult{Tables: []rpc.DBTableState{}}
	if err := ownedDB(p.Owner, p.Name); err != nil {
		return out, err
	}
	db, err := a.mysql(ctx)
	if err != nil {
		return out, err
	}
	defer db.Close()
	tables, err := column(ctx, db, "SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_TYPE='BASE TABLE' ORDER BY TABLE_NAME", p.Name)
	if err != nil {
		return out, err
	}
	verb := "CHECK TABLE "
	if p.Repair {
		verb = "REPAIR TABLE "
	}
	for _, t := range tables {
		rows, err := db.QueryContext(ctx, verb+ident(p.Name)+"."+ident(t))
		if err != nil {
			return out, err
		}
		st := rpc.DBTableState{Table: t}
		for rows.Next() {
			var tb, op, typ, msg string
			if err := rows.Scan(&tb, &op, &typ, &msg); err != nil {
				rows.Close()
				return out, err
			}
			if typ == "error" {
				st.Failed = true
			}
			st.Text = msg
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		// InnoDB repairs itself on start and answers REPAIR TABLE with a note
		if p.Repair && strings.Contains(st.Text, "doesn't support repair") {
			st.NoRepair = true
		}
		out.Tables = append(out.Tables, st)
	}
	return out, nil
}

// dbRename moves every table to a new database in one statement (all or
// none) and drops the empty old one. Views, triggers, routines and events
// cannot be moved this way; such a database is refused before anything
// changes. Grants are moved by the API, which knows them.
func (a *Agent) dbRename(ctx context.Context, p rpc.DBRenameReq) (rpc.Empty, error) {
	for _, n := range []string{p.Name, p.NewName} {
		if err := ownedDB(p.Owner, n); err != nil {
			return rpc.Empty{}, err
		}
	}
	db, err := a.mysql(ctx)
	if err != nil {
		return rpc.Empty{}, err
	}
	defer db.Close()
	var cs, coll string
	if err := db.QueryRowContext(ctx, "SELECT DEFAULT_CHARACTER_SET_NAME, DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", p.Name).Scan(&cs, &coll); err == sql.ErrNoRows {
		return rpc.Empty{}, errf("not_found", "%s", p.Name)
	} else if err != nil {
		return rpc.Empty{}, err
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", p.NewName).Scan(&n); err != nil {
		return rpc.Empty{}, err
	}
	if n > 0 {
		return rpc.Empty{}, errf("already_exists", "%s", p.NewName)
	}
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM information_schema.VIEWS WHERE TABLE_SCHEMA=?) + (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)
		+ (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?) + (SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)`, p.Name, p.Name, p.Name, p.Name).Scan(&n); err != nil {
		return rpc.Empty{}, err
	}
	if n > 0 {
		return rpc.Empty{}, errf("db_has_routines", "%s", p.Name)
	}
	tables, err := column(ctx, db, "SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", p.Name)
	if err != nil {
		return rpc.Empty{}, err
	}
	if _, err := db.ExecContext(ctx, "CREATE DATABASE "+ident(p.NewName)+" CHARACTER SET "+cs+" COLLATE "+coll); err != nil {
		return rpc.Empty{}, err
	}
	if len(tables) > 0 {
		var mv []string
		for _, t := range tables {
			mv = append(mv, ident(p.Name)+"."+ident(t)+" TO "+ident(p.NewName)+"."+ident(t))
		}
		if _, err := db.ExecContext(ctx, "RENAME TABLE "+strings.Join(mv, ", ")); err != nil {
			a.dropEmptyDB(ctx, db, p.NewName)
			return rpc.Empty{}, err
		}
	}
	a.dropEmptyDB(ctx, db, p.Name)
	return rpc.Empty{}, nil
}

// dropEmptyDB drops a database only when it holds no table.
func (a *Agent) dropEmptyDB(ctx context.Context, db *sql.DB, name string) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name).Scan(&n)
	if err == nil && n == 0 {
		_, err = db.ExecContext(ctx, "DROP DATABASE "+ident(name))
	}
	if err != nil || n > 0 {
		a.Log.Warn("database left in place", "db", name, "tables", n, "err", err)
	}
}

// dbUserRename gives a user another name on every host it exists for;
// password and privileges stay.
func (a *Agent) dbUserRename(ctx context.Context, p rpc.DBRenameReq) (rpc.Empty, error) {
	for _, n := range []string{p.Name, p.NewName} {
		if err := checkDBName(n); err != nil {
			return rpc.Empty{}, errf("invalid_db_user", "%s", n)
		}
		if err := checkOwned(p.Owner, n, "invalid_db_user"); err != nil {
			return rpc.Empty{}, err
		}
	}
	db, err := a.mysql(ctx)
	if err != nil {
		return rpc.Empty{}, err
	}
	defer db.Close()
	if have, err := column(ctx, db, "SELECT Host FROM mysql.user WHERE User=?", p.NewName); err != nil {
		return rpc.Empty{}, err
	} else if len(have) > 0 {
		return rpc.Empty{}, errf("already_exists", "%s", p.NewName)
	}
	hosts, err := column(ctx, db, "SELECT Host FROM mysql.user WHERE User=?", p.Name)
	if err != nil {
		return rpc.Empty{}, err
	}
	if len(hosts) == 0 {
		return rpc.Empty{}, errf("not_found", "%s", p.Name)
	}
	var parts []string
	var args []any
	for _, h := range hosts {
		parts = append(parts, "?@? TO ?@?")
		args = append(args, p.Name, h, p.NewName, h)
	}
	_, err = db.ExecContext(ctx, "RENAME USER "+strings.Join(parts, ", "), args...)
	return rpc.Empty{}, err
}
