package api

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/store"
)

// Backups an account takes and restores itself: the whole account as one
// archive in its home, or the home, a database, forwarders and filters as
// separate files.

const jobFullBackup = "account.full_backup"

var reFullBackup = regexp.MustCompile(`^backup-([0-9]{1,2})\.([0-9]{1,2})\.([0-9]{4})_([0-9]{2})-([0-9]{2})-([0-9]{2})_[a-z0-9_-]+\.tar\.gz$`)

type FullBackupReq struct {
	Email string `json:"email"` // "" = no message
}

type fullBackupPayload struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

func (s *Server) mountBackupParts(r chi.Router) {
	s.Jobs().Register(jobFullBackup, s.runFullBackup)
	s.op(r, "GET", "/user/backups/full", "backup", "Full account backups in the home directory", nil, s.h(s.fullBackups))
	s.op(r, "POST", "/user/backups/full", "backup", "Write a full account backup to the home directory (job)", FullBackupReq{}, s.h(s.fullBackupStart))
	s.op(r, "GET", "/user/backups/find", "backup", "Versions of one file or folder in the automatic backups (?path=)", nil, s.h(s.backupVersions))
	s.op(r, "GET", "/user/backups/part/{kind}", "backup", "Download the home directory, a database (?name=), the forwarders of a domain (?name=) or the email filters", nil, s.backupPart)
	s.op(r, "POST", "/user/backups/part/{kind}", "backup", "Restore a downloaded part (multipart/form-data: file)", nil, s.h(s.backupPartRestore))
}

// ---- full backup ----

