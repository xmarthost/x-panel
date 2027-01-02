// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/certs"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// The certificate store of an account: ~/ssl/{keys,certs,csrs}. The files are
// the account's own and are read and written as the account; the web server
// uses its own copy, made when a certificate is installed.

type SSLKeyReq struct {
	Type        string `json:"type"` // for a new key
	Text        string `json:"text"` // or an own key
	Description string `json:"description"`
}

// SSLSubjectReq describes a new request or self-signed certificate.
type SSLSubjectReq struct {
	Key         string   `json:"key"` // id of a key, "" = make one
	Names       []string `json:"names"`
	City        string   `json:"city"`
	State       string   `json:"state"`
	Country     string   `json:"country"`
	Company     string   `json:"company"`
	Division    string   `json:"division"`
	Email       string   `json:"email"`
	Description string   `json:"description"`
}

type SSLCertReq struct {
	Text        string         `json:"text"`
	Description string         `json:"description"`
	Generate    *SSLSubjectReq `json:"generate"`
}

type SSLNoteReq struct {
	Description string `json:"description"`
}

type SSLInstallReq struct {
	DomainID int64  `json:"domain_id"`
	Cert     string `json:"cert"`
	Key      string `json:"key"` // "" = the matching key of the store
	Bundle   string `json:"bundle"`
}

type SSLPrefsReq struct {
	KeyType string `json:"key_type"` // "" = the server's default
}

const (
	sslMaxText  = 128 << 10
	sslMaxItems = 200
)

var (
	sslExt   = map[string]string{"keys": ".key", "certs": ".crt", "csrs": ".csr"}
	reSSLID  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	reNation = regexp.MustCompile(`^[A-Z]{2}$`)
)

func (s *Server) mountSSL(r chi.Router) {
	const tg = "ssl"
	s.op(r, "GET", "/user/ssl/store", tg, "Private keys, certificates and signing requests of the account", nil, s.h(s.sslStore))
	s.op(r, "PUT", "/user/ssl/settings", tg, "Set the type of new keys", SSLPrefsReq{}, s.h(s.sslPrefsSet))
	s.op(r, "POST", "/user/ssl/keys", tg, "Make or import a private key", SSLKeyReq{}, s.h(s.mayInstallSSL(s.sslKeyAdd)))
	s.op(r, "POST", "/user/ssl/certs", tg, "Import a certificate or make a self-signed one", SSLCertReq{}, s.h(s.mayInstallSSL(s.sslCertAdd)))
	s.op(r, "POST", "/user/ssl/csrs", tg, "Make a certificate signing request", SSLSubjectReq{}, s.h(s.mayInstallSSL(s.sslCSRAdd)))
	s.op(r, "GET", "/user/ssl/store/{kind}/{id}", tg, "One key, certificate or request as text", nil, s.h(s.sslItem))
	s.op(r, "PUT", "/user/ssl/store/{kind}/{id}", tg, "Change the description of a key, certificate or request", SSLNoteReq{}, s.h(s.sslNote))
	s.op(r, "DELETE", "/user/ssl/store/{kind}/{id}", tg, "Delete a key, certificate or request", nil, s.h(s.sslDelete))
	s.op(r, "POST", "/user/ssl/install", tg, "Install an own certificate on a site", SSLInstallReq{}, s.h(s.mayInstallSSL(s.sslInstallOwn)))
	s.op(r, "GET", "/user/ssl/install/{id}", tg, "The certificate a site uses now", nil, s.h(s.sslInstalled))
	s.op(r, "DELETE", "/user/ssl/install/{id}", tg, "Take the certificate off a site", nil, s.h(s.mayInstallSSL(s.sslUninstallOwn)))
}

// ---- the files -------------------------------------------------------------------

func (s *Server) sslFile(r *http.Request, op rpc.FileOp) (rpc.FileResult, error) {
	op.User = userOf(r).Username
	var res rpc.FileResult
	err := s.agentCall(r, rpc.MFiles, op, &res)
	return res, err
}

