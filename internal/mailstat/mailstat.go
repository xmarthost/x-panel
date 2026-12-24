// SPDX-License-Identifier: Apache-2.0

// Package mailstat turns the log of Postfix into the figures of the mail
// reports: totals, tops, who sent how much and what was refused.
package mailstat

import (
	"bufio"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/mailx"
)

const (
	maxKeys  = 50000 // of each table; more would only cost memory
	maxQueue = 200000
	Top      = 50
)

// Count is one line of a table.
type Count struct {
	Name  string `json:"name"`
	N     int64  `json:"n"`
	Bytes int64  `json:"bytes"`
}

// Table holds the first lines by number and by volume.
type Table struct {
	ByCount []Count `json:"by_count"`
	ByBytes []Count `json:"by_bytes"`
}

type Total struct {
	Bytes     int64 `json:"bytes"`
	Messages  int64 `json:"messages"`
	Addresses int64 `json:"addresses"`
	Hosts     int64 `json:"hosts"`
}

// Sender is what one login, local user or outside domain sent.
type Sender struct {
	Login    string `json:"login"`  // SMTP login
	User     string `json:"user"`   // system user (uid as text until the caller resolves it)
	Domain   string `json:"domain"` // of the sender address
	Remote   bool   `json:"remote"` // came from another server
	OK       int64  `json:"ok"`
	Deferred int64  `json:"deferred"`
	Failed   int64  `json:"failed"`
	Messages int64  `json:"messages"`
	Bytes    int64  `json:"bytes"`
	OutOK    int64  `json:"out_ok"` // delivered to other servers
	OutBytes int64  `json:"out_bytes"`
}

type Relay struct {
	Host string `json:"host"`
	From string `json:"from"`
	To   string `json:"to"`
	N    int64  `json:"n"`
}

type Report struct {
	First       int64    `json:"first"` // time of the first and last line used
	Last        int64    `json:"last"`
	Lines       int64    `json:"lines"`
	Cut         bool     `json:"cut"` // the log was too long to read whole
	Received    Total    `json:"received"`
	Delivered   Total    `json:"delivered"`
	Rejected    Total    `json:"rejected"`
	Delayed     int64    `json:"delayed"` // messages with at least one delayed address
	Failed      int64    `json:"failed"`
	Transports  []Count  `json:"transports"`
	HourIn      []int64  `json:"hour_in"`
	HourOut     []int64  `json:"hour_out"`
	Queue       []int64  `json:"queue"` // one per QueueSteps, and one for longer
	QueueRemote []int64  `json:"queue_remote"`
	Relayed     []Relay  `json:"relayed"`
	Reasons     []Count  `json:"reasons"`
	RejectedIPs []Count  `json:"rejected_ips"`
	Hosts       Table    `json:"hosts"`   // sending hosts
	Senders     Table    `json:"senders"` // local senders
	OutHosts    Table    `json:"out_hosts"`
	Local       Table    `json:"local"` // local destinations
	Errors      []Count  `json:"errors"`
	Sent        []Sender `json:"sent"`
}

// QueueSteps are the upper limits of the times on the queue, in seconds.
var QueueSteps = []float64{60, 300, 900, 1800, 3600, 10800, 21600, 43200, 86400}

type message struct {
	host, ip, login, uid, from string
	size                       int64
	fresh, counted             bool // accepted within the time read; from= was seen
	delivered, late, failed    bool
	remote                     bool // at least one delivery to another server
	delay                      float64
}

type Parser struct {
	from, to         time.Time
	year             int
	loc              *time.Location
	r                Report
	msgs             map[string]*message
	inHosts, outHost map[string]bool
	badHosts         map[string]bool
	transports, reasons, badIPs, hosts,
	senders, dest, local, errors map[string]*Count
	relayed map[Relay]int64
	sent    map[[3]string]*Sender
}

// New reads lines between two times. now gives the year to lines without one.
func New(from, to, now time.Time) *Parser {
	c := func() map[string]*Count { return map[string]*Count{} }
	return &Parser{from: from, to: to, year: now.Year(), loc: now.Location(), msgs: map[string]*message{}, inHosts: map[string]bool{}, outHost: map[string]bool{}, badHosts: map[string]bool{},
		transports: c(), reasons: c(), badIPs: c(), hosts: c(), senders: c(), dest: c(), local: c(), errors: c(), relayed: map[Relay]int64{}, sent: map[[3]string]*Sender{},
		r: Report{HourIn: make([]int64, 24), HourOut: make([]int64, 24), Queue: make([]int64, len(QueueSteps)+1), QueueRemote: make([]int64, len(QueueSteps)+1)}}
}

var (
	reHead   = regexp.MustCompile(`^((?:[A-Z][a-z]{2} [ \d]\d \d\d:\d\d:\d\d)|\d{4}-\d\d-\d\dT\S+)\s+\S+\s+postfix\S*?/(\w+)\[\d+\]:\s+(.*)$`)
	reClient = regexp.MustCompile(`^client=([^\[]*)\[([^\]]*)\]`)
	reAddr   = regexp.MustCompile(`<[^<>]*>`)
	reNumber = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
)

