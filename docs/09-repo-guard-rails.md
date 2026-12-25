# 09 · Repo guard rails and open-source standards

Written 2026-12-11 by task T14 (ergon-repo-guard-rails). Bound for the public repo: it names no
host, address, secret or person (D-19). Controls are named by their id and name from the
guard-rails lexicon (`G1 commit message format`), never by a tool alone. A claim about an outside
tool gives its source and the date it was read; anything not checked says so.

**Settles:** how a public GitHub repo for Ergon holds every control in the lexicon (Go, TypeScript,
repo level); the owner's four requirements in full (Conventional Commits, linear history,
automated semver and changelog, OpenSSF Scorecard); the import-boundary rule for D-21; the
open-source files and the licence check; the README spec that meets S-01; the order everything
is wired in on day one; and how each gate is shown to bite.

**Leaves to other docs:** test strategy and the T1-T7 test-strength floors (`03-definition-of-done.md`,
T05); package names and the composition root (`01-architecture.md`, T13); the route from a release to
a cluster (`10-hosting-and-deploy.md`, T15); the API and MCP contracts that D6 locks (T08, T09).

## 1. Rules this doc follows

1. **A guard rail is a deterministic control:** same input, same verdict, no person or model judging
   (`guard-rails-standard`). Test strength (T1-T7) is outside it and belongs to T05.
2. **Every control has a state:** gated at target, ratcheting, advisory with an end date, or absent
   with a reason. Ergon starts empty, so **every gate starts at its target and there are no
   baselines.** A baseline file appearing later is itself a failure (G10).
3. **CI is the wall; hooks are a convenience.** A hook can be skipped with `--no-verify`; a required
   check on a ruleset cannot. Every hook check runs again in CI.
4. **Host settings are controls too.** Rulesets and repo settings are kept as JSON in the repo and a
   scheduled job compares them with the live settings (G8, G11).
5. **One entry point.** `just check` runs every gate a pull request needs (H5); CI jobs call `just`
   recipes and nothing else, so local and CI verdicts cannot differ.
6. **A gate is proven, not assumed.** Each gate has a canary: a known-bad input that must fail with
   the expected rule id, and a good one that must pass (section 10, `fleet-green-check-not-proof`).
7. **Gate tools are pinned** by version and checksum (or by the `tool` directive in `go.mod`, or the
   pnpm lockfile), never by a mutable tag or a piped installer (H1, E6).

Stages used in the tables: **ed** editor, **cm** commit hook, **pu** pre-push hook, **ci** every pull
request, **mn** after merge to main, **sch** schedule, **rel** release job, **host** a GitHub setting.

## 2. The owner's four

### 2.1 Conventional Commits, enforced in hook and CI (G1)

Format: Conventional Commits 1.0 (`type(scope)!: subject`), linted by **commitlint** with
`@commitlint/config-conventional` (the pick in `repo-guard-rail-tools-change` for repos that have
Node; Ergon has a front end, so Node is already there).

- **Types:** feat, fix, perf, refactor, docs, test, build, ci, chore, revert. **Scopes:** a closed
  list (`scope-enum`), provisional until T13 names the packages: core, api, mcp, web, ui, realtime,
  store, deploy, deps, ci, docs, release. Header at most 72 characters; a breaking change is `!` or a
  `BREAKING CHANGE:` footer.
- **Hook (cm):** lefthook `commit-msg` runs the repo's pinned commitlint. Convenience only.
- **CI (ci), the binding check `commit-format`:** the repo allows **squash merges only**, with the
  squash commit message set to the pull request title and description. What lands on `main` is
  therefore the PR title and body, so the job lints exactly that text, and re-runs on the
  `edited` event so a title changed after the checks ran is linted again. It also lints every commit
  in the PR range, so a skipped hook is visible. The title is untrusted input: it reaches the
  script through `env:`, never through `${{ }}` in `run:` (`security-ci-cd-hardening`).
- **After merge (mn):** a job on push to `main` lints the commit that landed. It catches anything
  that reached `main` around the PR flow (the bootstrap commit, a bypass) and fails loudly.