func (s *Server) sslRead(r *http.Request, kind, id string) ([]byte, error) {
	if sslExt[kind] == "" || !reSSLID.MatchString(id) {
		return nil, notFound()
	}
	res, err := s.sslFile(r, rpc.FileOp{Op: "read", Path: "ssl/" + kind + "/" + id + sslExt[kind]})
	return []byte(res.Content), err
}

func (s *Server) sslWrite(r *http.Request, kind, id string, text []byte, note string) error {
	have, err := s.accountFiles(r, "ssl/"+kind)
	if err != nil {
		return err
	}
	name := id + sslExt[kind]
	known := slices.ContainsFunc(have, func(f rpc.FileEntry) bool { return f.Name == name })
	if len(have) >= sslMaxItems && !known {
		return limitReached("ssl_" + kind)
	}
	// the folder is closed before a key goes in
	for _, op := range []rpc.FileOp{{Op: "mkdir", Path: "ssl/" + kind}, {Op: "chmod", Paths: []string{"ssl", "ssl/" + kind}, Path: "ssl", Mode: 0o700},
		{Op: "write", Path: "ssl/" + kind + "/" + name, Content: string(text)}, {Op: "chmod", Path: "ssl/" + kind + "/" + name, Mode: 0o600}} {
		if _, err := s.sslFile(r, op); err != nil {
			return err
		}
	}
	if note == "" && known {
		return nil
	}
	return s.sslSetNote(r.Context(), userOf(r).ID, kind, id, note)
}

func (s *Server) sslSetNote(ctx context.Context, uid int64, kind, id, note string) error {
	_, err := s.Store.DB.ExecContext(ctx, `INSERT INTO ssl_notes(user_id,kind,item,note) VALUES(?,?,?,?) ON CONFLICT(user_id,kind,item) DO UPDATE SET note=excluded.note`, uid, kind, id, note)
	return err
}

func (s *Server) sslNotes(ctx context.Context, uid int64) map[string]string {
	type row struct {
		Kind string `db:"kind"`
		Item string `db:"item"`
		Note string `db:"note"`
	}
	out := map[string]string{}
	rows, _ := store.Select[row](ctx, s.Store.DB, `SELECT kind, item, note FROM ssl_notes WHERE user_id=?`, uid)
	for _, x := range rows {
		out[x.Kind+"/"+x.Item] = x.Note
	}
	return out
}

type sslItemInfo struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	KeyType     string   `json:"key_type"`
	KeyID       string   `json:"key_id"`
	HasKey      bool     `json:"has_key"`
	Names       []string `json:"names"`
	Issuer      string   `json:"issuer,omitempty"`
	SelfSigned  bool     `json:"self_signed"`
	NotBefore   string   `json:"not_before,omitempty"`
	NotAfter    string   `json:"not_after,omitempty"`
	Created     int64    `json:"created"`
}

func certItem(c *x509.Certificate) sslItemInfo {
	iss := c.Issuer.CommonName
	if len(c.Issuer.Organization) > 0 {
		iss = strings.TrimSpace(c.Issuer.Organization[0] + " " + iss)
	}
	n := certs.Names(c)
	if n == nil {
		n = []string{}
	}
	return sslItemInfo{ID: certs.CertID(c), KeyType: certs.KeyType(c.PublicKey), KeyID: certs.KeyID(c.PublicKey), Names: n, Issuer: iss,
		SelfSigned: certs.SelfSigned(c), NotBefore: c.NotBefore.UTC().Format(time.RFC3339), NotAfter: c.NotAfter.UTC().Format(time.RFC3339)}
}