func (p *Parser) time(s string) (time.Time, bool) {
	if s[0] >= '0' && s[0] <= '9' {
		for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700", "2006-01-02T15:04:05.999999-0700"} {
			if t, err := time.Parse(l, s); err == nil {
				return t.In(p.loc), true
			}
		}
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("Jan _2 15:04:05 2006", s+" "+strconv.Itoa(p.year), p.loc)
	if err != nil {
		return t, false
	}
	if t.After(p.to.Add(48*time.Hour)) && t.Month() == time.December { // the log of the last year
		t = t.AddDate(-1, 0, 0)
	}
	return t, true
}

func add(m map[string]*Count, k string, bytes int64) {
	c := m[k]
	if c == nil {
		if len(m) >= maxKeys {
			return
		}
		c = &Count{Name: k}
		m[k] = c
	}
	c.N++
	c.Bytes += bytes
}

func mark(m map[string]bool, k string) {
	if len(m) < maxKeys {
		m[k] = true
	}
}

func domain(a string) string {
	if i := strings.LastIndexByte(a, '@'); i >= 0 {
		return strings.ToLower(a[i+1:])
	}
	return ""
}

func field(s, k string) string {
	i := strings.Index(s, k+"=")
	if i < 0 || i > 0 && s[i-1] != ' ' {
		return ""
	}
	v := s[i+len(k)+1:]
	if strings.HasPrefix(v, "<") {
		if e := strings.IndexByte(v, '>'); e > 0 {
			return v[1:e]
		}
	}
	if e := strings.IndexAny(v, ", "); e >= 0 {
		v = v[:e]
	}
	return v
}

func loopback(ip string) bool { return strings.HasPrefix(ip, "127.") || ip == "::1" || ip == "" }

func (p *Parser) sender(m *message) *Sender {
	k := [3]string{m.login, m.uid, domain(m.from)}
	remote := m.login == "" && m.uid == "" && !loopback(m.ip)
	if remote {
		k = [3]string{"\x00"} // outside mail is one line, whatever domain it claims
	}
	s := p.sent[k]
	if s == nil {
		if len(p.sent) >= maxKeys {
			return &Sender{}
		}
		s = &Sender{Login: m.login, User: m.uid, Domain: k[2], Remote: remote}
		p.sent[k] = s
	}
	return s
}

// Line reads one line of the log; false = it is later than the end.
func (p *Parser) Line(l string) bool {
	h := reHead.FindStringSubmatch(l)
	if h == nil {
		return true
	}
	at, ok := p.time(h[1])
	if !ok || at.Before(p.from) {
		return true
	}
	if at.After(p.to) {
		return false
	}
	if p.r.First == 0 {
		p.r.First = at.Unix()
	}
	p.r.Last = at.Unix()
	p.r.Lines++
	prog, rest := h[2], h[3]
	if strings.HasPrefix(rest, "NOQUEUE: reject") || strings.Contains(rest, ": milter-reject: ") || strings.Contains(rest, ": reject: ") {
		p.reject(l)
		return true
	}
	id, msg, ok := strings.Cut(rest, ": ")
	if !ok || len(id) < 5 || len(id) > 20 || strings.ContainsAny(id, " [=") {
		return true
	}
	m := p.msgs[id]
	if m == nil {
		if msg == "removed" || len(p.msgs) >= maxQueue {
			return true
		}
		m = &message{}
		p.msgs[id] = m
	}
	switch {
	case strings.HasPrefix(msg, "client="):
		if c := reClient.FindStringSubmatch(msg); c != nil {
			m.host, m.ip = c[1], c[2]
		}
		m.login, m.fresh = strings.ToLower(field(msg, "sasl_username")), true
	case strings.HasPrefix(msg, "uid="):
		m.uid, m.fresh = field(msg, "uid"), true
	case strings.HasPrefix(msg, "message-id="):
		m.fresh = true
	case strings.HasPrefix(msg, "from=<") && !strings.Contains(msg, "status="):
		p.accepted(m, msg, at)
	case strings.HasPrefix(msg, "to=<"):
		p.delivery(m, prog, msg, at)
	case msg == "removed":
		p.done(m)
		delete(p.msgs, id)
	}
	return true
}

func (p *Parser) accepted(m *message, msg string, at time.Time) {
	m.from = field(msg, "from")
	m.size, _ = strconv.ParseInt(field(msg, "size"), 10, 64)
	if m.counted {
		return
	}
	m.counted = true
	if !m.fresh { // only another try of an older message
		return
	}
	p.r.Received.Messages++
	p.r.Received.Bytes += m.size
	p.r.HourIn[at.Hour()]++
	host := m.host
	if host == "" || host == "unknown" {
		host = m.ip
	}
	if host != "" {
		add(p.hosts, host, m.size)
		mark(p.inHosts, m.ip)
	} else {
		add(p.hosts, "local", m.size)
	}
	if m.login != "" || m.uid != "" || loopback(m.ip) {
		n := m.login
		if n == "" {
			n = m.from
		}
		if n == "" {
			n = "<>"
		}
		add(p.senders, n, m.size)
	}
	s := p.sender(m)
	s.Messages++
	s.Bytes += m.size
}

