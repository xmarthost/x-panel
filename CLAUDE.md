# xPanel

A web hosting control panel based on BPanel 1.2.1 (Apache-2.0, Go + SvelteKit).
The unmodified import is tagged `upstream-bpanel-1.2.1`.

**Current phase: 1 (base).** Phase 0 is done. Plan: `docs/PLAN.md`. Results and the list of defects to fix: `docs/test-report.md`.

**Name: xPanel**, for the display name and for every technical name (owner decision, 2026-12-23): Go module, binaries,
units, paths, `XPANEL_*` variables, `X-XPanel-*` headers. `docs/PLAN.md` still says Smart Panel; read `smartpanel` in its
paths and commands as `xpanel`. "BPanel" stays only in `LICENSE`, `NOTICE`, the changelog and the history.

**Directories** (owner decision, 2026-12-23): xPanel's own files live in `/etc/xpanel`, `/var/lib/xpanel`,
`/usr/local/xpanel` and `/var/log/xpanel`. Paths that third-party software expects from a cPanel server
(`/usr/local/cpanel`, `/var/cpanel`, `/opt/cpanel/ea-phpNN`, `/etc/apache2/conf.d`, `/scripts`, `/etc/userdomains` ...) keep
exactly those names, so existing plugins install unchanged. They are built in phases 2 and 4 together with the commands
and API behind them: an empty `/usr/local/cpanel` would make installers detect cPanel and then fail.

## Rules

- Reply to the owner in Roman Urdu (Latin script), short and direct. Code, comments and docs are in English.
- Build real, working features. No demo screens, simulated output or hardcoded success.
- Report results only as PASS, FAIL, BLOCKED (say by what) or NOT RUN. Compiling is not testing.
- Stay inside the owner's plan. Ask before adding features that are not in it.
- Small, targeted commits. Do not rewrite BPanel code that already works.
- Meet a phase's pass conditions before starting the next one.
- Never commit passwords, tokens, licence keys or private signing keys. The plan has private owner notes: ask before this repository is ever made public.
- Work only on containers or the test VPS, never on live servers.
  Exception, owner decision of 2026-12-23: a WHM reference server that the owner names and has a snapshot of may be used through its
  web interface, as an administrator would, to learn what each function does. Change things only on test accounts made for it. Never
  put its customers' names, domains, addresses or screenshots into this repository.
- Do not use the names or logos "cPanel", "WHM" or "WebHost Manager" in the UI, logo, page titles or marketing. Do not copy cPanel code, templates, images, CSS or text. Looking at the screens of the reference server is fine; reading or copying its program files is not. All code, text and icons here are our own.
  One exception, asked for by the owner on 2026-12-23: the server administration panel is shown as "xPanel WHM". The name is set
  only in `web/src/lib/brand.js` (and the `WHM` logo suffix from it). WHM is a cPanel trademark: change it there before the panel is sold or published.
- Do not bypass any licence check.
- Keep `LICENSE`, `NOTICE` and the upstream attribution.
- Keep the split between the unprivileged API and the root agent, which accepts only fixed, typed actions.

## Commands

- `make web embed build`: UI and binaries (Go 1.27+, Node 20+, pnpm 10)
- `make vet test`: run as an ordinary user; 15 tests in `internal/agent` fail as root
- `make test-installer`: needs `minisign`
- `make release-unsigned ARCHES=amd64`: test archive
- End-to-end suites: `test/e2e/`, run in a systemd container or VM
