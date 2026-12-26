# Architecture — Ergon

Doc 1 of the Ergon doc set. Written 2026-12-11 by task T13 (`ergon-architecture`). State: draft
for the owner's approval. Decisions made here are AR-01 to AR-15 in `decisions.md`; they are
worker defaults, reversible until this doc is approved. It closes `adr/ADR-001-stack.md` (section 14).

This doc turns the owner's answer to Q1 (D-21: Laravel Go is the web shell around a plain Go core,
REST API and MCP server, with the seam kept clean) into a structure. It settles the components and
processes, the package layout, the seam and the rule that enforces it, how a change flows for each
persona, where data and file bytes are stored, configuration, where the test seams sit, and what
build phase 1 must prove about the framework. It does not settle the API's shapes (`04-api.md`),
the MCP tools (`05-mcp.md`), the realtime envelope and channels (`06-realtime.md`), the views
(`07-dashboard-views.md`) or deployment (`10-hosting-and-deploy.md`).

**Nothing here is built (D-00).** A claim about Laravel Go names its guide: `<guide>` means the
guide of that name bundled in module `go.laravel.com@v0.3.0` under `docs/` (the same text as
`https://laravel.com/go/docs/<guide>`), read 2026-12-11. "ADR" means `adr/ADR-001-stack.md`.
**(phase 1)** marked something the guides say and nobody had run; section 13 collected those. Phase 1 has run them, and the markers below are resolved (decisions W1-18a to W1-18d).

Contents: 1 the shape in one page · 2 components · 3 processes · 4 package layout and roles ·
5 the seam · 6 how an operation runs · 7 storage · 8 attachment bytes · 9 data flow for the three
personas · 10 configuration · 11 test seams · 12 where instruments attach · 13 framework risk
check for build phase 1 · 14 ADR-001 closed, decisions, notes for other docs.

## 1. The shape in one page

- **One binary, one image, one database.** The binary runs four ways (web, worker, Reverb,
  migrate) plus one-off commands. PostgreSQL holds all durable state (D-36), file bytes included
  (section 8).
- **Two kinds of code in two places.**
  - The **plain side**, under `internal/`: the core (the domain rules and the operations
    catalogue of `02-domain-model.md`), its PostgreSQL store, and the two protocol adapters, REST
    and MCP. It uses the standard library, the MCP Go SDK and generated SQL code. It imports
    nothing from the framework.
  - The **shell**, in the packages a Laravel Go application is scaffolded with, at the repository
    root: routing, sessions, the dashboard (the third adapter), live props, the queue, Reverb,
    migrations and commands.
- **One seam.** The two sides meet at ten named crossings (section 5) and nowhere else. An import
  rule (D1) makes any other crossing a failed build.
- **One path for every change.** Whichever adapter a call arrives through, it runs the same
  pipeline in the core (section 6): one operation, one transaction, one audit event, one signal
  (D-03, D-04, D-05).
- **Nothing correct depends on there being one web process.** Claims are decided by row locks, the
  lease sweep is safe to run twice, and event order comes from the database. Only Reverb, the
  choice of clock (AR-12) and the rate counters kept in memory assume one (D-35).

```mermaid
flowchart LR
    P["Producer: agent"] -->|MCP or REST, bearer token| TR
    C["Consumer: worker or dispatcher"] -->|MCP or REST, bearer token| TR
    O["Observer: browser"] -->|pages and forms, session| UI
    O -. WebSocket .-> RV["reverb process"]

    subgraph WEB["web process"]
        subgraph SHELL["shell: Laravel Go"]
            RT["router and middleware"]
            UI["dashboard handlers, Inertia"]
            SG["signal adapter"]
            TK["lease-sweep tick"]
        end
        subgraph PLAIN["plain side: internal/"]
            TR["transport: token auth"] --> RA["rest adapter"]
            TR --> MA["mcp adapter"]
            RA --> CORE["core: domain and operations"]
            MA --> CORE
            CORE --> ST[store]
        end
        UI --> CORE
        TK --> CORE
        CORE -->|signals port| SG
    end

    ST --> DB[(PostgreSQL)]
    SG -->|queued broadcast| DB
    DB --> WK["worker process"]
    WK -->|publish| RV
```

The router sits in front of everything in the web process: REST and MCP requests pass through it
to the plain handlers (crossing SP-2). It is left out of the arrows to keep the picture readable.

## 2. Components

