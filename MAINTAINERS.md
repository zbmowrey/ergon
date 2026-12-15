# Maintainers

| GitHub handle | Roles |
|---|---|
| [@zbmowrey](https://github.com/zbmowrey) | admin, release |

## Who has access to sensitive resources

Sensitive resources are the repository settings and rulesets, the Actions secrets and variables,
the release automation's GitHub App, the container registry (GHCR) package and the signing
identity used for releases (keyless, tied to the release workflow).

| Resource | Held by |
|---|---|
| Repository admin, rulesets, secrets | @zbmowrey |
| Release automation GitHub App | @zbmowrey (installation owner) |
| GHCR package and release assets | the release workflow, under @zbmowrey's admin |
| Private vulnerability reports | @zbmowrey |

There are no other collaborators with write or admin access. Adding one changes this table in
the same pull request. (OSPS GV-01.01.)

## What each role may do

- **admin**: change repository settings and rulesets, manage collaborators and secrets, and
  handle security reports.
- **release**: approve the release pull request opened by the release automation. Versions, tags
  and the changelog are produced from the commits; nobody types a version.

## Responsibilities

- **admin**: keeps the rulesets and settings as recorded in `.github/settings.json` (the scheduled
  settings-drift job reports any difference), keeps MFA on the account, and answers security
  reports within the times in [SECURITY.md](SECURITY.md).
- **release**: reads the release pull request (version, changelog, artifacts) before merging it,
  and runs the stability-window check after the deploy.
- If a maintainer is unreachable, nothing is released and no security report is answered until
  they return; agents never take a role in their place. (OSPS GV-01.02.)

Agents that write code hold no role: their changes reach `main` only through pull requests that
pass the required checks.