func (s *Server) fullRunning(ctx context.Context, uid int64) bool {
	var n int
	_ = s.Store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE kind=? AND owner_id=? AND status IN (?,?)`, jobFullBackup, uid, jobs.Queued, jobs.Running).Scan(&n)
	return n > 0
}

func (s *Server) fullBackups(w http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	var res rpc.FileResult
	if err := s.agentCall(r, rpc.MFiles, rpc.FileOp{User: u.Username, Op: "list"}, &res); err != nil {
		return nil, err
	}
	type item struct {
		Name  string `json:"name"`
		Bytes int64  `json:"bytes"`
		Time  int64  `json:"time"`
	}
	l := []item{}
	running := s.fullRunning(r.Context(), u.ID)
	for _, e := range res.Entries {
		if !e.IsDir && !e.IsLink && reFullBackup.MatchString(e.Name) {
			l = append(l, item{e.Name, e.Size, e.ModUnix})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Time > l[j].Time })
	var last string
	_ = s.Store.DB.QueryRowContext(r.Context(), `SELECT status FROM jobs WHERE kind=? AND owner_id=? AND status IN (?,?) ORDER BY created_at DESC LIMIT 1`, jobFullBackup, u.ID, jobs.Succeeded, jobs.Failed).Scan(&last)
	return map[string]any{"backups": l, "running": running, "failed": last == string(jobs.Failed) && !running, "email": u.Email}, nil
}

func (s *Server) fullBackupStart(w http.ResponseWriter, r *http.Request) (any, error) {
	var in FullBackupReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	if in.Email = strings.TrimSpace(in.Email); in.Email != "" {
		if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email || len(in.Email) > 254 {
			return nil, badField("invalid_email", "email")
		}
	}
	if s.fullRunning(r.Context(), u.ID) {
		return nil, conflict("backup_running")
	}
	name := "backup-" + s.Now().Format("01.02.2006_15-04-05") + "_" + u.Username + ".tar.gz"
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobFullBackup, ActorID: u.ID, Payload: fullBackupPayload{UserID: u.ID, Email: in.Email, Name: name}})
	if err != nil {
		return nil, err
	}
	s.audit(r, "backup.full", u.Username, name, true)
	return map[string]any{"job_id": id, "name": name}, nil
}

func (s *Server) runFullBackup(ctx context.Context, j *jobs.Job) (any, error) {
	var pl fullBackupPayload
	if err := json.Unmarshal(j.Payload, &pl); err != nil {
		return nil, err
	}
	u, err := s.userByID(ctx, pl.UserID)
	if err != nil {
		return nil, err
	}
	archive := "account-" + u.Username + "-" + auth.RandomToken(8) + ".tar.gz"
	if _, _, err = s.xferDoExport(ctx, xferExportPayload{UserID: u.ID, Archive: archive, Root: strings.TrimSuffix(pl.Name, ".tar.gz")}); err == nil {
		err = s.Agent.Call(ctx, rpc.MBackupDeliver, rpc.BackupDeliver{User: u.Username, Archive: archive, Name: pl.Name}, nil)
	}
	if pl.Email != "" {
		sub, text := "Backup complete: "+u.PrimaryDomain, "The full backup of the account \""+u.Username+"\" is ready.\n\nYou find it in your home directory:\n"+pl.Name+"\n"
		if err != nil {
			sub, text = "Backup failed: "+u.PrimaryDomain, "The full backup of the account \""+u.Username+"\" could not be written ("+errCode(err)+").\n"
		}
		if merr := s.panelMail(pl.Email, sub, text); merr != nil {
			s.Log.Warn("backup: message", "err", merr)
		}
	}
	return map[string]string{"name": pl.Name}, err
}

func (s *Server) backupVersions(w http.ResponseWriter, r *http.Request) (any, error) {
	u, p := userOf(r).Username, strings.Trim(r.URL.Query().Get("path"), "/")
	if p == "" {
		return nil, badField("invalid_path", "path")
	}
	var snaps rpc.BackupList
	if err := s.agentCall(r, rpc.MBackupList, rpc.BackupListReq{User: u}, &snaps); err != nil {
		return nil, err
	}
	type version struct {
		rpc.BackupVersion
		Time string `json:"time"`
	}
	out := []version{}
	if len(snaps.Snapshots) > 0 {
		var res rpc.BackupVersions
		if err := s.agentCall(r, rpc.MBackupFind, rpc.BackupFind{User: u, Path: p}, &res); err != nil {
			return nil, err
		}
		for _, sn := range snaps.Snapshots { // newest first
			for _, v := range res.Versions {
				if v.Snapshot == sn.ID {
					out = append(out, version{v, sn.Time})
				}
			}
		}
	}
	return map[string]any{"path": p, "versions": out, "snapshots": len(snaps.Snapshots)}, nil
}

// ---- parts ----

type filterFile struct {
	Mailbox string       `json:"mailbox,omitempty"` // "" = the whole account
	Name    string       `json:"name"`
	Rules   []mailx.Cond `json:"rules"`
	Actions []mailx.Act  `json:"actions"`
}

func (s *Server) backupPart(w http.ResponseWriter, r *http.Request) {
	name, open, err := s.backupPartFile(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "backup.download", name, "", true)
	head := func(n int64) {
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	if open.text != nil {
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		_, _ = gz.Write(open.text)
		_ = gz.Close()
		head(int64(b.Len()))
		_, _ = w.Write(b.Bytes())
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(s.Now().Add(6 * time.Hour))
	u, id := userOf(r).Username, auth.RandomToken(12)
	var d rpc.BackupPartData
	if err := s.agentCall(r, rpc.MBackupPart, rpc.BackupPart{User: u, ID: id, Kind: open.kind, Name: open.db}, &d); err != nil {
		s.fail(w, r, err)
		return
	}
	defer func() {
		ctx, cancel := undoCtx(r.Context())
		defer cancel()
		_ = s.Agent.Call(ctx, rpc.MBackupPartDrop, rpc.BackupPartRead{User: u, ID: id}, nil)
	}()
	head(d.Size)
	for off := int64(0); off < d.Size; {
		var c rpc.BackupPartData
		if err := s.agentCall(r, rpc.MBackupPartRead, rpc.BackupPartRead{User: u, ID: id, Offset: off}, &c); err != nil {
			s.Log.Warn("backup download aborted", "user", u, "err", err)
			panic(http.ErrAbortHandler) // headers are out
		}
		b, err := base64.StdEncoding.DecodeString(c.Content)
		if err != nil || len(b) == 0 {
			panic(http.ErrAbortHandler)
		}
		if _, err := w.Write(b); err != nil {
			return // the browser went away
		}
		off += int64(len(b))
	}
}

type partSource struct {
	kind, db string
	text     []byte
}

func (s *Server) backupPartFile(r *http.Request) (string, partSource, error) {
	u, name := userOf(r), strings.ToLower(r.URL.Query().Get("name"))
	switch chi.URLParam(r, "kind") {
	case "home":
		return "backup-" + u.PrimaryDomain + "-" + s.Now().Format("1-2-2006") + ".tar.gz", partSource{kind: "home"}, nil
	case "database":
		d, err := store.One[store.Database](r.Context(), s.Store.DB, `SELECT * FROM databases WHERE name=? AND user_id=?`, name, u.ID)
		if err != nil {
			return "", partSource{}, notFound()
		}
		return d.Name + ".sql.gz", partSource{kind: "db", db: d.Name}, nil
	case "forwarders":
		d, err := s.ownDomainByName(r, name)
		if err != nil {
			return "", partSource{}, notFound()
		}
		l, err := store.Select[store.Forwarder](r.Context(), s.Store.DB, `SELECT * FROM forwarders WHERE user_id=? AND source LIKE '%@'||? ORDER BY source, destination`, u.ID, d.Name)
		if err != nil {
			return "", partSource{}, err
		}
		b := []byte("# mail forwarders of " + d.Name + "\n")
		for _, f := range l {
			src := f.Source
			if strings.HasPrefix(src, "@") {
				src = "*"
			}
			b = append(b, src+": "+f.Destination+"\n"...)
		}
		return "aliases-" + d.Name + ".gz", partSource{text: b}, nil
	case "filters":
		all, err := s.filterRows(r.Context(), u.ID)
		if err != nil {
			return "", partSource{}, err
		}
		l := []filterFile{}
		for _, f := range all {
			l = append(l, filterFile{f.Email, f.Name, f.Rules, f.Actions})
		}
		b, err := json.MarshalIndent(l, "", "  ")
		return "filter_info." + u.Username + ".json.gz", partSource{text: append(b, '\n')}, err
	}
	return "", partSource{}, notFound()
}

func (s *Server) backupPartRestore(w http.ResponseWriter, r *http.Request) (any, error) {
	_ = http.NewResponseController(w).SetReadDeadline(s.Now().Add(30 * time.Minute))
	_ = http.NewResponseController(w).SetWriteDeadline(s.Now().Add(6 * time.Hour))
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadRequest)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, bad("bad_upload")
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		return nil, bad("bad_upload")
	}
	name, kind := part.FileName(), chi.URLParam(r, "kind")
	var out map[string]any
	switch kind {
	case "home":
		err = s.restoreHomeFile(r, name, part)
	case "database":
		out, err = s.restoreDBFile(r, name, part)
	case "forwarders", "filters":
		var text []byte
		if text, err = smallText(part); err != nil {
			return nil, err
		}
		if kind == "forwarders" {
			out, err = s.restoreForwarders(r, name, text)
		} else {
			out, err = s.restoreFilters(r, text)
		}
	default:
		return nil, notFound()
	}
	s.audit(r, "backup.part_restore", kind, name, err == nil)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{"ok": true}
	}
	return out, nil
}

// smallText reads a text file of at most 4 MB, compressed or not.
func smallText(r io.Reader) ([]byte, error) {
	const limit = 4 << 20
	br := bufio.NewReader(r)
	var src io.Reader = br
	if h, _ := br.Peek(2); len(h) == 2 && h[0] == 0x1f && h[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, bad("bad_archive")
		}
		src = gz
	}
	b, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil {
		return nil, bad("bad_archive")
	}
	if len(b) > limit {
		return nil, &apiError{Status: 413, Code: "file_too_large"}
	}
	return b, nil
}

// stash puts an uploaded file into the home for the time of a restore.
func (s *Server) stash(r *http.Request, ext string, src io.Reader, use func(p string) error) error {
	release, ok := s.uploadGate.acquire(r.Context(), 0)
	if !ok {
		return serverBusy()
	}
	u, p := userOf(r), ".xpanel-restore-"+auth.RandomToken(8)+ext
	bufp := getChunk(8 << 20)
	err := s.uploadOne(r, u, p, src, *bufp)
	putChunk(bufp)
	release()
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := undoCtx(r.Context())
		defer cancel()
		if err := s.Agent.Call(ctx, rpc.MFiles, rpc.FileOp{User: u.Username, Op: "delete", Path: p}, nil); err != nil {
			s.Log.Warn("restore: clean-up", "file", p, "err", err)
		}
	}()
	return use(p)
}

func (s *Server) restoreHomeFile(r *http.Request, name string, src io.Reader) error {
	ext := ""
	for _, e := range []string{".tar.gz", ".tgz", ".tar.bz2", ".tar", ".zip"} {
		if strings.HasSuffix(strings.ToLower(name), e) {
			ext = e
			break
		}
	}
	if ext == "" {
		return badField("backup_file_type", "file")
	}
	return s.stash(r, ext, src, func(p string) error {
		return s.agentCall(r, rpc.MFiles, rpc.FileOp{User: userOf(r).Username, Op: "unzip", Path: p, Dest: "/"}, nil)
	})
}

// restoreDBFile: the file name says which database it is.
func (s *Server) restoreDBFile(r *http.Request, name string, src io.Reader) (map[string]any, error) {
	n, ext := strings.ToLower(name), ".sql"
	if strings.HasSuffix(n, ".gz") {
		n, ext = strings.TrimSuffix(n, ".gz"), ".sql.gz"
	}
	if !strings.HasSuffix(n, ".sql") {
		return nil, badField("backup_file_type", "file")
	}
	u := userOf(r)
	db := s.prefixed(u, strings.TrimSuffix(n, ".sql"))
	created := false
	err := s.stash(r, ext, src, func(p string) error {
		if s.count(`SELECT COUNT(*) FROM databases WHERE name=? AND user_id=?`, db, u.ID) == 0 {
			if _, _, err := s.newDatabase(r, db); err != nil {
				return err
			}
			created = true
		}
		return s.agentCall(r, rpc.MDBLoadFile, rpc.DBLoadFile{Owner: u.Username, DB: db, Path: p}, nil)
	})
	return map[string]any{"database": db, "created": created}, err
}

// each runs a change of the panel's own API once per entry and counts.
type restoreCount struct {
	added, kept int
	failed      []string
}

func (c *restoreCount) add(what string, err error) {
	switch {
	case err == nil:
		c.added++
	default:
		if len(c.failed) < 50 {
			c.failed = append(c.failed, what+": "+errCode(err))
		}
	}
}

func (c *restoreCount) out() map[string]any {
	if c.failed == nil {
		c.failed = []string{}
	}
	return map[string]any{"added": c.added, "kept": c.kept, "failed": c.failed}
}

func (s *Server) restoreForwarders(r *http.Request, name string, text []byte) (map[string]any, error) {
	u := userOf(r)
	fallback := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(name), "aliases-"), ".gz")
	var c restoreCount
	for _, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		from, to, ok := strings.Cut(line, ":")
		from = strings.ToLower(strings.Trim(strings.TrimSpace(from), `"`))
		local, domain, at := strings.Cut(from, "@")
		if !at {
			domain = fallback
		}
		if local == "" {
			local = "*"
		}
		to = strings.TrimSpace(to)
		if !ok || to == "" {
			c.add(line, bad("bad_params"))
			continue
		}
		dests := []string{to}
		// a, b: two addresses; |program and :fail: text may hold commas
		if !strings.HasPrefix(to, "|") && !strings.HasPrefix(to, `"`) && !strings.HasPrefix(to, ":") {
			dests = strings.Split(to, ",")
		}
		for _, d := range dests {
			if d = strings.TrimSpace(d); d == "" {
				continue
			}
			src := local + "@" + domain
			if local == "*" {
				src = "@" + domain
			}
			if p, err := mailx.ParseDestination(d); err == nil && s.count(`SELECT COUNT(*) FROM forwarders WHERE user_id=? AND source=? AND destination=?`, u.ID, src, p.String()) > 0 {
				c.kept++
				continue
			}
			_, err := s.createForwarder(nil, asUser(r.Context(), u, ForwarderReq{Source: local, Domain: domain, Destination: d}))
			c.add(src+" -> "+d, err)
		}
	}
	return c.out(), nil
}

func (s *Server) restoreFilters(r *http.Request, text []byte) (map[string]any, error) {
	var l []filterFile
	if err := json.Unmarshal(text, &l); err != nil || len(l) > 5000 {
		return nil, badField("backup_file_type", "file")
	}
	u := userOf(r)
	have, err := s.filterRows(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	boxes, err := s.ownBoxes(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	ids := map[string]int64{"": 0}
	for _, b := range boxes {
		ids[b.Email] = b.ID
	}
	var c restoreCount
	for _, f := range l {
		id, ok := ids[strings.ToLower(f.Mailbox)]
		if !ok {
			c.add(f.Mailbox+" "+f.Name, notFound())
			continue
		}
		same := false
		for _, h := range have {
			if h.MailboxID == id && h.Name == f.Name {
				same = true
			}
		}
		if same {
			c.kept++
			continue
		}
		_, err := s.saveMailFilter(nil, asUser(r.Context(), u, FilterReq{MailboxID: id, Name: f.Name, Rules: f.Rules, Actions: f.Actions}))
		c.add(f.Name, err)
	}
	return c.out(), nil
}