| Component | Role (D1) | Where | What it does | Imports the framework |
|---|---|---|---|---|
| **Domain** | core | `internal/core/domain` | Entities, enums, refusal codes, and the pure rules: the transition table, the ready rule, eligibility, lease state, flags and the other derived values. No I/O, no clock of its own | no |
| **Operations** | core | `internal/core/ops` | The operations catalogue: one function per operation of `02-domain-model.md` section 16, the pipeline that runs them (section 6), the catalogue as data, and the ports the core needs filled | no |
| **Store** | store | `internal/store/postgres`, `internal/store/memory` | Fills the storage ports: SQL the project owns, against PostgreSQL; and an in-memory twin held to the same contract suite | no |
| **Transport** | transport | `internal/transport` | What REST and MCP share over plain HTTP: bearer-token authentication (it calls the core's verifier), the request id, the session-context headers, the caller record, body limits and deadlines per operation, rate limits per actor (`04-api.md` section 11) | no |
| **REST adapter** | rest | `internal/rest` | An `http.Handler` for the API of `04-api.md`: decodes a request, calls one operation, encodes the answer or the problem document | no |
| **MCP adapter** | mcp | `internal/mcp` | An `http.Handler` for the MCP server of `05-mcp.md`, built with the MCP Go SDK from the same catalogue | no |
| **Dashboard adapter** | shell | `handlers/`, `resources/js/` | Inertia pages and the owner's break-glass writes: session in, one operation called in-process, props out (`07-dashboard-views.md`) | yes |
| **Signal adapter** | shell | `realtime/` | Fills the signals port: turns a committed event into a queued broadcast (`06-realtime.md`) | yes |
| **Console adapter** | shell | `commands/` | One-off commands of the binary: create the owner, issue the first token | yes |
| **Migrations** | shell | `database/migrations/` | Runs the framework's table helpers and the store's SQL files, in one history | yes |
| **Composition root** | cmd | `main.go`, `bootstrap/`, `services/` | Builds the core once with its ports filled, mounts the two handlers, registers routes, commands and the tick | yes |

The REST API, the MCP server and the dashboard are the three adapters of D-03. The console
adapter and the tick are callers of the same operations; they add no operation of their own.

## 3. Processes

All four are commands of the one binary (ADR section 8), run from one image digest
(`10-hosting-and-deploy.md` section 1, D-35). This table adds what each one hosts.

| Process | Command (confirmed, W1-14) | Hosts | Durable state |
|---|---|---|---|
| **migrate** | `ergon migrate --force` | The migration list, once, before the others start. The binary never migrates on start (`deployment`) | writes the schema |
| **web** | `ergon serve --quiet` | The router; the dashboard; REST under `/api/v1`; MCP at `/mcp`; channel authorisation; the health route; **the lease-sweep tick**; the metrics listener | none of its own |
| **worker** | `ergon queue:work --quiet --sleep=1` | Publishes queued broadcasts to Reverb, the only kind of job in v1; **the housekeeping tick** | none of its own |
| **reverb** | `ergon reverb:start --quiet` | The WebSocket server for live props. In-memory, exactly one (ADR section 8) | none |

- **The lease sweep** (rule CL-8) is a framework **tick** in the web process (AR-10). A tick runs
  a function at an interval inside a running server process, hands it a context that carries the
  application, never overlaps with itself, and can be run by name in a test (`tasks`, "Ticks").
  The tick is named `lease-sweep`, runs every 30 seconds (the setting `lease.sweep_seconds`),
  only where the host is the server, and calls the operation `lease.sweep` as the actor `system`.
  It lives in web and not in the worker because a lease can only be renewed through web: if web is
  down nobody can heartbeat, and when it returns the sweep returns with it. Reads never wait for
  the sweep: lease state is computed from the clock (CL-8).
- **Grace after a start.** For one heartbeat interval after the process starts (the setting
  `lease.heartbeat_seconds`), the sweep ends no attempt. Holders that could not reach Ergon while
  it was down get one chance to renew before anything is handed out again, so an outage of Ergon
  does not show in the history as failures of its workers (`08-conductor-integration.md` asks for
  this). Reads still show such a lease as expired during the grace: that is what the clock says.
- **Housekeeping** is a second tick, hourly, in the worker (ticks also run in queue workers,
  `tasks` "Ticks"). It removes idempotency records older than their retention (`04-api.md`
  section 4) and refreshes the flow aggregates (section 7.5). Neither is part of the model: the
  records are a short memory and the aggregates a cache, so the tick writes no event.
- **One-off commands** run in the same image: create the owner, issue the owner's first token
  (`10-hosting-and-deploy.md` section 3). They call the core like any adapter. Phase 1 built none of them (its one bearer
  was an environment value, W1-08h, removed by W2-20); they come with the real tokens (story S-02, phase 2), and the credential
  operations are `04-api.md`'s.
- **No scheduler process.** The framework's scheduler needs `schedule:run` every minute
  (`deployment`) and v1 has nothing on a timetable.
- **Stopping.** On SIGTERM the server stops accepting connections and waits for requests, ticks
  and background work (`lifecycle`, "Shutting down"); the worker drains its jobs (ADR section 7).
  A deploy is a short gap (D-35): consumers retry, leases outlast it, browsers reconnect and
  refetch (D-04).

## 4. Package layout and roles

One Go module, one binary. The shell keeps the scaffold's layout so that the framework's
generators, its bundled guides and its upgrade skill keep working (`structure`, ADR section 1).
Everything Ergon adds that is not framework glue goes under `internal/`. **The directory is the
seam: a file under `internal/` never imports the framework.**

```text
main.go                       cmd     runs the options (laravel.Run)
bootstrap/                    cmd     the options: routes, middleware, migrations, commands, tick
services/                     cmd     builds the core once, fills its ports, holds the two handlers
routes/                       shell   web.go (dashboard), bare.go (mounts /api/v1 and /mcp),
                                      channels.go (who may subscribe)
handlers/<view>/              shell   dashboard adapter: one package per view
realtime/                     shell   signal adapter: the broadcast event and the port's implementation
commands/                     shell   console adapter
events/, listeners/, jobs/    shell   the framework's events, listeners and queued jobs (scaffold glue)
models/                       shell   the login user only (sessions); no task tables
database/migrations/          shell   framework tables by helper; the store's SQL files, in order
resources/js, css, views      shell   front end: pages, components, lib
tests/                        shell   tests of the shell through the framework's test client
internal/core/domain/         core    entities, enums, refusals, pure rules
internal/core/ops/            core    operations, pipeline, catalogue, ports
internal/store/postgres/      store   schema/*.sql, queries/*.sql, generated code, the store
internal/store/memory/        store   in-memory store for core tests
internal/store/storetest/     store   the contract suite both stores must pass
internal/transport/           transport
internal/rest/                rest
internal/mcp/                 mcp
internal/harness/             harness test-only: drives REST and MCP side by side (parity, TS-6)
acceptance/                   harness black-box acceptance tests (TS-12): imports nothing above
tools/                        tools   repository tools (private-string scan, role-map generator), not in the binary
```

**The role map.** This is the map `09-repo-guard-rails.md` section 3 asks for. The linter
configuration (depguard, go-arch-lint) is generated from it, so the doc and the gate cannot drift
(D-29). It confirms that doc's recommendation that the core does not import `net/http`, and adds
one role, **transport** (AR-02): REST and MCP may not import each other, and the code they share
needs `net/http`, so it can live in neither the core nor an adapter.

| Role | Packages | May import | Must not import |
|---|---|---|---|
| **core** | `internal/core/...` | The standard library except the packages on the right; a UUID library; nothing else. `domain` does not import `ops` | `go.laravel.com/...`, every other role, `net/http`, `database/sql`, `os` and its subpackages, `net` itself (`net/url` and `net/netip` are allowed) |
| **store** | `internal/store/...` | core; `database/sql` for its types; its own generated code; the PostgreSQL driver in test files only | `go.laravel.com/...`, transport, rest, mcp, shell, cmd |
| **transport** | `internal/transport` | core; `net/http` | `go.laravel.com/...`, store, rest, mcp, shell, cmd |
| **rest** | `internal/rest` | core; transport; the standard library | `go.laravel.com/...`, store, mcp, shell, cmd |
| **mcp** | `internal/mcp` | core; transport; the MCP Go SDK | `go.laravel.com/...`, store, rest, shell, cmd |
| **shell** | `routes`, `handlers`, `realtime`, `commands`, `models`, `database`, `resources`, `events`, `listeners`, `jobs`, `tests` | core; `services` (to reach the core and the two handlers); `go.laravel.com/...`; `tests` also imports `bootstrap`, to build the application under test as `main.go` does | store, transport, rest, mcp |
| **cmd** | `main.go`, `bootstrap`, `services` | everything | (nothing: it wires the parts) |
| **tools** | `tools/contractlock`, `tools/privatescan`, `tools/rolemap`, `tools/stories`, `tools/testframe` | The standard library, goleak in tests, and YAML (`go.yaml.in/yaml/v3`) for the contract lock to read `openapi.yaml` | every package of this module |
| **harness** | `internal/harness`, `acceptance`, test files | `internal/harness`: every plain role. `acceptance`: the standard library and an HTTP and MCP client only (D-23) | `acceptance`: every package of this module |

Rules that go with the map:

- **PK-1** Every package belongs to exactly one role; go-arch-lint fails a package that belongs
  to none (`09-repo-guard-rails.md` section 3). The machine copy of this table is
  `tools/rolemap/roles.json`: the depguard rules and the go-arch-lint config are generated from it,
  and `just rolemap-check` fails when they, or this table's roles and packages, drift from it.
- **PK-2** Ports are declared in `ops`, the package that uses them, not in a shared package of
  interfaces (`go-project-structure`: interfaces live with the consumer).
- **PK-3** The shell holds no task logic. A dashboard handler reads its input, calls one
  operation, and renders. A rule about tasks found in `handlers/` is a defect, whatever the tests say.
- **PK-4** The shell never queries a core table and the store never queries a framework table.
  `models/` holds the login user and nothing else. The one link between the two sets of tables is
  the login user's reference to its actor (section 7).
- **PK-5** The module path is the repository's path, not the scaffold's default `app` (phase 1
  checked that the generators accept it, risk check B7, W1-06a; the fallback was not needed). The binary is built as
  `ergon`.
- **Front end.** `resources/js/pages/` (one component per page, named as the handler renders
  it), `components/`, `lib/`. The dependency rules are those of `09-repo-guard-rails.md`
  section 3: in v1 the browser does not call `/api` (AR-05), so there is no generated API client
  for the pages to import.

## 5. The seam

D-21 asks for one narrow, documented boundary, so that more can move into Laravel Go later by
changing adapters and not the core. This section is that boundary.

### 5.1 What crosses

The plain side does not know the framework exists. The shell knows the plain side only as the
operations (a Go API) and two opaque HTTP handlers. Everything else is a port: an interface the
core declares and the composition root fills. These ten crossings are the whole seam (AR-03).

| # | Crossing | Plain side | Shell side | Framework API it leans on |
|---|---|---|---|---|
| **SP-1** | **Operations** (shell calls core) | `ops`: one function per operation; takes a context, the caller record and a typed input; returns domain values or a refusal | Dashboard handlers, console commands and the tick call them | none |
| **SP-2** | **Mounted handlers** | Two `http.Handler` values, REST and MCP, built in `services` | `routes/bare.go` mounts them with `route.Handle` on routes with no session, no CSRF check and no prefix; the body is left unread for the handler; the framework's own body limit and route timeout are lifted on these two mounts, because `transport` enforces the API's (so they are tested without the framework) | `handlers` "Standard handlers"; `routing` "The default route files" (ADR section 4) |
| **SP-3** | **Database handle** | The store asks a function for "the handle for this context" and uses four methods of `database/sql` on it (exec, query, query row, prepare) | The function returns `db.From(ctx)`: the framework's connection, or its transaction when one is open | `database` "Using database/sql directly" (ADR section 5) |
| **SP-4** | **Unit of work** | Port: "run this function atomically; retry it if the database reports a deadlock" | Implemented with `db.Transaction` (and its with-attempts form) | `database` "Transactions" |
| **SP-5** | **Schema** | The store owns its DDL as numbered SQL files, embedded in the binary | Each file is one entry in the migration list, run with `db.Exec`; framework tables come from the framework's helpers; one history, one `migrate` | `migrations` (ADR section 6) |
| **SP-6** | **Signals** (core calls out) | Port: "these events were committed", plus the one signal that is not an event, the beat of `06-realtime.md` (RT-04). Called by the pipeline after the commit, with the caller's context untouched | Dispatches one broadcast event per signal; the queue and the worker carry it to Reverb. What the shell needs from the request (the browser's socket id, RT-10) it reads from that context | `broadcasting` "Queues and transactions"; `inertia` "Live props" (ADR sections 7 to 9) |
| **SP-7** | **Clock and ids** | Ports: "now" and "a new id" | The composition root passes the system clock and a UUIDv7 source | none |
| **SP-8** | **Configuration** | A plain struct of values, given once when the core is built. The core never reads the environment | `services.New` reads the environment and builds the struct | `configuration` "Your own settings" |
| **SP-9** | **Timed triggers** | The operation `lease.sweep`; housekeeping (pruning idempotency records, refreshing flow aggregates) | Two ticks: the sweep every 30 seconds in the server, housekeeping hourly in the worker | `tasks` "Ticks" |
| **SP-10** | **The owner's identity** | The caller record names an actor id | The session's login user carries its actor id; the dashboard builds the caller record from it, with surface `ui` | `authentication` (sessions) |

