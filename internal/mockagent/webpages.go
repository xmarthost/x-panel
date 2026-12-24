//go:build dev

// SPDX-License-Identifier: Apache-2.0

package mockagent

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"sync"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/templates"
)

var (
	webPagesMu sync.Mutex
	webPages   = map[string]string{}
)

func mockWebPages(p rpc.WebPageReq) rpc.WebPages {
	webPagesMu.Lock()
	defer webPagesMu.Unlock()
	if p.Name != "" {
		delete(webPages, p.Name)
		if p.Content != nil {
			webPages[p.Name] = *p.Content
		}
	}
	res := rpc.WebPages{Pages: []rpc.WebPage{}}
	for _, n := range templates.Pages {
		b, _ := templates.Page(n)
		c, ok := webPages[n]
		if !ok {
			c = string(b)
		}
		res.Pages = append(res.Pages, rpc.WebPage{Name: n, Content: c, Changed: c != string(b)})
	}
	return res
}

func gzB64(s string) string {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return base64.StdEncoding.EncodeToString(z.Bytes())
}
