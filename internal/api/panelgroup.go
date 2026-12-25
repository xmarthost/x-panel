// SPDX-License-Identifier: Apache-2.0

package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg" // sizes of uploaded pictures
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	xpanel "github.com/xmarthost/x-panel"
	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// The "xPanel" and "Themes" groups: change log, upgrade of the panel,
// customization of the hosting panel, default themes, owners of mailing lists.

const (
	defaultReleases = "https://github.com/xmarthost/x-panel/releases"
	brandMaxBytes   = 256 << 10
	brandMaxSide    = 1200
)

var (
	brandKinds     = []string{"logo", "logo_light", "favicon"}
	brandColorRe   = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	releaseVerRe   = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)
	releaseClient  = &http.Client{Timeout: 20 * time.Second}
	themeAreas     = []string{"user", "login", "webmail"}
	themeChoices   = []string{"light", "dark", "system"}
	brandTextKeys  = []string{"company", "primary", "sidebar", "docs_url", "help_url", "privacy_url"}
	releaseLatest  = "/latest/download/latest.txt"
	brandCacheTime = "public, max-age=31536000, immutable"
)

func (s *Server) mountPanelGroup(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/changelog", "server", "Change log of the panel", nil, s.h(s.changelogGet))
	s.opPerm(r, rbac.RootAccess, "GET", "/admin/panel-upgrade", "server", "Installed and newest version of the panel, state of an upgrade", nil, s.h(s.panelUpGet))
	s.opPerm(r, rbac.RootAccess, "PUT", "/admin/panel-upgrade", "server", "Where releases come from, automatic upgrades", PanelUpPrefs{}, s.h(s.panelUpSet))
	s.opPerm(r, rbac.RootAccess, "POST", "/admin/panel-upgrade/check", "server", "Ask for the newest release", nil, s.h(s.panelUpCheck))
	s.opPerm(r, rbac.RootAccess, "POST", "/admin/panel-upgrade", "server", "Upgrade the panel to the newest release", PanelUpReq{}, s.h(s.panelUpStart))

	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/customization", "server", "Name, pictures, colours and links of the hosting panel", nil, s.h(s.brandGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/customization", "server", "Change the customization", BrandReq{}, s.h(s.brandSet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/customization/{kind}", "server", "Replace a picture: logo, logo_light or favicon (base64)", BrandFileReq{}, s.h(s.brandPut))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/customization/{kind}", "server", "Back to the picture of the panel", nil, s.h(s.brandDelete))
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/themes", "server", "Default themes and how many accounts use each", nil, s.h(s.themesGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/themes", "server", "Set the default theme of an interface", ThemeReq{}, s.h(s.themesSet))

	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/mailing-lists", "mail", "Mailing lists of every account", nil, s.h(s.allListsGet))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/mailing-lists/{id}", "mail", "Give a mailing list another owner", ListOwnerReq{}, s.h(s.allListsSet))
}

func (s *Server) changelogGet(_ http.ResponseWriter, _ *http.Request) (any, error) {
	return map[string]any{"version": s.Version, "text": xpanel.Changelog}, nil
}

// ---- upgrade of the panel -----------------------------------------------------------

type PanelUpPrefs struct {
	URL  string `json:"url"`
	Auto bool   `json:"auto"`
}

type PanelUpReq struct {
	Force bool `json:"force"` // install the release again
}

func (s *Server) releaseURL() string { return s.Store.Get("panel_release_url", defaultReleases) }

func versionNewer(a, b string) bool { // a is newer than b
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		m, _ := strconv.Atoi(x[i])
		n := 0
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	return false
}

func (s *Server) panelUpInfo(ctx context.Context) (map[string]any, rpc.PanelUpState, error) {
	var st rpc.PanelUpState
	if err := s.Agent.Call(ctx, rpc.MPanelUpState, rpc.Empty{}, &st); err != nil {
		return nil, st, err
	}
	latest := s.Store.Get("panel_latest", "")
	return map[string]any{"version": s.Version, "latest": latest, "newer": latest != "" && versionNewer(latest, s.Version),
		"checked_at": s.settingInt("panel_latest_at", 0), "url": s.releaseURL(), "auto": s.Store.Get("panel_auto_upgrade", "0") == "1",
		"ready": st.Installer && st.Key, "running": st.Running, "result": st.Result, "log": st.Log}, st, nil
}