Two things cross implicitly and are standard library on both sides: the `context.Context` (the
plain side uses it for cancellation and passes it back through SP-3; it never asks it for the
application), and `log/slog` (the framework makes its logger the default one, `lifecycle`
"Running a command", so a plain `slog` call with the context lands in the same JSON stream with
the same request id).

### 5.2 What stays on each side

| Stays in the shell | Stays on the plain side |
|---|---|
| Sessions, cookies, CSRF, the owner's login | Every rule about tasks, attempts, questions and events |
| Inertia rendering, shared props, live props | Capabilities and who may do what |
| Trusted hosts and proxies, the health route, static assets | Tokens: issue, hash, look up, revoke (`04-api.md`) |
| The queue, the worker, Reverb, channel authorisation | The REST and MCP wire formats and their errors |
| The migration runner and its history table | All SQL against Ergon's own tables |

Never allowed to cross, because each one would make the core move when the framework does:

- A framework type in a signature under `internal/` (a request, a database handle, a config struct).
- A call from under `internal/` that reads the application from the context (`config.From`,
  `services.From`, the model and query-builder functions).
- A second connection pool in production. The framework's `Pool()` skips transactions and
  listeners (ADR section 5); the store's own pool exists in tests only (section 11).
- Token checks done by a framework guard. Authentication for REST and MCP is plain middleware in
  `transport` that calls the core (AR-04), so the two behave the same under a test server, in the
  binary and behind any router.

### 5.3 The import rule, and how it is proven

The rule is D1 as written in `09-repo-guard-rails.md` section 3, over the role map of section 4.
Three independent checks hold it, so that one misconfigured tool cannot open the seam:

1. **depguard** per role, generated from the map (editor and CI).
2. **go-arch-lint** with the same map: also fails a package that has no role.
3. **A closure check** (CI): the full dependency list of `./internal/...`, test files included,
   contains no package of `go.laravel.com`. It asks the Go toolchain, not a linter, so it also
   catches a framework import that arrives through a third package.

Proof that the gate bites is the canary `D1-core-imports-framework` (D-25, D-32) and item A5 of
section 13. The living proof is an upgrade: **a framework version bump changes no file under
`internal/`** (section 13, B8).

### 5.4 Moving a piece into the framework later

The owner's words: B for now; as Laravel Go evolves we may move more into it. Each candidate is
one adapter behind one crossing. The core (`internal/core`) is the part that never moves.

| If the framework grows... | What changes | What does not | What proves the move |
|---|---|---|---|
| Models and a query builder worth using for tasks | A new store written with them replaces `internal/store/postgres` behind the storage ports (SP-3, SP-4); the store role may then import the framework | The ports, the operations, the schema's meaning | The store contract suite (TS-3) and the concurrency suite (TS-4) pass against the new store |
| An API-token package | The token lookup in `transport` is replaced by a framework guard that yields the same caller record | Token format and scopes as `04-api.md` defines them, unless that doc changes too | The refusal suite (TS-14), unchanged |
| An MCP package | `internal/mcp` is replaced by a shell package built from the same catalogue | Tool names and schemas | The MCP contract lock (D6: the tool list is a golden file) and parity (TS-6) |
| REST as framework routes and handlers | `internal/rest` becomes shell handlers that call the same operations | `openapi.yaml` | The API contract lock (D6) and black-box acceptance (TS-12) |
| A supported production WebSocket server, or another transport for live props | Only the signal adapter and `06-realtime.md` | The signals port and what a signal carries | The realtime tests (TS-8) |
| File storage we want to use for attachments | A new implementation of the blob port (section 8) | The attachment model | The store contract suite; and D-36 requires the new store's backup stream first |

Every such move is one pull request that changes the adapter and the role map together, with a
line in `decisions.md` (D-29). The map never gains an exception: a role's allowance changes, or
the code stays where it is.

## 6. How an operation runs

Every write, from any adapter, goes through one pipeline in `ops`. This is where D-03 (one core),
D-05 (everything is an audited event) and rule OP-3 (all or nothing) are made true once, not once
per adapter.

1. **The adapter builds the caller record**: the actor, `on_behalf_of` if relayed, the surface
   (`api`, `mcp`, `ui`, `system`), the session context the caller stated (rule A-2), the
   request id and the idempotency key. The caller is an explicit argument, never read from a
   global or from the context (`03-definition-of-done.md` section 5.2, identity).
2. **Capability check** against the catalogue's entry for the operation. Refusal: `forbidden`.
3. **Validation** of the input by pure functions in `domain`. Refusal: `validation_failed`.
4. **The unit of work begins** (SP-4). Inside it:
   1. the idempotency key is checked (`04-api.md` section 4): a key seen before with the same
      content replays the stored answer; a duplicate still in flight is told apart by a lock on
      the key that is tried, not waited for;
   2. the task row is locked first (section 7.3), then whatever else the operation changes;
   3. the pure rules decide: the transition table, the ready rule, eligibility, the version
      check. A refusal ends the unit of work with no change to the model; only the idempotency
      record of the refusal is kept, since a refusal is final for its key;
   4. the rows are written;
   5. **the event is written last**, with its `seq` (section 7.4). One event per changed task
      (rule E-1). The idempotency record, with the answer to replay, is stored in the same
      transaction, so a change and the memory of it cannot part.
5. **Commit.**
6. **After the commit**, the pipeline hands the committed events to the signals port (SP-6) and
   returns the changed row with its new `version` and `last_event_seq` (rule OP-9).