func (s *Server) sslList(r *http.Request) (map[string][]sslItemInfo, error) {
	notes := s.sslNotes(r.Context(), userOf(r).ID)
	out := map[string][]sslItemInfo{"keys": {}, "certs": {}, "csrs": {}}
	have := map[string]bool{}
	for _, kind := range []string{"keys", "certs", "csrs"} {
		files, err := s.accountFiles(r, "ssl/"+kind)
		if err != nil {
			return nil, err
		}
		for i, f := range files {
			id, ok := strings.CutSuffix(f.Name, sslExt[kind])
			if !ok || !reSSLID.MatchString(id) || f.IsDir || f.Size > sslMaxText || i > 2*sslMaxItems {
				continue
			}
			b, err := s.sslRead(r, kind, id)
			if err != nil {
				continue
			}
			it := sslItemInfo{Names: []string{}}
			switch kind {
			case "keys":
				k, err := certs.ParseKey(b)
				if err != nil {
					continue
				}
				it.KeyType, it.KeyID = certs.KeyType(k.Public()), certs.KeyID(k.Public())
				have[it.KeyID] = true
			case "certs":
				c, err := certs.ParseCerts(b)
				if err != nil {
					continue
				}
				it = certItem(c[0])
			case "csrs":
				q, err := certs.ParseCSR(b)
				if err != nil {
					continue
				}
				it.KeyType, it.KeyID = certs.KeyType(q.PublicKey), certs.KeyID(q.PublicKey)
				if q.DNSNames != nil {
					it.Names = q.DNSNames
				}
			}
			it.ID, it.Description, it.Created, it.HasKey = id, notes[kind+"/"+id], f.ModUnix, have[it.KeyID]
			out[kind] = append(out[kind], it)
		}
	}
	return out, nil
}

// mayInstallSSL: Tweak Settings can keep own certificates to the administrator.
func (s *Server) mayInstallSSL(next func(http.ResponseWriter, *http.Request) (any, error)) func(http.ResponseWriter, *http.Request) (any, error) {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		if ss := sessionOf(r); !s.tweakOn("allow_ssl_install") && realmOf(r) == RealmUser && (ss == nil || ss.ImpersonatorID == 0) {
			return nil, &apiError{Status: 403, Code: "ssl_install_off"}
		}
		return next(w, r)
	}
}

func (s *Server) sslKeyTypeOf(ctx context.Context, uid int64) string {
	var k string
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT key_type FROM ssl_prefs WHERE user_id=?`, uid).Scan(&k)
	if k == "" {
		k = s.tweakStr("ssl_key_type")
	}
	return k
}

func (s *Server) sslStore(w http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.sslList(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"keys": l["keys"], "certs": l["certs"], "csrs": l["csrs"], "key_types": certs.KeyTypes, "key_type": s.sslKeyTypeOf(r.Context(), userOf(r).ID)}, nil
}

func (s *Server) sslPrefsSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSLPrefsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.KeyType != "" && !slices.Contains(certs.KeyTypes, in.KeyType) {
		return nil, badField("bad_params", "key_type")
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO ssl_prefs(user_id,key_type) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET key_type=excluded.key_type`, userOf(r).ID, in.KeyType); err != nil {
		return nil, err
	}
	s.audit(r, "ssl.settings", in.KeyType, "", true)
	return map[string]any{"key_type": in.KeyType}, nil
}

// sslErr turns a problem of the pasted text into an API error.
func sslErr(err error, field string) error {
	for _, e := range []error{certs.ErrKey, certs.ErrKeyLocked, certs.ErrCert, certs.ErrMismatch, certs.ErrExpired, certs.ErrName, certs.ErrWeak} {
		if errors.Is(err, e) {
			return badField(e.Error(), field)
		}
	}
	return err
}

func (s *Server) sslNewKey(r *http.Request, kind, note string) (crypto.Signer, string, error) {
	if kind == "" {
		if kind = s.sslKeyTypeOf(r.Context(), userOf(r).ID); kind == "" {
			kind = certs.KeyTypes[0]
		}
	}
	if !slices.Contains(certs.KeyTypes, kind) {
		return nil, "", badField("bad_params", "type")
	}
	k, err := certs.NewKey(kind)
	if err != nil {
		return nil, "", err
	}
	return k, certs.KeyID(k.Public()), s.sslSaveKey(r, k, note)
}

