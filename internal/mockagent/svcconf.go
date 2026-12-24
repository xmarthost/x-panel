// SPDX-License-Identifier: Apache-2.0

//go:build dev

package mockagent

import (
	"strings"
	"sync"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

var mockSvcFiles = struct {
	sync.Mutex
	m map[string]string
}{m: map[string]string{}}

// mockSvc checks what the real agent would check; there is no service behind it.
func mockSvc(method string, params any) (any, error) {
	refused := func(err error) (any, error) {
		if err != nil {
			return nil, &rpc.Error{Code: "bad_params", Message: err.Error()}
		}
		return rpc.Empty{}, nil
	}
	switch method {
	case rpc.MSvcWeb:
		var p svcconf.Web
		conv(params, &p)
		return refused(p.Check())
	case rpc.MSvcLogs:
		var p svcconf.Logs
		conv(params, &p)
		return refused(p.Check())
	case rpc.MSvcFTP:
		var p svcconf.FTP
		conv(params, &p)
		return refused(p.Check())
	case rpc.MSvcDovecot:
		var p svcconf.Dovecot
		conv(params, &p)
		return refused(p.Check())
	case rpc.MSvcInclude:
		var p rpc.SvcInclude
		conv(params, &p)
		mockSvcFiles.Lock()
		defer mockSvcFiles.Unlock()
		if p.Name != "" {
			if strings.Contains(p.Text, "NoSuchDirective") {
				return nil, &rpc.Error{Code: "bad_params", Message: "Invalid command 'NoSuchDirective'"}
			}
			mockSvcFiles.m[p.Name] = p.Text
		}
		out := rpc.SvcIncludes{Dir: "/etc/apache2/conf.d/includes", Version: "2.4", Files: map[string]string{}}
		for _, n := range svcconf.Includes {
			out.Files[n] = mockSvcFiles.m[n]
		}
		return out, nil
	case rpc.MSvcLogList:
		return rpc.SvcLogList{Panel: []rpc.SvcLog{{Name: "access.log", Bytes: 4 << 20, Rotated: 2}, {Name: "agent.log", Bytes: 90 << 10}, {Name: "error.log", Bytes: 12 << 10, Rotated: 1}},
			Sites: []rpc.SvcLog{{Name: "access", Bytes: 30 << 20}, {Name: "error", Bytes: 1 << 20}, {Name: "apache_error", Bytes: 200 << 10}}}, nil
	case rpc.MSvcCerts:
		out := rpc.SvcCerts{}
		for _, s := range rpc.SvcServices {
			out.Certs = append(out.Certs, rpc.SvcCert{Service: s})
		}
		return out, nil
	}
	return rpc.Empty{}, nil
}
