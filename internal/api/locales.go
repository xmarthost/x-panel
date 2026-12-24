// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Locales: the texts of the shipped languages are part of the interface. Here
// are only the differences: languages the administrator adds as a copy of one,
// and single texts changed in any of them. XML files are written and read by
// the browser, the API gets plain keys and values.

const (
	maxLocales     = 40
	maxPhrases     = 20000
	maxPhraseBytes = 4000
)

var (
	localeCodeRe = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)
	phraseKeyRe  = regexp.MustCompile(`^[a-zA-Z0-9_]+(\.[a-zA-Z0-9_-]+)+$`)
	localeNames  = map[string]string{"en": "English", "tr": "Türkçe"} // shipped ones, as in web/src/lib/i18n/locales
)

func (s *Server) mountLocales(r chi.Router) {
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/locales", "server", "Languages of the interface", nil, s.h(s.localesGet))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/locales", "server", "Copy a language into a new one", LocaleReq{}, s.h(s.localeCopy))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/locales", "server", "Default language and which ones people may choose", LocaleConfig{}, s.h(s.localesSet))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/locales/{code}", "server", "Delete a language that was added", nil, s.h(s.localeDelete))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/locales/{code}/phrases", "server", "Change texts of a language, or take changes back", PhrasesReq{}, s.h(s.phrasesSet))
}

type LocaleReq struct {
	From    string `json:"from"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Dir     string `json:"dir"`     // ltr | rtl
	Numbers string `json:"numbers"` // language tag, "" = the language itself
}

type LocaleConfig struct {
	Default string   `json:"default"`
	Off     []string `json:"off"`
}

type PhrasesReq struct {
	Set   map[string]string `json:"set"`
	Clear []string          `json:"clear,omitempty"`
}

type localeRow struct {
	Code    string `db:"code" json:"code"`
	Name    string `db:"name" json:"name"`
	Base    string `db:"base" json:"base"`
	Dir     string `db:"dir" json:"dir"`
	Numbers string `db:"numbers" json:"numbers"`
	Changed int    `db:"changed" json:"changed"`
	Own     bool   `db:"-" json:"own"`
	Off     bool   `db:"-" json:"off"`
}

func (s *Server) localeRows(ctx context.Context) ([]localeRow, error) {
	own, err := store.Select[localeRow](ctx, s.Store.R, `SELECT l.*, (SELECT COUNT(*) FROM locale_phrases p WHERE p.locale=l.code) AS changed FROM locales l ORDER BY l.name`)
	if err != nil {
		return nil, err
	}
	off := strings.Fields(s.Store.Get("locales_off", ""))
	var out []localeRow
	for _, c := range validate.UILanguages {
		out = append(out, localeRow{Code: c, Name: localeNames[c], Base: c, Dir: "ltr", Changed: int(s.count(`SELECT COUNT(*) FROM locale_phrases WHERE locale=?`, c))})
	}
	for _, l := range own {
		l.Own = true
		out = append(out, l)
	}
	for i := range out {
		out[i].Off = slices.Contains(off, out[i].Code)
	}
	return out, nil
}

// loadLocales tells the validation which languages exist besides the shipped ones.
func (s *Server) loadLocales(ctx context.Context) {
	l, err := s.localeRows(ctx)
	if err != nil {
		s.Log.Warn("languages", "err", err)
		return
	}
	var codes []string
	for _, x := range l {
		if x.Own {
			codes = append(codes, x.Code)
		}
	}
	validate.SetExtraLanguages(codes)
}

func (s *Server) metaLocales(ctx context.Context) []localeRow {
	l, err := s.localeRows(ctx)
	if err != nil {
		s.Log.Warn("languages", "err", err)
	}
	return l
}

// localePhrases answers the changed texts of a language, also before the login.
func (s *Server) localePhrases(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.phrasesOf(r.Context(), chi.URLParam(r, "code"))
}

func (s *Server) phrasesOf(ctx context.Context, code string) (map[string]string, error) {
	type row struct {
		Key   string `db:"key"`
		Value string `db:"value"`
	}
	l, err := store.Select[row](ctx, s.Store.R, `SELECT key, value FROM locale_phrases WHERE locale=?`, code)
	out := make(map[string]string, len(l))
	for _, x := range l {
		out[x.Key] = x.Value
	}
	return out, err
}

func (s *Server) localesGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.localeRows(r.Context())
	return map[string]any{"locales": l, "default": s.Store.Get("default_lang", "en")}, err
}

func (s *Server) localeByCode(ctx context.Context, code string) (localeRow, error) {
	l, err := s.localeRows(ctx)
	if err != nil {
		return localeRow{}, err
	}
	i := slices.IndexFunc(l, func(x localeRow) bool { return x.Code == code })
	if i < 0 {
		return localeRow{}, notFound()
	}
	return l[i], nil
}

func (s *Server) localeCopy(w http.ResponseWriter, r *http.Request) (any, error) {
	var in LocaleReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case !localeCodeRe.MatchString(in.Code):
		return nil, badField("invalid_language", "code")
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 60 || strings.ContainsFunc(in.Name, func(c rune) bool { return c < ' ' }):
		return nil, badField("invalid_name", "name")
	case in.Dir != "ltr" && in.Dir != "rtl":
		return nil, badField("bad_params", "dir")
	case in.Numbers != "" && !localeCodeRe.MatchString(in.Numbers):
		return nil, badField("invalid_language", "numbers")
	}
	from, err := s.localeByCode(r.Context(), in.From)
	if err != nil {
		return nil, badField("invalid_language", "from")
	}
	if _, err := s.localeByCode(r.Context(), in.Code); err == nil {
		return nil, conflict("already_exists")
	}
	if s.count(`SELECT COUNT(*) FROM locales`) >= maxLocales {
		return nil, limitReached("locales")
	}
	err = s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO locales(code,name,base,dir,numbers) VALUES(?,?,?,?,?)`, in.Code, in.Name, from.Base, in.Dir, in.Numbers); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), `INSERT INTO locale_phrases(locale,key,value) SELECT ?, key, value FROM locale_phrases WHERE locale=?`, in.Code, from.Code)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.loadLocales(r.Context())
	s.audit(r, "server.locale_add", in.Code, "from="+from.Code, true)
	return s.localesGet(w, r)
}

