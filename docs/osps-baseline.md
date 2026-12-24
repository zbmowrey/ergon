# OSPS Baseline: the Level 2 report

[OSPS Baseline v2026.08.28](https://baseline.openssf.org/versions/2026-08-28), Level 2, read against
`main` on 2026-12-24 (W7-09). It has two halves:

- **By machine.** The weekly `osps-report` job runs Scorecard 5.7.0 with `--profile=maturity-2` and
  stores the JSON as the artifact `osps-baseline-level2`. Scorecard judges two controls, AC-03.01 and
  AC-03.02, both PASS, and lists the other 40 as not evaluated. A green job is therefore not proof of
  Level 2 by itself.
- **By hand.** The table below: an agent's self-assessment for the maintainer, not an audit. Read it
  again before `1.0.0` (W7-12) and when the Baseline version in the artifact changes.

**Result:** every Level 2 control is met except **AC-01.01**, which only the account's owner can
confirm. The Baseline asks for no human review at Level 2 (QA-07.01 is Level 3), so Q5 = A rules out
nothing here.

| Control | Asks for | Result | Evidence |
|---|---|---|---|
| AC-01.01 | multi-factor sign-in to change sensitive resources | **owner to confirm** | An account setting the project's tokens cannot read |
| AC-02.01 | new collaborators get rights by hand or the lowest | met | Collaborators are invited one by one; there are none beside the maintainer ([MAINTAINERS.md](../MAINTAINERS.md)) |
| AC-03.01, AC-03.02 | no direct commit to `main`, no deletion of it | met | PASS in the Scorecard report; `.github/rulesets/main.json` |
| AC-04.01 | CI permissions default to the lowest | met | Actions token read-only (`.github/settings.json`); `contents: read` or less at the top of every workflow |
| BR-01.01 | untrusted CI input sanitised | met | zizmor on every pull request; Scorecard Dangerous-Workflow 10 |
| BR-01.02 | retired from the Baseline | n/a | Still listed by Scorecard 5.7.0 |
| BR-01.03 | untrusted code kept from CI credentials | met | `pull_request` only, never `pull_request_target`; GitHub gives forks no secrets |
| BR-02.01, BR-04.01 | unique version and a change log per release | met | SemVer tags by release-please, a protected `v*` ruleset, [CHANGELOG.md](../CHANGELOG.md) and the release notes |
| BR-03.01, BR-03.02 | encrypted, authenticated channels | met | GitHub and GHCR over HTTPS only; signed artifacts |
| BR-05.01 | standard dependency tooling | met | Go modules and pnpm, from lockfiles |
| BR-06.01 | signed releases | met | `checksums.txt.sigstore.json` and `*.intoto.jsonl` on each release; Scorecard Signed-Releases 10 |
| DO-01.01 | user guides for basic functionality | met | [README](../README.md) quick start and interfaces, [04-api.md](04-api.md), [05-mcp.md](05-mcp.md), [10-hosting-and-deploy.md](10-hosting-and-deploy.md) |
| DO-02.01 | a guide for reporting defects | met | [README](../README.md), "Contributing, security and licence" (added with this report) |
| DO-06.01 | how dependencies are chosen, obtained, tracked | met | [README](../README.md), "Dependencies" (added with this report) |
| DO-07.01 | build instructions | met | [README](../README.md) quick start; [CONTRIBUTING.md](../CONTRIBUTING.md), "Build and check" |
| GV-01.01, GV-01.02 | who has access; roles and duties | met | [MAINTAINERS.md](../MAINTAINERS.md) |
| GV-02.01 | public discussion | met | GitHub issues, open to all |
| GV-03.01, GV-03.02 | how to contribute; what is accepted | met | [CONTRIBUTING.md](../CONTRIBUTING.md) |
| LE-01.01 | contributors assert their right on every commit | met | DCO sign-off, checked by `commit-format` since 2026-12-15; Dependabot and the release App are exempt, and earlier history is not rewritten |
| LE-02.01, LE-02.02, LE-03.01, LE-03.02 | an OSI licence for source and releases, in place | met | MIT in [LICENSE](../LICENSE) and in each release archive |
| QA-01.01, QA-01.02 | public source and history | met | The public GitHub repository; linear history |
| QA-02.01 | a list of direct dependencies | met | `go.mod`, `package.json` |
| QA-03.01 | status checks pass before merge | met | Five required checks in `.github/rulesets/main.json`, no bypass actor |
| QA-04.01 | a list of the project's repositories | n/a | There is one repository |
| QA-05.01, QA-05.02 | no generated or unreviewable binaries | met | `just hygiene`; Scorecard Binary-Artifacts 10 |
| QA-06.01 | tests in CI before a commit is accepted | met | The required `check` job |
| SA-01.01, SA-02.01 | design and interface documents | met | [01-architecture.md](01-architecture.md), [02-domain-model.md](02-domain-model.md), [openapi.yaml](openapi.yaml), [05-mcp.md](05-mcp.md) |
| SA-03.01 | a security assessment | met | [security-assessment.md](security-assessment.md) |
| VM-01.01, VM-03.01 | disclosure policy with times; private reporting | met | [SECURITY.md](../SECURITY.md); private vulnerability reporting is on |
| VM-04.01 | known vulnerabilities published | met | GitHub Security Advisories, as [SECURITY.md](../SECURITY.md) says; none so far |

Two Level 1 controls are not in the Level 2 list and are met too: BR-07.01 (no secrets in the
repository: a secret scan of commits and history, push protection) and VM-02.01 (security contacts:
[SECURITY.md](../SECURITY.md)).