- **Bots follow the same format:** Dependabot is configured with `commit-message.prefix: "build"`
  and `include: "scope"` (giving `build(deps): …`); release-please's own PR title is
  `chore(main): release X.Y.Z`, which passes. Both are canaries in section 10. Dependabot cannot
  be told to shorten its titles, and a grouped update runs past 72 characters (PR #25: 116), so a
  pull request opened by `dependabot[bot]`, and a commit on `main` authored by it, are linted with
  `commitlint.dependabot.config.js`: every rule but the header length (decision PW-9a).
- **Why not a ruleset rule:** GitHub's commit-message pattern rules ("metadata restrictions") are
  available only to organisations on a GitHub Enterprise plan (GitHub Docs, "Available rules for
  rulesets", Enterprise Cloud edition, read 2026-12-11; the github.com edition does not list them).
  A required status check is the server-side control instead.

### 2.2 Linear history by ruleset (G3, with G4)

Ruleset `main` (target: the default branch), stored as `.github/rulesets/main.json`:

| Rule | Setting | Control |
|---|---|---|
| Restrict deletions | on | G3 |
| Block force pushes | on | G3 |
| Require linear history | on (needs squash or rebase allowed in repo settings) | G3 |
| Require a pull request before merging | on; allowed merge method **squash** only; required approvals **0** (Q5 = A, section 11); dismiss stale approvals; require conversation resolution | G4, G5 |
| Require status checks to pass | strict (branch must be up to date); checks `check`, `commit-format`, `security`, `image`, `codeql` | G4 |
| Require code scanning results | CodeQL, alerts of severity high or above block | G4, E1 |
| Bypass list | **empty**: no person or app may bypass (Scorecard counts any bypass actor as "admins not enforced") | G4 |

Repo settings (`.github/settings.md` records them; set by `gh api` in the bootstrap): allow squash
merge only, default squash message "pull request title and description", auto-delete head
branches, always suggest updating branches, wiki off, private vulnerability reporting on, secret
scanning and push protection on, Dependabot alerts on, Actions default token read-only, Actions
may not create or approve pull requests.

Ruleset `release-tags` (target `v*` tags): restrict updates and deletions; creation restricted to
the release automation's GitHub App (the only bypass actor in any ruleset, and on tags only).
**Not isolated:** whether Scorecard's bypass test looks at tag rulesets. Phase 1 read the result on main (W1-13): Branch-Protection scored 4, as estimated in section 2.4.

Sources: GitHub Docs, "Available rules for rulesets" (github.com edition, read 2026-12-11): linear
history needs squash or rebase allowed; force pushes blocked by default; strict status checks.
Rulesets are available on GitHub Free for public repositories (same docs family, read the same day).

### 2.3 Automated semver tags and changelog (G6)

**Pick: release-please** (`googleapis/release-please-action`, v4, manifest config), GitHub-native.
The maintainers' tool notes rule it out only for Forgejo; Ergon is on GitHub (D-14).

- Every merge to `main` updates one standing **release PR** that holds the next version and the
  `CHANGELOG.md` entries, both computed from the Conventional Commits since the last tag: `fix`
  is a patch, `feat` a minor, `!`/`BREAKING CHANGE` a major. Merging the release PR creates the
  tag `vX.Y.Z` and the GitHub release. A release can therefore never disagree with its history.
- Pre-1.0: start at `0.1.0` with `bump-minor-pre-major: true`, so a breaking change moves
  0.x to 0.(x+1) and `1.0.0` is a deliberate act (T17 places it). Laravel Go itself is 0.x, so Ergon's
  own 1.0 should not come before the framework's risk check has held for a while.
- **Token:** release-please runs with a GitHub App installation token, not the default
  `GITHUB_TOKEN`. GitHub does not start workflows for events made with `GITHUB_TOKEN`, so a release
  PR opened with it would never get its required checks and could not merge (GitHub Actions docs;
  from prior knowledge, not re-read today; phase 1 proved it: canary G6-token, release PRs #27 and #42 opened by the App ran every required check).
- **Artifacts (rel), in the same workflow, gated on release-please's `release_created` output** (so no
  tag-push trigger is needed): GoReleaser builds the binaries (`CGO_ENABLED=0`, `-trimpath`),
  archives, `checksums.txt`, an SPDX SBOM per archive (syft), and a keyless cosign signature bundle
  `checksums.txt.sigstore.json`; `actions/attest-build-provenance` writes the SLSA provenance, which
  is attached as `ergon_X.Y.Z.intoto.jsonl`; the container image is built with buildx
  (`--sbom --provenance`), pushed to GHCR, signed by digest with cosign, and its digest written
  into the release notes. This is the strata release pipeline (`strata-guard-rails`) with
  release-please in front of it instead of a hand-pushed tag.
- **Who merges the release PR** is the release decision. Under Q5 = A (section 11) it merges like
  any other PR: an agent merges it when every required check is green, at a point it chooses (the
  end of a story or a phase), and every stable release then deploys (T15, D-34). Auto-merge stays
  off, so it is never an unattended merge (FX-34).

### 2.4 OpenSSF Scorecard

**Run:** `ossf/scorecard-action` pinned by SHA, on push to `main`, weekly, and on
`branch_protection_rule`; `publish_results: true` (needed for the public badge and the API entry);
SARIF uploaded to code scanning. No admin token: rulesets are readable without one, and the
check then scores admin-only settings as met (Scorecard docs, checks.md, read 2026-12-11).
**Badge:** in the README (section 8). **Floor:** a scheduled job, `just scorecard-floor`, reads the
published JSON and fails when any check falls below its target in `.github/scorecard-floor.json`;
the floor moves only up (G10 applied to Scorecard).

Targets for each check (check list and scoring from ossf/scorecard `docs/checks.md`, read
2026-12-11). "Day 1" is the end of build phase 1; "v1" is the v1 release.

| Check (risk) | Day 1 | v1 | How | Why not 10, where not |
|---|---|---|---|---|
| Binary-Artifacts (high) | 10 | 10 | A5 large and binary file check; `dist/` ignored | |
| Branch-Protection (high) | ~3 | 3 | ruleset in 2.2; 4 needs up-to-date branches or last-push approval, both off (ERG-1975c) | Tier 2 needs at least one required reviewer, and Q5 = A sets none (section 11). Tier 4 needs two reviewers. Estimate, not measured |
| CI-Tests (low) | 10 | 10 | GitHub Actions check runs on every PR | |
| CII-Best-Practices (low) | 0 | 0 | none | The badge is not registered: the owner dropped it for v1 (ERG-1975c) |
| Code-Review (high) | 0 | 0 | none: agents merge their own PRs (Q5 = A) | Review by a bot or an AI does not count; with one human, nothing else can. Accepted and said so in the README (section 8) |
| Contributors (low) | 0 | 0 | none | Needs contributors from three organisations; accepted |
| Dangerous-Workflow (critical) | 10 | 10 | no `pull_request_target` or `workflow_run` with a PR checkout; zizmor gate | |
| Dependency-Update-Tool (high) | 10 | 10 | `.github/dependabot.yml` (H4) | |
| Fuzzing (medium) | 10 | 10 | native Go fuzz targets (E9); Scorecard detects `func Fuzz…` | |
| License (low) | 10 | 10 | `LICENSE` at the root, MIT | |
| Maintained (high) | 0 | 10 | at least one commit a week | Scores only once the repo is over 90 days old; the floor is 0 until then |
| Packaging (medium) | 10 | 10 | image published to GHCR by the release workflow | Detected: Packaging scored 10 on main (W1-13) |
| Pinned-Dependencies (medium) | 10 | 10 | actions by SHA, `FROM` by digest, frozen lockfiles, no `curl \| sh` | Go modules with full versions count as pinned |
| SAST (medium) | 10 | 10 | CodeQL on every PR (free for public repos) | |
| SBOM (medium) | 10 | 10 | SBOM files in every release's assets (5 points for existing, 5 for being a release artifact) | |
| Security-Policy (medium) | 10 | 10 | `SECURITY.md` with a reporting link, free text, "vulnerability", "disclosure" and day counts | |
| Signed-Releases (high) | 10 | 10 | `*.sigstore.json` (8) and `*.intoto.jsonl` provenance (10) on each release | Counts the last five releases with assets |
| Token-Permissions (high) | 10 | 10 | `permissions: contents: read` at the top of every workflow; writes per job | |
| Vulnerabilities (high) | 10 | 10 | no open OSV advisory (E4 gates) | |
| Webhooks | n/a | n/a | no webhooks configured | |

**OSPS Baseline:** Scorecard can report conformance with
`--catalog=osps-baseline --profile=maturity-2 --format=json` (marked experimental in the Scorecard
README, read 2026-12-11; its docs map Baseline v2026.02.19, while baseline.openssf.org shows
2026-08-28 as current). A scheduled job stores that report as an artifact, `osps-baseline-level2`.
Scorecard 5.7.0 reads Baseline v2026.08.28 and judges 2 of its Level 2 controls; the others are
read by hand in [osps-baseline.md](osps-baseline.md). Targets:

- **Level 1 at the end of build phase 1.** It needs: MFA on the account (AC-01.01, owner),
  least-privilege collaborators (AC-02.01), no direct commits or deletion on `main` (AC-03.01/02,
  the ruleset), untrusted CI input sanitised and kept from secrets (BR-01.01/03, zizmor), HTTPS
  only (BR-03.01/02), no secrets in the repo (BR-07.01, E3), user and defect-reporting docs once
  released (DO-01.01, DO-02.01), public discussion (GV-02.01, issues), a contribution guide
  (GV-03.01), an OSI licence in `LICENSE` for source and release (LE-02/03), public history
  (QA-01), a dependency list (QA-02.01, `go.mod` and `package.json`), no generated executables or
  unreviewable binaries (QA-05), security contacts (VM-02.01).
- **Level 2 by v1.** Adds: CI tokens default to least privilege
  (AC-04.01), unique versions and a changelog per release (BR-02.01, BR-04.01: G6), standard
  dependency tooling (BR-05.01), signed releases (BR-06.01), dependency and build docs (DO-06.01,
  DO-07.01), `MAINTAINERS.md` with roles (GV-01.01/02), a contributor guide with acceptance rules
  (GV-03.02), **a sign-off on every commit (LE-01.01, DCO; section 7)**, status checks pass before
  merge (QA-03.01), a test suite in CI (QA-06.01), design and interface docs (SA-01.01, SA-02.01:
  the doc set itself), a security assessment (SA-03.01), a disclosure policy with a timeframe
  and private reporting (VM-01.01, VM-03.01), and published advisories (VM-04.01).
- **Level 3 is not a v1 target.** QA-07.01 needs a non-author human approval on every merge
  (Q5 = A rules it out); VM-04.02 needs VEX documents; the rest (SCA and SAST remediation
  thresholds, release verification docs, support windows) are cheap and land when v1 does.

## 3. The import boundary (D1, D2) that keeps the core free of the framework (D-21)

D-21: Laravel Go is the web shell; the task core, REST API and MCP server are plain Go and do not
import it. The rule is written over **roles**; T13 maps each role to package paths, and the rule's
config is generated from that one map so the doc and the gate cannot drift. Where a cell below
differs from `01-architecture.md` section 4 (the core's allow-list, the shell's import of the
composition root's `services`), 01's map is the one the config is generated from.

| Role (T13 names the packages) | May import | Must not import |
|---|---|---|
| **core**: domain types, state machine, operations catalogue, ports (interfaces) | standard library, a small allow-list (uuid, time helpers) | `go.laravel.com/...`, any adapter, any shell package, `net/http` (recommended; T13 confirms) |
| **store**: the core's storage adapter (PostgreSQL) | core, `database/sql` for its types, its own generated code; the PostgreSQL driver in test files only | `go.laravel.com/...` (so "two ways to the database" stays an explicit, single seam), other adapters |
| **transport**: what REST and MCP share over plain HTTP: the token guard, the request id, the session-context headers, body limits and deadlines, rate limits (AR-02) | core, `net/http` | `go.laravel.com/...`, store, rest, mcp, shell |
| **rest**, **mcp**: protocol adapters | core, transport, standard library, the MCP Go SDK (mcp only) | `go.laravel.com/...`, store, shell, each other |
| **shell**: Laravel Go app (Inertia pages, sessions, live props, queue, migrations) | core, `go.laravel.com/...`, front-end manifest | store, transport, rest and mcp internals |
| **harness**: test-only (`internal/harness` for parity, TS-6; `acceptance` for TS-12) | `internal/harness`: every plain role. `acceptance`: the standard library and an HTTP and MCP client only | `acceptance`: every package of this module; no production package imports either |
| **cmd / composition root** | everything | (nothing; it wires the parts) |

- **Floor (ci, ed):** `internal/` for compiler-enforced privacy, and **depguard** rules in the root
  `.golangci.yml` with file globs per role (the floor in `go-guard-rail-tools-code`).
- **Complement (ci):** **go-arch-lint** with the component map above as its config: it also checks
  that every package belongs to a role, so a new package cannot slip outside the rule. arch-go is
  the alternative (it has compliance thresholds); one is enough for a greenfield repo.
- **Closure check (ci):** the full dependency list of `./internal/...`, test files included, holds
  no `go.laravel.com` package (01#5.3). It asks the Go toolchain, not a linter, so it also catches
  the framework arriving through a third package.
- **Front end (ci, ed):** **dependency-cruiser** for the TypeScript tree: pages may import
  components, never another page; nothing imports from `pages/`; no cycles (D3). Pages get their
  data as Inertia props; the browser does not call `/api` in v1 (AR-05, API-03), so there is no
  generated API client.
- **Moving a piece into the framework later** (D-21's "keep the seam clean") is a change to this
  map in the same pull request as the code, reviewed as a decision in `decisions.md`; the map never
  gains an exception line.
- **Proof:** canary `D1-core-imports-framework` (section 10).

## 4. The control map

Each row: the control, the Go pick, the TypeScript pick, the repo-level or host pick, the stage.
Picks come from the maintainers' tool maps for Go, TypeScript, the repository and containers
(internal notes, all checked 2026-12-10). Where a pick
differs from the map, the row says why.

### A. Surface

| Control | Go | TypeScript | Repo / host | Stage |
|---|---|---|---|---|
| A1 formatter | gofumpt + goimports via `golangci-lint fmt` | Prettier (one owner per file type; see note) | | ed, cm, ci |
| A2 editor baseline | | | editorconfig-checker, `.gitattributes` `* text=auto eol=lf` | cm, ci |
| A3 config and data lint | gomoddirectives | `@eslint/json`, eslint-plugin-package-json | yamllint; check-jsonschema with vendored schemas (workflows, dependabot, rulesets); rumdl for Markdown; Redocly lint for `openapi.yaml` | cm, ci |
| A4 spell check | | | typos over code and docs (a public repo's prose is part of the product) | cm, ci |
| A5 file and path conventions | | eslint-plugin-check-file | ls-lint; large-file, case-conflict, binary and private-key checks | cm, ci |
| A6 embedded code | sqlc vet if T13 picks sqlc | stylelint; eslint-plugin-better-tailwindcss | actionlint (with shellcheck on PATH), hadolint, shellcheck and shfmt on scripts | cm, ci |

Note on A1 and B3: the Laravel Go scaffold runs `vp check` (Vite Plus) for the front end
(`laravel-for-go-notes`). **Not checked** which formatter and linter it bundles. If it formats,
either it or Prettier owns formatting, never both; typed lint stays typescript-eslint
`strictTypeChecked` whatever runs in front of it (oxlint is a sound pre-filter, not a replacement).
ADR-001 names Vite Plus but not its linters; phase 1 confirmed what `vp check` runs: oxfmt (format), oxlint with type-aware rules and warnings as errors, and the type check; typescript-eslint `strictTypeChecked` is not wired (control B3, E1.6 table).

### B. Correctness

| Control | Go | TypeScript | Stage |
|---|---|---|---|
| B1 type check | `go build ./...`, `go vet ./...` | `tsc --noEmit`, `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noImplicitOverride` | ci |
| B2 type coverage | n/a; zero budget on `forcetypeassert`, `errchkjson`, `musttag` | `no-explicit-any` and `no-unsafe-*` at zero; type-coverage floor 100% on `lib/` | ci |
| B3 correctness lint | golangci-lint, named linters only (never `default: all`), the map's set incl. govet `nilness`/`shadow`, `rowserrcheck`, `sqlclosecheck` | typescript-eslint `strictTypeChecked`, react-hooks 7, `@eslint-react` | ed, ci |
| B4 standards lint | revive, gocritic, forbidigo, errname, sloglint, `gochecknoglobals` | `stylisticTypeChecked`, unicorn, `naming-convention` | ci |
| B5 modernizer | `modernize` linter; staticcheck SA1019 | `@typescript-eslint/no-deprecated` | ci |
| B6 custom rules | forbidigo and depguard patterns; ast-grep with rule tests | `no-restricted-syntax`; ast-grep | ci |
| B7 documentation | godoclint, revive `exported` | eslint-plugin-jsdoc on `lib/` | ci; lychee `--offline` on docs (ci), outside links (sch) |
| B8 dynamic analysers | `go test -race` | React `StrictMode` in dev and test; tests fail on `console.error` | ci |
| B9 exhaustiveness | `exhaustive` (every switch on status, kind and verb enums), `gochecksumtype` | `switch-exhaustiveness-check` | ci |

B9 matters more than usual here: the status state machine (T01) is an enum that three adapters
switch on. A new status must fail the build everywhere it is not handled.

### C. Size and shape

| Control | Go | TypeScript | Stage |
|---|---|---|---|
| C1 complexity ceiling | gocognit 15, gocyclo 15, nestif 4 | sonarjs `cognitive-complexity` 15, core `complexity` 10 | ci |
| C2 size ceilings | funlen 80 lines, `interfacebloat`, revive `argument-limit` 5, `file-length-limit` 500 | `max-lines` 400, `max-lines-per-function` 80, `max-params` 4, `max-depth` 4 | ci |
| C3 coupling metrics | gap: no maintained gating tool; go-arch-lint's map (D1) bounds it | dependency-cruiser `--metrics` report, advisory | ci (report) |
| C4 duplication | dupl 100, goconst | jscpd 5 over both trees, ceiling per tree | ci |
| C5 dead code | unused, unparam, x/tools `deadcode` diffed against a committed allow-list that only shrinks (empty at start) | knip | ci |
| C6 dependency hygiene | `go mod tidy -diff`, `go mod verify` | knip (unused and unlisted) | ci |

Thresholds are provisional starting targets for new code, taken from strata's config and the
maps; they only tighten (G10).

### D. Architecture

| Control | Go | TypeScript | Stage |
|---|---|---|---|
| D1 dependency rules | depguard + go-arch-lint (section 3) | dependency-cruiser | ed, ci |
| D2 module boundaries | `internal/`, depguard, `gomodguard_v2` | `no-restricted-imports`, path aliases only into `lib/` | ci |
| D3 cycles | n/a, the compiler refuses import cycles | dependency-cruiser `no-circular` | ci |
| D4 structural conventions | revive naming, errname, `testpackage` | check-file, barrel-file ban | ci |
| D5 public API lock | n/a: Ergon is an application, not a library; its public surface is REST and MCP (D6) | n/a | |
| D6 contract and schema lock | `tools/contractlock` (W2-17b; oasdiff `breaking` was the plan) over `openapi.yaml` and the golden of the MCP `tools/list` output, against the last release (W2-17a); generated code regenerated then `git diff --exit-code` | none: no generated API client in v1 (AR-05) | ci |
| D7 dependency policy | depguard (deny `unsafe`, `reflect` outside an allow-list, the framework outside the shell), `gomodguard_v2` (module allow-list), gomoddirectives (no `replace`) | pnpm `blockExoticSubdeps`, `allowBuilds`, `overrides` | ci |

D6 is how "one core, three adapters" (D-03) stays true: a change that alters the API or MCP
contract without a `feat!`/`BREAKING CHANGE` commit fails, because oasdiff reports a breaking diff
and `commit-format` finds no breaking marker. The pairing is a small custom check, EXT.

### E. Security

| Control | Go | TypeScript | Repo / host | Stage |
|---|---|---|---|---|
| E1 SAST | gosec (in golangci) | eslint-plugin-no-unsanitized | **CodeQL** (Go and JS/TS; free on public repos, and the check Scorecard's SAST looks for); Semgrep CE only if a custom rule needs it | ci |
| E2 taint | gosec's taint analysers (thin) | | CodeQL's data-flow queries cover both | ci |
| E3 secret scan | | | betterleaks (reads `.gitleaks.toml`) on staged files (cm), the tree (ci), full history (sch); GitHub secret scanning and push protection (host) | cm, ci, host |
| E4 dependency audit (SCA) | govulncheck (reachable code only) | `pnpm audit` | osv-scanner over all lockfiles; Dependabot alerts | ci, sch |
| E5 licence compliance | go-licenses `check --allowed_licenses` | osv-scanner `--licenses` | allow-list in section 7.1 | ci |
| E6 supply-chain integrity | `go.sum`, `-mod=readonly`, `go mod verify`; capslock report (advisory, EXT) | pnpm `--frozen-lockfile`, `minimumReleaseAge`, `trustPolicy: no-downgrade` | actions pinned by SHA (pinact `--check`), zizmor `--offline`, `FROM` by digest, cosign-signed releases and image, provenance | ci, rel |
| E7 IaC and config scan | | | `trivy config` on the Dockerfile and any example manifests | ci |
| E8 image scan | | | `trivy image` installed by version and checksum, on the built image (ci) and daily on the latest release (sch); ignores carry an expiry | ci, sch |
| E9 fuzzing | native `go test -fuzz` on every parser of outside input (filters, cursors, idempotency keys, MCP arguments); seeds run as tests every time, time-boxed fuzzing on schedule | fast-check property tests stand in (T4) | | ci, sch |
| E10 language safety policy | depguard denies `unsafe`; gosec G103; `CGO_ENABLED=0`; forbidigo on `//go:linkname` | `no-eval`, `no-implied-eval`, `no-new-func`, ban on `dangerouslySetInnerHTML`; task text is rendered through one sanitising Markdown component | | ci |

E10's last line is specific to Ergon: every task, comment and result is text written by an agent
or pasted from elsewhere, and the dashboard renders it. One component renders it, and a rule bans
every other route to raw HTML.

**D-19 as a control (G2, EXT):** a public repo must not leak the owner's private names. A public
rule in the E3 config denies private address ranges (RFC 1918, link-local) and private-looking
host suffixes in tracked files, with the documentation ranges and `example.com` allowed. The
owner's own names cannot be listed in a public file, so a second pattern list lives in a repository
secret and a CI step greps the tree with it; the same list is applied locally before the first
push of the doc set (section 9, step 1). The same step scans every pull request's title,
description and commit messages (PS-c), and `just scan-private-history` scans the history after
the commit the owner accepted: messages, authors and committers, added lines (PS-d, on schedule).
The public exceptions, GitHub noreply addresses, the account's name next to one in an identity
line or trailer, and that accepted history, are in `tools/privatescan/exceptions.txt` (PS-a, PS-b,
PS-g).

### F. Budgets and release checks

| Control | Go | TypeScript | Stage |
|---|---|---|---|
| F6 performance budgets | `testing.AllocsPerRun` on the claim and context-bundle paths; image size budget (script on `docker image inspect`) | size-limit on the built bundle | ci |
| F7 accessibility | | eslint-plugin-jsx-a11y (or its ESLint 10 fork; the map's pitfall) and axe-core through Playwright on each view | ci |
| F8 migration safety | Laravel Go migrations are compiled Go and forward-only, but the core owns its DDL as SQL that the migration functions execute (`adr/ADR-001-stack.md`, sections 5 and 6), so **squawk** lints that SQL. Framework tables come from the framework's helpers and are not linted. Applied migrations are append-only (G8); a migration test runs every migration up on an empty database and on the previous release's schema | | ci |

### G. Change and history

| Control | Pick | Stage |
|---|---|---|
| G1 commit message format | section 2.1 | cm, ci, mn |
| G2 commit content rules | conflict markers, large files, private keys (lefthook + ls-lint); E3 on staged files; the D-19 check; a DCO `Signed-off-by` on every commit (OSPS LE-01.01, from Level 2; `tools/dco/dco.sh` in `commit-format`, W7-08a) | cm, ci |
| G3 history shape | section 2.2 | host |
| G4 merge protection | section 2.2; empty bypass list | host |
| G5 pull request rules | the PR title is the commit (G1); PR template (what, why, how verified, risk); a diff-size budget script against the merge base, 400 changed lines excluding generated files and lockfiles, waivable only by a `size-exception` label that the check records | ci |
| G6 changelog and version automation | section 2.3 | mn, rel |
| G7 hook manager | lefthook (one Go binary; runs the repo's pinned tools, so hooks and CI share one version source); `just doctor` fails if the hooks are not installed in the checkout | cm, pu |
| G8 drift checks | `go mod tidy -diff`; `pnpm install --frozen-lockfile`; regenerate (`openapi.yaml` from the catalogue (AR-15), MCP golden, sqlc if used) then `git diff --exit-code`; applied migrations unchanged (`git diff --diff-filter=MDR` against the merge base is empty for them); live rulesets and repo settings equal the committed JSON (sch) | ci, sch |
| G9 suppression audit | nolintlint (linter named, reason given, unused fails), `linters.exclusions.warn-unused`; ESLint `reportUnusedDisableDirectives: "error"`, eslint-comments `require-description`; ast-grep rules requiring a reason on every other suppression marker (trivy, osv-scanner, zizmor, typos); osv-scanner `ignoreUntil` with a reason | ci |
| G10 baseline guard | no baselines at start; a script fails when a baseline or threshold file appears or loosens against the merge base (pattern: the fleet's `baseline-guard`); Scorecard floor (2.4) | ci, sch |
| G11 gate config integrity | one root `.golangci.yml` and `golangci-lint config verify`; one ESLint flat config; `ast-grep test` and the gate self-test (section 10) whenever a gate config changes; tools pinned by version and checksum; CODEOWNERS on the gate configs and `.github/` | ci |

### H. Build and environment

| Control | Pick | Stage |
|---|---|---|
| H1 toolchain pin | `go` and `toolchain` lines in `go.mod` (Go 1.27, Laravel Go's floor); Laravel Go and the MCP SDK pinned to exact versions (D-26); Go tools in `go.mod` `tool` directives; `packageManager` with hash, `.node-version`, `engines` with `engine-strict`; release binaries by version and checksum; CI reads the versions from those files, never its own copy | ci |
| H2 warnings as errors | golangci `max-issues-per-linter: 0`, `max-same-issues: 0`; `eslint --max-warnings 0`; Vite build warnings fail | ci |
| H3 compatibility matrix | one Go version (Laravel Go needs 1.27; the oldest supported is the one supported); browserslist with eslint-plugin-compat; linux/amd64 and linux/arm64 builds | ci, rel |
| H4 dependency update automation | Dependabot (`gomod`, `npm` with pnpm, `github-actions`, `docker`), weekly, grouped minor and patch, with a cooldown; the strata precedent. Renovate is the alternative if digest pinning of `FROM` lines needs it; **not checked** whether Dependabot's cooldown option suits this setup | sch |
| H5 entry point | `just check` | all |
| H6 runtime strict mode | n/a for Go (the race detector is B8); TypeScript strictness is B1; React `StrictMode` in dev and test | |
| H7 artifact verification | container-structure-test (non-root user, no shell, expected files and port); `go version -m` shows the expected module versions; the image starts and lists its routes (proves the wiring resolves); the front-end manifest is present in the binary | ci, rel |

### T. Test strength (outside the standard; owned by T05)

Listed so nothing falls between the docs: T1 strict runner (`go test -race -shuffle=on`, Vitest
`allowOnly: false`), T2 coverage floors, T3 mutation (gremlins 0.7+, Stryker 10.1.1+), T4 property
tests (rapid, fast-check), T5 goldens, T6 isolation (goleak), T7 test-code lint. T05 sets the floors
and where they run; this doc only guarantees that CI runs whatever T05 names inside `just check`.

## 5. Workflows and required checks

| Workflow | Trigger | Jobs (required check name) | Token |
|---|---|---|---|
| `ci.yml` | pull request, push to main | `check` (`just check`: A-D, F, G8-G11, T05's tests), `commit-format`, `security` (E3, E4, E5, D-19 check), `image` (build, hadolint, E7, E8, H7) | `contents: read` |
| `codeql.yml` | pull request, push to main, weekly | `codeql` | `security-events: write` on the job |
| `release.yml` | push to main | release-please; on `release_created`: GoReleaser, SBOM, cosign, provenance, image push | App token for release-please; `contents: write`, `packages: write`, `id-token: write`, `attestations: write` on the release job only |
| `scorecard.yml` | push to main, weekly, `branch_protection_rule` | `scorecard` (publish, SARIF) | `security-events: write`, `id-token: write` on the job |
| `scheduled.yml` | daily and weekly | full-history E3, E8 on the latest release, fuzzing, outside links, Scorecard floor, OSPS report, settings drift, the long property run (daily, E2.3) | `contents: read` |

**Release-please's pull request runs `just release-check`, not `just check` (decision RO-a).** The
`check` job first runs `tools/releaseonly/releaseonly.sh`. It answers `true` only when the event is
a pull request, its author is the release App, its branch is release-please's in this repository,
and every changed path is `CHANGELOG.md` or `.release-please-manifest.json`, modified in place as an
ordinary file. The job then runs `just release-check`: the checks of `just check` that read those
two files (S-24's test of the manifest against the changelog, typos, hygiene). That takes about a
minute where `just check` takes 8 to 13. Any other answer runs `just check`, and a script that
cannot judge fails the job. The choice sits inside the job, because a required check that never
reports (a `paths` filter on the workflow) would block the merge. `commit-format`, `security`,
`image` and `codeql` still run on that pull request, and the push to `main` after the merge runs
every job in full. The rest of the code needs no second run because the `main` ruleset holds every
pull request to the required checks on an up-to-date branch, with no bypass: loosening either rule
takes this shortcut away with it. The script's canaries are in `tools/selftest/releaseonly.sh`.

**The `image` job takes the same answer (decision RO-b).** On release-please's pull request the
job asks the same script and, on `true`, skips `just image` with a notice. The required check
still reports, and it passes. Neither of the two files reaches the image: the final stage copies
only the binary, `public/` and `storage/`, and no `go:embed` reads them. The push to `main`
after the merge runs `just image` in full, and the release builds the image it ships from that
commit. `security` keeps running in full: its secret and private-string scans read the new
changelog text, and the dependency and licence scans it could skip take about 9 seconds of its 70.

Every workflow: `permissions: contents: read` at the top, actions pinned by full SHA with the
version in a comment, no `pull_request_target`, untrusted values through `env:`, runners
GitHub-hosted (no self-hosted runner on a public repo).

## 6. What the repo holds on day one

```text
LICENSE  README.md  SECURITY.md  CONTRIBUTING.md  CODE_OF_CONDUCT.md  MAINTAINERS.md  CHANGELOG.md
.editorconfig  .gitattributes  .gitignore  .golangci.yml  .gitleaks.toml  typos.toml  lefthook.yml
commitlint.config.js  justfile  go.mod  package.json  pnpm-lock.yaml  release-please-config.json
.release-please-manifest.json  .goreleaser.yaml  Dockerfile
.github/  CODEOWNERS  dependabot.yml  PULL_REQUEST_TEMPLATE.md  ISSUE_TEMPLATE/ (bug, feature,
          config.yml sending security reports to private reporting)  rulesets/main.json
          rulesets/release-tags.json  settings.md  scorecard-floor.json  workflows/
docs/     the doc set from know (D-02), scrubbed by the D-19 check; adr/
testdata/canaries/   one bad and one good input per gate (section 10)
```

## 7. Open-source files

### 7.1 Licence: MIT, checked against the dependencies (D-18)

Checked 2026-12-11. Ergon pins Laravel Go v0.3.0 and the MCP Go SDK v1.9.1 (D-26, from T06). Their
requirement lists (read from the Go module proxy) name the same modules as v0.2.0 and v1.8.0, whose
licence files were read in the local Go module cache, direct and indirect requirements both. The
E5 gate re-checks the exact pinned versions: it runs in the `security` job and passed on main at the phase 1 exit.

| Licence | Modules (examples) |
|---|---|
| MIT | go.laravel.com (Laravel Go), pgx and its pool, mimetype, go-pluralize, rs/cors, backoff, xxhash, go-humanize, go-isatty, go-strftime, uber atomic, jsonschema-go, segmentio encoding |
| BSD-2/3-Clause | golang.org/x/* (crypto, net, sys, term, sync, text, time), go-cmp, protobuf, google/uuid, go-redis, modernc sqlite/libc/mathutil/memory, edwards25519, bigfft, grpc-gateway, uritemplate |
| Apache-2.0 | OpenTelemetry (otel, sdk, exporters, proto), grpc, genproto, go-logr |
| Apache-2.0, with legacy MIT parts | MCP Go SDK (the MCP project is moving from MIT to Apache-2.0; its LICENSE says so) |
| MPL-2.0 | go-sql-driver/mysql (required by Laravel Go; **not checked** whether Ergon's binary links it, since Ergon uses PostgreSQL) |
| not in the cache, not checked | joho/godotenv, golang-jwt v5, x/oauth2, x/tools, segmentio/asm; the whole front-end tree (React, Inertia, Tailwind, Vite are MIT by common knowledge, unverified here) |

**Result:** nothing is copyleft beyond MPL-2.0's file-level terms, so MIT is a sound licence for
Ergon. Two duties follow. Apache-2.0 asks that its licence and any NOTICE travel with binaries,
so every release archive and the image carry `THIRD_PARTY_LICENSES` produced by
`go-licenses save` and the pnpm licence report. MPL-2.0 is allowed only unmodified (no vendored
edits). **E5 allow-list:** MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, ISC, 0BSD, MPL-2.0;
anything else, or unknown, fails. The copyright line defaults to "The Ergon Authors" (no personal
name in the public repo, D-19); the owner may change it.

### 7.2 Other files

- **SECURITY.md:** supported versions (the latest 1.x release only); report through GitHub
  private vulnerability reporting (the advisory URL, which also meets Scorecard's link
  requirement); acknowledgement within 5 business days, assessment within 30 days, coordinated
  disclosure within 90 days; scope (the service, its API and MCP surface, release artifacts) and
  areas of interest specific to Ergon: task text being treated as instructions by a consumer agent,
  token scopes, lease and claim abuse, data reaching the realtime channel that should not.
  Modelled on strata's.
- **CONTRIBUTING.md:** how to build (`just bootstrap`, `just check`), the commit format with
  examples, DCO sign-off (`git commit -s`), squash-only and PR size, the guard rails and how to
  read a failing gate, how decisions are recorded (`docs/decisions.md`), and a plain statement
  that most of the code is written by AI agents under these gates and that human contributions go
  through the same gates.
- **CODE_OF_CONDUCT.md:** Contributor Covenant, enforcement contact through the repository's
  private channel, not a personal address.
- **MAINTAINERS.md:** who holds admin and release rights, by GitHub handle, and what each role may
  do (OSPS GV-01).
- **CODEOWNERS:** the maintainer owns everything; the gate configs and `.github/` are listed
  explicitly so a change to them is visible in every PR.
- **PR template and issue templates:** what, why, how verified, risk; bug and feature forms;
  security reports routed away from public issues.
- **CHANGELOG.md:** written only by release-please.

## 8. The README spec (meets S-01)

The README is a product of build phase 1 and is checked at its exit (S-01 criterion 5). Order:

1. **Title and the name, first screen.** "Ergon" and, in the same opening passage: Greek *ergon*,
   "the work", and Aristotle's word for a thing's proper function; then what the service does with
   work: **holds it, hands it out, shows it moving, records it done.** (S-01.1)
2. **Badges directly under the title:** CI (`ci.yml` on main), latest release, OpenSSF Scorecard
   (`api.scorecard.dev` badge for the repo), licence; the Best Practices badge when earned. (S-01.3)
3. **The three users,** a short paragraph each, named Producer, Consumer and Observer as in the
   docs, each described by its function: the Producer turns a conversation into work with a stated
   goal; the Consumer takes the work its lane is for and does it; the Observer watches the work move
   and steps in when it stalls. (S-01.3)
4. **How the name shapes the design** (S-01.2), each a sentence or two with a link into the docs:
   every task states its function (goal, scope and how it will be verified); every agent has a
   function (its lane); a task is done when its work is verified, not when someone says so;
   everything that happens to a task is recorded as an event; the core does the work and the web
   shell only presents it (D-21).
5. **Quick start:** run it locally in one command; link to the generic deploy guide (doc 10).
6. **Interfaces:** links to the REST API doc and `openapi.yaml`, and to the MCP doc, with one
   example call each.
7. **Status:** version 1; built on Laravel Go, which is itself beta; LAN-only in v1 (D-16).
8. **Guard rails and Scorecard:** one paragraph on the gates, and why Code-Review and
   Branch-Protection score low (Q5 = A: one human maintainer, agents merge on green checks, and AI
   review is not counted as review).
9. **Contributing, security, licence:** links to CONTRIBUTING, SECURITY (S-01.3) and the MIT licence.

Mechanical checks (ci): the badges and the four links exist (a small README test), links resolve
offline (B7), the D-19 check passes (S-01.4). S-01.1 and S-01.2 are judged by reading, at the doc
review (T19) and at the phase 1 exit; no gate pretends to judge them. Not in the README: a logo, a
website, anything about this owner's own deployment.

## 9. Day-one order (build phase 1)

Rails before feature code (D-12). Each step is one pull request unless it says otherwise, and each
ends with its canaries run (section 10).

0. **Owner, before anything (outward acts):** create the public repo (or approve its creation);
   confirm MFA on the account; create the GitHub App for release automation (Q5 is answered: A,
   section 11). Enable private vulnerability reporting, secret scanning with push protection, and
   Dependabot alerts.
1. **Bootstrap commit, pushed straight to the empty `main`** (the only direct push the repo will
   ever take; it is linted after the fact by the `mn` job once that exists): LICENSE, README (S-01
   draft), SECURITY, CONTRIBUTING, CODE_OF_CONDUCT, MAINTAINERS, `.editorconfig`, `.gitattributes`,
   `.gitignore`, `go.mod` with the toolchain line, `justfile` with `check` and `doctor`,
   `lefthook.yml`, commitlint config, the scrubbed `docs/`. Before pushing, the D-19 pattern list
   runs over every file locally.
2. **Rulesets and repo settings applied from the committed JSON** (`gh api`), with the required
   checks list empty for now except `commit-format`. From here, `main` takes pull requests only.
3. **PR: `ci.yml`** with `check` (A, B, C, D on the empty scaffold; actionlint, zizmor, pinact) and
   `commit-format`. Add `check` to the required list.
4. **PR: security:** `security` job (E3, E4, E5, D-19), `codeql.yml`, `scorecard.yml`,
   `dependabot.yml`. Add `security` and `codeql` to the required list.
5. **PR: the Laravel Go scaffold and the D1 map** with empty core, store, rest, mcp and shell
   roles; depguard, go-arch-lint, dependency-cruiser live. This is where the framework's risk check
   (`11-roadmap.md` section 4.3) starts.
6. **PR: Dockerfile and `image` job** (hadolint, E7, E8, H7, size budget). Add `image` to the
   required list.
7. **PR: `release.yml`** (release-please with the App token, GoReleaser, SBOM, signing, provenance,
   image push). Merge the first release PR: `v0.1.0`.
8. **PR: `scheduled.yml`** (full-history secrets, image rescan, fuzzing, outside links, Scorecard
   floor, OSPS report, settings drift) and `.github/scorecard-floor.json` from the first result.
9. **The walking skeleton** enters through all of the above as ordinary feature PRs.
10. **Phase 1 exit evidence:** every canary's result linked; first Scorecard and OSPS Level 1
    reports; README checked against S-01.

## 10. Proving each gate bites

A gate is done when it has been seen to refuse something, not when it is wired.

- **Self-test in the repo (G11):** the canaries live in three places. `just gates-selftest` (in the
  `justfile`) builds its bad and good inputs from parts in a temporary directory (E3, D-19,
  SC-floor, G10-floor) or reads them from `testdata/canaries/D3/`. `just gates-selftest-controls`
  (`tools/selftest/controls.sh`, with `linters.sh`) makes a bad and a good input per control in a
  scratch directory and runs the gate's own recipe or tool on each. Both assert the bad one fails
  **with the expected rule id or message** (not just a non-zero exit) and the good one passes. They
  run in CI whenever a gate config, a tool version or a canary changes, and weekly.
- **Scan failed is not findings:** every scanner wrapper (trivy, osv-scanner, govulncheck,
  betterleaks, CodeQL upload) fails with its own message when the tool could not run (no image, no
  network, no database), and that case has its own canary. For betterleaks, govulncheck and
  osv-scanner, `tools/selftest/scanfail-shim.sh` stands in for the `scanners` prefix and makes one
  tool exit 2 while the rest run; for trivy, a scan of a missing directory and of an image that
  cannot be found. Each case (`SF-*` in `controls.sh`) asserts exit 2 and the recipe's "scan failed
  (<tool> could not run)" line, so a recipe that turned exit 2 into 1 (findings) or 0 fails it.
- **Host-level canaries,** run once in phase 1 and again whenever a ruleset or setting changes;
  each result (refused, with the message) is recorded in the phase 1 exit evidence:

| Canary | Expected |
|---|---|
| `G1-bad-title`: PR titled "Update stuff" | `commit-format` fails; merge blocked |
| `G1-hook`: `git commit -m "wip"` with hooks installed | commit-msg hook refuses; `just doctor` reports hooks installed |
| `G1-edited`: valid title, then edited to an invalid one | `commit-format` re-runs and fails |
| `G1-bots`: first Dependabot PR and first release PR | both pass `commit-format` |
| `G3-direct-push`: push a commit straight to `main` | refused by the ruleset |
| `G3-force-push`: force-push `main` | refused |
| `G3-merge-commit`: `gh pr merge --merge` | refused; only squash is offered |
| `G4-red-check`: PR with a lint error | merge blocked until fixed |
| `G4-stale`: PR behind `main` | merge blocked until updated |
| `G6-bump`: merge `fix:`, then `feat:`, then `feat!:` (pre-1.0) | release PR proposes patch, minor, minor |
| `G6-token`: release PR opened by the App | its required checks run |
| `D1-core-imports-framework`: core imports `go.laravel.com/...` | depguard and go-arch-lint fail naming the rule |
| `D3-page-imports-page`: a page that imports another page | `just frontend` fails naming the rule (dependency-cruiser); a run that reads no source file is "scan failed", never a pass |
| `D6-breaking`: remove a response field without `!` | `just contract-lock` fails naming the field (W2-17c) |
| `E3-secret`: commit a test-format private key | betterleaks fails (hook, `security` job, history); GitHub push protection is on but does not cover a generic private key, a non-provider pattern that a user-owned repository cannot enable (CP-a) |
| `E4-vuln`: canary module pinned to a version with a known advisory, with the vulnerable function called | govulncheck fails (it reports only reachable code, so the call is required) |
| `E5-gpl`: add a GPL-licensed module | go-licenses fails |
| `E6-unpinned`: an action used by tag | pinact and zizmor fail |
| `D19-private`: a private address in a doc | the D-19 check fails |
| `D19-private-message`: a pull request with a listed private string in a commit message or the title | the security job's private-strings step fails, naming the commit or the title and the line (tool level: `gates-selftest-controls`) |
| `D19-private-history`: a commit after the accepted one with a listed string in its message, author or added lines | `just scan-private-history` fails naming the commit and the line; a commit before the boundary passes; a boundary not in the history is "scan failed" (tool level: `gates-selftest-controls`) |
| `TS2-model`: four breaks of E2.3 planted as ports that misbehave (task.create's event moved to ready, two events per change, a key store that forgets, a unit that commits a refused call with an event) | the property model's short run fails, naming the rule each time (`TestPropertyModelCatchesPlantedBreaks` in `just test`, W2-41) |
| `TS2-property-long`: a property that breaks, planted in a scratch module | `just property-long` fails, printing rapid's fail file; a holding property passes; no property is exit 2 (tool level: `gates-selftest-controls`; the job: a dispatched `scheduled.yml` run on a canary branch) |
| `SC-floor`: lower a floor's actual by removing `SECURITY.md` on a branch scan | the floor job fails (run on a fork or a branch scan, never on `main`) |
| `G10-floor-lowered`: a pull request that lowers a value in `.github/scorecard-floor.json` | `floor-guard` fails naming the check and both values (tool level: `gates-selftest`) |
| `G10-floor-removed`: a pull request that removes a check from the floor file | `floor-guard` fails, naming the check as removed |
| `G10-floor-raised`: a pull request that raises a value | `floor-guard` passes; the floor moves only up |
| `G10-floor-unreadable`: a floor file without a `floor` object | `floor-guard` exits 2, "scan failed", never a pass |
| `G5-diff-budget`: a change of 401 lines (the budget plus one, read from the script) in a scratch repository | `diff-budget` fails naming the count and the budget; at the budget it passes; with the `size-exception` label in the event it passes and prints that the label is present; a lockfile of any size does not count, nor does the generated contract (`docs/openapi.yaml`, the MCP tools/list golden), while a hand-written file over the budget beside it still fails (tool level: `gates-selftest-controls`) |
| `G10-coverage-floor`, `G10-efficacy-floor`, `G10-lint-ceiling`: a lowered coverage floor, a lowered mutation efficacy floor, a raised complexity or length ceiling, a removed value, an added coverage exemption | `threshold-guard` fails naming the value and both numbers; a raised floor passes (tool level: `gates-selftest-controls`) |
| `B7-links-offline`: a docs page with a relative link to a file that is not there | `links-offline` fails naming the link target; a page whose links resolve passes (tool level: `gates-selftest-controls`) |

Canary pull requests are closed, never merged; their links are the evidence.

## 11. Decisions, Q5, and notes for other docs

Decisions recorded in `decisions.md` by this task: D-27 to D-32 (squash-only with the PR title as
the commit and `commit-format` as the binding G1 check; release-please with GoReleaser and an App
token; the D1 role map with depguard and go-arch-lint; Scorecard targets with a floor that only
rises, OSPS Level 1 at the end of phase 1 and Level 2 by v1; the E5 allow-list and "The Ergon
Authors"; host settings kept as code with a drift check).

**Q5, merge approval: answered A (owner, Q5 = A, 2026-12-11).** No required approval. An agent
merges its own PR when every required check is green; the owner observes and breaks glass.
Code-Review stays 0 and Branch-Protection about 4, and the README says why (section 8). A solo
maintainer cannot approve their own pull request, and Scorecard does not count review by a bot or
an AI. Option B, one required approval from the owner on every agent PR (Code-Review and
Branch-Protection about 8, OSPS QA-07.01 within reach), was weighed and not taken: every change
would wait for the owner.

**Notes for other docs (not edited here):** T05 should cite the control ids of sections 4 and 10
in the definitions of done. Phase 1 confirmed what `vp check` runs (A1, B3, see section 4); ADR-001 names Vite Plus but not its
linters. T13 should map the roles in section 3 to packages. T15 should take the image digest from the
release (2.3) for its route to the cluster. T16 should keep S-01 pointing at section 8 of this
doc. `docs/README.md`'s State row for this doc was not updated (outside this task's allowed
changes).

## Sources

- The maintainers' internal engineering notes (not published; RF-10): a guard-rail vocabulary and
  standard, change and build controls, tool maps for the repository, Go, TypeScript and containers,
  CI/CD hardening, the guard rails of an earlier public Go project, why a green check is not proof,
  test-strength controls, and notes on Laravel Go.
- OpenSSF Scorecard, `docs/checks.md` and `README.md` on the main branch of github.com/ossf/scorecard,
  read 2026-12-11.
- OpenSSF OSPS Baseline, baseline.openssf.org, version 2026-08-28, read 2026-12-11.
- GitHub Docs, "Available rules for rulesets", github.com and Enterprise Cloud editions, read
  2026-12-11.
- release-please-action README (v4, manifest config), via search, 2026-12-11.
- Licence files in the local Go module cache: go.laravel.com v0.2.0 and its requirements;
  github.com/modelcontextprotocol/go-sdk v1.8.0 and its requirements; read 2026-12-11.
- The strata repository's release, CodeQL and Scorecard workflows and `SECURITY.md` (the GitHub
  precedent), read 2026-12-11.