func (s *Server) sslSaveKey(r *http.Request, k crypto.Signer, note string) error {
	b, err := certs.KeyPEM(k)
	if err != nil {
		return sslErr(err, "text")
	}
	return s.sslWrite(r, "keys", certs.KeyID(k.Public()), b, note)
}

func cleanNote(n string) (string, error) {
	n = strings.TrimSpace(strings.Join(strings.Fields(n), " "))
	return n, maxLen("description", n, 255)
}

func (s *Server) sslKeyAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSLKeyReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	note, err := cleanNote(in.Description)
	if err != nil {
		return nil, err
	}
	id := ""
	if in.Text != "" {
		if err := maxLen("text", in.Text, sslMaxText); err != nil {
			return nil, err
		}
		k, err := certs.ParseKey([]byte(in.Text))
		if err != nil {
			return nil, sslErr(err, "text")
		}
		if err := s.sslSaveKey(r, k, note); err != nil {
			return nil, err
		}
		id = certs.KeyID(k.Public())
	} else if _, id, err = s.sslNewKey(r, in.Type, note); err != nil {
		return nil, err
	}
	s.audit(r, "ssl.key_add", id, "", true)
	return map[string]any{"id": id}, nil
}

// sslForm checks the names and the subject of a form.
func sslForm(in *SSLSubjectReq) ([]string, certs.Subject, error) {
	var none certs.Subject
	names := []string{}
	for _, n := range in.Names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" || slices.Contains(names, n) {
			continue
		}
		if validate.Domain(strings.TrimPrefix(n, "*.")) != nil {
			return nil, none, badField("invalid_domain", "names")
		}
		names = append(names, n)
	}
	if len(names) == 0 {
		return nil, none, badField("invalid_domain", "names")
	}
	if len(names) > 100 {
		return nil, none, limitReached("ssl_names")
	}
	sub := certs.Subject{City: strings.TrimSpace(in.City), State: strings.TrimSpace(in.State), Country: strings.ToUpper(strings.TrimSpace(in.Country)),
		Company: strings.TrimSpace(in.Company), Division: strings.TrimSpace(in.Division), Email: strings.TrimSpace(in.Email)}
	if sub.Country != "" && !reNation.MatchString(sub.Country) {
		return nil, none, badField("bad_params", "country")
	}
	if sub.Email != "" && validate.Email(sub.Email) != nil {
		return nil, none, badField("invalid_email", "email")
	}
	for f, v := range map[string]string{"city": sub.City, "state": sub.State, "company": sub.Company, "division": sub.Division} {
		if err := maxLen(f, v, 64); err != nil {
			return nil, none, err
		}
	}
	return names, sub, nil
}

// sslSubject checks a form and finds or makes its key.
func (s *Server) sslSubject(r *http.Request, in *SSLSubjectReq) (crypto.Signer, []string, certs.Subject, error) {
	names, sub, err := sslForm(in)
	if err != nil {
		return nil, nil, sub, err
	}
	if in.Key == "" {
		k, _, err := s.sslNewKey(r, "", names[0])
		return k, names, sub, err
	}
	b, err := s.sslRead(r, "keys", in.Key)
	if err != nil {
		return nil, nil, sub, err
	}
	k, err := certs.ParseKey(b)
	return k, names, sub, sslErr(err, "key")
}

func (s *Server) sslCertAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSLCertReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	text, desc := []byte(in.Text), in.Description
	if in.Generate != nil {
		desc = in.Generate.Description
		k, names, sub, err := s.sslSubject(r, in.Generate)
		if err != nil {
			return nil, err
		}
		if text, err = certs.NewSelfSigned(k, names, sub, s.Now()); err != nil {
			return nil, err
		}
	}
	note, err := cleanNote(desc)
	if err != nil {
		return nil, err
	}
	if len(text) > sslMaxText {
		return nil, tooLong("text", sslMaxText)
	}
	c, err := certs.ParseCerts(text)
	if err != nil {
		return nil, sslErr(err, "text")
	}
	id := certs.CertID(c[0])
	if err := s.sslWrite(r, "certs", id, certs.CertPEM(c...), note); err != nil {
		return nil, err
	}
	s.audit(r, "ssl.cert_add", id, strings.Join(certs.Names(c[0]), " "), true)
	return map[string]any{"id": id}, nil
}

