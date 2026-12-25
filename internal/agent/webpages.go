// SPDX-License-Identifier: Apache-2.0

package agent

// The pages the web server shows instead of a website, and the FTP log of one
// account.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/templates"
)

const (
	maxWebPage = 512 << 10
	maxFTPLog  = 64 << 20
)

func init() {
	gateExempt[rpc.MWebPages] = "server (fixed names below the page directory)"
	accountField[rpc.MFTPLogRead] = struct {
		key      string
		optional bool
	}{"user", false}
}

func (a *Agent) webPageRoutes() map[string]handler {
	return map[string]handler{rpc.MWebPages: bind(a.webPages), rpc.MFTPLogRead: bind(a.ftpLogRead)}
}

func (a *Agent) webPages(_ context.Context, p rpc.WebPageReq) (rpc.WebPages, error) {
	res := rpc.WebPages{Pages: []rpc.WebPage{}}
	defer a.lock("web-pages")()
	if len(p.Company) > 200 || len(p.Contact) > 500 {
		return res, errf("bad_params", "contact")
	}
	if err := templates.WritePages(); err != nil {
		return res, err
	}
	if p.Name != "" {
		if !slices.Contains(templates.Pages, p.Name) {
			return res, errf("bad_params", "%s", p.Name)
		}
		b, err := templates.Page(p.Name)
		if err != nil {
			return res, err
		}
		if p.Content != nil {
			if b = []byte(*p.Content); len(b) == 0 || len(b) > maxWebPage || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
				return res, errf("invalid_web_page", "%d bytes", len(b))
			}
		}
		if err := writeAtomic(templates.Source(p.Name), b, 0o644, -1, -1); err != nil {
			return res, err
		}
	}
	for _, n := range templates.Pages {
		b, err := os.ReadFile(templates.Source(n))
		if err != nil {
			return res, err
		}
		html := templates.Fill(b, p.Company, p.Contact)
		out := filepath.Join(templates.PagesDir, n+".html")
		if old, err := os.ReadFile(out); err != nil || !bytes.Equal(old, html) { // #nosec G304 -- fixed names
			if err := writeAtomic(out, html, 0o644, -1, -1); err != nil {
				return res, err
			}
		}
		def, err := templates.Page(n)
		if err != nil {
			return res, err
		}
		res.Pages = append(res.Pages, rpc.WebPage{Name: n, Content: string(b), Changed: !bytes.Equal(b, def)})
	}
	return res, nil
}

func (a *Agent) ftpLogRead(_ context.Context, p rpc.FTPLogReq) (rpc.FTPLogData, error) {
	var res rpc.FTPLogData
	if len(p.Logins) == 0 || len(p.Logins) > 5000 {
		return res, errf("bad_params", "logins")
	}
	f, err := os.Open(ftpLog) // #nosec G304 -- fixed path
	if err != nil {
		if os.IsNotExist(err) {
			return res, nil
		}
		return res, errf("io_error", "%v", err)
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > maxFTPLog {
		res.Cut = true
		if _, err := f.Seek(-maxFTPLog, 2); err != nil {
			return res, errf("io_error", "%v", err)
		}
	}
	b, err := ftpLines(f, p.Logins)
	if err != nil {
		return res, errf("io_error", "%v", err)
	}
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	if _, err := w.Write(b); err != nil {
		return res, err
	}
	if err := w.Close(); err != nil {
		return res, err
	}
	if z.Len() > 20<<20 {
		return res, errf("file_too_large", "%d bytes", z.Len())
	}
	res.Lines, res.Content = bytes.Count(b, []byte("\n")), base64.StdEncoding.EncodeToString(z.Bytes())
	return res, nil
}
