package agent

import (
	"context"
	"encoding/json"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

const maxHeld = 500

func init() {
	for _, m := range []string{rpc.MMailFolders, rpc.MMailClean, rpc.MMailHeld, rpc.MMailRelease} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"user", false}
	}
}

func (a *Agent) mailFolderRoutes() map[string]handler {
	return map[string]handler{
		rpc.MMailFolders: bind(a.mailFolders), rpc.MMailClean: bind(a.mailClean),
		rpc.MMailHeld: bind(a.mailHeld), rpc.MMailRelease: bind(a.mailRelease),
	}
}

// boxLogin is the Dovecot user of a mailbox of the account.
func (a *Agent) boxLogin(user, email string) (string, error) {
	if _, err := a.home(user); err != nil {
		return "", err
	}
	if !lookPathFn("doveadm") {
		return "", errf("not_installed", "doveadm")
	}
	if email == "" {
		return user, nil
	}
	local, domain, err := splitEmail(email)
	if err != nil {
		return "", err
	}
	if err := a.mustOwn(kindMail, domain, user); err != nil {
		return "", err
	}
	if !a.hasMailbox(local + "@" + domain) {
		return "", errf("not_found", "%s", email)
	}
	return local + "@" + domain, nil
}

// doveJSON runs doveadm and returns its rows.
func doveJSON(ctx context.Context, args ...string) ([]map[string]string, error) {
	out, err := run(ctx, nil, append([]string{"doveadm", "-f", "json"}, args...)...)
	if i := strings.IndexByte(out, '['); i >= 0 {
		var rows []map[string]string
		if jerr := json.NewDecoder(strings.NewReader(out[i:])).Decode(&rows); jerr == nil {
			return rows, nil
		}
	}
	if err != nil {
		return nil, errf("action_failed", "%s", lastLines(out, 3))
	}
	return nil, nil
}

// folderPattern refuses wildcards, so a name stands for one folder.
func folderPattern(name string) error {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || strings.ContainsAny(name, "*%\x00\r\n") || strings.HasPrefix(name, "-") {
		return errf("invalid_folder", "%q", name)
	}
	return nil
}

func folderStatus(ctx context.Context, login, pattern string) ([]rpc.MailFolder, error) {
	rows, err := doveJSON(ctx, "mailbox", "status", "-u", login, "messages vsize", pattern)
	if err != nil {
		return nil, err
	}
	out := make([]rpc.MailFolder, 0, len(rows))
	for _, r := range rows {
		f := rpc.MailFolder{Name: r["mailbox"]}
		f.Messages, _ = strconv.ParseInt(r["messages"], 10, 64)
		f.Bytes, _ = strconv.ParseInt(r["vsize"], 10, 64)
		out = append(out, f)
	}
	return out, nil
}

func (a *Agent) mailFolders(ctx context.Context, p rpc.MailBoxRef) (rpc.MailFolders, error) {
	res := rpc.MailFolders{Folders: []rpc.MailFolder{}}
	login, err := a.boxLogin(p.User, p.Email)
	if err != nil {
		return res, err
	}
	l, err := folderStatus(ctx, login, "*")
	if l != nil {
		res.Folders = l
	}
	return res, err
}

func cleanQuery(what string, n int) ([]string, error) {
	switch {
	case what == "all":
		return []string{"ALL"}, nil
	case what == "seen":
		return []string{"SEEN"}, nil
	case what == "older" && n >= 1 && n <= 36500:
		return []string{"BEFORE", strconv.Itoa(n) + "d"}, nil
	case what == "larger" && n >= 1 && n <= 10240:
		return []string{"LARGER", strconv.Itoa(n) + "M"}, nil
	}
	return nil, errf("bad_params", "what")
}

func (a *Agent) mailClean(ctx context.Context, p rpc.MailCleanReq) (rpc.MailCleanResult, error) {
	var res rpc.MailCleanResult
	q, err := cleanQuery(p.What, p.Value)
	if err != nil {
		return res, err
	}
	if err := folderPattern(p.Folder); err != nil {
		return res, err
	}
	login, err := a.boxLogin(p.User, p.Email)
	if err != nil {
		return res, err
	}
	before, err := folderStatus(ctx, login, p.Folder)
	if err != nil || len(before) == 0 {
		return res, errf("not_found", "%s", p.Folder)
	}
	if out, err := run(ctx, nil, append([]string{"doveadm", "expunge", "-u", login, "mailbox", p.Folder}, q...)...); err != nil {
		return res, errf("action_failed", "%s", lastLines(out, 3))
	}
	after, err := folderStatus(ctx, login, p.Folder)
	if err != nil || len(after) == 0 {
		return res, err
	}
	res.Messages, res.Bytes = max(before[0].Messages-after[0].Messages, 0), max(before[0].Bytes-after[0].Bytes, 0)
	return res, nil
}

func (a *Agent) mailHeld(ctx context.Context, p rpc.MailHeldReq) (rpc.MailHeld, error) {
	res := rpc.MailHeld{Messages: []rpc.HeldMail{}}
	if err := folderPattern(p.Folder); err != nil {
		return res, err
	}
	login, err := a.boxLogin(p.User, p.Email)
	if err != nil {
		return res, err
	}
	if l, err := folderStatus(ctx, login, p.Folder); err != nil || len(l) == 0 || l[0].Messages == 0 {
		return res, nil // no folder yet: nothing was held
	}
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	rows, err := doveJSON(cctx, "fetch", "-u", login, "uid hdr.from hdr.subject date.received size.virtual", "mailbox", p.Folder, "ALL")
	if err != nil {
		return res, err
	}
	res.Total = len(rows)
	for i := len(rows) - 1; i >= 0 && len(res.Messages) < maxHeld; i-- {
		r := rows[i]
		h := rpc.HeldMail{Subject: r["hdr.subject"], Date: r["date.received"], From: strings.TrimSpace(r["hdr.from"])}
		if ad, err := mail.ParseAddress(h.From); err == nil {
			h.From = strings.ToLower(ad.Address)
		}
		if len(h.Subject) > 300 {
			h.Subject = strings.ToValidUTF8(h.Subject[:300], "")
		}
		h.UID, _ = strconv.ParseInt(r["uid"], 10, 64)
		h.Bytes, _ = strconv.ParseInt(r["size.virtual"], 10, 64)
		res.Messages = append(res.Messages, h)
	}
	return res, nil
}

func (a *Agent) mailRelease(ctx context.Context, p rpc.MailReleaseReq) (rpc.Empty, error) {
	if err := folderPattern(p.Folder); err != nil {
		return rpc.Empty{}, err
	}
	if len(p.UIDs) == 0 || len(p.UIDs) > maxHeld {
		return rpc.Empty{}, errf("bad_params", "uids")
	}
	ids := make([]string, len(p.UIDs))
	for i, n := range p.UIDs {
		if n < 1 || n > 1<<32-1 {
			return rpc.Empty{}, errf("bad_params", "uids")
		}
		ids[i] = strconv.FormatInt(n, 10)
	}
	login, err := a.boxLogin(p.User, p.Email)
	if err != nil {
		return rpc.Empty{}, err
	}
	q := []string{"mailbox", p.Folder, "UID", strings.Join(ids, ",")}
	args := append([]string{"move", "-u", login, "INBOX"}, q...)
	if p.Delete {
		args = append([]string{"expunge", "-u", login}, q...)
	}
	if out, err := run(ctx, nil, append([]string{"doveadm"}, args...)...); err != nil {
		return rpc.Empty{}, errf("action_failed", "%s", lastLines(out, 3))
	}
	return rpc.Empty{}, nil
}
