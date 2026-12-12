# ADR-001: Stack, with evidence for Laravel Go as the web shell

| | |
|---|---|
| Status | **Accepted.** Evidence recorded by T06 and closed by T13 on 2026-12-11 (section 15). The structure built on it is `01-architecture.md` |
| Decides | Nothing new. Records what Laravel Go v0.3.0 and the MCP Go SDK provide, so that Q1 = B (D-21), realtime (T12), architecture (T13) and hosting (T15) build on checked facts |
| Owner decisions it serves | D-14 public GitHub repo, D-15 Laravel Go with Inertia, D-16 LAN-only v1, D-21 Laravel Go shell around a plain-Go core |
| Read | The complete Markdown guides bundled in module `go.laravel.com@v0.3.0` (`docs/`, the same guides as <https://laravel.com/go/docs>), plus source files where the guides were silent. All read 2026-12-11 |

Every claim below carries the guide it comes from. `<guide>` means
`https://laravel.com/go/docs/<guide>` (also `docs/<guide>.md` inside the module). "Source" means a
file in the module, read at v0.3.0. Anything marked **not verified** was not run or not found.

## 1. Version and pinning

- **Current version: v0.3.0**, tagged 2026-12-08 (module proxy `go.laravel.com/@latest`; tags v0.1.0,
  v0.1.1, v0.1.2, v0.2.0, v0.3.0). Repo: <https://github.com/laravel/go-framework> (framework);
  starter app: <https://github.com/laravel/go>. Licence MIT (`LICENSE.md` in the module).
- **Beta.** "Releases before 1.0 may include breaking changes to APIs and configuration"
  (`installation`, `upgrading`). v0.3.0 alone broke: CSRF mismatch now 403 with
  `middleware.ErrCSRFTokenMismatch` (was 419); maintenance mode removed; the user type implements
  `auth.Authenticatable`; `auth.Ability` takes `context.Context`; `channel.Private`/`Presence` typed
  to a user; lazy `cache.Use`; `storage.Stat`; `db.Writer` returns a context; `redis.From` changed
  (`upgrade`, section v0.3.0). Two minor releases in a week each carried breaking changes.
- **Needs Go 1.27 or later** (`installation`; module `go.mod`: `go 1.27`).
- **How to pin:** an ordinary Go module requirement, `go.laravel.com v0.3.0` in `go.mod` with
  `go.sum`. Go's minimal version selection never moves it on its own. Upgrades are deliberate:
  bump, `go mod tidy`, read the new module's bundled `docs/upgrade.md` in full, apply each
  section newer than the old version, then `gofmt`, `go vet ./...`, `go test ./...`,
  `go run . route:list` (`upgrading`). New apps ship an `upgrading-laravel-go` agent skill that
  does exactly this.
- **Version-matched docs ship inside the module** (`development`, "Version-matched framework
  documentation"): agents must read `$(go env GOMODCACHE)/go.laravel.com@<version>/docs/`, not
  the web or memory.
- Frontend pins that come with it: Inertia v3 (live props need `@inertiajs/react` 3.11 or later),
  React, TypeScript, Tailwind CSS v4, Vite Plus (`development`, `inertia`).

## 2. Routing

- Route functions `routes.Web` and `routes.API` are passed in `bootstrap/app.go` as
  `laravel.Routes{Web, API, Channels, Bare, Health, APIPrefix}` (`routing`, "The default route files").
  - `Web`: the `web` middleware group (encrypted cookies, session, CSRF).
  - `API`: stateless, the `api` group is empty by default, paths prefixed `/api` (or
    `APIPrefix`, for example `/api/v1`); errors are always JSON. CORS only covers `/api` paths
    unless you add the prefix to the CORS middleware's `Paths` (`routing`, "CORS").
  - `Bare`: no session, no CSRF, no prefix; you choose the middleware. Made for webhooks.
  - `Health`: `/up` answers `GET` with 200 **before any middleware**, on any host (`routing`,
    "The health route"). Note the TrustHosts check (`middleware`, "Trusting hosts"): every other
    route answers 400 in production to a Host that is not `APP_URL`'s.
- Resource, nested and singleton routes, named routes, groups with prefix and middleware,
  `Without(...)` to drop a middleware from a route or group, request size limits, timeouts
  (`routing`, `middleware`).

## 3. Authentication, and whether API tokens exist

- Built in: **session authentication only** (`auth.Session` on web routes, login throttling,
  remember-me, password reset, email verification) (`authentication`, "Introduction").
- **There is no API-token package** (nothing like Sanctum or personal access tokens; no match for
  "personal access" or "sanctum" in any guide). The documented route is a **request guard**: a
  function `func(r *web.Request) (*User, error)` that reads `r.BearerToken()`, looks up a
  **SHA-256 hash** of the token, and is applied with `auth.Via(guard)`; a nil user gives 401 on an
  API route; `r.User`, `auth.Can` and policies then work as for a session user
  (`authentication`, "Stateless authentication"). Throttling by user must come after `auth.Via`
  (`rate-limiting`).
- Consequence for Ergon: agent identities, token issue, scopes, rotation and revocation are ours to
  design (T08) and fit naturally in the plain-Go core; the shell only adapts them as a guard.
- Policies: `auth.Ability` functions and `auth.Authorize` (`authorization`).

## 4. Mounting other handlers: the MCP server

- The app **is** an `http.Handler` built on `net/http`; each request embeds `*http.Request`
  (`installation`, `lifecycle`). The value `laravel.New` returns may be served by your own
  `http.Server` or mounted inside a larger program (`handlers`, "Standard handlers").
- `route.Handle("/path", h)` serves any `http.Handler` for every method;
  `route.Handle("POST /path", h)` for one method. Laravel leaves the body unread, so the handler
  reads it. Use `Handle`, not `Post`, because `Post` parses a form body first. The route still
  runs its middleware (`handlers`, "Standard handlers").
- Standard `func(http.Handler) http.Handler` middleware wraps with `web.WrapMiddleware`
  (`middleware`, "Standard middleware").
- **MCP Go SDK:** `github.com/modelcontextprotocol/go-sdk` **v1.9.1** (2026-12-07; module proxy),
  requires Go 1.25. `mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{Stateless: true})`
  returns an `http.Handler`; in stateless mode only POST is served (GET and DELETE answer 405)
  (source `mcp/streamable.go`). Protocol versions known to it go up to **2026-07-28**
  (source `mcp/shared.go`). Its `auth.RequireBearerToken(verifier, opts)` is standard middleware
  that puts `TokenInfo` in the context (source `auth/auth.go`).
- **So the MCP endpoint mounts as**: a `Bare` route (no session, no CSRF, our own middleware),
  `route.Handle("/mcp", handler)`, with auth either as the SDK's `RequireBearerToken` wrapped by
  `web.WrapMiddleware` or our own guard. Mounting is documented; **not verified by running it**
  (build phase 1 risk check).
- Laravel Go has **no MCP package** (no "mcp" or "model context" in any guide).

## 5. Models and the query builder

- Models are plain structs with field tags, no base type or code generation; nullable columns are
  pointers; `model.Query[T]()`, `model.Find[T]`, relations by tag (`models`,
  `model-relationships`). Query builder `db.Table(...)` with typed `Get[T]`, JSON columns,
  full-text, joins, upserts (`queries`).
- **Claims:** `LockForUpdate()`, `SharedLock()`, `SkipLocked()` and `NoWait()` exist; the guide
  names "multiple workers claim jobs from a shared table" as the use (`queries`, "Pessimistic
  locking"). That covers D-06/D-08.
- Transactions ride on the `context.Context`: `db.Transaction(ctx, fn)`; everything run with that
  ctx joins; nesting makes savepoints; `db.Outside(ctx)` escapes (`database`, "Transactions").
- **Escape hatch that matters for the seam:** `db.From(ctx)` returns a `*db.DB` with
  `ExecContext`, `QueryContext`, `QueryRowContext`, `PrepareContext`; inside `db.Transaction`
  it **is** the transaction, so sqlc-style code joins it. `Pool()` gives the `*sql.DB` but its
  queries skip listeners and never join a transaction (`database`, "Using database/sql directly").
  Placeholders are the driver's own (`$1` on PostgreSQL). Driver underneath: pgx v5 (module go.mod).
- Every `model`/`db` call needs a context that carries the application; `context.Background()`
  panics with a named message (`context`).

## 6. Migrations

- A migration is `func(ctx context.Context) error` listed in `database/migrations.All`; it may use
  the schema builder **or raw SQL via `db.Exec`**; each runs in one transaction with its
  `migrations` table row (PostgreSQL rolls back cleanly); `NoTransaction` for statements that
  cannot run in one (`migrations`).
- **Forward only**: no `down`, no rollback command; never edit or rename one that has run
  (`migrations`, "Changing a migration that has run").
- Compiled into the binary. **The binary does not migrate on start**: run `./app migrate --force`
  before serving; `migrate` holds a database lock so concurrent runs are safe (`deployment`,
  `migrations`). Framework tables come from helpers: `queue.CreateTables`,
  `session.CreateTable`, `cache.CreateTables`, `workflow.CreateTables`, `feature.CreateTable`.
- Schema squashing to a dump file exists (`migrations`, "Squashing migrations").

## 7. The queue worker

- Default connection `database` (tables `jobs`, `failed_jobs`, `job_batches`,
  `job_batch_jobs`); also `redis`, `sqs`, `cloud`, `sync`, `discard` (`queues`, "Drivers").
- Run `./app queue:work [--queue=high,default] [--concurrency=N]` as its own long-lived process;
  SIGTERM drains in-flight jobs; a killed worker's jobs are reclaimed after about a minute and the
  run counts as an attempt (`queues`, "Running the worker").
- `queue:restart` coordinates through the default cache store, so the cache must be shared
  (`database`); restart workers on every deploy (`deployment`, `queues`).
- **Broadcasts go through the queue by default**, so live updates need a running worker, unless an
  event's `BroadcastNow()` returns true (publishes in-request; error returned directly)
  (`broadcasting`, "Queues and transactions").
- Also available, not needed by v1 as planned: batches, chains, durable workflows (`workflows`),
  scheduler (`scheduling`, needs `schedule:run` every minute).

## 8. Running Reverb ourselves, and what "local" costs

What the guides say:
- "This server is for local development. When you deploy to production, switch your credentials
  to managed Reverb on Laravel Cloud." In production it "runs in a single process, keeps all
  connections and channel state in memory, and does not scale across multiple servers"
  (`websockets`, "Introduction", "Production"; same in `broadcasting` and `deployment`).
- It speaks the Pusher protocol (public, `private-`, `presence-`, `cache-` channels, client
  events); browsers connect with Echo and `pusher-js`. The app signs channel auth at
  `POST /broadcasting/auth` and publishes over Reverb's signed HTTP API using `REVERB_APP_SECRET`;
  Reverb needs no database or session access (`websockets`, "The Pusher protocol").
- Settings: `REVERB_APP_ID/KEY/SECRET`, bind `REVERB_SERVER_HOST/PORT` (default 0.0.0.0:8080) vs
  connect `REVERB_HOST/PORT/SCHEME`, optional TLS cert, `REVERB_SERVER_PATH` for a proxy subpath,
  allowed origins, ping/activity timeouts, max connections, client events `members|all|none`,
  rate limits (`websockets`, "Configuration").
- Broadcast connections: `reverb`, `log`, `discard` (default when unset). With `log` or
  `discard`, every private or presence subscription is refused with 403 (`broadcasting`).

What the source shows (v0.3.0):
- `reverb:start` is a **command of the application binary itself** (`reverb.go`, long-running
  command), so `./app reverb:start` runs it from the same image: no extra dependency, no separate
  build. The server is the framework's own package `internal/reverb` (hand-written WebSocket over
  `net/http` hijack, HTTP/1.1 only), with **no production guard**: it does not check `APP_ENV`.

What "local" costs Ergon (inference from the above, for T12 and T15):
- **One Reverb process, one replica.** No fan-out across instances; a second app instance can
  still publish to the one Reverb, but a second Reverb needs a shared backplane that does not exist.
- **State is lost on restart:** connections drop, presence lists and `cache-` channel last values
  vanish. Echo reconnects. Under D-04 (signals only; clients refetch) a restart costs a refetch,
  not data. The UI needs a resync-on-reconnect rule (T12).
- **We own TLS and routing for the socket** (proxy path or second port), its probes and its
  metrics; Reverb's activity log exists only with `--debug`.
- **Supported-ness:** running it in production is outside the documented use; a beta release may
  change or remove it without an upgrade note aimed at us. Build phase 1 must prove it.
- Alternatives the guides offer if it fails: Inertia polling (`usePoll`, `inertia` "Polling"),
  and server-sent events (`web.StreamEvents`, `responses` "Event streams"; streams close on
  graceful shutdown so browsers reconnect, `deployment`). Live props document only the Echo
  transport. If Reverb is bypassed entirely, `github.com/coder/websocket` v1.8.16 (2026-12-04) is
  actively released; `github.com/gorilla/websocket`'s latest tag is v1.5.3 (2024-06-14) (module
  proxy).

## 9. Live props

- `inertia.Lazy(fn).Live(event)` (or `LiveOn(channel, event)`, `inertia.Live(value, event)`)
  makes a prop refresh by partial reload when a matching broadcast arrives; `Live` only reads the
  event's channels and name. Combines with `Defer`, `Optional`, `Once`, `Always`; merge props
  cannot be live (`inertia`, "Live props").
- Client: Inertia 3.11+, `createInertiaApp({ live: echo() })` with `@laravel/echo-react`
  configured for `reverb` (`inertia`, "Set up the client").
- Default throttle: at most one refresh per prop per second; `.Throttle(d)` changes it.
  `BroadcastProps()` on the event pushes values in the payload (every subscriber gets the same
  payload, so only data all may see). `broadcast.ToOthers` skips the tab that made the change
  (`inertia`, "Throttle refreshes", "Broadcast new values").
- Fit with D-04: a signal-only event (id, verb, version) plus `Live` gives exactly "signal, then
  refetch" for Inertia pages with no extra client code.

## 10. Tracing and logs

- OpenTelemetry built in; export starts when `OTEL_EXPORTER_OTLP_ENDPOINT` (or
  `..._TRACES_ENDPOINT`) is set; OTLP over HTTP; standard sampler variables; `OTEL_SDK_DISABLED`
  (`tracing`, "Exporting traces").
- Spans: each HTTP request (not `/up`), command (not long-running ones), job attempt, scheduled
  task, query (`SELECT orders`), transaction, cache op, outgoing request. Query literals and
  parameters are redacted. JSON log lines carry `trace_id`/`span_id` (`tracing`, "What's traced").
- Custom spans with `tracing.Start(ctx, name, attrs...)`; `tracing.Span` is OTel's `trace.Span`.
  Spans attach only through a context that carries the application (`tracing`).
- Long-running commands (`queue:work`, `reverb:start`) get no command span; jobs do.
- **Not found:** a metrics (Prometheus) endpoint. The guides show mounting `promhttp.Handler()`
  with `route.Handle` (`handlers`), so metrics are ours to add.

## 11. Testing

- `tests.New(t)` builds the whole app from `bootstrap.Options()`; requests go through middleware
  and routing with no server; fluent JSON and Inertia assertions; `ActingAs` (also bypasses
  request guards); fakes for queue, broadcasts (`broadcasttest.New`), events, mail, time
  (`testing`, `broadcasting` "Testing").
- Test env defaults: `BROADCAST_CONNECTION=discard`, `QUEUE_CONNECTION=sync`, memory cache and
  session, `OTEL_SDK_DISABLED=true` (`testing`, "Configuring your tests"). **No socket server is
  needed in tests.**
- `laraveltest.RefreshDatabase` gives each test package its own numbered copy of the database
  (`<db>_test_1`, ...), so **the PostgreSQL user needs CREATEDB**; each client runs in a
  never-committed transaction; rows are **not visible to other connections** (a worker you start
  yourself, or a core that opens its own pool) (`testing`, "Testing the database").
- Plain packages that need no app are tested with plain `go test` (`testing`, "Writing tests").

## 12. What this means for the seam (D-21), as input to T13

Facts above that make Q1 = B workable, with the place each crosses the seam:

| Concern | Core (plain Go, no `go.laravel.com` import) | Shell adapter |
|---|---|---|
| Database | Accepts a small interface (`ExecContext`, `QueryContext`, `QueryRowContext`) and SQL it owns (hand-written or sqlc) | Passes `db.From(ctx)`, so core queries join the shell's transaction and test rollback (section 5). Not `Pool()`: it skips transactions |
| Schema | Owns its DDL as SQL | Migration funcs call `db.Exec(ctx, coreSQL)`; framework tables via helpers (section 6) |
| Claims | `FOR UPDATE SKIP LOCKED` in its own SQL | none |
| Tokens and identity | Issue, hash (SHA-256), scope, revoke | A request guard via `auth.Via` for REST; WrapMiddleware or a guard for `/mcp` (sections 3, 4) |
| MCP | Builds `*mcp.Server` from the operations catalogue | `route.Handle` on a `Bare` route (section 4) |
| REST | Handlers as `http.Handler` or plain functions over the catalogue | `route.Handle` under `API`, or framework handlers calling the core. T13 picks |
| Change signals | Emits domain events through a port | Dispatches a broadcast event that `Live` props listen on (sections 7 to 9) |
| Context | Takes `context.Context`; never needs the app in it | The shell's ctx carries the app; core code calling `config.From` etc. would break the rule |

Watch item: a core query run on a context with no app is fine for `database/sql` but invisible to
Laravel's tracing; give the core its own spans or pass the shell's ctx (section 10).

## 13. Build phase 1 risk check (fixed in advance; restates D-21's)

1. A clean CI build at the pinned `go.laravel.com v0.3.0` reproduces (go.sum verified, Go 1.27).
2. `./app reverb:start` runs as a second process or container from the same image; a live prop
   on one page updates within the throttle after a change made through the REST API; Reverb
   restart is followed by reconnect and refetch.
3. `/mcp` mounted with `route.Handle` on a `Bare` route answers an MCP `initialize` and one
   tool call in stateless mode, behind bearer auth.
4. A core package with no `go.laravel.com` import runs a query inside the shell's
   `db.Transaction` via `db.From(ctx)` and is rolled back by `RefreshDatabase`.
5. The import rule (D1) fails the build when a core package imports `go.laravel.com`.
If any fails, the question returns to the owner (D-21).

## 14. Not verified, and open

- Nothing was built or run; every "works" above is from the guides or source reading.
- Reverb's behaviour under a reverse proxy subpath with TLS terminated in front: documented
  settings only (`REVERB_SERVER_PATH`), not tried.
- Whether a future release ships an API-token or MCP package: none in v0.3.0.
- The guides do not say what the 1.0 timeline is.
- Inertia live props with a transport other than Echo: not documented.

## 15. Closure (T13, 2026-12-11)

This ADR is accepted. `01-architecture.md` builds on the evidence above and makes the choices
that section 12 left open (decisions AR-01 to AR-15 in `decisions.md`):

| Left open in section 12 | Chosen | Where |
|---|---|---|
| REST: `route.Handle` or framework handlers | Plain `http.Handler`s for REST and MCP, mounted with `route.Handle` on `Bare` routes, with the framework's body limit and timeout lifted there | 01 sections 5.1 (SP-2), AR-04 |
| Tokens: `auth.Via` guard or our own middleware | Plain middleware shared by REST and MCP that calls the core's verifier; no framework guard | 01 section 5.2, AR-04 |
| The SQL layer | SQL files and sqlc-generated `database/sql` code over `db.From(ctx)`; one pool | 01 section 7.1, AR-06 |
| Change signals | A port the core calls after the commit; the shell dispatches a queued broadcast | 01 sections 5.1 (SP-6), 6 |
| The tracing watch item | The store's handle is the framework's, so its query spans see the core's queries; one wrapper around the operation pipeline adds the rest | 01 section 12 |

Section 13's five checks stand unchanged as Part A of the phase 1 risk check; the architecture
adds nine of its own with fallbacks (01 section 13).

Facts T13 read in the same v0.3.0 guides and relies on, beyond the sections above (none was run):

- **Ticks** (`tasks`, "Ticks"): `Options.Ticks` runs a function at an interval inside each
  server process and each queue worker, with a context that carries the application; runs never
  overlap; `When` picks the host (`IsServer`, `IsWorker`); a test runs one by name with
  `client.Tick`. Used for the lease sweep and for housekeeping.
- **After the commit** (`database`, "Work after the commit"; `broadcasting`, "Queues and
  transactions"): `db.AfterCommit` holds work until the outermost transaction commits; jobs,
  events and broadcasts dispatched inside a transaction wait for the commit and are discarded on
  rollback. `db.TransactionWithAttempts` reruns the function after a deadlock.
- **Request limits and timeouts** (`routing`): 2 MiB body, 16 MiB multipart and 30 seconds per
  route by default; `Limits` (with `web.NoLimit`) and `Timeout` change them per route or group.
- **Defaults that must be set** (`configuration`, `session`, `logging`): `SESSION_DRIVER` is
  `cookie` when unset (new applications set `database`); `CACHE_STORE` is `memory`;
  `LOG_FORMAT` is `text` (`json` gives one object per line); the server listens on
  `127.0.0.1:8000` unless `SERVER_HOST` and `SERVER_PORT` say otherwise.
- **Start order** (`lifecycle`, `structure`): routes are registered while the application is
  built and `services.New` runs last, once; `main.go` is `laravel.Run(bootstrap.Options())`;
  the scaffold names the module `app` and puts packages at the root. Outside a request, command
  or tick, `app.Context(ctx)` gives a context that carries the application (`context`).

## Sources

| Source | Read |
|---|---|
| <https://laravel.com/go/docs> (sitemap: <https://laravel.com/go/docs/sitemap.xml>); same guides bundled in module `go.laravel.com@v0.3.0/docs/` (guides used: installation, upgrading, upgrade, development, deployment, structure, lifecycle, context, routing, handlers, middleware, authentication, authorization, rate-limiting, inertia, broadcasting, websockets, queues, migrations, database, models, queries, tracing, testing, responses) | 2026-12-11 |
| <https://proxy.golang.org/go.laravel.com/@v/list> and `@latest` (v0.3.0, 2026-12-08) | 2026-12-11 |
| The same module's guides read by T13 for section 15: tasks, console, configuration, session, logging, and again structure, lifecycle, context, database, broadcasting, handlers, middleware, routing, deployment, testing | 2026-12-11 |
| <https://github.com/laravel/go-framework>, source files `reverb.go`, `internal/reverb/server.go`, `go.mod`, `LICENSE.md` at v0.3.0 | 2026-12-11 |
| <https://github.com/modelcontextprotocol/go-sdk> v1.9.1 (`mcp/streamable.go`, `mcp/shared.go`, `auth/auth.go`) | 2026-12-11 |
| <https://proxy.golang.org/github.com/coder/websocket/@latest>, <https://proxy.golang.org/github.com/gorilla/websocket/@latest> | 2026-12-11 |