func (s *Server) panelUpGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	out, _, err := s.panelUpInfo(r.Context())
	return out, err
}

func (s *Server) panelUpSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PanelUpPrefs
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.URL = strings.TrimRight(strings.TrimSpace(in.URL), "/")
	if in.URL == "" {
		in.URL = defaultReleases
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(in.URL) > 300 || strings.ContainsAny(in.URL, " \"'\\$`") {
		return nil, badField("invalid_url", "url")
	}
	m := map[string]string{"panel_release_url": in.URL, "panel_auto_upgrade": strconv.Itoa(boolInt(in.Auto))}
	if in.URL != s.releaseURL() {
		m["panel_latest"] = ""
	}
	if err := s.setAll(sortedKeys(m), m); err != nil {
		return nil, err
	}
	s.audit(r, "server.panel_upgrade_settings", in.URL, "auto="+strconv.FormatBool(in.Auto), true)
	return s.panelUpGet(w, r)
}

// newestRelease asks the release address for its version. The answer is only a
// hint: what is installed has to carry a valid signature for that version.
func (s *Server) newestRelease(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", s.releaseURL()+releaseLatest, nil)
	if err != nil {
		return "", badField("invalid_url", "url")
	}
	res, err := releaseClient.Do(req)
	if err != nil {
		return "", &apiError{Status: 422, Code: "release_unreachable"}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	v := strings.TrimPrefix(strings.TrimSpace(string(b)), "v")
	if res.StatusCode != 200 || !releaseVerRe.MatchString(v) {
		return "", &apiError{Status: 422, Code: "release_unreachable"}
	}
	return v, s.setAll([]string{"panel_latest", "panel_latest_at"}, map[string]string{"panel_latest": v, "panel_latest_at": strconv.FormatInt(s.Now().Unix(), 10)})
}

func (s *Server) panelUpCheck(w http.ResponseWriter, r *http.Request) (any, error) {
	if _, err := s.newestRelease(r.Context()); err != nil {
		return nil, err
	}
	return s.panelUpGet(w, r)
}

func (s *Server) panelUpStart(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PanelUpReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	v, err := s.newestRelease(r.Context())
	if err != nil {
		return nil, err
	}
	if !versionNewer(v, s.Version) && !in.Force {
		return nil, conflict("panel_up_to_date")
	}
	err = s.agentCall(r, rpc.MPanelUpStart, rpc.PanelUpStart{Version: v, Base: s.releaseURL(), Force: in.Force}, nil)
	s.audit(r, "server.panel_upgrade", v, "force="+strconv.FormatBool(in.Force), err == nil)
	return map[string]string{"version": v}, err
}

// panelUpTick upgrades by itself, in the hour chosen for updates.
func (s *Server) panelUpTick(ctx context.Context, now time.Time) {
	if s.Store.Get("panel_auto_upgrade", "0") != "1" {
		return
	}
	slot := validate.CronPrev(strings.Fields(s.updateTimes()), now, nil)
	done, _ := strconv.ParseInt(s.Store.Get("panel_auto_slot", "0"), 10, 64)
	if slot.IsZero() || now.Sub(slot) >= time.Hour || slot.Unix() <= done {
		return
	}
	_ = s.Store.Set("panel_auto_slot", strconv.FormatInt(slot.Unix(), 10))
	v, err := s.newestRelease(ctx)
	if err == nil && !versionNewer(v, s.Version) {
		return
	}
	if err == nil {
		err = s.Agent.Call(ctx, rpc.MPanelUpStart, rpc.PanelUpStart{Version: v, Base: s.releaseURL()}, nil)
	}
	if err != nil {
		s.Log.Warn("automatic upgrade of the panel", "err", err)
	}
	s.auditSystem("server.panel_upgrade", v, "automatic", err == nil)
}

// ---- customization ---------------------------------------------------------------------

type BrandReq struct {
	Company    string `json:"company"`
	Primary    string `json:"primary"` // #rrggbb or "" for the colour of the panel
	Sidebar    string `json:"sidebar"`
	DocsURL    string `json:"docs_url"`
	HelpURL    string `json:"help_url"`
	PrivacyURL string `json:"privacy_url"`
}

type BrandFileReq struct {
	Data string `json:"data"`
}

type brandFile struct {
	Kind string `db:"kind"`
	Mime string `db:"mime"`
	Data []byte `db:"data"`
	Tag  string `db:"tag"`
}

// brand is what every visitor of the hosting panel and webmail gets to see.
func (s *Server) brand(ctx context.Context) map[string]string {
	out := map[string]string{}
	for _, k := range brandTextKeys {
		if v := s.Store.Get("brand_"+k, ""); v != "" {
			out[k] = v
		}
	}
	files, err := store.Select[brandFile](ctx, s.Store.R, `SELECT kind, mime, x'' AS data, tag FROM brand_files`)
	if err != nil {
		s.Log.Warn("customization", "err", err)
	}
	for _, f := range files {
		out[f.Kind] = "/brand/" + f.Kind + "?v=" + f.Tag
	}
	return out
}

func (s *Server) brandGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.brand(r.Context()), nil
}

