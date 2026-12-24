package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/fileops"
	"github.com/xmarthost/x-panel/internal/logstat"
	"github.com/xmarthost/x-panel/internal/validate"
)

// AWStats and Webalizer run as the account and keep their data in
// ~/tmp/awstats, ~/tmp/webalizer and ~/tmp/webalizerftp. The log reaches them
// through standard input, so the account never needs access to the log files.

const (
	ftpLog       = "/var/log/pureftpd.log"
	statsConfDir = "/usr/local/xpanel/stats"
	statsMaxLog  = 1 << 30 // per run; the rest follows in the next one
)

var (
	reStatsMonth  = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])$`)
	reStatsOutput = regexp.MustCompile(`^[a-z0-9]{0,24}$`)
	reStatsLang   = regexp.MustCompile(`^[a-z]{2}$`)
	reLogArchive  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,250}-[A-Z][a-z]{2}-20[0-9]{2}\.gz$`)
)

const awstatsConf = `# Managed by xPanel
LogFile="cat |"
LogType=W
LogFormat=1
SiteDomain="__XP_DOMAIN__"
HostAliases="www.__XP_DOMAIN__"
DNSLookup=0
DirData="__XP_DATA__"
DirIcons="icon"
DirCgi=""
DirLang="__XP_LANGDIR__"
Lang="__XP_LANG__"
AllowToUpdateStatsFromBrowser=0
CreateDirDataIfNotExists=0
SaveDatabaseFilesWithPermissionsForEveryone=0
EnableLockForUpdate=0
UseFramesWhenCGI=0
ShowLinksOnUrl=1
`

const webalizerConf = `# Managed by xPanel
HistoryName webalizer.hist
Incremental yes
IncrementalName webalizer.current
DNSChildren 0
`

func init() {
	for _, m := range []string{rpc.MStatsRun, rpc.MStatsPage, rpc.MLogChunk} {
		accountField[m] = struct {
			key      string
			optional bool
		}{"user", false}
	}
	gateExempt[rpc.MStatsHave] = "server (which statistics programs are installed)"
	gateExempt[rpc.MFTPScan] = "server (read-only parse of the FTP transfer log)"
}

func (a *Agent) metricsRoutes() map[string]handler {
	return map[string]handler{
		rpc.MStatsRun: bind(a.statsRun), rpc.MStatsPage: bind(a.statsPage), rpc.MStatsHave: bind(a.statsHave), rpc.MFTPScan: bind(a.ftpScan),
		rpc.MLogChunk: bind(a.logChunk),
	}
}

func awstatsPaths() (prog, lang string) {
	for _, x := range [][2]string{{"/usr/share/awstats/wwwroot/cgi-bin/awstats.pl", "/usr/share/awstats/wwwroot/cgi-bin/lang"}, {"/usr/lib/cgi-bin/awstats.pl", "/usr/share/awstats/lang"}} {
		if regularFile(x[0]) {
			return x[0], x[1]
		}
	}
	return "", ""
}

func (a *Agent) statsHave(ctx context.Context, _ rpc.Empty) (rpc.StatsHave, error) {
	out := rpc.StatsHave{Programs: []string{}}
	if p, _ := awstatsPaths(); p != "" {
		out.Programs = append(out.Programs, "awstats")
	}
	if regularFile("/usr/bin/webalizer") {
		out.Programs = append(out.Programs, "webalizer")
	}
	return out, nil
}

func statsConfigs() error {
	if err := os.MkdirAll(statsConfDir, 0o755); err != nil {
		return err
	}
	for n, text := range map[string]string{"awstats.xpanel.conf": awstatsConf, "webalizer.conf": webalizerConf} {
		p := filepath.Join(statsConfDir, n)
		if b, err := os.ReadFile(p); err == nil && string(b) == text {
			continue
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// logChunk is what a log gained since the last run: the rest of the rotated
// file, then the present one, up to the last complete line.
type logChunk struct {
	parts  []*io.SectionReader
	files  []*os.File
	inode  uint64
	offset int64
	bytes  int64
}

func (c *logChunk) close() {
	for _, f := range c.files {
		f.Close()
	}
}

func (c *logChunk) reader() io.Reader {
	rs := make([]io.Reader, 0, len(c.parts))
	for _, p := range c.parts {
		_, _ = p.Seek(0, io.SeekStart)
		rs = append(rs, p)
	}
	return io.MultiReader(rs...)
}

func openLog(p string) (*os.File, uint64, int64) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, 0, 0
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, 0, 0
	}
	var ino uint64
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		ino = sys.Ino
	}
	return f, ino, st.Size()
}

// lastLine returns the end of the last complete line in f[from:to].
func lastLine(f *os.File, from, to int64) int64 {
	buf := make([]byte, 64<<10)
	for to > from {
		n := min(int64(len(buf)), to-from)
		m, err := f.ReadAt(buf[:n], to-n)
		if int64(m) < n && err != nil {
			return from
		}
		if i := bytes.LastIndexByte(buf[:n], '\n'); i >= 0 {
			return to - n + int64(i) + 1
		}
		to -= n
	}
	return from
}