func (p *Parser) delivery(m *message, prog, msg string, at time.Time) {
	s := p.sender(m)
	status, to := field(msg, "status"), strings.ToLower(field(msg, "to"))
	if d, err := strconv.ParseFloat(field(msg, "delay"), 64); err == nil && d > m.delay {
		m.delay = d
	}
	switch status {
	case "sent":
		s.OK++
		p.r.Delivered.Addresses++
		p.r.Delivered.Bytes += m.size
		if !m.delivered {
			m.delivered = true
			p.r.Delivered.Messages++
		}
		p.r.HourOut[at.Hour()]++
		add(p.transports, prog, m.size)
		if prog != "smtp" {
			add(p.local, to, m.size)
			return
		}
		m.remote = true
		s.OutOK++
		s.OutBytes += m.size
		host, _, _ := strings.Cut(field(msg, "relay"), "[")
		if host == "" {
			host = "?"
		}
		add(p.dest, host, m.size)
		mark(p.outHost, host)
		if !loopback(m.ip) && m.login == "" && m.uid == "" {
			k := Relay{Host: m.host + "[" + m.ip + "]", From: m.from, To: to}
			if _, ok := p.relayed[k]; ok || len(p.relayed) < maxKeys {
				p.relayed[k]++
			}
		}
	case "deferred":
		s.Deferred++
		if !m.late {
			m.late = true
			p.r.Delayed++
		}
	case "bounced", "expired", "undeliverable":
		s.Failed++
		if !m.failed {
			m.failed = true
			p.r.Failed++
		}
		why := msg
		if i := strings.Index(msg, " ("); i >= 0 {
			why = strings.TrimSuffix(msg[i+2:], ")")
		}
		if len(why) > mailx.MaxDetail {
			why = strings.ToValidUTF8(why[:mailx.MaxDetail], "")
		}
		add(p.errors, to+" ("+prog+"): "+why, m.size)
	}
}

func (p *Parser) done(m *message) {
	if m.delay <= 0 && !m.delivered {
		return
	}
	i := sort.SearchFloat64s(QueueSteps, m.delay)
	p.r.Queue[i]++
	if m.remote {
		p.r.QueueRemote[i]++
	}
}

func (p *Parser) reject(l string) {
	x, ok := mailx.ParseRefused(l)
	if !ok {
		return
	}
	p.r.Rejected.Messages++
	mark(p.badHosts, x.IP)
	add(p.badIPs, x.IP, 0)
	why := reNumber.ReplaceAllString(reAddr.ReplaceAllString(x.Reason, "<…>"), "…")
	add(p.reasons, why, 0)
}

func top(m map[string]*Count, n int, bytes bool) []Count {
	out := make([]Count, 0, len(m))
	for _, c := range m {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b Count) int {
		x, y := a.N, b.N
		if bytes {
			x, y = a.Bytes, b.Bytes
		}
		switch {
		case x > y:
			return -1
		case x < y:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out[:min(n, len(out))]
}

func table(m map[string]*Count) Table {
	return Table{ByCount: top(m, Top, false), ByBytes: top(m, Top, true)}
}

// Report closes the reading.
func (p *Parser) Report() Report {
	r := p.r
	r.Received.Hosts, r.Delivered.Hosts, r.Rejected.Hosts = int64(len(p.inHosts)), int64(len(p.outHost)), int64(len(p.badHosts))
	r.Transports, r.Reasons, r.RejectedIPs, r.Errors = top(p.transports, Top, false), top(p.reasons, Top, false), top(p.badIPs, Top, false), top(p.errors, 200, false)
	r.Hosts, r.Senders, r.OutHosts, r.Local = table(p.hosts), table(p.senders), table(p.dest), table(p.local)
	r.Relayed = []Relay{}
	for k, n := range p.relayed {
		k.N = n
		r.Relayed = append(r.Relayed, k)
	}
	slices.SortFunc(r.Relayed, func(a, b Relay) int {
		if a.N != b.N {
			return int(b.N - a.N)
		}
		return strings.Compare(a.Host+a.From+a.To, b.Host+b.From+b.To)
	})
	r.Relayed = r.Relayed[:min(200, len(r.Relayed))]
	r.Sent = []Sender{}
	for _, s := range p.sent {
		r.Sent = append(r.Sent, *s)
	}
	slices.SortFunc(r.Sent, func(a, b Sender) int {
		return strings.Compare(a.Login+"\x00"+a.User+"\x00"+a.Domain, b.Login+"\x00"+b.User+"\x00"+b.Domain)
	})
	r.Sent = r.Sent[:min(5000, len(r.Sent))]
	return r
}

// Read feeds a log; false = a limit or the end of the time was reached.
func (p *Parser) Read(in io.Reader, maxLines int64) bool {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if p.r.Lines >= maxLines {
			p.r.Cut = true
			return false
		}
		if !p.Line(sc.Text()) {
			return false
		}
	}
	return sc.Err() == nil
}