// whiteContrast is the WCAG contrast of white text on a colour.
func whiteContrast(hexColor string) float64 {
	n, _ := strconv.ParseUint(hexColor[1:], 16, 32)
	l := 0.0
	for i, f := range []float64{0.2126, 0.7152, 0.0722} {
		c := float64(n>>(16-8*i)&255) / 255
		if c <= 0.03928 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		l += f * c
	}
	return 1.05 / (l + 0.05)
}

func (s *Server) brandSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in BrandReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Company = strings.TrimSpace(in.Company)
	if len(in.Company) > 60 || strings.ContainsFunc(in.Company, func(c rune) bool { return c < ' ' }) {
		return nil, tooLong("company", 60)
	}
	m := map[string]string{"brand_company": in.Company}
	for k, v := range map[string]string{"primary": in.Primary, "sidebar": in.Sidebar} {
		v = strings.ToLower(strings.TrimSpace(v))
		if v != "" && !brandColorRe.MatchString(v) {
			return nil, badField("invalid_color", k)
		}
		if v != "" && whiteContrast(v) < 4.5 {
			return nil, badField("color_too_light", k)
		}
		m["brand_"+k] = v
	}
	for k, v := range map[string]string{"docs_url": in.DocsURL, "help_url": in.HelpURL, "privacy_url": in.PrivacyURL} {
		v = strings.TrimSpace(v)
		u, err := url.Parse(v)
		if v != "" && (err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || len(v) > 500) {
			return nil, badField("invalid_url", k)
		}
		m["brand_"+k] = v
	}
	if err := s.setAll(sortedKeys(m), m); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MWebPages, s.pageReq("", nil), nil); err != nil { // they name the provider
		s.Log.Warn("pages with the new name", "err", err)
	}
	s.audit(r, "server.customization", "", "", true)
	return s.brandGet(w, r)
}

func (s *Server) brandPut(w http.ResponseWriter, r *http.Request) (any, error) {
	kind := chi.URLParam(r, "kind")
	if !slices.Contains(brandKinds, kind) {
		return nil, notFound()
	}
	var in BrandFileReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	b, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		return nil, badField("invalid_image", "data")
	}
	if len(b) > brandMaxBytes {
		return nil, tooLong("data", brandMaxBytes)
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width < 8 || c.Height < 8 || c.Width > brandMaxSide || c.Height > brandMaxSide {
		return nil, badField("invalid_image", "data")
	}
	sum := sha256.Sum256(b)
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO brand_files(kind,mime,data,tag) VALUES(?,?,?,?)
		ON CONFLICT(kind) DO UPDATE SET mime=excluded.mime, data=excluded.data, tag=excluded.tag`, kind, "image/"+format, b, hex.EncodeToString(sum[:6])); err != nil {
		return nil, err
	}
	s.audit(r, "server.customization", kind, fmt.Sprintf("%dx%d %s", c.Width, c.Height, format), true)
	return s.brandGet(w, r)
}

func (s *Server) brandDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	kind := chi.URLParam(r, "kind")
	if !slices.Contains(brandKinds, kind) {
		return nil, notFound()
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM brand_files WHERE kind=?`, kind); err != nil {
		return nil, err
	}
	s.audit(r, "server.customization", kind, "removed", true)
	return s.brandGet(w, r)
}