func openChunk(p string, inode uint64, offset, limit int64) *logChunk {
	f, ino, size := openLog(p)
	if f == nil {
		return nil
	}
	c := &logChunk{inode: ino, files: []*os.File{f}}
	from := int64(0)
	if ino == inode && offset >= 0 && offset <= size {
		from = offset
	} else if old, oino, osize := openLog(p + ".1"); old != nil {
		c.files = append(c.files, old)
		start := int64(-1)
		if inode == 0 {
			start = 0 // the first run also takes yesterday's file
		} else if oino == inode && offset >= 0 && offset <= osize {
			start = offset
		}
		if start >= 0 && osize-start <= limit {
			c.parts = append(c.parts, io.NewSectionReader(old, start, osize-start))
			c.bytes += osize - start
		}
	}
	end := lastLine(f, from, min(size, from+limit))
	c.offset = end
	if end > from {
		c.parts = append(c.parts, io.NewSectionReader(f, from, end-from))
		c.bytes += end - from
	}
	return c
}

func (a *Agent) statsRun(ctx context.Context, p rpc.StatsRun) (rpc.StatsRunResult, error) {
	res := rpc.StatsRunResult{Failed: []string{}}
	d := strings.ToLower(p.Domain)
	if validate.Domain(d) != nil {
		return res, errf("invalid_domain", "%s", p.Domain)
	}
	if err := a.ownsNoClaim(kindWeb, d, p.User); err != nil {
		return res, err
	}
	e, err := a.home(p.User)
	if err != nil {
		return res, err
	}
	if p.Archive != "" && !reLogArchive.MatchString(p.Archive) {
		return res, errf("bad_params", "archive")
	}
	file := filepath.Join(a.domlogDir, d+".access.log")
	if len(p.FTP) > 0 {
		file = ftpLog
	}
	c := openChunk(file, p.Inode, p.Offset, statsMaxLog)
	if c == nil {
		return res, nil
	}
	defer c.close()
	res.Inode, res.Offset, res.Bytes = c.inode, c.offset, c.bytes
	if c.bytes == 0 {
		return res, nil
	}
	read := func() io.Reader { return c.reader() }
	if len(p.FTP) > 0 {
		b, err := ftpLines(c.reader(), p.FTP)
		if err != nil {
			return res, errf("io_error", "%v", err)
		}
		if res.Bytes = int64(len(b)); len(b) == 0 {
			return res, nil
		}
		read = func() io.Reader { return bytes.NewReader(b) }
	}
	if err := statsConfigs(); err != nil {
		return res, errf("io_error", "%v", err)
	}
	defer a.lock("stats:" + p.User)()
	fail := func(what string, out []byte, err error) {
		if err != nil {
			res.Failed = append(res.Failed, what)
			a.Log.Warn("statistics", "program", what, "domain", d, "err", err, "output", lastLines(string(out), 3))
		}
	}
	for _, prog := range p.Programs {
		dir := filepath.Join(e.home, "tmp", prog, d)
		var argv, env []string
		switch {
		case prog == "awstats" && len(p.FTP) == 0:
			argv, env = awstatsCmd(d, dir, "en", "-update")
		case prog == "webalizer" && regularFile("/usr/bin/webalizer"):
			if len(p.FTP) > 0 {
				dir = filepath.Join(e.home, "tmp", "webalizerftp")
			}
			argv = []string{"/usr/bin/webalizer", "-Q", "-c", filepath.Join(statsConfDir, "webalizer.conf"), "-F", "clf", "-n", d, "-o", dir, "-"}
		}
		if argv == nil {
			continue
		}
		if out, err := runAs(ctx, e, "/usr/bin/install", "-d", "-m", "700", dir); err != nil {
			fail(prog, []byte(out), err)
			continue
		}
		cmd := userCmd(ctx, e, append([]string{"/usr/bin/nice", "-n", "15"}, argv...)...)
		cmd.Env, cmd.Stdin = append(cmd.Env, env...), read()
		out, err := cmd.CombinedOutput()
		fail(prog, out, err)
	}
	if p.Archive != "" {
		cmd := userCmd(ctx, e, "/usr/bin/dd", "of="+filepath.Join(e.home, "logs", p.Archive), "oflag=append", "conv=notrunc", "status=none")
		pr, pw := io.Pipe()
		cmd.Stdin = pr
		go func() {
			zw := gzip.NewWriter(pw)
			_, err := io.Copy(zw, read())
			if cerr := zw.Close(); err == nil {
				err = cerr
			}
			_ = pw.CloseWithError(err)
		}()
		out, err := cmd.CombinedOutput()
		_ = pr.Close()
		fail("archive", out, err)
	}
	return res, nil
}

