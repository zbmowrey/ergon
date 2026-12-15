# Repository settings, kept as code

The repository's settings and rulesets live in this directory and are applied with `gh api`
(`docs/09-repo-guard-rails.md` section 2.2). Change them here, in a pull request, then a
maintainer runs `just settings-apply`. `just settings-check` reads the live values back and fails
on any drift; the scheduled drift job (W1-13) runs it.

| File | What it sets |
|---|---|
| `settings.json` | Squash merges only, with the pull request title and description as the commit; no auto-merge; head branches deleted after merge; "update branch" offered; wiki off; secret scanning and push protection on; Actions token read-only and unable to approve pull requests; private vulnerability reporting and Dependabot alerts on |
| `rulesets/main.json` | The default branch: no deletion, no force push, linear history, pull request required (squash only, 0 approvals per Q5 = A, stale approvals dismissed, conversations resolved), required checks not strict (the owner turned off "up to date"); last-push approval stays off (task 71, 2026-12-15: on, it blocked merges with 0 approvals required), CodeQL results required with no open security alert of high severity or above. No bypass actor |
| `rulesets/release-tags.json` | `v*` tags: no creation, update or deletion. The release App (`Integration`, id 6176361, bypass mode always) is the only bypass actor, so only release-please can create the release tag (W1-12f) |

The required checks grow with the guard rails: `check`, `commit-format` and `security` (from
`workflows/ci.yml`) and `codeql` (from `workflows/codeql.yml`) with the code scanning rule now;
`image` when its job lands (09#9 step 6).

The scheduled `settings-drift` job runs `just settings-check`. Its own token cannot read the Actions
workflow permissions, vulnerability reporting or bypass actors, so without the repository secret
`ERGON_SETTINGS_TOKEN` (a fine-grained read-only token with Administration: read, set by a
maintainer) it checks the rulesets only and says what it skipped.

The `security` job reads the private list from the repository secret `ERGON_PRIVATE_LIST`, and
Dependabot's pull requests read the Dependabot secret of the same name. A maintainer sets both
from their local list (`tools/privatescan`); without them the job fails as "scan failed".