Rules:

- **PL-1 Reads** run in one read-only transaction, so that a context bundle (several queries)
  describes one moment.
- **PL-2 Time.** Every time the core writes or compares comes from the clock port. SQL never
  calls the database's own clock. Rule CL-14 (only Ergon's clock counts) is therefore one clock:
  the web process's, in v1 (AR-12).
- **PL-3 Retries.** Until the commit an operation has no effect outside the database, so the
  unit of work may run it again after a deadlock. Signals go out only after the commit.
- **PL-4 A lost signal is not a lost change.** If the process stops between the commit and the
  signal, the change is stored and the signal is not sent. Clients repair that by comparing
  `last_event_seq` and reading events after a `seq` (D-04; `06-realtime.md`).
- **PL-5 Refusals are values.** A refusal carries a code of `02-domain-model.md` section 16.4 and
  its detail. Each adapter maps it to its own form. Anything else is an internal error: logged
  with the request id, never shown raw.
- **PL-6 The catalogue is data.** `ops` lists every operation with its name, whether it reads or
  writes, the capability rule, the surfaces that must offer it and its input and output types. The
  REST routes, the MCP tools, `meta.describe`, the parity test (TS-6) and the refusal suite
  (TS-14) are all driven from that list. An operation added to the core and missing from an
  adapter fails a test, not a review.
- **PL-7 One source of schemas** (AR-15). The catalogue's input and output types are the source.
  The MCP tool schemas are generated from them (`05-mcp.md`, MCP-06), and so are the schemas in
  `openapi.yaml`; the REST adapter adds only its table of routes. `openapi.yaml` is a committed
  file: CI regenerates it and fails on any difference, and the contract lock (D6) compares it with
  the last release. The draft written with `04-api.md` is what the first generated file must
  match. This answers `04-api.md` section 12 and `05-mcp.md` section 19 point 7.

The ports the core declares, all filled by the composition root:

| Port | Asks for | Production | Tests |
|---|---|---|---|
| Storage (per entity) and blobs | Rows and file bytes | `internal/store/postgres` | `internal/store/memory` |
| Unit of work | Atomic run with retry | The bridge over `db.Transaction` (SP-4) | The memory store's own; a plain `database/sql` transaction in store tests |
| Clock | Now | System clock | A clock the test moves |
| Ids | A new UUIDv7 | Random source | A counting source, so golden files are stable |
| Signals | "These events were committed"; a beat | The signal adapter (SP-6) | A recorder |
| Media sniffer | The media type of a file's first bytes (attachment field `media_type`) | The standard library's detector, passed in by the composition root because it lives in `net/http` | A table |

## 7. Storage

### 7.1 Rules

- **One database, one login role, one pool.** Framework tables (login user, sessions, cache,
  jobs, the migration history) and Ergon's tables share it (D-08, D-36). Rule PK-4 keeps the two
  sets apart in code.
- **SQL is written as SQL** (AR-06). The store's schema and queries are `.sql` files; sqlc
  generates typed Go from them in its `database/sql` mode, which needs exactly the four methods
  of SP-3. Generated code is regenerated and diffed in CI (D6). The few queries whose shape is
  decided at run time (the filters and sort of `task.list`, `task.search`) are built by hand
  in the store, with parameters only, and fuzzed (TS-13).
- **Types** follow the standard for PostgreSQL schemas: `timestamptz` for every time; `uuid`
  primary keys, made by the id port and not by the database; `text` with a length check where
  `02-domain-model.md` section 18 sets a limit; `NOT NULL` wherever the model says `req`; a
  foreign key for every reference, never cascading (nothing is deleted); `jsonb` only for the
  open-ended fields (`custom`, `changes`, `contract_snapshot`, `usage_detail`, question
  options, the result lists).
- **Enums are `text` with a check constraint**, not database enum types (AR-13): an enum grows
  by adding values (`02-domain-model.md` section 5), and replacing a check is an ordinary
  migration.
- **Migrations are forward-only and additive by default** (ADR section 6, DOD-R-9). Each is one
  SQL file in `internal/store/postgres/schema/`, never edited after release.

### 7.2 Tables

Logical model to tables. Column lists are the field tables of `02-domain-model.md`; this table
adds only what storage decides.

| Table | Holds (model section) | Storage notes |
|---|---|---|
| `actors` | Actors (3) | `handle` unique. At most one row with `is_owner` (partial unique index) |
| `tasks` | Tasks (4) | `number` from a database sequence (gaps allowed, never reused). `key` is not stored: it is the prefix setting plus `number`. `external_ref` unique where set. A stored rank for `priority` and `ordinal` compared byte-wise give one index for the order of 13.5: (rank, ordinal, number), and a partial one for `ready` tasks by lane, which the claim uses. A generated text-search column. A nullable `deleted_at` (soft delete, S1); the order index is partial on live rows (`WHERE deleted_at IS NULL`), so list and board skip deleted tasks; nothing is hard deleted |
| `tags`, `task_tags` | Tags (6) | One row per task and tag, so adding and removing never rewrites a set |
| `lanes`, `lane_accepts` | Lanes (6) | |
| `links` | Links (7) | Unique per (from, to, kind). `related_to` stored with the smaller id first, so the pair is one row. Indexed from both ends |
| `comments` | Comments (8) | A generated text-search column |
| `attachments` | Attachments (9) | Unique per (task, checksum) for files (rule AT-2). `storage_key` names the blob (section 8) |
| `attachment_chunks` | File bytes | Section 8 |
| `attempts` | Attempts (10) | **A partial unique index on the task for attempts that have not ended**: the database itself refuses a second open attempt (invariant I-3). An index on lease expiry for open attempts, which the sweep reads. A check that an open, not waiting attempt has a lease expiry and no other has (I-17) |
| `questions` | Questions (11) | Indexed by state and age: the owner's list |
| `events` | Audit events (12) | `seq` is the primary key (section 7.4). Indexed by task and `seq`, and by request id. **Append-only by trigger**: an update or delete is refused unless the transaction is a redaction (rule E-7), so invariant I-2 does not rest on application code alone |
| `event_counter` | One row | Section 7.4 |
| `settings` | Settings (18) | Read inside the transaction that needs them; no cache in v1 |
| `credentials` | Tokens (`04-api.md` section 3.1) | The hash is unique and is the lookup key. Rows are never deleted. `last_used_at` is written at most once a minute, outside the pipeline, with no event |
| `idempotency_keys` | Idempotency records (`04-api.md` section 4) | Unique per actor and key; holds the fingerprint and the answer to replay; removed by the housekeeping tick |
| `saved_views` | Saved views (`07-dashboard-views.md`) | Same rules as above |
| `flow_aggregates` | Cached numbers for the flow views (section 7.5) | Rebuilt from `events`; dropping it loses nothing |
| Framework tables | Login user, sessions, cache and its locks, jobs and failed jobs, migration history | Created by the framework's helpers. The login user row carries its actor's id (SP-10) |

Checks the database holds as a backstop, besides the two above: `resolution` is set exactly when
the status is closed, and is `completed` exactly for `done` (I-5); `current_attempt_id` is set
only in the statuses that allow it (I-4). The property tests (TS-2) prove the rules in the core;
the constraints make a bug there a refused write and not a corrupt row.

### 7.3 Concurrency

- **Read committed, with the task row as the lock** (AR-07). Every write that touches a task
  locks that task's row first, then reads and decides. So two writes to one task run one after
  the other, and `version`, the single open attempt and the transition table hold without a
  stricter isolation level. An operation on several tasks (a batch, a cascade) is under the
  graph lock, so two of them never cross.
