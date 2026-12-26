// SPDX-License-Identifier: Apache-2.0

package api

// Manage Account Enhancements: a named set of functions that single accounts
// get on top of what the feature list of their package allows.

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

type EnhancementReq struct {
	Name     string   `json:"name"`
	Features []string `json:"features"`
}

type EnhancementAccounts struct {
	Accounts []int64 `json:"accounts"`
}

type enhancement struct {
	ID       int64    `db:"id" json:"id"`
	Name     string   `db:"name" json:"name"`
	JSON     string   `db:"features" json:"-"`
	Features []string `db:"-" json:"features"`
	Accounts []int64  `db:"-" json:"accounts"`
	Created  int64    `db:"created_at" json:"created_at"`
}

func (s *Server) mountEnhancements(r chi.Router) {
	op := func(perm, method, path, text string, body any, h func(http.ResponseWriter, *http.Request) (any, error)) {
		s.opPerm(r, perm, method, "/admin/enhancements"+path, "accounts", "Account Enhancements: "+text, body, s.h(h))
	}
	op(rbac.ServerRead, "GET", "", "all, with the accounts that have them", nil, s.enhList)
	op(rbac.ServerWrite, "POST", "", "create", EnhancementReq{}, s.enhSave)
	op(rbac.ServerWrite, "PUT", "/{id}", "change", EnhancementReq{}, s.enhSave)
	op(rbac.ServerWrite, "DELETE", "/{id}", "delete", nil, s.enhDelete)
	op(rbac.ServerWrite, "PUT", "/{id}/accounts", "set the accounts that have it", EnhancementAccounts{}, s.enhAccounts)
}

// enhanced takes away from off what the account got.
func (s *Server) enhanced(ctx context.Context, u *store.User, off []string) ([]string, error) {
	type row struct {
		F string `db:"features"`
	}
	l, err := store.Select[row](ctx, s.Store.R, `SELECT e.features FROM enhancements e JOIN account_enhancements a ON a.enh_id=e.id WHERE a.user_id=?`, u.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		f := asStrings(x.F)
		off = slices.DeleteFunc(off, func(id string) bool { return slices.Contains(f, id) })
	}
	return off, nil
}

func (s *Server) enhList(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[enhancement](r.Context(), s.Store.DB, `SELECT * FROM enhancements ORDER BY name`)
	if err != nil {
		return nil, err
	}
	type link struct {
		E int64 `db:"enh_id"`
		U int64 `db:"user_id"`
	}
	links, err := store.Select[link](r.Context(), s.Store.DB, `SELECT enh_id, user_id FROM account_enhancements`)
	if err != nil {
		return nil, err
	}
	for i := range l {
		l[i].Features, l[i].Accounts = asStrings(l[i].JSON), []int64{}
		for _, x := range links {
			if x.E == l[i].ID {
				l[i].Accounts = append(l[i].Accounts, x.U)
			}
		}
	}
	ids := []string{}
	for _, f := range panelFeatures {
		ids = append(ids, f.ID)
	}
	return map[string]any{"enhancements": l, "features": ids}, nil
}

func (s *Server) enhSave(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in EnhancementReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if err := validate.PackageName(in.Name); err != nil {
		return nil, fieldErr(err, "name", 64)
	}
	f, err := cleanFeatures(in.Features)
	if err != nil {
		return nil, badField("bad_params", "features")
	}
	if len(f) == 0 {
		return nil, badField("enh_empty", "features")
	}
	id := int64(0)
	if chi.URLParam(r, "id") != "" {
		id = idParam(r, "id")
		if s.count(`SELECT COUNT(*) FROM enhancements WHERE id=?`, id) == 0 {
			return nil, notFound()
		}
	}
	if s.count(`SELECT COUNT(*) FROM enhancements WHERE name=? AND id<>?`, in.Name, id) > 0 {
		return nil, &apiError{Status: 409, Code: "already_exists", Field: "name"}
	}
	if id == 0 {
		res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO enhancements(name,features,created_at) VALUES(?,?,?)`, in.Name, mustJSON(f), s.Now().Unix())
		if err != nil {
			return nil, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return nil, err
		}
	} else if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE enhancements SET name=?, features=? WHERE id=?`, in.Name, mustJSON(f), id); err != nil {
		return nil, err
	}
	s.audit(r, "enhancement.save", in.Name, strings.Join(f, " "), true)
	return map[string]any{"id": id}, nil
}

func (s *Server) enhDelete(_ http.ResponseWriter, r *http.Request) (any, error) {
	e, err := store.One[enhancement](r.Context(), s.Store.DB, `SELECT * FROM enhancements WHERE id=?`, idParam(r, "id"))
	if err != nil {
		return nil, notFound()
	}
	for _, q := range []string{`DELETE FROM account_enhancements WHERE enh_id=?`, `DELETE FROM enhancements WHERE id=?`} {
		if _, err := s.Store.DB.ExecContext(r.Context(), q, e.ID); err != nil {
			return nil, err
		}
	}
	s.audit(r, "enhancement.delete", e.Name, "", true)
	return nil, nil
}

func (s *Server) enhAccounts(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in EnhancementAccounts
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	e, err := store.One[enhancement](r.Context(), s.Store.DB, `SELECT * FROM enhancements WHERE id=?`, idParam(r, "id"))
	if err != nil {
		return nil, notFound()
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // after Commit it does nothing
	if _, err := tx.Exec(`DELETE FROM account_enhancements WHERE enh_id=?`, e.ID); err != nil {
		return nil, err
	}
	for _, id := range in.Accounts {
		res, err := tx.Exec(`INSERT OR IGNORE INTO account_enhancements(enh_id,user_id) SELECT ?, id FROM users WHERE id=? AND system_user=1`, e.ID, id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, badField("invalid_value", "accounts")
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.audit(r, "enhancement.accounts", e.Name, "", true)
	return map[string]any{"ok": true}, nil
}