// brandServe answers /brand/{kind}, also before the login.
func (s *Server) brandServe(w http.ResponseWriter, r *http.Request) {
	f, err := store.One[brandFile](r.Context(), s.Store.R, `SELECT kind, mime, data, tag FROM brand_files WHERE kind=?`, chi.URLParam(r, "kind"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", f.Mime)
	h.Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") == f.Tag {
		h.Set("Cache-Control", brandCacheTime)
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(f.Data)
}

// ---- default themes ------------------------------------------------------------------------

type ThemeReq struct {
	Area     string `json:"area"` // user | login | webmail
	Theme    string `json:"theme"`
	Existing bool   `json:"existing,omitempty"` // user: change the accounts that exist, too
}

func (s *Server) defaultTheme(area string) string { return s.Store.Get("theme_"+area, "light") }

func (s *Server) themesGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		Theme string `db:"theme"`
		N     int    `db:"n"`
	}
	l, err := store.Select[row](r.Context(), s.Store.R, `SELECT theme, COUNT(*) AS n FROM users WHERE system_user=1 GROUP BY theme`)
	if err != nil {
		return nil, err
	}
	used, def := map[string]int{}, map[string]string{}
	for _, x := range l {
		used[x.Theme] = x.N
	}
	for _, a := range themeAreas {
		def[a] = s.defaultTheme(a)
	}
	return map[string]any{"default": def, "accounts": used}, nil
}

func (s *Server) themesSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ThemeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains(themeAreas, in.Area) {
		return nil, badField("bad_params", "area")
	}
	if !slices.Contains(themeChoices, in.Theme) {
		return nil, badField("invalid_theme", "theme")
	}
	if err := s.Store.Set("theme_"+in.Area, in.Theme); err != nil {
		return nil, err
	}
	if in.Existing && in.Area == "user" {
		if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE users SET theme=? WHERE system_user=1`, in.Theme); err != nil {
			return nil, err
		}
	}
	s.audit(r, "server.theme", in.Area, in.Theme, true)
	return s.themesGet(w, r)
}

// ---- mailing lists of every account -----------------------------------------------------------

type ListOwnerReq struct {
	Owner string `json:"owner"`
}

type adminList struct {
	ID      int64  `db:"id" json:"id"`
	User    string `db:"username" json:"username"`
	Address string `db:"address" json:"address"`
	Owner   string `db:"owner" json:"owner"`
	Name    string `db:"name" json:"-"`
	Domain  string `db:"domain" json:"-"`
	Private bool   `db:"private" json:"private"`
}

const adminListSQL = `SELECT l.id, u.username, l.address, l.owner, l.name, d.name AS domain, l.private FROM mailing_lists l JOIN users u ON u.id=l.user_id JOIN domains d ON d.id=l.domain_id`

func (s *Server) allListsGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[adminList](r.Context(), s.Store.R, adminListSQL+` ORDER BY l.address`)
	return map[string]any{"lists": l}, err
}

func (s *Server) allListsSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ListOwnerReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Owner = strings.TrimSpace(in.Owner); len(in.Owner) > 254 || validate.Email(in.Owner) != nil {
		return nil, badField("invalid_email", "owner")
	}
	l, err := store.One[adminList](r.Context(), s.Store.R, adminListSQL+` WHERE l.id=?`, idParam(r, "id"))
	if err != nil {
		return nil, notFound()
	}
	var st rpc.ListStatus
	if err := s.agentCall(r, rpc.MListApply, rpc.ListReq{User: l.User, Domain: l.Domain, Name: l.Name, Owner: in.Owner, Private: l.Private, Action: "set"}, &st); err != nil {
		return nil, err
	}
	if st.Status == "not_installed" {
		return nil, notInstalled(st)
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE mailing_lists SET owner=? WHERE id=?`, in.Owner, l.ID); err != nil {
		return nil, err
	}
	s.audit(r, "mlist.update", l.Address, "owner", true)
	return s.allListsGet(w, r)
}