- **Claim** (rules CL-1, CL-2, CL-4). One statement picks the first eligible task in the order of
  13.5 for the lane, locking it and **skipping rows that are locked**; the same transaction
  inserts the attempt, moves the task and writes the event. Eligibility is in the statement's
  conditions: status, no children, no unmet dependency, `not_before`, lane, agent kind. For rule
  LN-2 a second pass over the accepted lanes runs only when the first finds nothing. Two claims
  at the same moment get different tasks; the partial unique index of 7.2 is the backstop.
- **The sweep** (CL-8) selects open attempts whose lease has run out, skipping locked rows, and
  ends each in its own small transaction with a conditional update. However many copies run, each
  attempt is ended once.
- **Graph edits** (`depends_on` links, parents) take one advisory lock for the instance before
  they check for a cycle, so that two edits made at the same moment cannot each pass the check and
  together close a loop (I-13).
- **The graph lock comes first** in these writes: filing, moving, reopening and restoring a child, a
  batch, `task.close`, `task.drop`, `review.accept`, a finish with outcome `done`, a claim by
  name and a heartbeat that revives an attempt. They take it before any row, so a write that waits
  for it holds nothing (PC-2, PC-3, PC-4, PC-7; ERG-2433, ERG-2525). A heartbeat learns only from
  the rows that it revives, so it then ends its transaction and runs again under the lock
  (ERG-2603). `link.add` takes it before it writes. A pull does not take it: filing a child takes
  the parent's key share before it reads the parent, which waits for a pull of it; a pull skips a
  task that is shared, and once it holds a task it looks again for a child filed since its
  statement began.
- **Then the order's lock, then rows, then tags, then the event counter** (ERG-2525). A write that
  gives a task a place (filing, a batch, `task.move`, a new priority) takes the order's lock before
  any row. So does a change of `external_ref`: two writes that give one at the same moment run one
  after the other, and the second is refused `duplicate` (ERG-2603). A row lock comes with the key
  share of the task's parent. Tags no task has used are added after every row is locked, in name
  order: a batch locks the tasks it names and adds the tags of all its items before it files the
  first.
- **The row lock lets foreign keys through.** It is `FOR NO KEY UPDATE`: a write to a child ends
  with a foreign key check on its parent while it holds the event counter (7.4), and with
  `FOR UPDATE` that check waited for whoever wrote the parent, who waited for the counter.
  Two writes still block it, a pull and a change of the parent's `external_ref` (a unique key), so
  a write takes the key share on its task's parent before the counter. A change of `external_ref`
  takes the full row lock from the start: one that grew into it deadlocked with `link.add`
  (ERG-2525). A call that also puts the task under a task below it does not, as it is refused.

### 7.4 Event order

`02-domain-model.md` section 20 point 8: if `seq` came from an ordinary sequence, a
transaction that took a lower number could commit after one that took a higher number, and a
client reading "events after N" could miss it.

**Decision (AR-08): `seq` is commit-ordered and has no gaps.** The pipeline writes events last
(section 6). To number one, it increments the single row of `event_counter`; that row lock is
held until the commit. So event-writing transactions commit in `seq` order, a reader never sees
`seq` N+1 before N, and "events after N" needs no further guard. A gap seen by a client means a
missed event, never a rolled-back one. This is the first of the two mechanisms `04-api.md`
section 7.5 names, and it keeps that doc's promise (API-12); its `high_water_seq` is the
counter's value.

The cost: transactions that write an event queue for that one row for the length of one insert
and a commit (milliseconds). For one owner and a handful of agents that is far below any load
that matters. It is contained in the store: if it ever limits Ergon, the store can change to an
ordinary sequence with a reader-side watermark, and nothing outside it moves. One wording
follows: rule CL-2 says neither of two simultaneous claims waits for the other. That holds for
choosing the task; their commits take turns.

### 7.5 Derived values, lists and search

- **Derived values are computed in `domain`** from rows and the clock (`02-domain-model.md`
  section 15), for one task or a page of them.
- **Filters on derived values** (`task.list` by flag or `attention`, `flow.summary`) cannot
  load every task to compute them, so the store carries the same definitions as SQL conditions,
  with the time and the thresholds passed in. Two definitions of one rule can drift; the store
  contract suite therefore compares the SQL result with the `domain` function over generated
  tasks (TS-3).
- **`time_in_status`** and the flow numbers are queries over the status events (rule E-6).
- **Flow aggregates.** The adaptive slow thresholds and the per-day counts of
  `07-dashboard-views.md` look back over weeks of events, too much to recompute for every page.
  The store computes them from `events` into `flow_aggregates`; the housekeeping tick refreshes
  them hourly, and a read that finds none computes them once. They are a cache of derived values
  (D-05: never typed in): no operation writes them and no event records them.
- **`task.search`** uses PostgreSQL full-text search over the generated columns of tasks,
  comments and questions, with its ranking for relevance and its headline function for the
  snippet (`04-api.md` section 7.6). No search service.

## 8. Attachment bytes

The question (`02-domain-model.md` section 20 point 9): D-36 keeps no durable state outside
PostgreSQL in v1, and a file may be 25 MB (rule AT-1). Where do the bytes live?

