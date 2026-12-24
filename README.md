# Ergon

[![CI](https://github.com/zbmowrey/ergon/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/zbmowrey/ergon/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zbmowrey/ergon?include_prereleases&sort=semver)](https://github.com/zbmowrey/ergon/releases)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/zbmowrey/ergon/badge)](https://scorecard.dev/viewer/?uri=github.com/zbmowrey/ergon)
[![License: MIT](https://img.shields.io/github/license/zbmowrey/ergon)](LICENSE)

*Ergon* is Greek for "the work", and it is the word Aristotle used for a thing's proper
function: what it is for, and what it does when it does it well. This service has one function,
and it is work: Ergon **holds it, hands it out, shows it moving, and records it done.**

Ergon is a small, self-hosted task service built for Claude first. Agents file work into it
and take work out of it through a REST API and an MCP server, and a person watches all of it on
a live dashboard and steps in when something needs a human.

## Who it is for

**The Producer** turns a conversation into work. It takes what was agreed and files it as tasks,
each with a stated goal, a scope and how it will be verified, and with the order the work must
happen in.

**The Consumer** takes the work its lane is for and does it. It claims a task, reads everything
the task needs in one bundle, keeps its claim alive while it works, and finishes with evidence or
with a question.

**The Observer** watches the work move and steps in when it stalls. It sees what is running,
what waits on a human, and what is stuck, and it answers, nudges, reorders or drops.

The three are described in full in [docs/requirements/](docs/requirements/traceability.md).

## How the name shapes the design

- **Every task states its function.** A task carries its goal, its scope and how it will be
  verified, not just a title ([domain model](docs/02-domain-model.md)).
- **Every agent has a function.** A worker serves a lane, and the queue hands each lane only the
  work it is for, in order and with its dependencies met ([domain model](docs/02-domain-model.md),
  [Conductor integration](docs/08-conductor-integration.md)).
- **Done means the work is verified.** A task is done when its stated check passes, not when
  someone says so ([definition of done](docs/03-definition-of-done.md)).
- **Everything that happens to a task is recorded.** Each change is an event: when, who, what and,
  where given, why ([domain model](docs/02-domain-model.md)).
- **The core does the work; the web shell only presents it.** The task core, the REST API and the
  MCP server are plain Go; the dashboard is a thin shell around them
  ([architecture](docs/01-architecture.md), [ADR-001](docs/adr/ADR-001-stack.md)).

## Quick start

Ergon is one Go binary. You need Go (the version in `go.mod`), Node and pnpm (to build the pages,
see [CONTRIBUTING.md](CONTRIBUTING.md)) and a PostgreSQL server (17 or newer) with an empty database.
This starts the web process on `http://localhost:8000`; its health route answers at `/up`:

```sh
go build -o ergon .
export DATABASE_URL=postgres://postgres@127.0.0.1/ergon APP_URL=http://localhost:8000
export APP_KEY="$(./ergon key:generate --show)"
./ergon migrate --force
./ergon credential:owner-token   # prints the owner's first API token, once
./ergon user:owner-login you@example.com   # the dashboard sign-in; asks for the password (or reads a pipe)
./ergon serve
```

The live dashboard also needs a worker and the socket server, each a command of the same binary
(`./ergon queue:work`, `./ergon reverb:start`) and the `REVERB_*` settings of
[.env.example](.env.example). The pages need `pnpm install && pnpm build` first.

To deploy it on your own infrastructure, follow the [hosting and deploy guide](docs/10-hosting-and-deploy.md).

## Interfaces

**REST API.** Described in [docs/04-api.md](docs/04-api.md), with the full contract in
[docs/openapi.yaml](docs/openapi.yaml). A worker claiming the next task in its lane:

```sh
curl -X POST https://ergon.example.com/api/v1/queue/claim \
  -H "Authorization: Bearer $ERGON_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"lane": "opus"}'
```

The contract holds every REST operation, from filing and claiming tasks to the owner's set-up of
actors, lanes, tags and tokens. Each call may state its session in the `Ergon-Session-Ref` and
`Ergon-Worker-Label` headers.

**MCP server.** Described in [docs/05-mcp.md](docs/05-mcp.md). The same claim as an MCP tool
call to `/mcp`:

```json
{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
 "params": {"name": "queue_claim", "arguments": {"lane": "opus"}}}
```

## Status

Ergon is **pre-1.0** and under construction. The first build phase is done: the pipeline from a
commit to a signed release to a running deployment works, and its gates have each been seen to
refuse a bad change. The second build phase is done: tasks work on both REST and MCP (release 0.10.0). The third build phase is done: filing, search, batches, files, the brief and MCP resources and prompts (release 0.16.0). The fifth and sixth are done: the dashboard, then stuck and slow markers, saved views and the Workers, Flow and Settings pages. The queue and the dashboard come next. It is built on Laravel Go, which is itself in beta.
Version 1 is meant for a private network only: it is not hardened for exposure to the internet.

## Guard rails and Scorecard

Every change reaches `main` through a pull request that passes the same gates: Conventional
Commits, linear history, formatting, linting, import boundaries that keep the core free of the
framework, tests with coverage and mutation floors, secret, dependency and licence scans, and a
check that no private detail enters the repository. Releases, versions and the changelog are
produced from the commits by automation, and release artifacts are signed. The full map is in
[docs/09-repo-guard-rails.md](docs/09-repo-guard-rails.md). The OpenSSF Scorecard scores
Code-Review and Branch-Protection low, on purpose: the project has one human maintainer, agents
merge on green checks, and an AI review is not counted as a review.

Every commit to `main` since 2026-12-15 carries a Developer Certificate of Origin sign-off
(OSPS LE-01.01): the `commit-format` check refuses a pull request whose commits or description lack
one. The history before that date has no sign-offs and is not rewritten; Dependabot's and the
release App's commits are exempt.

The project works to Level 2 of the [OSPS Baseline](https://baseline.openssf.org/). Scorecard can
read only a few of its controls, so [docs/osps-baseline.md](docs/osps-baseline.md) answers the rest,
each with its evidence.

## Dependencies

- **Chosen:** a direct dependency needs a stated reason in its pull request and a licence on the
  allow-list. The standard library or a few lines of our own are preferred.
- **Obtained:** through Go modules and pnpm only, from the lockfiles (`go.sum`, `pnpm-lock.yaml`);
  actions are pinned by commit, base images by digest, and CI tools by version and checksum.
- **Tracked:** Dependabot proposes updates; every pull request is scanned for known
  vulnerabilities and licences; every release carries an SBOM.

## Contributing, security and licence

- How to build, test and propose a change: [CONTRIBUTING.md](CONTRIBUTING.md).
- Found a defect, stuck, or have a proposal? Open a
  [GitHub issue](https://github.com/zbmowrey/ergon/issues) with the version, what you did, what you
  expected and what happened. Issues are public, so leave tokens and private details out.
- How to report a vulnerability, privately: [SECURITY.md](SECURITY.md).
- Ergon is released under the [MIT licence](LICENSE).
