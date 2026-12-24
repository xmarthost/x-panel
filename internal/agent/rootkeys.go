// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

// The keys of root (Security Center > Manage root's SSH Keys): the functions
// of the accounts' keys on the .ssh directory of root. Only the routes below
// lead there; the methods of the accounts refuse every system user.

type rootKeysMark struct{}

func init() {
	for _, m := range []string{rpc.MRootKeyList, rpc.MRootKeyImport, rpc.MRootKeyGenerate, rpc.MRootKeyAuthorize, rpc.MRootKeyShow, rpc.MRootKeyDelete} {
		gateExempt[m] = "server (administrator only; validated key files of root)"
	}
}

func ofRoot[P, R any](f func(context.Context, P) (R, error), user func(*P) *string) handler {
	return bind(func(ctx context.Context, p P) (R, error) {
		*user(&p) = "root"
		return f(context.WithValue(ctx, rootKeysMark{}, true), p)
	})
}

func (a *Agent) rootKeyRoutes() map[string]handler {
	ref := func(p *rpc.SSHKeyRef) *string { return &p.User }
	return map[string]handler{
		rpc.MRootKeyList:      ofRoot(a.sshKeyList, func(p *rpc.SSHKeyListParams) *string { return &p.User }),
		rpc.MRootKeyImport:    ofRoot(a.sshKeyImport, func(p *rpc.SSHKeyImportParams) *string { return &p.User }),
		rpc.MRootKeyGenerate:  ofRoot(a.sshKeyGenerate, func(p *rpc.SSHKeyGenerateParams) *string { return &p.User }),
		rpc.MRootKeyShow:      ofRoot(a.sshKeyShow, func(p *rpc.SSHKeyShowParams) *string { return &p.User }),
		rpc.MRootKeyAuthorize: ofRoot(a.sshKeyAuthorize, ref),
		rpc.MRootKeyDelete:    ofRoot(a.sshKeyDelete, ref),
	}
}

// rootHome answers with root's home for the calls above, with no name for others.
func rootHome(ctx context.Context) (passwdEntry, error) {
	if ctx.Value(rootKeysMark{}) == nil {
		return passwdEntry{}, nil
	}
	return passwdEntry{name: "root", uid: os.Geteuid(), gid: os.Getegid(), home: filepath.Dir(filepath.Dir(rootAuthKeys))}, nil
}

// keepsRootLogin refuses to take the last key away while passwords are off.
func keepsRootLogin(ctx context.Context, root *os.Root, k ssh.PublicKey, on bool) error {
	if on || ctx.Value(rootKeysMark{}) == nil {
		return nil
	}
	have, _ := authorizedBlobs(root)
	if len(have) == 1 && have[string(k.Marshal())] && sshdEffective(ctx)["passwordauthentication"] == "no" {
		return errf("no_root_key", "this is the last key and password logins are off")
	}
	return nil
}

// rootKeyCount is how many keys may log in as root.
func rootKeyCount() int {
	b, _ := os.ReadFile(rootAuthKeys)
	n := 0
	for len(b) > 0 {
		_, comment, _, rest, err := ssh.ParseAuthorizedKey(b)
		if err != nil {
			break
		}
		if b = rest; !strings.HasPrefix(comment, accessMark) { // those end by themselves
			n++
		}
	}
	return n
}
