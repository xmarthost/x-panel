// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/store"
)

// PHP PEAR Packages and Perl Modules. The catalogues come from pear.php.net
// and CPAN and are kept on disk; installing is done by the agent as the account.

const (
	jobMods    = "mods.change"
	modMaxAge  = 24 * time.Hour
	modMaxHits = 1000
)

// sources; variables for tests
var (
	pearBase = "https://pear.php.net/rest"
	peclBase = "https://pecl.php.net/rest"
	cpanList = "https://www.cpan.org/modules/02packages.details.txt.gz"
)

var modMu sync.Mutex // one download at a time

type ModChangeReq struct {
	Name string `json:"name"`
}

type modJob struct {
	UserID int64  `json:"user_id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Remove bool   `json:"remove"`
}

type modHit struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Info    string `json:"info"`
}

func (s *Server) modRoutes(r chi.Router) {
	s.op(r, "GET", "/user/modules/{kind}", "php", "PEAR packages (pear) or Perl modules (perl) of the account; ?system=1: those of the server", nil, s.h(s.modsGet))
	s.op(r, "GET", "/user/modules/{kind}/search", "php", "Search the public catalogue (?q=, empty = everything, at most 1000)", nil, s.h(s.modsSearch))
	s.op(r, "POST", "/user/modules/{kind}", "php", "Install a package into the home; answers with a job", ModChangeReq{}, s.h(s.modsInstall))
	s.op(r, "DELETE", "/user/modules/{kind}/{name}", "php", "Remove a package; answers with a job", nil, s.h(s.modsRemove))
	s.Jobs().Register(jobMods, s.modsRun)
}

func modKind(r *http.Request) (string, error) {
	k := chi.URLParam(r, "kind")
	if k != rpc.ModPEAR && k != rpc.ModPerl {
		return "", notFound()
	}
	return k, nil
}

func (s *Server) modsGet(w http.ResponseWriter, r *http.Request) (any, error) {
	k, err := modKind(r)
	if err != nil {
		return nil, err
	}
	var res rpc.ModListResult
	return &res, s.agentCall(r, rpc.MModList, rpc.ModReq{User: userOf(r).Username, Kind: k, System: r.URL.Query().Get("system") == "1"}, &res)
}

func (s *Server) modsInstall(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ModChangeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.modsEnqueue(r, strings.TrimSpace(in.Name), false)
}

func (s *Server) modsRemove(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.modsEnqueue(r, pathParam(r, "name"), true)
}

func (s *Server) modsEnqueue(r *http.Request, name string, remove bool) (any, error) {
	k, err := modKind(r)
	if err != nil {
		return nil, err
	}
	if name == "" || len(name) > 200 || strings.HasPrefix(name, "-") {
		return nil, badField("mod_invalid_name", "name")
	}
	u := userOf(r)
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobMods, ActorID: u.ID, Payload: modJob{UserID: u.ID, Kind: k, Name: name, Remove: remove}})
	if err != nil {
		return nil, err
	}
	s.audit(r, "mods.change", u.Username, map[bool]string{true: "remove ", false: "install "}[remove]+k+" "+name, true)
	return map[string]any{"job": id}, nil
}

func (s *Server) modsRun(ctx context.Context, j *jobs.Job) (any, error) {
	var p modJob
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	u, err := store.One[store.User](ctx, s.Store.DB, userSelect+` WHERE u.id=?`, p.UserID)
	if err != nil {
		return nil, err
	}
	m := rpc.MModInstall
	if p.Remove {
		m = rpc.MModRemove
	}
	var out rpc.ModOutput
	if err := s.Agent.Call(ctx, m, rpc.ModReq{User: u.Username, Kind: p.Kind, Name: p.Name}, &out); err != nil {
		var ae *rpc.Error
		if errors.As(err, &ae) && ae.Code == "mod_failed" { // a normal result: the user reads the output
			return map[string]any{"ok": false, "output": ae.Message}, nil
		}
		return map[string]any{"ok": false, "code": agentCode(err)}, nil
	}
	return map[string]any{"ok": true, "output": out.Output}, nil
}

// ---- catalogue ----------------------------------------------------------------------

func (s *Server) modsSearch(w http.ResponseWriter, r *http.Request) (any, error) {
	k, err := modKind(r)
	if err != nil {
		return nil, err
	}
	return s.modSearch(r, k)
}

func (s *Server) modSearch(r *http.Request, k string) (any, error) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if len(q) > 100 {
		return nil, tooLong("q", 100)
	}
	f, err := s.modCatalogue(r.Context(), k)
	if err != nil {
		s.Log.Warn("module catalogue", "kind", k, "err", err)
		return nil, &apiError{Status: 502, Code: "mod_catalogue"}
	}
	h, err := os.Open(f)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	hits, total := []modHit{}, 0
	first := func(n string) int { // the name itself, then names that begin with it
		switch n = strings.ToLower(n); {
		case n == q:
			return 0
		case strings.HasPrefix(n, q):
			return 1
		case strings.Contains(n, q):
			return 2
		}
		return 3
	}
	sc := bufio.NewScanner(h)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if q != "" && !strings.Contains(strings.ToLower(sc.Text()), q) {
			continue
		}
		p := strings.SplitN(sc.Text(), "\t", 3)
		if len(p) != 3 {
			continue
		}
		total++
		if len(hits) < 20*modMaxHits {
			hits = append(hits, modHit{p[0], p[1], p[2]})
		}
	}
	if q != "" {
		slices.SortStableFunc(hits, func(a, b modHit) int {
			return cmp.Or(cmp.Compare(first(a.Name), first(b.Name)), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
		})
	}
	if len(hits) > modMaxHits {
		hits = hits[:modMaxHits]
	}
	return map[string]any{"items": hits, "total": total}, sc.Err()
}

// modCatalogue returns the file with "name<TAB>version<TAB>text" lines, made
// again when it is a day old. An old one is better than none.
func (s *Server) modCatalogue(ctx context.Context, kind string) (string, error) {
	f := filepath.Join(filepath.Dir(s.Cfg.DBPath), "modules-"+kind+".tsv")
	modMu.Lock()
	defer modMu.Unlock()
	fi, err := os.Stat(f)
	if err == nil && s.Now().Sub(fi.ModTime()) < modMaxAge {
		return f, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	tmp, terr := os.CreateTemp(filepath.Dir(f), "modules-*")
	if terr != nil {
		return f, terr
	}
	defer os.Remove(tmp.Name())
	out := bufio.NewWriter(tmp)
	if kind == rpc.ModPEAR {
		terr = pearCatalogue(ctx, pearBase, out)
	} else if kind == rpc.ModPECL {
		terr = pearCatalogue(ctx, peclBase, out)
	} else {
		terr = cpanCatalogue(ctx, out)
	}
	terr = errors.Join(terr, out.Flush(), tmp.Close())
	if terr == nil {
		terr = os.Rename(tmp.Name(), f)
	}
	if terr != nil && err == nil {
		s.Log.Warn("module catalogue: the old one stays", "kind", kind, "err", terr)
		return f, nil
	}
	return f, terr
}

func modFetch(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return http.MaxBytesReader(nil, res.Body, 64<<20), nil
}

func cpanCatalogue(ctx context.Context, out io.Writer) error {
	b, err := modFetch(ctx, cpanList)
	if err != nil {
		return err
	}
	defer b.Close()
	z, err := gzip.NewReader(b)
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(io.LimitReader(z, 256<<20))
	sc.Buffer(nil, 1<<20)
	head, n := true, 0
	for sc.Scan() {
		if head {
			head = strings.TrimSpace(sc.Text()) != "" // a blank line ends the head
			continue
		}
		p := strings.Fields(sc.Text())
		if len(p) != 3 {
			continue
		}
		if p[1] == "undef" {
			p[1] = ""
		}
		n++
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s\n", p[0], p[1], strings.TrimSuffix(filepath.Base(p[2]), ".tar.gz")); err != nil {
			return err
		}
	}
	if n == 0 && sc.Err() == nil {
		return errors.New("the list is empty")
	}
	return sc.Err()
}

func pearCatalogue(ctx context.Context, base string, out io.Writer) error {
	var cats struct {
		C []struct {
			Href string `xml:"href,attr"`
		} `xml:"c"`
	}
	b, err := modFetch(ctx, base+"/c/categories.xml")
	if err != nil {
		return err
	}
	err = xml.NewDecoder(b).Decode(&cats)
	b.Close()
	if err != nil {
		return err
	}
	type pkg struct {
		Name    string `xml:"p>n"`
		Summary string `xml:"p>s"`
		Rel     []struct {
			V string `xml:"v"`
			S string `xml:"s"`
		} `xml:"a>r"`
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var all []pkg
	var bad error
	slot := make(chan struct{}, 6)
	for _, c := range cats.C {
		dir := strings.TrimSuffix(c.Href, "/info.xml")
		if i := strings.Index(dir, "/c/"); i >= 0 {
			dir = dir[i:]
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			slot <- struct{}{}
			defer func() { <-slot }()
			var l struct {
				P []pkg `xml:"pi"`
			}
			b, err := modFetch(ctx, base+dir+"/packagesinfo.xml")
			if err == nil {
				err = xml.NewDecoder(b).Decode(&l)
				b.Close()
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				bad = err // an empty category has no list
				return
			}
			all = append(all, l.P...)
		}()
	}
	wg.Wait()
	if len(all) == 0 {
		return errors.Join(errors.New("the list is empty"), bad)
	}
	slices.SortFunc(all, func(a, b pkg) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	for _, p := range all {
		v := ""
		for _, x := range p.Rel {
			if v == "" || x.S == "stable" {
				v = x.V
			}
			if x.S == "stable" {
				break
			}
		}
		if v == "" { // never released
			continue
		}
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s\n", p.Name, v, strings.Join(strings.Fields(p.Summary), " ")); err != nil {
			return err
		}
	}
	return nil
}