func (s *Server) sslCSRAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSLSubjectReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	note, err := cleanNote(in.Description)
	if err != nil {
		return nil, err
	}
	k, names, sub, err := s.sslSubject(r, &in)
	if err != nil {
		return nil, err
	}
	b, err := certs.NewCSR(k, names, sub)
	if err != nil {
		return nil, err
	}
	q, err := certs.ParseCSR(b)
	if err != nil {
		return nil, err
	}
	id := certs.CertID(&x509.Certificate{Raw: q.Raw})
	if err := s.sslWrite(r, "csrs", id, b, note); err != nil {
		return nil, err
	}
	s.audit(r, "ssl.csr_add", id, strings.Join(names, " "), true)
	return map[string]any{"id": id}, nil
}

func (s *Server) sslItem(w http.ResponseWriter, r *http.Request) (any, error) {
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	b, err := s.sslRead(r, kind, id)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": id, "text": string(b), "description": s.sslNotes(r.Context(), userOf(r).ID)[kind+"/"+id]}
	switch kind {
	case "keys":
		s.audit(r, "ssl.key_view", id, "", true)
	case "certs":
		if c, err := certs.ParseCerts(b); err == nil {
			out["cert"] = certItem(c[0])
		}
	case "csrs":
		if q, err := certs.ParseCSR(b); err == nil {
			out["names"], out["subject"] = q.DNSNames, q.Subject.String()
		}
	}
	return out, nil
}

func (s *Server) sslNote(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSLNoteReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	if _, err := s.sslRead(r, kind, id); err != nil {
		return nil, err
	}
	note, err := cleanNote(in.Description)
	if err != nil {
		return nil, err
	}
	if err := s.sslSetNote(r.Context(), userOf(r).ID, kind, id, note); err != nil {
		return nil, err
	}
	s.audit(r, "ssl.describe", id, note, true)
	return map[string]any{"ok": true}, nil
}

func (s *Server) sslDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	kind, id := chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	if sslExt[kind] == "" || !reSSLID.MatchString(id) {
		return nil, notFound()
	}
	if _, err := s.sslFile(r, rpc.FileOp{Op: "delete", Path: "ssl/" + kind + "/" + id + sslExt[kind]}); err != nil {
		return nil, err
	}
	_, _ = s.Store.DB.ExecContext(r.Context(), `DELETE FROM ssl_notes WHERE user_id=? AND kind=? AND item=?`, userOf(r).ID, kind, id)
	s.audit(r, "ssl.delete", kind+" "+id, "", true)
	return map[string]any{"ok": true}, nil
}

// ---- on a site -------------------------------------------------------------------

func (s *Server) sslSite(r *http.Request, id int64) (store.Domain, error) {
	d, err := s.ownDomain(r, id)
	if err == nil && d.Kind == "alias" {
		err = notFound()
	}
	return d, err
}