func (s *Server) localesSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in LocaleConfig
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	l, err := s.localeRows(r.Context())
	if err != nil {
		return nil, err
	}
	known := func(c string) bool { return slices.ContainsFunc(l, func(x localeRow) bool { return x.Code == c }) }
	if !known(in.Default) || slices.Contains(in.Off, in.Default) {
		return nil, badField("invalid_language", "default")
	}
	slices.Sort(in.Off)
	in.Off = slices.Compact(in.Off)
	for _, c := range in.Off {
		if !known(c) {
			return nil, badField("invalid_language", "off")
		}
	}
	m := map[string]string{"default_lang": in.Default, "locales_off": strings.Join(in.Off, " ")}
	if err := s.setAll(sortedKeys(m), m); err != nil {
		return nil, err
	}
	s.audit(r, "server.locales", in.Default, "off="+m["locales_off"], true)
	return s.localesGet(w, r)
}

func (s *Server) localeDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.localeByCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		return nil, err
	}
	if !l.Own {
		return nil, conflict("locale_shipped")
	}
	def := s.Store.Get("default_lang", "en") == l.Code
	err = s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		// whoever used it gets the language it was made from
		for _, q := range []string{`DELETE FROM locale_phrases WHERE locale=?2 AND ?1<>''`, `DELETE FROM locales WHERE code=?2 AND ?1<>''`, `UPDATE users SET lang=?1 WHERE lang=?2`, `UPDATE packages SET lang=?1 WHERE lang=?2`} {
			if _, err := tx.ExecContext(r.Context(), q, l.Base, l.Code); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	off := slices.DeleteFunc(strings.Fields(s.Store.Get("locales_off", "")), func(c string) bool { return c == l.Code || def && c == l.Base })
	m := map[string]string{"locales_off": strings.Join(off, " ")}
	if def {
		m["default_lang"] = l.Base
	}
	if err := s.setAll(sortedKeys(m), m); err != nil {
		return nil, err
	}
	s.loadLocales(r.Context())
	s.audit(r, "server.locale_delete", l.Code, "", true)
	return s.localesGet(w, r)
}

func (s *Server) phrasesSet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PhrasesReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	l, err := s.localeByCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		return nil, err
	}
	for k, v := range in.Set {
		if len(k) > 200 || !phraseKeyRe.MatchString(k) || strings.HasPrefix(k, "_meta") {
			return nil, badField("bad_params", "set")
		}
		if strings.TrimSpace(v) == "" || len(v) > maxPhraseBytes || !utf8.ValidString(v) {
			return nil, badField("invalid_phrase", "set")
		}
	}
	if len(in.Set) > maxPhrases {
		return nil, tooLong("set", maxPhrases)
	}
	err = s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		for _, k := range in.Clear {
			if _, err := tx.ExecContext(r.Context(), `DELETE FROM locale_phrases WHERE locale=? AND key=?`, l.Code, k); err != nil {
				return err
			}
		}
		for _, k := range sortedKeys(in.Set) {
			if _, err := tx.ExecContext(r.Context(), `INSERT INTO locale_phrases(locale,key,value) VALUES(?,?,?) ON CONFLICT(locale,key) DO UPDATE SET value=excluded.value`, l.Code, k, in.Set[k]); err != nil {
				return err
			}
		}
		n, err := txCount(r.Context(), tx, `SELECT COUNT(*) FROM locale_phrases WHERE locale=?`, l.Code)
		if err == nil && n > maxPhrases {
			return tooLong("set", maxPhrases)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	s.audit(r, "server.locale_texts", l.Code, strconv.Itoa(len(in.Set))+" changed, "+strconv.Itoa(len(in.Clear))+" taken back", true)
	return s.phrasesOf(r.Context(), l.Code)
}
