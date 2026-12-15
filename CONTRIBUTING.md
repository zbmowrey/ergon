# Contributing to Ergon

Thank you for looking. Most of Ergon's code is written by AI agents working under the gates
described below. Human contributions are welcome and go through exactly the same gates.

## Build and check

You need Go (the version in `go.mod`), Node (the version in `.node-version`), pnpm (the version
in `package.json`), [just](https://github.com/casey/just), and a PostgreSQL server for the tests:
`DATABASE_URL` names it (the default is `postgres://postgres@127.0.0.1/laravel`), and its user must
be able to create databases, since each test package gets a database of its own.

```sh
just bootstrap   # install the pinned tools and the git hooks
just doctor      # confirm the toolchain and the hooks are in place
just check       # everything CI runs as the `check` job
```

## Commits

Commits follow [Conventional Commits 1.0](https://www.conventionalcommits.org/en/v1.0.0/):
`type(scope)!: subject`, header at most 72 characters.

- Types: feat, fix, perf, refactor, docs, test, build, ci, chore, revert.
- Scopes (optional, from a closed list): core, api, mcp, web, ui, realtime, store, deploy, deps,
  ci, docs, release.
- A breaking change is marked with `!` or a `BREAKING CHANGE:` footer.

Examples:

```text
feat(api): add the queue claim route
fix(store): keep the lease when a heartbeat races a sweep
docs: explain the stability window
```

The `commit-msg` hook checks this locally; CI checks it again and is the one that counts.

### Sign-off (DCO)

Every commit certifies the [Developer Certificate of Origin](https://developercertificate.org/)
with a `Signed-off-by: Name <email>` trailer whose address is the commit's author. The
`prepare-commit-msg` hook adds it from your git identity (`git commit -s` does the same without
the hooks). The pull request's description ends with the same line too, because the description
becomes the squash commit on `main`. The `commit-format` check refuses a pull request with an
unsigned commit or an unsigned description; fix one with `git rebase --signoff origin/main` and a
force push. Dependabot's and the release App's own pull requests are exempt. Commits before
2026-12-15 were made before the rule and are not rewritten.

## Pull requests

- `main` takes pull requests only, merged by **squash**. The PR title becomes the commit, so it
  must be a valid Conventional Commit header.
- Keep a PR under 400 changed lines (generated files and lockfiles excluded): `just diff-budget`
  refuses a larger one. Only the owner waives that, with the `size-exception` label.
- Say what changed, why, how you verified it and what could go wrong.

## What is accepted

A pull request is accepted when all of these hold (OSPS GV-03.02):

- every required status check is green; there is no way to merge around them, and a suppression
  needs a rule id and a reason;
- it does one thing: a bug fix, a feature from the roadmap, or a documented chore, with tests for
  the behaviour it changes (coverage and mutation floors apply) and docs updated alongside;
- every commit carries a DCO sign-off and the PR title is a valid Conventional Commit header;
- it keeps the import boundaries, adds no secret, private detail or unreviewable binary, and adds a
  dependency only with a stated need (the licence and vulnerability scans must pass);
- a change that departs from a recorded decision adds a new entry to
  [docs/decisions.md](docs/decisions.md) in the same pull request;
- the maintainer may close a pull request that is out of scope, too large to review, or not
  responsive within 30 days.

**Review.** The project has one human maintainer and requires no approving review: agents and the
maintainer merge on green checks (decision Q5 = A in
[docs/09-repo-guard-rails.md](docs/09-repo-guard-rails.md)). An AI review is not counted as a
human one. A contribution from outside is read by the maintainer before it is merged, and its
author is asked for changes in the pull request thread.

## Guard rails

The gates are listed control by control in [docs/09-repo-guard-rails.md](docs/09-repo-guard-rails.md).
When one fails, its output names the rule; fix the cause rather than suppress the finding. A
suppression needs the rule id and a reason, and is audited.

## Decisions

Design decisions and their reasons are recorded in [docs/decisions.md](docs/decisions.md).
A change that departs from a recorded decision adds a new entry in the same pull request.

## Conduct

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).
