package agentrpc

// Statistics programs (AWStats, Webalizer), archived logs, FTP traffic.
const (
	MStatsRun  = "stats.run"  // feed the new log lines of one domain or of the account's FTP logins
	MStatsPage = "stats.page" // one AWStats page
	MStatsHave = "stats.have" // which programs are installed
	MFTPScan   = "usage.ftp_scan"
)

type StatsRun struct {
	User     string   `json:"user"`
	Domain   string   `json:"domain"`
	FTP      []string `json:"ftp,omitempty"` // logins: read the FTP log instead of the domain's
	Inode    uint64   `json:"inode"`
	Offset   int64    `json:"offset"`
	Programs []string `json:"programs"`          // awstats | webalizer
	Archive  string   `json:"archive,omitempty"` // file name in ~/logs, .gz, appended to
}

type StatsRunResult struct {
	Inode  uint64   `json:"inode"`
	Offset int64    `json:"offset"`
	Bytes  int64    `json:"bytes"`
	Failed []string `json:"failed"` // programs that reported an error
}

type StatsPage struct {
	User   string `json:"user"`
	Domain string `json:"domain"`
	Month  string `json:"month"` // YYYY-MM
	Output string `json:"output"`
	Lang   string `json:"lang"`
}

type StatsText struct {
	Text string `json:"text"`
}

type StatsHave struct {
	Programs []string `json:"programs"`
}

type FTPScan struct {
	Inode  uint64 `json:"inode"`
	Offset int64  `json:"offset"`
}

type FTPScanResult struct {
	Inode  uint64       `json:"inode"`
	Offset int64        `json:"offset"`
	Hours  []FTPTraffic `json:"hours"`
}

type FTPTraffic struct {
	Login string `json:"login"`
	Hour  int64  `json:"hour"` // unix time of the full hour
	Bytes int64  `json:"bytes"`
}

// MLogChunk reads a part of the current access log of a domain; without a
// length it only reports size and time.
const MLogChunk = "log.chunk"

type LogChunk struct {
	User   string `json:"user"`
	Domain string `json:"domain"`
	Offset int64  `json:"offset"`
	Length int64  `json:"length"`
}

type LogChunkData struct {
	Content string `json:"content"` // base64
	Size    int64  `json:"size"`
	ModUnix int64  `json:"mod_unix"`
}