| Option | Verdict |
|---|---|
| **A. PostgreSQL, as rows of small chunks, streamed** | **Chosen (AR-09)** |
| B. PostgreSQL, one value per file | Refused. A value is read and written whole, and is copied more than once on the way (the request, the driver's encoding, the reply). One 25 MB upload can hold 50 MB or more of memory in a web process sized in the low hundreds of megabytes (`10-hosting-and-deploy.md` section 5), and two at once can end it |
| C. PostgreSQL large objects | Refused. They stream, but through driver calls that are not the four methods of SP-3, so the store would need its own connection and the seam a second database handle; they also need their own clean-up of orphans |
| D. A volume on the pod | Refused for v1. A second durable store: its own backup stream and restore step before it may exist (D-36), no shared transaction with the row and the event, and it pins the pod to a node |
| E. An object store | Refused for v1, for the same reasons as D, plus a service to run. It is the right answer if attachments ever outgrow the database, and the port below is the way there |

How A works:

- **Layout.** `attachment_chunks`: the attachment's id, a chunk number, and up to 256 KiB of
  bytes (provisional). The byte column is stored out of line and uncompressed: most files are
  already compressed, and reading a range of chunks stays cheap.
- **Writing.** The upload arrives as one raw body (`04-api.md` section 9) and is read as a
  stream. Each chunk is written as it arrives while the checksum and the size are computed, and
  the type is detected from the first bytes. A declared length over the limit is refused before
  anything is read; the limit is then enforced again by counting, so a body longer than it
  declared stops at 25 MB plus one byte and is refused (`limit_exceeded`). The attachment row and the event are written
  last, in the same transaction as the chunks, so an upload happens completely or not at all
  (rule OP-3) and there is never an orphan to collect. A duplicate (rule AT-2) rolls the
  transaction back and returns the first attachment.
- **Reading.** `attachment.download` streams the chunks in order. Memory per transfer is a few
  chunks, whatever the file's size. The checksum is the entity tag. A removed attachment keeps
  its chunks (`02-domain-model.md` section 9).
- **Redaction** (rule E-7) deletes the chunk rows. The bytes then leave backups as the backup
  retention runs out, which `10-hosting-and-deploy.md` should say.
- **Backup and restore are unchanged**: one stream, one drill (D-36, D-37).

What this costs, and what bounds it:

- **The database grows by every byte uploaded**, and so do the write-ahead log and each base
  backup. The limits of the model allow 100 files of 25 MB on one task; expected use is
  screenshots, logs and short documents, a few megabytes per task.
- **The 25 MB limit stays** (AT-1). With streaming, a file's size is a storage question and no
  longer a memory question.
- **A new instance-wide cap is needed**, and is recommended to the model as a setting:
  `attachments.max_total_bytes`, default 5 GiB (provisional), refused with `limit_exceeded`.
  The total is a metric with an alert before the cap (`10-hosting-and-deploy.md` section 7).
- **An upload holds a transaction open** for as long as the bytes take to arrive. It holds no
  lock anyone else needs until its last statements, because the event is written last (7.4).
- **The framework's defaults would stop it.** The framework caps a request body at 2 MiB and a
  route at 30 seconds by default; both can be lifted per route (`routing`, "Request limits",
  "Timeouts"). They are lifted on the two mounts and `transport` applies the API's own limits per
  operation (SP-2). Confirmed in phase 1: section 13, B3 (W1-08d).
- **MCP is the wrong road for large files**, and `05-mcp.md` already says so: bytes up to 1 MB
  a call, larger through REST (MCP-14).

The way out is already in place: file bytes sit behind a **blob port** in the core (put a stream,
open a stream, delete), and `storage_key` starts with the store's name (`pg:` in v1). Another
store is a new implementation and a decision, and D-36 requires its backup stream first.

## 9. Data flow for the three personas

The names of operations are those of `02-domain-model.md` section 16. Route and tool names are
`04-api.md`'s and `05-mcp.md`'s.

### 9.1 Producer: file a task and enrich it

1. The agent calls an MCP tool (or a REST route) with its bearer token, over TLS, using the
   instance's one host name.
2. The router matches a bare route and passes the request, body unread, to the mounted handler
   (SP-2). `transport` gives the request an id, checks the token through the core (hash lookup,
   not expired or revoked, actor not disabled, scopes), reads the session-context headers, and
   builds the caller record with surface `mcp` or `api`.
3. The adapter decodes the input and calls `task.create`. The pipeline of section 6 runs: the
   task row and one event are written in one transaction; the event takes the next `seq`.
4. The answer carries the task's `id`, `key`, `version` and `last_event_seq`. After the
   commit the signals port is told (step 3 of 9.3 follows from here).
5. Enriching later is the same path with `task.update`, `comment.add`, `link.add` or
   `attachment.add`. A file goes to `attachment.upload` as a streamed body (section 8). The
   owner's words are passed verbatim, with `on_behalf_of` when relayed (rule A-3); the core
   stores them untouched (invariant I-15).

### 9.2 Consumer: pull, work, report

1. **Pull.** `queue.claim` for a lane, by the worker or by a dispatcher naming the worker
   (rule CL-5). The claim statement of 7.3 picks the task; the same transaction creates the
   attempt with its lease and writes the event. The answer is the attempt and the **context
   bundle**, read in the same call, so one round trip is enough to start (rule CL-4).
2. **Work.** `attempt.start`, then `attempt.heartbeat` on the interval the claim gave. A
   heartbeat is one small transaction: it moves the lease and returns notices (rule CL-6). It
   writes no event unless it carries a note (rule E-5), so heartbeats do not queue for the event
   counter.
3. **Ask.** `question.ask` moves the task to `needs_owner` and stops the lease clock. The
   signal reaches the dashboard; the owner answers there (9.3), or a relaying agent records the
   answer. The holder learns of it from the notices on its next call.
4. **Finish.** `attempt.finish` stores the result fields on the attempt and moves the task
   (T-15 to T-17) in one transaction.
5. **If the worker goes silent**, reads show the lease as late and then expired at once, from the
   clock. Within 30 seconds the tick ends the attempt and returns the task to `ready` (CL-8).
   A late call from the old holder is refused by the attempt id and recorded (CL-9), or revives
   the attempt if nobody else took the task (CL-10; not by a heartbeat once the task is a parent). All of that is decided in the core under the
   task's row lock.

### 9.3 Observer: watch, open, step in

1. **Load.** The browser asks for a page with its session cookie. The shell's web middleware
   checks the session; the dashboard handler builds the caller record for the owner (SP-10), calls
   read operations (`task.list`, `flow.summary`, `task.get`) in-process and renders an Inertia
   page with the results as props. The browser never calls `/api` in v1 (AR-05).
2. **Subscribe.** The page's props are marked live for the signal event (`inertia`, "Live
   props"). The browser opens a WebSocket to Reverb; the shell authorises the private channel
   against the session (`06-realtime.md`).
3. **See a change.** After any commit (9.1, 9.2, the tick, the owner's own edit) the signal
   adapter dispatches one broadcast per event, carrying only the task id, the action, `seq` and
   the task version (rule E-8). The broadcast is a queued job; the worker publishes it to Reverb
   over the loopback; Reverb pushes it to the browser; the live prop reloads through step 1's
   handler, at most once a second per prop (ADR section 9). The data always comes from the core,
   never from the socket.
4. **With no socket** (Reverb or the worker is down, or the connection dropped) every page still
   loads and every write still works. The page catches up when it reconnects or reloads, by
   `last_event_seq` and `event.list` (D-04; the rule is `06-realtime.md`'s).
5. **Step in (break-glass).** An edit, a drag between columns, an answer or an approval is a form
   post to a web route with the session and the CSRF token. The handler calls the same operation
   an agent would (`task.update` with `expected_version`, `task.move`, `question.answer`,
   `task.decide_approval`), with surface `ui`. A refusal comes back as a message on the page,
   with the allowed operations where the core lists them. There is no second way to change a task.
6. **Open a file.** The handler streams `attachment.download` through a web route, `GET
   /attachments/{attachment}/content`, under the session. Which types may be shown inline is
   `04-api.md`'s rule (AT-3), applied here too with its headers, but `Cache-Control: private,
   no-store`: a file is not read from the browser's cache after signing out or a redaction.

## 10. Configuration

Three kinds, and a value belongs to exactly one (AR-11):

| Kind | What | Changed by | Recorded |
|---|---|---|---|
| **Environment** | What a process needs in order to start and to reach things: addresses, secrets, switches of the framework | A deploy | In the deployment, not in Ergon |
| **Settings** | Behaviour: lease length, thresholds, the key prefix, the attachment cap (`02-domain-model.md` section 18) | `setting.set`, by the owner, while running | As an audit event |
| **Limits** | Sizes and counts fixed for a release (same section) | A release | In the changelog |

Nothing about how tasks behave is in the environment, so two instances on the same release differ
only by their settings, which are data and are backed up. The core reads neither: it is given a
struct of values when it is built (SP-8) and reads settings through the store.

**The environment, final list.** Names are the framework's at v0.3.0 (`configuration` "The
built-in settings", `deployment`, `logging`, `session`; Reverb names from ADR section 8).
`10-hosting-and-deploy.md` section 3 says which process needs which.

| Variable | Value for Ergon | Secret | Why |
|---|---|---|---|
| `APP_NAME` | `Ergon` | no | |
| `APP_ENV`, `APP_DEBUG` | `production`, `false` | no | Debug pages show errors to anyone |
| `APP_KEY` | generated per instance | yes | Sessions and encrypted cookies. Tokens do not depend on it |
| `APP_URL` | the instance's one https name | no | Every route but health answers only this host |
| `SERVER_HOST`, `SERVER_PORT` | the web listener | no | The default listens on the loopback only |
| `SERVER_SHUTDOWN_TIMEOUT` | a little under the platform's kill delay | no | Default 20 seconds |
| `DATABASE_URL` | one role, no superuser | yes | |
| `SESSION_DRIVER` | `database` | no | The database keeps sessions revocable and in the one backup. Unset or `cookie` (the framework's default) is read as `database`: sessions are never kept in the browser (W2-18c) |
| `CACHE_STORE` | `database` | no | Unset means memory; the worker's restart signal goes through the cache and must be shared (ADR section 7) |
| `QUEUE_CONNECTION` | `database` | no | The default once a database is set; stated so that it cannot change silently |
| `BROADCAST_CONNECTION` | `reverb` | no | Any other value refuses every private subscription |
| `REVERB_APP_ID`, `REVERB_APP_KEY`, `REVERB_APP_SECRET` | per instance | secret only | |
| `REVERB_SERVER_HOST`, `REVERB_SERVER_PORT` | Reverb's listener | no | |
| `REVERB_HOST`, `REVERB_PORT`, `REVERB_SCHEME` | how publishers and browsers reach Reverb | no | |
| `LOG_CHANNEL`, `LOG_FORMAT`, `LOG_LEVEL` | `stderr`, `json`, `info` | no | The format's default is text |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | unset (traces off) or a collector | no | D-38 |
| `METRICS_ADDR` (Ergon's own) | the metrics listener | no | D-38 |
| (none: the trusted proxies are set in code, `bootstrap/app.go`) | loopback only (`127.0.0.1`, `::1`) | no | The TLS proxy runs in the pod and calls web over loopback, so generated URLs and cookies know the request was https (W1-17a). A deployment with its proxy elsewhere changes the list in code |

**Links to the dashboard** (story P-20; `05-mcp.md` section 19 point 4) are built from
`APP_URL`, which the composition root passes to the core in its struct of values. It is
environment and not a setting, because it must be the one host name the framework answers to; and
it is never a name written in the repository (D-19).

Not configuration: tokens (issued through Ergon, stored hashed), lanes and actors (data), and
anything in the settings table. Tests use the framework's test defaults: broadcasts discarded,
the queue run in line, memory cache and sessions, tracing off (ADR section 11).

## 11. Test seams

`03-definition-of-done.md` section 5.2 names six seams and leaves their place to this doc.

| Seam | Where it is | Real | In tests |
|---|---|---|---|
| **Clock** | Clock port in `ops` (rule PL-2: SQL never reads the database clock) | System clock | A clock the test advances. Lease, heartbeat, stuck and age tests never sleep |
| **Ids and keys** | Id port in `ops`; task numbers from the store | UUIDv7; a database sequence | A counting source in the core tests, so golden files are stable |
| **Storage** | Storage and unit-of-work ports in `ops` | `internal/store/postgres` | `internal/store/memory`. Both pass `internal/store/storetest`, which includes rollback: the memory store must undo a failed unit of work, or OP-3 is tested against a fake that cannot fail the same way |
| **Signals** | Signals port in `ops` | The signal adapter | A recorder: tests assert exactly which signals a change produced |
| **Identity** | The caller record, an argument of every operation | Built by an adapter from a token or a session | A literal |
| **The framework** | The role map: nothing under `internal/` can start it | | Only tests in `tests/` build the application |

Where each layer of the test strategy runs, and what it may start:

| Layer (03 section 5.1) | Package | Starts |
|---|---|---|
| TS-1 core unit, TS-2 property, TS-7 context and brief | `internal/core/...` | Nothing: memory store, test clock, counting ids |
| TS-3 storage contract | `internal/store/...` | PostgreSQL. The store applies its own SQL files to a scratch database and opens its own `database/sql` pool; no framework |
| TS-4 concurrency | `internal/store/postgres`, `internal/core/ops` over it | PostgreSQL with several real connections and the test clock |
| TS-5 adapter contract, TS-13 fuzz, TS-14 refusals | `internal/rest`, `internal/mcp`, `internal/transport` | The handlers under a test server, over the memory store |
| TS-6 parity | `internal/harness` | Both handlers over one core; one table of operations from the catalogue |
| TS-8 realtime | Core: signals recorded. Shell: `tests/` with the framework's broadcast fake, for the envelope | No socket server |
| Shell tests (mounting, sessions, CSRF, dashboard handlers, the tick, live-prop wiring) | `tests/` | The application through the framework's test client, each test in a transaction that is rolled back |
| TS-9 UI components | `resources/js` | Nothing |
| TS-10 end to end, TS-12 acceptance, TS-15 deploy smoke | `acceptance/` and the browser suite | The built binary and PostgreSQL |
| TS-11 migrations | `tests/` and the release pipeline | PostgreSQL, through `migrate` |

Three consequences worth stating:

- **Concurrency is tested on the plain side by design.** The framework's test database runs each
  test inside one transaction that other connections cannot see (ADR section 11). Two consumers
  racing for a task need two connections, so TS-4 cannot run through the framework's client; it
  runs against the store with its own pool.
- **The framework's tick is tested by name.** A shell test runs `lease-sweep` through the test
  client (`tasks`, "Testing ticks"); the sweep's logic is tested in the core with the test clock.
- **Black-box tests cannot move the clock.** Acceptance tests of lease expiry (TS-12) shorten
  the lease with `setting.set` on their own instance, which is why lease lengths are settings
  and not limits.

Two schemas must be the same one: what the store's tests build from the SQL files, and what
`migrate` builds. They are the same files in the same order; TS-11 compares the two results so
that a file missing from the migration list fails.

## 12. Where instruments attach

`10-hosting-and-deploy.md` section 7 says what is observed. This says where, so that the core
needs no telemetry import:

- **Around the pipeline.** The composition root wraps the one entry point of section 6. The
  wrapper has the operation's name, the surface, the outcome (done or a refusal code) and the
  duration: one span, one metric series and one log line per operation, with no ids in labels.
- **In `transport`**: HTTP metrics by surface, route pattern and status class.
- **In the database handle.** In production the store's handle is the framework's (SP-3), with a
  context that carries the application, so the framework's own query spans and listeners see the
  core's queries. This settles the watch item of ADR section 12.
- **Logs** from the plain side are `log/slog` calls with the context (section 5.1). A token
  never reaches a log: `transport` logs the actor id.
- **Counters the core owns** (claims, lease expiries, heartbeats, stale calls) come from the
  wrapper and from the tick's result, not from code spread through the rules.

## 13. Framework risk check for build phase 1

Phase 1's walking skeleton must run these and record each result (D-25: a recorded run, not a
claim). **Part A is fixed by D-21 and ADR section 13 and is not changed here: if an A item fails,
the question returns to the owner.**

| # | Check (ADR section 13) |
|---|---|
| A1 | A clean CI build at the pinned `go.laravel.com v0.3.0` reproduces (checksums verified, Go 1.27) |
| A2 | Reverb runs as its own process from the same image; a live prop updates within its throttle after a change made through REST; after a Reverb restart the page reconnects and refetches |
| A3 | `/mcp`, mounted with `route.Handle` on a bare route, answers an MCP `initialize` and one tool call in stateless mode, behind bearer authentication |
| A4 | A package with no framework import runs a query inside the shell's transaction through `db.From(ctx)`, and the test client's rollback undoes it |
| A5 | The import rule fails the build when a core package imports the framework |

**Part B is what this architecture adds.** Each has a fallback decided now. A failed B item is
handled by its fallback and recorded as a decision; it returns to the owner only if the fallback
also fails or would put framework code under `internal/`.

| # | Check | Fallback |
|---|---|---|
| B1 | A handler mounted on a bare route reaches the services built at start through its request's context, so routes can be registered before the core exists | Build the two handlers behind a holder that `services.New` fills |
| B2 | One wildcard route (`/api/v1/{path...}`) passes every method and path to the plain handler untouched: no body read, no redirect of trailing slashes that the API cares about, no rewriting of the handler's error responses | Register each REST route separately from the catalogue. If the router still interferes: serve the two plain handlers on a second listener of the same binary, which the guides allow (`handlers`: the application is itself a handler and may sit inside a larger program) |
| B3 | With the framework's body limit and timeout lifted on the two mounts, `transport`'s own limits hold (2 MiB JSON, 8 MiB batch, 25 MB upload on REST; 4 MiB on MCP), and a 25 MB file goes in and out while the web process's memory stays flat | The second listener of B2. If memory does not stay flat: lower rule AT-1's limit to what does hold (it is provisional) |
| B4 | The tick `lease-sweep` runs every 30 seconds in the server only and the housekeeping tick hourly in the worker only, with working queries; each runs by name in a test; the sweep ends nothing during the grace after a start | A long-running command of the binary as a fifth container |
| B5 | The unit-of-work bridge: a retry after a deadlock runs the operation again; the signal is published once, after the outermost commit; it behaves the same inside the test client's transaction | Publish from the framework's after-commit hook in the bridge instead of from the pipeline |
| B6 | The generated SQL code runs against the framework's handle with the types Ergon uses (uuid, timestamptz, jsonb, bytes, text arrays) | Hand-written queries in the store for the types that do not pass |
| B7 | The module path can be the repository's path without breaking the generators or the upgrade skill (rule PK-5) | Keep the scaffold's module name |
| B8 | **The upgrade drill.** When the next framework release exists, bump the pin by the documented steps (D-26). Pass: no file under `internal/` changes and the suites pass | None: a failure here is the seam leaking, and is fixed in the shell or the bridge |
| B9 | Agents and the browser reach every route by the instance's name through the TLS proxy; requests by address get the documented 400; health is exempt | A deployment matter: `10-hosting-and-deploy.md` |

Phase 1 confirmed the names marked (phase 1) here and in `10-hosting-and-deploy.md` at its exit (W1-18); the corrections are decisions W1-18a to W1-18d.

## 14. ADR-001 closed, decisions, and notes for other docs

**ADR-001 is accepted.** Its evidence stands as read on 2026-12-11. Where its section 12 left a
choice to this doc: REST is a plain handler mounted on a bare route, not framework handlers under
the API group (AR-04); tokens are checked in `transport`, not by a framework guard (AR-04); the
store uses generated `database/sql` code through `db.From(ctx)` (AR-06); change signals leave
the core through a port after the commit (SP-6); the tracing watch item is settled in section 12.
Its section 13 is Part A above, unchanged.

**Decisions made here** (in `decisions.md` as AR-01 to AR-15):

| Id | Decision | Section |
|---|---|---|
| AR-01 | Layout: the shell keeps the scaffold's packages at the root; the plain side is `internal/` (core, store, transport, rest, mcp); the composition root is `main.go`, `bootstrap` and `services` | 4 |
| AR-02 | The D1 map gains a role, transport, for what REST and MCP share; the core imports no HTTP, SQL, network or environment package | 4 |
| AR-03 | The seam is ten named crossings; the shell reaches the plain side only through the operations and two handlers, the plain side reaches out only through ports | 5 |
| AR-04 | REST and MCP are plain handlers with plain token middleware, mounted on bare routes | 5, 9 |
| AR-05 | The dashboard is the third adapter and calls the operations in-process; the browser does not call `/api` in v1 | 9.3 |
| AR-06 | Storage is SQL files and generated `database/sql` code over the framework's handle; one pool; the store's SQL files are the schema, run by the framework's migrator | 5, 7 |
| AR-07 | Read committed with the task row as the lock; graph edits under one advisory lock; database constraints back invariants I-2 to I-5 and I-17 | 7 |
| AR-08 | Event `seq` is commit-ordered and gapless, numbered from a one-row counter as the last write of the transaction | 7.4 |
| AR-09 | Attachment bytes live in PostgreSQL as streamed chunk rows; the 25 MB limit stays; an instance-wide cap is recommended; a blob port is the way to another store | 8 |
| AR-10 | The lease sweep is a framework tick in the web process calling `lease.sweep`, with a grace of one heartbeat interval after a start; housekeeping (pruning, flow aggregates) is a second tick, in the worker | 3 |
| AR-11 | Three kinds of configuration; the environment list of section 10 is the final one; sessions, cache and queue are in the database | 10 |
| AR-12 | One clock: the web process's, through a port; SQL never reads the database clock. A database-backed clock is the route to more than one web process | 6 |
| AR-13 | Enums are text with check constraints; ids are UUIDv7 from the id port; derived values are computed in the core, with SQL twins held equal by the contract suite | 7 |
| AR-14 | The phase 1 risk check is the ADR's five (Part A, to the owner on failure) plus nine architecture checks with fallbacks (Part B); ADR-001 is accepted | 13 |
| AR-15 | The catalogue's types are the one source of schemas: MCP tool schemas and `openapi.yaml` are both generated from them, and `openapi.yaml` is committed and diffed | 6 |

**Notes for other docs** (not edited here; for T16 or the doc's owner). Done by the fix pass
(F-08, F-09, F-10 and FX-06) or by T19: 1, 2, 5, 6 and 8. Notes 3, 4 and 7 are applied in 02, 04,
06 and 03.

1. `09-repo-guard-rails.md` section 3: add the role **transport** and the **harness** row; the
   driver is imported by the store's tests only; the bullet about pages importing "the generated
   API client" fits neither AR-05 nor API-03 (the browser does not call `/api`); add the closure
   check of 5.3.
2. `10-hosting-and-deploy.md`: sessions are in PostgreSQL only if `SESSION_DRIVER=database` is
   set (the framework's default when unset is cookie), and `CACHE_STORE`, `SERVER_HOST` and
   `SERVER_PORT` are missing from its table; `LOG_FORMAT=json` is confirmed by the logging
   guide; the sweep runs in web and housekeeping in the worker; add the attachment-bytes metric and
   alert, web's memory with uploads, and how long redacted or removed bytes stay in backups.
3. `02-domain-model.md`: section 18 needs the setting `attachments.max_total_bytes`; rule CL-8
   should carry the grace after a start (section 3); rule CL-2's "neither waits for the other" is
   true of choosing a task, while commits take turns (7.4); invariant I-8 should read "the first
   eligible task not being changed at that instant", since a claim skips locked rows.
4. `04-api.md` and `06-realtime.md`: with AR-08, "events after N" is exact with no reader-side
   guard, and a gap means a missed event: one mechanism, not two. Both docs now say the same
   (API-12, RT-08). `04-api.md`'s other open choices are made here: search (7.5), bytes (8), the
   contract file generated from the catalogue (PL-7), credentials and idempotency records in
   PostgreSQL with pruning by a worker tick (7.2, 3), mounting (SP-2). Its limits (API-16) are
   applied by `transport`, not by the framework.
5. `05-mcp.md` section 4 puts the token guard "in the `mcp` package". Here it is the one guard
   in `transport` that REST uses too (AR-02); the behaviour MCP-12 describes is unchanged.
6. `07-dashboard-views.md`: its cached aggregates are placed in 7.5. It refetches clock-driven
   flags every 60 seconds (DV-07) where `06-realtime.md` says 30 (RT-09): one number, for T16.
7. `03-definition-of-done.md` section 5: TS-4 runs on the plain side with its own pool; TS-12's
   lease tests shorten the lease by setting; TS-6 lives in `internal/harness`.
8. `docs/README.md`: the State row for this doc and the ADR should read "written (T13); ADR-001
   accepted".

**Not verified.** Nothing was built or run. The diagram in section 1 was not rendered. The
framework behaviours this doc relies on beyond the ADR (ticks, after-commit behaviour, route
limits and timeouts, the default session and cache drivers, the log format variable, building
services after routes) were read in the v0.3.0 guides on 2026-12-11 and are Part B's to prove.
sqlc's fit with the framework's handle is from the guide's own example, not from a run.

## Sources

| Source | Read |
|---|---|
| `adr/ADR-001-stack.md` and its sources | 2026-12-11 |
| Guides bundled in `go.laravel.com@v0.3.0` (`docs/`), also at `https://laravel.com/go/docs`: structure, lifecycle, context, tasks, console, configuration, deployment, database, broadcasting, handlers, middleware, routing, logging, session, testing | 2026-12-11 |
| `02-domain-model.md`, `03-definition-of-done.md`, `04-api.md`, `05-mcp.md`, `06-realtime.md`, `07-dashboard-views.md`, `08-conductor-integration.md` (the decisions and the notes each addresses to this doc), `09-repo-guard-rails.md`, `10-hosting-and-deploy.md`, `decisions.md` | 2026-12-11 |