func (s *Server) sslInstallOwn(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SSLInstallReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	d, err := s.sslSite(r, in.DomainID)
	if err != nil {
		return nil, err
	}
	for f, v := range map[string]string{"cert": in.Cert, "key": in.Key, "bundle": in.Bundle} {
		if err := maxLen(f, v, sslMaxText); err != nil {
			return nil, err
		}
	}
	list, err := certs.ParseCerts([]byte(in.Cert))
	if err != nil {
		return nil, sslErr(err, "cert")
	}
	leaf := list[0]
	u := userOf(r)
	if strings.TrimSpace(in.Key) == "" {
		b, err := s.sslRead(r, "keys", certs.KeyID(leaf.PublicKey))
		if err != nil {
			if agentCode(err) == "not_found" {
				return nil, badField("ssl_no_key", "key")
			}
			return nil, err
		}
		in.Key = string(b)
	}
	key, err := certs.ParseKey([]byte(in.Key))
	if err != nil {
		return nil, sslErr(err, "key")
	}
	if _, _, err := certs.Chain([]byte(in.Cert), []byte(in.Bundle), key, d.Name, nil, s.Now()); err != nil {
		f := "cert"
		if errors.Is(err, certs.ErrMismatch) {
			f = "key"
		}
		return nil, sslErr(err, f)
	}
	var out rpc.SSLInstalled
	if err := s.agentCall(r, rpc.MSSLInstall, rpc.SSLInstall{User: u.Username, Domain: d.Name, Cert: in.Cert, Key: in.Key, Bundle: in.Bundle, Later: r.Context().Value(kLater) != nil}, &out); err != nil {
		s.audit(r, "ssl.install", d.Name, agentCode(err), false)
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE domains SET ssl_status='active', ssl_expires=?, ssl_error='', ssl_own=1, ssl_names='' WHERE id=?`, out.Info.NotAfter, d.ID); err != nil {
		return nil, err
	}
	// both are kept in the store too; a full store does not undo the installation
	if err := s.sslSaveKey(r, key, ""); err != nil {
		s.Log.Info("ssl store", "user", u.Username, "err", err)
	}
	if err := s.sslWrite(r, "certs", certs.CertID(leaf), certs.CertPEM(list...), ""); err != nil {
		s.Log.Info("ssl store", "user", u.Username, "err", err)
	}
	s.audit(r, "ssl.install", d.Name, out.Info.Issuer, true)
	if r.Context().Value(kLater) != nil {
		return out, nil // the caller writes the sites once, after the last certificate
	}
	return out, s.applyWeb(r.Context(), u)
}

func (s *Server) sslInstalled(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.sslSite(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	var c rpc.SSLChain
	if err := s.agentCall(r, rpc.MSSLShow, rpc.SSLRef{User: userOf(r).Username, Domain: d.Name}, &c); err != nil {
		return nil, err
	}
	list, err := certs.ParseCerts([]byte(c.Chain))
	if err != nil {
		return nil, notFound()
	}
	return map[string]any{"cert": certItem(list[0]), "text": string(certs.CertPEM(list[0])), "bundle": string(certs.CertPEM(list[1:]...))}, nil
}

func (s *Server) sslUninstallOwn(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.sslSite(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	u := userOf(r)
	ctx, cancel := undoCtx(r.Context())
	defer cancel()
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE domains SET ssl_status='none', ssl_expires='', ssl_error='', ssl_own=0, ssl_names='' WHERE id=?`, d.ID); err != nil {
		return nil, err
	}
	// first the site stops using the files, then they go
	if err := s.applyWeb(ctx, u); err != nil {
		_, _ = s.Store.DB.ExecContext(ctx, `UPDATE domains SET ssl_status=?, ssl_expires=?, ssl_own=?, ssl_names=? WHERE id=?`, d.SSLStatus, d.SSLExpires, d.SSLOwn, d.SSLNames, d.ID)
		return nil, err
	}
	if err := s.agentCallCtx(ctx, rpc.MSSLUninstall, rpc.SSLRef{User: u.Username, Domain: d.Name}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "ssl.uninstall", d.Name, "", true)
	return map[string]any{"ok": true}, nil
}

// siteNames are the names one site answers to: its own, www and the aliases.
func siteNames(d store.Domain, aliases []store.Domain) []string {
	n := []string{d.Name}
	if d.Kind != "sub" {
		n = append(n, "www."+d.Name)
	}
	for _, a := range aliases {
		if a.Kind == "alias" && a.ParentID != nil && *a.ParentID == d.ID {
			n = append(n, a.Name, "www."+a.Name)
		}
	}
	return n
}
