// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/certs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Certificates and signing requests the administrator makes for the server
// itself (SSL/TLS). Private keys stay in the secret store.

type ServerSSLReq struct {
	SSLSubjectReq
	KeyType string `json:"key_type"` // "" = the server's default
	SendTo  string `json:"send_to"`  // "" = send no message
}

type serverSSLRow struct {
	Kind    string `db:"kind"`
	ID      string `db:"id"`
	KeyID   string `db:"key_id"`
	Text    string `db:"text"`
	Note    string `db:"note"`
	Created int64  `db:"created"`
}

func serverKeyName(id string) string { return "server:ssl:key:" + id }

func (s *Server) mountServerSSL(r chi.Router) {
	const tg = "ssl"
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/ssl/store", tg, "Certificates in use by the sites, and the keys, certificates and requests of the server", nil, s.h(s.serverSSLList))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/ssl/generate", tg, "Make a private key, a self-signed certificate and a signing request", ServerSSLReq{}, s.h(s.serverSSLMake))
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/ssl/store/{kind}/{id}", tg, "One key, certificate or request as text", nil, s.h(s.serverSSLItem))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/ssl/store/{kind}/{id}", tg, "Delete a key, certificate or request of the server", nil, s.h(s.serverSSLDelete))
}

func (s *Server) serverSSLList(_ http.ResponseWriter, r *http.Request) (any, error) {
	type site struct {
		ID      int64  `db:"id" json:"id"`
		UserID  int64  `db:"user_id" json:"user_id"`
		Domain  string `db:"name" json:"domain"`
		Owner   string `db:"username" json:"owner"`
		Expires string `db:"ssl_expires" json:"not_after"`
		Own     bool   `db:"ssl_own" json:"own"`
	}
	sites, err := store.Select[site](r.Context(), s.Store.R, `SELECT d.id, d.user_id, d.name, u.username, d.ssl_expires, d.ssl_own FROM domains d JOIN users u ON u.id=d.user_id
		WHERE d.kind<>'alias' AND d.ssl_status='active' ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	rows, err := store.Select[serverSSLRow](r.Context(), s.Store.R, `SELECT * FROM server_ssl ORDER BY created DESC, id`)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, x := range rows {
		have[x.KeyID] = have[x.KeyID] || x.Kind == "keys"
	}
	out := map[string][]sslItemInfo{"keys": {}, "certs": {}, "csrs": {}}
	for _, x := range rows {
		it := sslItemInfo{Names: []string{}, KeyID: x.KeyID}
		switch x.Kind {
		case "keys":
			it.KeyType = x.Text
		case "certs":
			if c, err := certs.ParseCerts([]byte(x.Text)); err == nil {
				it = certItem(c[0])
			}
		case "csrs":
			if q, err := certs.ParseCSR([]byte(x.Text)); err == nil {
				it.KeyType, it.Names = certs.KeyType(q.PublicKey), append(it.Names, q.DNSNames...)
			}
		}
		it.ID, it.Description, it.Created, it.HasKey = x.ID, x.Note, x.Created, have[x.KeyID]
		out[x.Kind] = append(out[x.Kind], it)
	}
	return map[string]any{"sites": sites, "keys": out["keys"], "certs": out["certs"], "csrs": out["csrs"]}, nil
}

func (s *Server) serverSSLMake(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ServerSSLReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	names, sub, err := sslForm(&in.SSLSubjectReq)
	if err != nil {
		return nil, err
	}
	if in.SendTo = strings.TrimSpace(in.SendTo); in.SendTo != "" && validate.Email(in.SendTo) != nil {
		return nil, badField("invalid_email", "send_to")
	}
	if in.KeyType == "" {
		in.KeyType = s.tweakStr("ssl_key_type")
	}
	if !slices.Contains(certs.KeyTypes, in.KeyType) {
		return nil, badField("bad_params", "key_type")
	}
	st, ok := s.secretsUsable()
	if !ok {
		return nil, conflict("secrets_unavailable")
	}
	if s.count(`SELECT COUNT(*) FROM server_ssl WHERE kind='keys'`) >= sslMaxItems {
		return nil, limitReached("ssl_keys")
	}
	k, err := certs.NewKey(in.KeyType)
	if err != nil {
		return nil, err
	}
	key, err := certs.KeyPEM(k)
	if err != nil {
		return nil, err
	}
	cert, err := certs.NewSelfSigned(k, names, sub, s.Now())
	if err != nil {
		return nil, err
	}
	csr, err := certs.NewCSR(k, names, sub)
	if err != nil {
		return nil, err
	}
	c, err := certs.ParseCerts(cert)
	if err != nil {
		return nil, err
	}
	q, err := certs.ParseCSR(csr)
	if err != nil {
		return nil, err
	}
	kid := certs.KeyID(k.Public())
	if err := st.Put(r.Context(), serverKeyName(kid), key); err != nil {
		return nil, err
	}
	now, reqID := s.Now().Unix(), certs.CertID(&x509.Certificate{Raw: q.Raw})
	err = s.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		for _, x := range []serverSSLRow{{"keys", kid, kid, in.KeyType, names[0], now}, {"certs", certs.CertID(c[0]), kid, string(cert), names[0], now}, {"csrs", reqID, kid, string(csr), names[0], now}} {
			if _, err := tx.ExecContext(r.Context(), `INSERT INTO server_ssl(kind,id,key_id,text,note,created) VALUES(?,?,?,?,?,?)`, x.Kind, x.ID, x.KeyID, x.Text, x.Note, x.Created); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = st.Delete(context.WithoutCancel(r.Context()), serverKeyName(kid))
		return nil, err
	}
	s.audit(r, "ssl.server_make", strings.Join(names, " "), in.KeyType, true)
	sent := false
	if in.SendTo != "" {
		text := fmt.Sprintf("Made on %s for: %s\n\nSigning request:\n%s\nCertificate (self-signed):\n%s\nPrivate key. Keep it secret, and delete this message once you have saved it:\n%s", s.Cfg.Hostname, strings.Join(names, ", "), csr, cert, key)
		if err := s.panelMail(in.SendTo, "Certificate, key and signing request for "+names[0], text); err != nil {
			s.Log.Warn("certificate mail", "err", err)
		} else {
			sent = true
		}
	}
	return map[string]any{"key": string(key), "cert": string(cert), "csr": string(csr), "sent": sent, "names": names}, nil
}

func (s *Server) serverSSLRow(r *http.Request) (serverSSLRow, error) {
	x, err := store.One[serverSSLRow](r.Context(), s.Store.R, `SELECT * FROM server_ssl WHERE kind=? AND id=?`, chi.URLParam(r, "kind"), chi.URLParam(r, "id"))
	if errors.Is(err, sql.ErrNoRows) {
		return x, notFound()
	}
	return x, err
}

func (s *Server) serverSSLItem(_ http.ResponseWriter, r *http.Request) (any, error) {
	x, err := s.serverSSLRow(r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": x.ID, "text": x.Text, "description": x.Note, "created": time.Unix(x.Created, 0).UTC().Format(time.RFC3339)}
	switch x.Kind {
	case "keys":
		st, ok := s.secretsUsable()
		if !ok {
			return nil, conflict("secrets_unavailable")
		}
		b, err := st.Get(r.Context(), serverKeyName(x.ID))
		if err != nil {
			return nil, err
		}
		out["text"] = string(b)
		s.audit(r, "ssl.key_view", x.ID, "server", true)
	case "certs":
		if c, err := certs.ParseCerts([]byte(x.Text)); err == nil {
			out["cert"] = certItem(c[0])
		}
	case "csrs":
		if q, err := certs.ParseCSR([]byte(x.Text)); err == nil {
			out["names"], out["subject"] = q.DNSNames, q.Subject.String()
		}
	}
	return out, nil
}

func (s *Server) serverSSLDelete(_ http.ResponseWriter, r *http.Request) (any, error) {
	x, err := s.serverSSLRow(r)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM server_ssl WHERE kind=? AND id=?`, x.Kind, x.ID); err != nil {
		return nil, err
	}
	if x.Kind == "keys" {
		if st, ok := s.secretsUsable(); ok {
			if err := st.Delete(r.Context(), serverKeyName(x.ID)); err != nil {
				return nil, err
			}
		}
	}
	s.audit(r, "ssl.delete", x.Kind+" "+x.ID, "server", true)
	return map[string]any{"ok": true}, nil
}
