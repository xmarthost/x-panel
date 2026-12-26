// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"os"
	"regexp"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/xfer"
)

var rePushRC = regexp.MustCompile(`(?m)^XPRC (\d+)$`)

// xferPush sends an account archive to another server, which restores it with
// its own command. Nothing is changed on this server.
func (a *Agent) xferPush(ctx context.Context, p rpc.XferPush) (rpc.XferPushResult, error) {
	var res rpc.XferPushResult
	to, err := xfer.PushPath(p.Archive, p.User)
	if err != nil {
		return res, xferErr(err)
	}
	src, err := xferPath(p.Archive)
	if err != nil {
		return res, err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return res, errf("not_found", "%s", p.Archive)
	}
	res.Bytes = fi.Size()
	p.Remote.RemotePath = anyArchive
	s, err := openSSH(ctx, p.Remote, p.Secret, p.AllowPrivate)
	if err != nil {
		return res, err
	}
	defer s.close()
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	out, err := s.run(cctx, xfer.PushCheck(p.User, fi.Size()))
	cancel()
	switch {
	case strings.Contains(out, "XPNO"):
		return res, errf("xfer_push_unsupported", "%s has no /scripts/restorepkg", s.r.Host)
	case err != nil:
		return res, err
	case strings.Contains(out, "XPTAKEN") && !p.Overwrite:
		return res, errf("xfer_push_exists", "%s", p.User)
	case strings.Contains(out, "XPFULL"):
		return res, errf("xfer_push_full", "%s", s.r.Host)
	case !strings.Contains(out, "XPOK"):
		return res, errf("xfer_remote_failed", "%s", lastLines(out, 2))
	}
	cctx, cancel = context.WithTimeout(ctx, 5*time.Hour)
	defer cancel()
	if _, err := s.exec(cctx, xfer.ScpToArgv(s.r, s.ip, s.key(), s.hosts(), src, to, 20)); err != nil {
		rctx, rc := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer rc()
		_, _ = s.run(rctx, "rm -f -- "+to) // half a file
		return res, err
	}
	out, err = s.run(cctx, xfer.PushRestore(to, p.User, p.Overwrite))
	out = strings.ReplaceAll(out, s.secret, "***")
	res.Log = lastLines(out, 60)
	if len(res.Log) > 6000 {
		res.Log = res.Log[len(res.Log)-6000:]
	}
	if err != nil {
		return res, err
	}
	if m := rePushRC.FindStringSubmatch(out); m == nil || m[1] != "0" || !strings.Contains(out, "XPDONE") {
		why := out
		if m != nil {
			why = out[:strings.Index(out, m[0])]
		}
		return res, errf("xfer_push_failed", "%s", lastLines(strings.TrimSpace(why), 4))
	}
	for _, l := range p.Lists {
		if strings.Contains(out, "[ok] mailing_list "+l.Address+":") { // this panel there too: it came with the archive
			continue
		}
		c, err := xfer.PushList(p.User, l, xferRandHex(12))
		if err == nil {
			lctx, lc := context.WithTimeout(ctx, 2*time.Minute)
			_, err = s.feed(lctx, xfer.SSHArgv(s.r, s.ip, s.key(), s.hosts(), c, 20), strings.Join(l.Members, "\n")+"\n")
			lc()
		}
		if err != nil {
			res.Notes = append(res.Notes, l.Address)
		}
	}
	return res, nil
}
