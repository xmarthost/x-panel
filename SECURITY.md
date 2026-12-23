# Security policy

## Supported versions

| Version | Supported |
|---|---|
| Latest commit on `main` | yes (no release yet) |

## Reporting a vulnerability

Please **do not open a public issue** for security problems.

Use GitHub's private vulnerability reporting:
<https://github.com/xmarthost/x-panel/security/advisories/new>
(repository → *Security* → *Report a vulnerability*).

Include the affected version/commit, the component (`xpanel-api`, `xpanel-agent`, installer, web UI),
the impact, and the steps to reproduce on a test system. You will get an acknowledgement as soon as
possible; fixes are released as patch versions with a CHANGELOG entry and a GitHub security advisory.
Please give us a reasonable time to fix the issue before public disclosure.

## Scope and design notes

The security model (privilege split between the unprivileged API and the root agent, typed agent
actions without a shell, tenant ownership checks, RBAC, encrypted secrets, firewall, isolation) is
described in [`docs/security.md`](docs/security.md), [`docs/isolation.md`](docs/isolation.md) and
[`docs/architecture.md`](docs/architecture.md). Known limitations are listed in the README.

`install.sh` refuses archives without a valid minisign signature. The xPanel release key does not
exist yet: `XPANEL_RELEASE_PUBKEY` in `installer/install.sh` is `UNSET`, so network installs are
refused. The owner creates the key with `make release-keygen` and keeps the private part outside
this repository. Until then only local archives install, with `XPANEL_ALLOW_UNSIGNED=1`.
