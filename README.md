<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo.svg" width="260" alt="xPanel">
  </picture>
</p>

<p align="center"><b>Web hosting control panel for AlmaLinux 9.</b></p>

xPanel is in development. What works and what does not is listed in the [test report](docs/test-report.md);
the next steps are in the [plan](docs/PLAN.md).

## Ports

| Interface | HTTPS | HTTP (redirects) |
| --- | --- | --- |
| Hosting panel, for account users | 2083 | 2082 |
| Server administration | 2087 | 2086 |
| Webmail (Roundcube) | 2096 | 2095 |

## Install a development build

There is no signed release yet, so the one-command download does not work. Build an archive and run it
on a fresh AlmaLinux 9 server:

```bash
make web embed && make release-unsigned ARCHES=amd64 ALLOW_DIRTY=1
```

Copy `dist/xpanel-1.4.12-linux-amd64.tar.gz` to the server, unpack it and run as root:

```bash
XPANEL_ALLOW_UNSIGNED=1 ./install.sh --hostname panel.example.com --email admin@example.com --profile full
```

## Development

Go 1.27+, Node 20+ and pnpm 10.

| Command | Purpose |
| --- | --- |
| `make web embed build` | User interface and binaries |
| `make vet test` | Checks and unit tests, as an ordinary user |
| `make test-installer` | Installer tests (needs `minisign`) |
| `test/e2e/` | End-to-end suites for a systemd container or VM |

Documentation: [docs/index.md](docs/index.md). Security model: [docs/security.md](docs/security.md).

## Licence

Apache-2.0. xPanel is a modified version of BPanel 1.2.1 by Cuma Bozkurt; see [NOTICE](NOTICE).
