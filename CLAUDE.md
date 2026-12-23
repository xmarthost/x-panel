# xPanel

A web hosting control panel based on BPanel 1.2.1 (Apache-2.0, Go + SvelteKit).
The unmodified import is tagged `upstream-bpanel-1.2.1`.

**Current phase: 1 (base).** Phase 0 is done. Plan: `docs/PLAN.md`. Results and the list of defects to fix: `docs/test-report.md`.

**Product name: xPanel** (owner decision, 2026-12-23). `docs/PLAN.md` still says Smart Panel; read `smartpanel` in its
paths and commands as `xpanel`. The displayed name and logo are done
(`docs/assets/`, screenshots in `docs/screenshots/xpanel/`). Technical names are still `bpanel`: Go module, binaries,
units, paths, `BPANEL_*` variables, `X-BPanel-*` headers. Renaming them is phase 1 work.

## Rules

- Reply to the owner in Roman Urdu (Latin script), short and direct. Code, comments and docs are in English.
- Build real, working features. No demo screens, simulated output or hardcoded success.
- Report results only as PASS, FAIL, BLOCKED (say by what) or NOT RUN. Compiling is not testing.
- Stay inside the owner's plan. Ask before adding features that are not in it.
- Small, targeted commits. Do not rewrite BPanel code that already works.
- Meet a phase's pass conditions before starting the next one.
- Never commit passwords, tokens, licence keys or private signing keys. The plan has private owner notes: ask before this repository is ever made public.
- Work only on containers or the test VPS, never on live servers.
- Do not use the names or logos "cPanel", "WHM" or "WebHost Manager" in the UI, logo, page titles or marketing. Do not copy cPanel code, templates, images, CSS or text.
- Do not bypass any licence check.
- Keep `LICENSE`, `NOTICE` and the upstream attribution.
- Keep the split between the unprivileged API and the root agent, which accepts only fixed, typed actions.

## Commands

- `make web embed build`: UI and binaries (Go 1.27+, Node 20+, pnpm 10)
- `make vet test`: run as an ordinary user; 15 tests in `internal/agent` fail as root
- `make test-installer`: needs `minisign`
- `make release-unsigned ARCHES=amd64`: test archive
- End-to-end suites: `test/e2e/`, run in a systemd container or VM
