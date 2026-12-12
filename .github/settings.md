# Repository settings, kept as code

The repository's settings and rulesets live in this directory and are applied with `gh api`
(`docs/09-repo-guard-rails.md` section 2.2). Change them here, in a pull request, then a
maintainer runs `just settings-apply`. `just settings-check` reads the live values back and fails
on any drift; the scheduled drift job (W1-13) runs it.

| File | What it sets |
|---|---|
| `settings.json` | Squash merges only, with the pull request title and description as the commit; no auto-merge; head branches deleted after merge; "update branch" offered; wiki off; secret scanning and push protection on; Actions token read-only and unable to approve pull requests; private vulnerability reporting and Dependabot alerts on |
| `rulesets/main.json` | The default branch: no deletion, no force push, linear history, pull request required (squash only, 0 approvals per Q5 = A, stale approvals dismissed, conversations resolved), required checks strict (up to date with `main`). No bypass actor |
| `rulesets/release-tags.json` | `v*` tags: no creation, update or deletion. The release App becomes the only bypass actor when the release workflow lands (W1-12) |

The required checks grow with the guard rails: `check` and `commit-format` (both from
`workflows/ci.yml`) now; `security`, `codeql`, `image` and the code scanning rule as their
workflows land (09#9 steps 4 to 6).