func awstatsCmd(domain, data, lang string, args ...string) (argv, env []string) {
	prog, langs := awstatsPaths()
	if prog == "" {
		return nil, nil
	}
	return append([]string{"/usr/bin/perl", prog, "-config=xpanel", "-configdir=" + statsConfDir}, args...),
		[]string{"XP_DOMAIN=" + domain, "XP_DATA=" + data, "XP_LANG=" + lang, "XP_LANGDIR=" + langs, "AWSTATS_ENABLE_CONFIG_DIR=1"}
}

func (a *Agent) statsPage(ctx context.Context, p rpc.StatsPage) (rpc.StatsText, error) {
	var out rpc.StatsText
	d := strings.ToLower(p.Domain)
	if validate.Domain(d) != nil {
		return out, errf("invalid_domain", "%s", p.Domain)
	}
	if !reStatsMonth.MatchString(p.Month) || !reStatsOutput.MatchString(p.Output) || !reStatsLang.MatchString(p.Lang) {
		return out, errf("bad_params", "page")
	}
	if err := a.ownsNoClaim(kindWeb, d, p.User); err != nil {
		return out, err
	}
	e, err := a.home(p.User)
	if err != nil {
		return out, err
	}
	if err := statsConfigs(); err != nil {
		return out, errf("io_error", "%v", err)
	}
	o := "-output"
	if p.Output != "" {
		o += "=" + p.Output
	}
	argv, env := awstatsCmd(d, filepath.Join(e.home, "tmp", "awstats", d), p.Lang, "-staticlinks", "-month="+p.Month[5:], "-year="+p.Month[:4], o)
	if argv == nil {
		return out, errf("not_installed", "awstats")
	}
	cmd := userCmd(ctx, e, argv...)
	cmd.Env = append(cmd.Env, env...)
	b, err := cmd.Output()
	i := bytes.Index(b, []byte("<"))
	if err != nil || i < 0 || len(b) > 16<<20 {
		return out, errf("action_failed", "awstats: %v", err)
	}
	out.Text = string(b[i:])
	return out, nil
}

// ftpLines keeps the transfers of the given logins.
func ftpLines(r io.Reader, logins []string) ([]byte, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	for l := range bytes.Lines(b) {
		if h, ok := logstat.ParseLine(l); ok && slices.Contains(logins, h.User) {
			out.Write(l)
		}
	}
	return out.Bytes(), nil
}

func (a *Agent) ftpScan(ctx context.Context, p rpc.FTPScan) (rpc.FTPScanResult, error) {
	res := rpc.FTPScanResult{Inode: p.Inode, Offset: p.Offset, Hours: []rpc.FTPTraffic{}}
	c := openChunk(ftpLog, p.Inode, p.Offset, 256<<20)
	if c == nil {
		return res, nil
	}
	defer c.close()
	res.Inode, res.Offset = c.inode, c.offset
	b, err := io.ReadAll(c.reader())
	if err != nil {
		return res, errf("io_error", "%v", err)
	}
	type key struct {
		login string
		hour  int64
	}
	sum := map[key]int64{}
	for l := range bytes.Lines(b) {
		if h, ok := logstat.ParseLine(l); ok && h.User != "" {
			sum[key{h.User, h.Time.Truncate(time.Hour).Unix()}] += h.Bytes
		}
	}
	for k, n := range sum {
		res.Hours = append(res.Hours, rpc.FTPTraffic{Login: k.login, Hour: k.hour, Bytes: n})
	}
	sort.Slice(res.Hours, func(i, j int) bool { return res.Hours[i].Hour < res.Hours[j].Hour })
	return res, nil
}

func (a *Agent) logChunk(ctx context.Context, p rpc.LogChunk) (rpc.LogChunkData, error) {
	var out rpc.LogChunkData
	d := strings.ToLower(p.Domain)
	if validate.Domain(d) != nil {
		return out, errf("invalid_domain", "%s", p.Domain)
	}
	if p.Offset < 0 || p.Length < 0 || p.Length > fileops.MaxChunkBytes {
		return out, errf("bad_params", "range")
	}
	if err := a.ownsNoClaim(kindWeb, d, p.User); err != nil {
		return out, err
	}
	f, _, size := openLog(filepath.Join(a.domlogDir, d+".access.log"))
	if f == nil {
		return out, nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return out, errf("io_error", "%v", err)
	}
	out.Size, out.ModUnix = size, st.ModTime().Unix()
	if p.Length > 0 && p.Offset < size {
		b := make([]byte, min(p.Length, size-p.Offset))
		n, err := f.ReadAt(b, p.Offset)
		if err != nil && err != io.EOF {
			return out, errf("io_error", "%v", err)
		}
		out.Content = base64.StdEncoding.EncodeToString(b[:n])
	}
	return out, nil
}
