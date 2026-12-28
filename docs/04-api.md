# REST API contract — Ergon

Doc 4 of the Ergon doc set. Written 2026-12-11 by task T08 (`ergon-api-contract`). State: draft
for the owner's approval. Decisions made here are API-01 to API-17 in `decisions.md`; they are
worker defaults, reversible until this doc is approved. The machine-readable draft is
`openapi.yaml` beside this doc; where the two disagree, this doc wins until build phase 2, and
from then on the checked-in `openapi.yaml` wins (API-17).

This doc is one projection of the operations catalogue (`02-domain-model.md` section 16, D-03).
It adds no behaviour of its own: every route calls exactly one catalogue operation, and every
rule (state machine, lease, ready rule, refusals) lives in the domain model. What this doc
settles is what the model left to it: identities and token scopes, idempotency keys, version
checks, filtering and paging, the error format, the bundle's size budget, and how file bytes
travel. `05-mcp.md` is the other projection; the parity table in section 6 is the REST half.

Contents: 1 scope · 2 conventions · 3 identity, tokens and scopes · 4 idempotency · 5 concurrency ·
6 routes and parity · 7 reads: filters, sort, paging · 8 the context bundle · 9 file bytes ·
10 errors · 11 limits and rate limits · 12 versions and the contract file · 13 not in v1 ·
14 notes for the other docs.

## 1. Scope

| In this doc | Elsewhere |
|---|---|
| Routes, request and response shapes, headers, status codes, error documents | What each operation does: `02-domain-model.md` |
| Credentials (tokens) and how capabilities become scopes | Actors and capabilities: `02-domain-model.md` section 3 |
| Idempotency records, version checks over HTTP | The MCP tools: `05-mcp.md` |
| Paging, filters, sort, the bundle's budget | The realtime signal and channels: `06-realtime.md` |
| Upload and download of attachment bytes | Where bytes are stored, how the sweep runs: `01-architecture.md` |
| Rate limits and request size limits | Dashboard pages and their sessions: `07-dashboard-views.md`, `01-architecture.md` |

**Who calls it.** Agents (Producer and Consumer personas) and the owner's own scripts. The
dashboard does not call the REST API: its pages are served by the web shell and call the same
core operations directly, under the owner's browser session (API-03). Acceptance tests drive
Ergon only through this API and MCP (D-23).

**Base path.** Every route below is relative to `/api/v1` on the instance's one public name
(`10-hosting-and-deploy.md` section 4). The REST API lives in the plain Go core and is mounted
by the shell under its `API` route group or as a standard handler (ADR-001 sections 2 and 12;
T13 picks). Nothing in this contract depends on the framework.

## 2. Conventions

- **JSON only.** Requests with a body send `Content-Type: application/json` (UTF-8); responses
  are `application/json`, errors `application/problem+json`. The exceptions are file bytes
  (section 9) and the bundle's brief form, `text/markdown` (section 8.1). A body of another type is refused with 415; an `Accept` that excludes JSON gets
  406.
- **Field names** are the domain model's, in `snake_case`, the same in requests, responses,
  filters and MCP. Paths are lower case; a path segment that names an operation's verb is the
  verb as the catalogue spells it (`decide_approval`, `record_usage`).
- **Nulls are sent** (API-01). A response carries every field of its schema; a field with no
  value is `null`, never left out, never `""` or `0`. This keeps the model's rule that null
  and empty differ (`02-domain-model.md` section 1) and lets a schema check catch a missing
  field. The one exception is the context bundle, which leaves out nulls and empty sections to
  save the reader's tokens (section 8).
- **Times** are RFC 3339 in UTC with a `Z` and microseconds (`2026-12-11T18:42:07.123456Z`).
  Durations are whole seconds in fields named `*_seconds`.
- **Ids.** Rows have UUIDv7 `id`s as strings. A task path parameter `{task}` accepts the id or
  the key (`ERG-142`, case-insensitive) (OP-2). Actors are named by `handle`, lanes by `key`,
  tags by `name` wherever a body or filter refers to them; responses return both the id and the
  handle or key for actors.
- **Enums** are strings. They grow by adding values (`02-domain-model.md` section 5), so a client
  must accept a value it does not know. Adding a value is not a breaking change (section 12).
- **Decimals** (`cost_usd`) are strings holding a plain decimal (`"0.4120"`), never floats.
- **Integers** fit in 53 bits, so every JSON parser reads them exactly.
- **Partial updates** (`PATCH`) change only the top-level fields they name; a field set to
  `null` is cleared (OP-6). This is not RFC 7396 merge patch: `custom` and other object fields
  are replaced whole, not merged (API-02).
- **Writes answer with the row** they changed, including its new `version` and the task's
  `last_event_seq` (OP-9). Creating a row answers 201 with a `Location` header; every other
  successful write answers 200 with a body; nothing answers 204.
- **Request headers Ergon reads**, besides the standard ones:

| Header | On | Meaning |
|---|---|---|
| `Authorization: Bearer <token>` | every route but the contract file | Section 3 |
| `Idempotency-Key` | every write | Section 4 |
| `Ergon-Session-Ref` | any | The caller's session id (rule A-2). At most 200 characters. Stored on events and on a new attempt as stated; never used to authorise |
| `Ergon-Worker-Label` | any | Where the work runs (rule A-2). At most 100 characters. Same treatment |

- **Response headers Ergon sends**: `X-Request-Id` on every answer (the `request_id` stored on
  the events the call wrote; Ergon makes it, it does not take the caller's), `Idempotent-Replay:
  true` on a replayed answer (section 4), `Location` on 201, `Retry-After` on 429 and 503,
  `WWW-Authenticate: Bearer` on 401, `Allow` on 405, and the rate-limit headers of section 11.

## 3. Identity, tokens and scopes

Laravel Go v0.3.0 has no API-token package; its documented route is a request guard that reads a
bearer token and looks up its SHA-256 hash (ADR-001 section 3). Tokens are therefore Ergon's own,
designed here and owned by the core.

### 3.1 Credentials

A **credential** is a bearer token that belongs to exactly one actor. Ergon stores only its
SHA-256 hash; the secret is shown once, in the answer that issues it.

| Field | Type | Null | Writes | Notes |
|---|---|---|---|---|
| `id` | uuid | req | S | |
| `actor` | ref(actor) | req | O | The actor the token speaks for. Never `system` (A-4) |
| `name` | text | req | O | What it is for, unique per actor (`worker-1 on the laptop`) |
| `scopes` | set<enum(capability)> | req | O | At most the actor's capabilities (3.2) |
| `prefix` | text | req | S | The first 12 characters of the secret, to recognise it in a list |
| `secret_hash` | text | req | S | SHA-256 of the secret. Never returned |
| `created_at` | time | req | S | |
| `created_by` | ref(actor) | req | S | |
| `expires_at` | time | req | O | Default 180 days after issue, at most 400 (API-05) |
| `last_used_at` | time | null | S | Updated at most once a minute, so a busy token does not write on every call |
| `revoked_at`, `revoked_by`, `revoke_reason` | time, ref(actor), text | null | S, S, O | A revoked token is refused at once. Rows are never deleted |

**Token format** (API-04): `ergon_` followed by 43 characters of base64url (32 random bytes)
and `_` and a 6-character CRC32 checksum, for example `ergon_Xb3…_a1b2c3`. The fixed prefix
and the checksum let secret scanners (GitHub's, gitleaks in the repo's own gates) find a leaked
token and reject a mistyped one without a database lookup.

**Operations** (the `credential.*` family that `02-domain-model.md` section 16 names; each is
one event of entity `credential`, with the secret never in it):

| Operation | Who | Effect |
|---|---|---|
| `credential.issue` | admin | Creates a credential for an actor and returns the secret once |
| `credential.list` | admin; any actor for its own | Credentials without secrets, newest first |
| `credential.revoke` | admin; any actor for its own | Sets `revoked_at` with a reason |

**Rotation** is issue then revoke: issue a new token, move the caller to it, revoke the old one.
Both live side by side as long as needed, so no call fails during the change.

**Bootstrap.** The first owner token comes from a one-off command of the binary run where the
database is reachable (`10-hosting-and-deploy.md` section 3; phase 1 names the command). It
prints the secret once. Every other token is issued through the API or the dashboard.

**Where agents keep tokens** is outside Ergon: the client's own secret store. Ergon never logs a
token, never puts one in an event, and answers 401 the same way for a missing, malformed, unknown,
expired or revoked token (the `detail` differs; the code does not), so a probe learns nothing.

### 3.2 Scopes

Scopes are the seven capabilities of `02-domain-model.md` section 3, by the same names: `read`,
`produce`, `consume`, `dispatch`, `relay`, `admin`, `report` (API-06). A call is allowed when the
token's scopes **and** the actor's capabilities both include what the operation needs, so
narrowing an actor narrows every token it holds at once. A token cannot be issued with a scope its
actor lacks. A refused call answers 403 `forbidden` naming the missing capability.

Typical tokens (examples, not built-in):

| Actor | Scopes |
|---|---|
| `conductor` (dispatcher, talks with the owner) | read, produce, dispatch, relay |
| `worker-1` to `worker-4` | read, consume |
| the owner's script token | all seven |
| a scheduler that reports its runs | report |
| a read-only dashboard export | read |

### 3.3 Session context and speaking for the owner

- **Session context** (rule A-2) travels in the `Ergon-Session-Ref` and `Ergon-Worker-Label`
  headers on any call. Attempt operations also accept `worker_label`, `session_ref` and `model`
  in the body, which set the attempt's own fields (section 10.1 of the model); when both are
  given, the body wins for the attempt and the headers still go on the event.
- **Relay** (rule A-3): where section 6 marks an operation "relay", the body may carry
  `"on_behalf_of": "owner"` (the owner's handle). Ergon checks the caller has `relay` and that
  the handle is the owner; anything else is 403 `forbidden` or 422 `validation_failed`.
- **Who the caller is**: `GET /actors/me` returns the actor, the token's scopes and expiry, and
  the effective capabilities (`actor.me`).

### 3.4 Browser sessions

The REST API accepts **bearer tokens only** (API-03). It ignores cookies, so it cannot be driven
by a cross-site request and needs no CSRF token. The dashboard uses the shell's session login and
CSRF protection on its own routes, and reaches the core directly, not through this API. An owner
who wants to script against Ergon issues a token for the owner actor.

## 4. Idempotency

Every write accepts an idempotency key (OP-4). Over REST it travels in the `Idempotency-Key`
header, as in the IETF HTTPAPI draft *The Idempotency-Key HTTP Header Field*
(draft-ietf-httpapi-idempotency-key-header, read 2026-12-11; the status codes below follow it).

- **IK-1 Required on every write** (API-07). A `POST`, `PATCH`, `PUT` or `DELETE` without the
  header is refused with 400 `idempotency_key_required`. One rule for every write is easier for
  an agent to keep than a list of exceptions, and a lost answer to `queue.claim` or
  `task.create` would otherwise cost a stranded claim or a duplicate task (C-15, P-02).
- **IK-2 Shape.** 1 to 200 printable ASCII characters. A client makes one per logical call (a
  UUID is enough) and reuses it only to retry that same call.
- **IK-3 Scope.** A key belongs to the actor that sent it. Two actors may use the same key
  without meeting.
- **IK-4 Fingerprint.** Ergon stores, with the key, the operation, the path parameters and a
  SHA-256 of the body (the bytes, for an upload). Same key and same fingerprint: the stored answer
  is returned with its original status and body and the header `Idempotent-Replay: true`;
  nothing is done again and no event is written (E-2). Same key, different fingerprint: 422
  `idempotency_conflict`. A call
  sent again with a changed body (a new `expected_version` after a conflict, `force` added) is a
  new call and takes a new key.
- **IK-5 In flight.** A second request with a key whose first request is still running gets 409
  `idempotency_in_progress` with `Retry-After: 1`.
- **IK-6 What is stored.** Answers with status 2xx, and the domain refusals of 409 and 422, are
  stored and replayed. 400 for a malformed request, 401, 403, 413, 415, 429 and 5xx are not
  stored: a retry with the same key runs afresh. So a timeout or a 503 is always safe to retry
  with the same key, and a refusal is final for that key.
- **IK-7 Retention.** A key is kept for 24 hours after its request finished, longer than any
  client should go on retrying (API-08). After that the same key is a new request. Records are
  pruned by the worker's hourly housekeeping tick, not on the request path, so an answer is out of the
  database at most about 25 hours after its request.
- **IK-8** The key is stored on each event the call wrote (`idempotency_key`,
  `02-domain-model.md` section 12), so a retry can be traced in the history.

The MCP surface uses the same store, scope and rules; how a tool call carries the key is
`05-mcp.md`'s choice.

## 5. Concurrency

Three mechanisms, each from the domain model; this section says how they look over HTTP.

**Version checks** (OP-5, DM-13). `task.decide_approval` and risky `question.answer` calls require the task version shown to the owner as `expected_version`. On conflict, show the current brief and ask again before submitting a new decision.

`task.update`, `task.move` and `comment.edit` must carry
`expected_version` in the body (API-09). It is the task's `version` for the first two, the
comment's for the third. Missing: 428 `version_required`. Stale: 409 `version_conflict` with the
members `current_version` and `changed_fields` (the fields changed since, from
`changed_since(v)`), and nothing is written. A field in the body equal to its stored value
counts as no change. Other writes need no version: they add rows (tags, comments, attachments,
links, questions), are guarded by the state machine, or are fenced by the attempt id.

Why a body field and not `If-Match`: a task's representation includes derived values that move
with the clock (`age_in_status`, `lease_state`), so an entity tag would change without a write,
and the same field travels unchanged through MCP. Reads carry no `ETag` in v1; a client that
wants to know whether to read again compares `last_event_seq` (D-04).

**Force** (rule F-1). An operation that would take a task from its holder is refused with 409
`task_held` unless the body says `"force": true`. The answer names the holder and the lease
expiry so the caller can decide.

**Attempt fencing** (rule CL-9). Every attempt route names the attempt in its path. A call for an
ended attempt is 409 `attempt_ended`, with how it ended, who ended it, why, and who holds the task
now; revival (CL-10) is the one exception and answers 200 with `revived: true`.

**Notices** (rule CL-6). Every attempt operation's answer and `queue.claim`'s answer carry
`notices` (the bundle does not): a list of `{seq, occurred_at, action, actor, summary, fields}` for what others
did to the task since the holder was last told. An empty list means nothing changed. A notice of
action `attempt.release` or `task.drop` by someone else is the "stop" C-14 asks for, and the next
call on that attempt answers `attempt_ended`.

## 6. Routes and parity

One route per catalogue operation, and no route that is not one (API-10). The `operationId` in
`openapi.yaml` is the catalogue name exactly (`task.create`), so a script can check this table,
the OpenAPI document and `05-mcp.md` against `02-domain-model.md` section 16 mechanically (D6,
TS-6). **Who** is the capability (section 3.2); "actors" means the attempt's actors. **IK**: the
`Idempotency-Key` header is required (all writes). **V**: `expected_version` is required. **F**:
`force` applies. **R**: `on_behalf_of` is allowed.

Mapping rule: create, get, list and update use the collection and item routes; every other
operation is `POST` on the row it acts on, with the operation's verb as the last segment.

### 6.1 Writes

| Operation | Method and path | Who | V | F | R | Success |
|---|---|---|---|---|---|---|
| `task.create` | `POST /tasks` | produce | | | | 201 task |
| `task.create_batch` | `POST /tasks/create_batch` | produce | | | | 201 `{items: [{local_name, id, key, status}]}` |
| `task.update` | `PATCH /tasks/{task}` | produce | yes | | yes | 200 task |
| `task.tag` | `POST /tasks/{task}/tag` | produce | | | | 200 task |
| `task.untag` | `POST /tasks/{task}/untag` | produce | | | | 200 task |
| `task.move` | `POST /tasks/{task}/move` | produce | yes | | | 200 task |
| `task.ready` | `POST /tasks/{task}/ready` | produce | | | | 200 task |
| `task.unready` | `POST /tasks/{task}/unready` | produce | | yes | | 200 task |
| `task.block` | `POST /tasks/{task}/block` | produce | | yes | | 200 task |
| `task.unblock` | `POST /tasks/{task}/unblock` | produce | | | | 200 task |
| `task.decide_approval` | `POST /tasks/{task}/decide_approval` | admin, relay; no token with the owner's passkey on (02#11.1) | yes | | yes | 200 task |
| `task.close` | `POST /tasks/{task}/close` | produce | | yes | | 200 task |
| `task.drop` | `POST /tasks/{task}/drop` | produce | | yes | | 200 task. A parent with open children is refused `open_children` unless the body says `cascade: true`, which drops the open tasks below it too (PC-4); the answer then adds `cascaded`, their keys, deepest first |
| `task.reopen` | `POST /tasks/{task}/reopen` | produce | | | | 200 task |
| `task.delete` | `POST /tasks/{task}/delete` | admin | | | | 200 task (soft delete: sets `deleted_at`; only a closed task) |
| `task.restore` | `POST /tasks/{task}/restore` | admin | | | | 200 task (clears `deleted_at`). An open task under a closed or deleted parent is refused (PC-7) |
| `link.add` | `POST /links` | produce | | | | 201 link |
| `link.remove` | `DELETE /links/{link}` | produce | | | | 200 the removed link |
| `comment.add` | `POST /tasks/{task}/comments` | produce, consume; relay for R | | | yes | 201 comment |
| `comment.edit` | `PATCH /comments/{comment}` | the author | yes | | | 200 comment |
| `attachment.add` | `POST /tasks/{task}/attachments` | produce, consume | | | | 201 attachment |
| `attachment.upload` | `POST /tasks/{task}/attachments/upload` | produce, consume | | | | 201 attachment (200 when AT-2 returns an existing one) |
| `attachment.update` | `PATCH /attachments/{attachment}` | who added it; produce | | | | 200 attachment |
| `attachment.remove` | `POST /attachments/{attachment}/remove` | who added it; produce | | | | 200 attachment |
| `question.ask` | `POST /tasks/{task}/questions` | produce; actors | | | | 201 question |
| `question.answer` | `POST /questions/{question}/answer` | admin, relay | if risky | | yes | 200 question |
| `question.withdraw` | `POST /questions/{question}/withdraw` | the asker; produce | | | | 200 question |
| `queue.claim` | `POST /queue/claim` | consume; dispatch for another `holder` | | | | 201 claim, or 200 `{claimed: false}` |
| `attempt.start` | `POST /attempts/{attempt}/start` | actors | | | | 200 attempt answer |
| `attempt.heartbeat` | `POST /attempts/{attempt}/heartbeat` | actors | | | | 200 attempt answer |
| `attempt.nudge` | `POST /attempts/{attempt}/nudge` | dispatch | | | | 200 attempt answer |
| `attempt.release` | `POST /attempts/{attempt}/release` | actors; produce with force | | yes | | 200 attempt answer |
| `attempt.finish` | `POST /attempts/{attempt}/finish` | actors | | | | 200 attempt answer. `done` over an open child is refused `open_children`; `partial` is not (PC-4) |
| `attempt.record_usage` | `POST /attempts/{attempt}/record_usage` | actors; produce | | | | 200 attempt answer |
| `review.accept` | `POST /tasks/{task}/review/accept` | admin, relay; produce if not the holder | | | yes | 200 task. Refused `open_children` over an open child (PC-4) |
| `review.request_changes` | `POST /tasks/{task}/review/request_changes` | as above | | | yes | 200 task |
| `actor.hold` | `POST /actors/{actor}/hold` | dispatch, admin | | | | 200 actor |
| `actor.unhold` | `POST /actors/{actor}/unhold` | dispatch, admin | | | | 200 actor |
| `actor.save` | `PUT /actors/{actor}` | admin | | | | 201 new or 200 changed actor |
| `actor.disable` | `POST /actors/{actor}/disable` | admin | | | | 200 actor |
| `lane.save` | `PUT /lanes/{lane}` | admin | | | | 201 new or 200 changed lane |
| `lane.archive` | `POST /lanes/{lane}/archive` | admin | | | | 200 lane |
| `tag.update` | `PATCH /tags/{tag}` | produce | | | | 200 tag |
| `setting.set` | `PUT /settings/{key}` | admin | | | | 200 setting |
| `admin.redact` | `POST /admin/redact` | admin | | | | 200 `{entity, id, field, event_seq}` |
| `credential.issue` | `POST /credentials` | admin | | | | 201 credential with `secret` (once) |
| `credential.revoke` | `POST /credentials/{credential}/revoke` | admin; own | | | | 200 credential |
| `lease.sweep` | none (system only) | | | | | |

Notes on the writes:

- `task.create` takes every field marked P in `02-domain-model.md` section 4, `parent_id` (a UUID,
  not a key) among them, plus `inherit` (a list of the PC-6 field groups to copy from the parent).
  It does not take `ready`, `links` or `attachments`: call `task.ready`, `link.add` and
  `attachment.add` afterwards. `task.create_batch` takes `{items: [...]}` where each item is
  `task.create`'s fields (not `inherit`) plus a `local_name`, `parent` (an id or a key) and
  `links` (`[{kind, to, note}]`); `parent` or a link's `to` may name another item's `local_name`
  as `"@name"`.
- A parent that is closed or deleted takes no open child (PC-7): `task.create`, `task.create_batch`,
  `task.update` and `task.reopen` answer 422 `validation_failed`, its `errors` naming
  `parent_id` with `not_allowed` (in a batch `items/0/parent_id`), its `detail` the parent and the way out.
- `task.tag` and `task.untag` take `{names: [...]}`; an unchanged set is not an error and
  writes no event (E-2).
- `task.move` takes exactly one of `{before: task}`, `{after: task}`, `{top: priority}`,
  `{bottom: priority}`, plus `expected_version`.
- Every write takes an optional `reason` (OP-7); `attempt.release`, `task.block`,
  `task.close`, `task.drop`, `task.delete` and `admin.redact` require it (E-4), and
  `review.request_changes` requires its `note`.
- **R follows the catalogue** (OP-8, RF-01): `on_behalf_of` is accepted only on the rows
  `02-domain-model.md` section 16.2 lists with `relay`, the same set on REST and MCP. When the
  owner asks Conductor to close, drop or reopen a task, Conductor records the owner's words as a
  comment `on_behalf_of` the owner (kind `decision`) and then makes the call in its own name with
  a `reason` that points to that comment, so the audit keeps both who asked and who acted.
- `link.remove` uses `DELETE` because the row really goes (LK-4); a reason, if any, is the
  query parameter `reason`. It is the one route whose reason is not in a body.
- `queue.claim` takes `{lane, include_accepted, task, holder, worker_label, session_ref,
  model, max_bytes, format}` (`max_bytes` and `format` as for the bundle, section 8); `lane` is required unless `task` is given (claim by id, CL-3). The claim answer is
  `{claimed: true, attempt, lease: {expires_at, heartbeat_seconds, late_after_seconds}, bundle,
  notices}`; with `format: "brief"` the answer carries `brief`, the Markdown document of 8.1 as
  a string, in place of `bundle`, and stays JSON (FX-22). With nothing eligible it is 200 `{claimed: false, lane, eligible_count: 0}`: not an
  error (CL-2), and stored for its key like any answer. Its `waiting` counts, by reason, the first
  200 ready tasks of the lane and of `any` only.
- An **attempt answer** is `{attempt, task: {id, key, status, status_reason, version,
  last_event_seq}, lease, notices, revived}`. `lease` is null once the attempt is waiting or
  ended.
- `attempt.finish` takes `{outcome, summary, changed, commits, verified, findings, next,
  result_raw, blocked_on, usage}` (`02-domain-model.md` sections 10.2 and 10.3).
- `task.delete` and `task.restore` are soft delete (owner answer PQ-2): a task is never removed.
  `task.delete` refuses a task that is not closed (`done` or `dropped`) with 409
  `invalid_transition`; it sets `deleted_at` and leaves `status` alone. Redaction (E-7) stays the
  only way content is erased. Both are admin only and, like `admin.redact`, not on MCP.
- `view.save` is `POST /views` (W6-03d, owner 2026-12-15): `{id, expected_version, name, kind,
  query, hidden, reason}`, admin. Without `id` it creates a view and answers 201; with `id` and
  the version read it replaces that view and answers 200. The other `view.*` writes
  (`view.delete`, `view.set_default`, `view.move`) have no route: they are the dashboard's own
  (surface U, `07-dashboard-views.md` section 8). The read `view.list` is on the API.
- `run.report` is `POST /runs` (`02-domain-model.md` section 22): the report's fields and
  `reason`, needing the scope `report` alone. It answers `{verdict, run}`, 201 for the run's first
  report and 200 after. `verdict` is `applied`, `duplicate`, `stale` or `ended`; none is an error,
  and none is to be sent again.
- `actor.save` and `lane.save` are upserts keyed by `handle` and `key`, which never change,
  so `PUT` fits: it replaces the writable fields and leaves out ones default as in the model.

### 6.2 Reads

All need `read` (section 3.2). None writes an event (E-5). Safe to retry; no idempotency key.

| Operation | Method and path | Answer |
|---|---|---|
| `task.get` | `GET /tasks/{task}` | One task, all fields and derived values; `include` adds related rows (7.4). `view=summary`: the summary view of `05-mcp.md` section 6 (P-20, W2-37a); an unknown key's `not_found` names the `closest` keys (W2-37c) |
| `task.list` | `GET /tasks` | A page of tasks (section 7) |
| `task.search` | `GET /tasks/search?q=` | A page of tasks with `match` (which fields matched, a snippet) |
| `task.bundle` | `GET /tasks/{task}/bundle` | The context bundle (section 8); `format=brief` for the Markdown brief (8.1) |
| `task.history` | `GET /tasks/{task}/history` | A page of the task's events in `seq` order |
| `queue.peek` | `GET /queue/peek?lane=` | Per lane: `counts` (ready, waiting, claimed, needs_owner, oldest_ready_age_seconds), the task that would be pulled next, open attempts with lease state. With no `lane`: every lane, empty ones included (C-17) |
| `attempt.get` | `GET /attempts/{attempt}` | One attempt with result, usage, derived `lease_state` and `wall_seconds` |
| `attempt.list` | `GET /attempts` | A page of attempts; filters `task`, `holder`, `claimed_by`, `state`, `outcome`, `lease_state`, `lane` (FX-25) |
| `question.list` | `GET /questions` | A page; default: open questions, oldest first; filters `state`, `task`, `blocking` |
| `comment.list` | `GET /tasks/{task}/comments` | A page, oldest first or with `order=newest` newest first; filters `kind`, `attempt` (written in this attempt of the task), `after` (added later than this time) |
| `attachment.list` | `GET /tasks/{task}/attachments` | A page; filters `role`, `kind`, `removed` |
| `attachment.get` | `GET /attachments/{attachment}` | One attachment's fields |
| `attachment.download` | `GET /attachments/{attachment}/content` | The bytes (section 9) |
| `event.list` | `GET /events?after_seq=` | Events after a `seq` (7.5) |
| `flow.summary` | `GET /flow/summary` | Counts by status and lane, by flag, and the tasks that need attention (`07-dashboard-views.md` defines the numbers) |
| `lane.list` | `GET /lanes` | Every lane, archived ones with `include_archived=true` |
| `tag.list` | `GET /tags` | A page of tags with usage counts |
| `actor.list` | `GET /actors` | Every actor (no credentials) |
| `actor.me` | `GET /actors/me` | The caller (3.3) |
| `credential.list` | `GET /credentials` | admin: all; others: their own. No secrets |
| `run.list` | `GET /runs` | Scheduled runs (`02-domain-model.md` section 22); `source`, `state`, `ended_from`, `ended_before`; adds `as_of`, `last_report_at` and `last_report_age_seconds` |
| `view.list` | `GET /views` | The owner's saved views and the built-in ones (`07-dashboard-views.md` section 8), in menu order, so a caller can link to a view by name |
| `meta.describe` | `GET /meta` | Enums, fields with their rules, limits, settings and their values, the API version |
| `system.health` | `GET /system/health` | `{status, version, sweep_last_run_at, sweep_ok, db_ok}` |

Two routes are not operations and need no token: `GET /openapi.yaml` (the contract, section 12)
and the shell's `/up` outside `/api/v1` (liveness, ADR-001 section 2). Neither returns data
about tasks.

Reserved words: `create_batch`, `search` and `me` are never task references or actor handles;
the router matches them first.

## 7. Reads: filters, sort, paging

### 7.1 Paging

Every list is paged by an opaque cursor (API-11), from day one
(`api-design-and-compatibility`, `fleet-principles-api-design`).

- Request: `limit` (default 50, at most 200) and `cursor` (from the previous page).
- Answer: `{items: [...], next_cursor: "…" | null}`. Null means the last page. No total count
  on task, event or attempt lists: counts come from `flow.summary` and `queue.peek`.
- A cursor is keyset (the sort key of the last item plus its `id`), base64url, and valid only
  with the same filters and sort it was made with; reused with others it is 400
  `invalid_parameter`. It does not expire. Where the cursor is the last row's `id` alone
  (`comment.list`, `attachment.list`, `run.list`), other filters or another order are not noticed:
  the page goes on from that row.
- Lists ordered by the one order (`02-domain-model.md` 13.5) can shift while a client pages, if a
  task is moved or reprioritised meanwhile: an item can be seen twice or missed. A client that
  needs a consistent picture reads `event.list` from the `seq` it started at.

### 7.2 Filters on `task.list`

Unknown parameters and values not allowed below are refused with 400 `invalid_parameter`
naming them: a filter that is silently ignored returns the wrong tasks
(`fleet-principles-api-design`). Repeat a parameter or separate values with commas for "any of".

| Parameter | Matches |
|---|---|
| `status`, `status_group` | Any of the statuses or groups (`backlog`, `queued`, `active`, `waiting`, `closed`) |
| `include_closed` | Default false: closed tasks are left out unless `status` or `status_group` names them |
| `type`, `priority`, `lane`, `project`, `repo`, `area`, `risk`, `resolution`, `reasoning_effort`, `agent_kind` | Any of the values (`reasoning_effort` and `agent_kind`: W2-34b) |
| `tag` | Has every tag named (`tag=a&tag=b`); `any_tag` has at least one |
| `parent` | Children of that task; `parent=none` for top-level tasks |
| `holder` | The open attempt's holder is any of these actors (handles); a handle nobody has matches nothing |
| `deleted` | `exclude` (default): soft-deleted tasks are left out; `include`: live and deleted; `only`: deleted ones. `include` and `only` need `admin` (403 `forbidden` otherwise) |
| `created_by` | Actor handle |
| `flag`, `attention` | Has any of the flags, by code (`02-domain-model.md` section 15); attention `slow` or `stuck` (derived, `02-domain-model.md` section 15) |
| `waiting_on_owner` | `true`: waits on the owner (`02-domain-model.md` section 15); `false`: does not; left out: both |
| `external_ref` | Exact |
| `created_after`, `created_before`, `updated_after`, `closed_after`, `due_before` | Times |
| `view` | `summary` (default) or `full` (7.3) |
| `sort` | 7.3 |

### 7.3 Sort and views

- `sort` takes one of `order` (the one order: priority, ordinal, number; the default),
  `created_at`, `updated_at`, `status_changed_at`, `due_at`, `number`, each with `-` for
  descending. Ties always break by `number`.
- `view=summary` returns, per task: `id`, `key`, `number`, `title`, `type`, `status`,
  `status_reason`, `priority`, `lane`, `tags`, `project`, `repo`, `parent_id`, `holder`,
  `lease_state`, `attention`, `flags`, `open_questions`, `due_at`, `created_at`,
  `status_changed_at`, `age_in_status_seconds`, `version`, `last_event_seq`, `deleted_at` (null
  on a live task, so a list with `deleted=include` shows which rows are deleted; FX-27). `view=full`
  returns the whole task, as `task.get` does without `include`, but no `available_operations`.

### 7.4 Includes on `task.get`

`include` takes any of `comments`, `attachments`, `links`, `attempts`, `questions`,
`children`. Each included list is capped at 50 rows with a `next_cursor` for the list route;
anything else is 400 `invalid_parameter`. History is never included: it has its own route.
As built (ERG-2348): `attempts` is refused until a task builds it; `comments` are the oldest 50,
and `comments_next_cursor`, present only when more follow, is the `cursor` for
`GET /tasks/{task}/comments`; the other lists carry no cursor yet.

Without `include` too, `task.get` answers `available_operations` (section 8), except with
`view=summary`.

`task.get` and `task.history` still return a soft-deleted task, with `deleted_at` set; every
other read (`task.list` by default, `task.search`, `queue.peek`, `flow.summary`) leaves it out.

### 7.5 Events after a seq

`GET /events?after_seq=N` returns events with `seq` greater than N, in `seq` order, paged by
`limit` (the cursor is the last `seq`). Filters: `task`, `action`, `entity`. The answer adds
`high_water_seq`, the highest `seq` the API will currently hand out. The dashboard also reads
`event.list`, in-process and not over HTTP, to resync after a gap or a reconnect, with limit 200
(`06-realtime.md` RT-08).

**No gaps** (API-12). The model gives `seq` inside the transaction, so a later `seq` can commit
before an earlier one (`02-domain-model.md` section 20 point 8). The contract: once
`event.list` has returned `seq` S, no event with a `seq` at or below S will ever appear later.
How the store keeps that is `01-architecture.md`'s choice; two ways that keep it are giving
`seq` from a counter row locked until commit, so commit order is `seq` order, or answering only
up to the highest `seq` below every transaction still open. `06-realtime.md` resyncs through
this route, so a gap here would lose a change for good.

### 7.6 Search

`task.search` takes `q` (required, 2 to 200 characters) and the filters of 7.2 except `deleted`,
`sort`, `view`, `cursor`, `flag` and `attention`: search always leaves soft-deleted tasks out (FX-26). It matches
words in title, description, owner's words, the work contract and comments (questions join in
phase 4); every word must be in the task's fields together or in one comment. The order is
relevance, then the one order. The answer is `{items, truncated}`: one row a hit (`key`, `title`,
`status`, `project`, `lane`, `updated_at`, `score`, `matched_field`, `snippet` of at most 200
characters), under 4,000 characters unless `limit` (1 to 25, default 10) asks for more; a miss is an
empty list (W3-06c). A Producer calls it before filing (P-01). The engine is PostgreSQL full-text
search (01#7.5, W3-06a).

## 8. The context bundle

`GET /tasks/{task}/bundle` returns everything a Consumer needs to do the task, in one read
(`02-domain-model.md` section 16.3). `queue.claim` returns the same object inside its answer.

Sections, in this order, emitted in this order in the JSON object:

| Key | Holds | Cut |
|---|---|---|
| `task` | Identity, owner's words, classification, routing, estimates, the work contract, times, `custom`, `version`, `last_event_seq` | Never |
| `attempt` | The open attempt: `id`, `number`, `lease_expires_at`, `heartbeat_seconds` | Never |
| `parents` | Each ancestor's `key`, `title`, `goal`, nearest first | Never |
| `dependencies` | Each `depends_on` task: `key`, `title`, `status`; for done ones, the result's `summary`, `findings`, `changed`, `commits` | 5th: results trimmed to `summary` |
| `links` | Other links: `kind`, `key`, `title`, `status` | 4th: left out |
| `earlier_attempts` | `number`, `outcome`, `summary`, `findings`, `verified`, `next`, `end_note`, `ended_by` | 3rd: only the latest 3 kept |
| `questions` | With answers, open ones first | Never |
| `comments` | Oldest first | 2nd: the oldest dropped, the latest 20 always kept |
| `attachments` | Role `context`, not removed: fields, and `text` for text files up to 32 KB | 1st: `text` dropped, fields kept |
| `available_operations` | The operations on this task that the caller's capabilities and the task's state allow now; `task.get` answers the same list (ERG-2348) | Never |
| `truncated` | One entry per cut: `{section, omitted, fetch}` where `fetch` is the route that returns the rest | |

- **Budget** (API-13). `max_bytes` (default 262144, from 16384 to 2097152) bounds the encoded
  JSON. When the bundle is larger, sections are cut in the order of the last column until it
  fits; a section marked "Never" is never cut, so a bundle can exceed the budget only by those.
  Every cut is listed in `truncated`, so the reader knows what it did not see and where to get it.
  `05-mcp.md` sets its own default budget for tool output and uses the same cut order.
- **No nulls inside** (API-01's exception): a field with no value and an empty section are left
  out. The schema in `openapi.yaml` marks every bundle field optional.
- `task.bundle` from a caller that is not the attempt's actor returns the same bundle without
  advancing `notified_seq` (only the holder is "told").
- **As built (W3-04, decisions W3-04a to W3-04e).** Phase 3 answers `task`, `parents`,
  `dependencies`, `links` (each with `direction`), `comments` (with `author_handle`),
  `attachments`, `available_operations` and `truncated`; phase 4 adds `questions` (W4-06) and
  `earlier_attempts` (W4-20a, with `changed`, `commits` and `ended_at` too); the open attempt and notices
  come with the claim. A truncated entry's `omitted` is words and its `fetch` a route.

### 8.1 The brief (`format=brief`)

`task.bundle` takes the query parameter `format`: `json` (the default, the object above) or
`brief`. `brief` returns the same bundle rendered as one Markdown document, in the layout of
`08-conductor-integration.md` section 6 and under its rules B-1 to B-5. It is a representation of
`task.bundle`, not a new operation (C-07); `queue.claim` takes `format` too (section 6.1).

- **Media type.** The answer is `text/markdown; charset=utf-8`. The format is chosen by the
  parameter, not by `Accept` (FX-20); an `Accept` that excludes `text/markdown` gets 406. Errors
  are still problem documents.
- **Same budget, same cut order.** `max_bytes` bounds the Markdown's bytes, and sections are cut
  in the order of the table above. The header and the ten contract sections (Owner's words to
  Escalation) are never cut, nor are the other "Never" sections.
- **Cuts are listed at the end** (FX-21), under a last heading `## Left out`, one line per cut:
  the section, what was omitted, and the route that returns the rest (the `truncated` entries,
  as text). No cut, no heading.
- Nulls follow B-2 (the word `none`) in the ten sections; elsewhere an empty section is left out
  (B-3), as in the JSON.

## 9. File bytes

- **Upload** (`attachment.upload`): `POST /tasks/{task}/attachments/upload` with the raw bytes
  as the body (API-14), `Content-Length` required, and the other inputs as query parameters:
  `file_name` (required), `role`, `title`, `description`, `reason`. No multipart:
  one body, one fingerprint for the idempotency key, and `curl --data-binary` is enough. The
  `Content-Type` sent is ignored: Ergon detects the media type from the bytes (section 9 of the
  model). An optional `Repr-Digest: sha-256=:…:` header (RFC 9530) is checked against the bytes
  received; a mismatch is 422 `validation_failed`. Over 25 MB: 413 `limit_exceeded`, refused
  from `Content-Length` before the body is read. Same checksum already on the task (AT-2): 200
  with the existing attachment.
- **Download** (`attachment.download`, AT-3): `GET /attachments/{attachment}/content` streams
  the bytes with `Content-Type` the detected type, `Content-Length`, `ETag` the `sha256`
  (the bytes never change), `X-Content-Type-Options: nosniff`, `Content-Security-Policy:
  default-src 'none'; style-src 'unsafe-inline'; sandbox` and `Cache-Control: private,
  max-age=31536000, immutable`. **Inline** only for
  `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `text/plain` and `application/pdf`;
  every other type, SVG and HTML included, is sent `Content-Disposition: attachment`. A removed
  attachment's bytes stay downloadable by `admin` only; a redacted one is 410 `redacted`.
- Where the bytes are kept (D-36 keeps all state in Postgres in v1) is `01-architecture.md`'s
  choice; nothing here depends on it.

## 10. Errors

Every error is an RFC 9457 problem document (`application/problem+json`), rendered in one place
(API-15):

```json
{
  "type": "urn:ergon:problem:version_conflict",
  "title": "The task changed since the version you sent",
  "status": 409,
  "detail": "ERG-142 is at version 9; you sent 7. Read it again and re-apply your change.",
  "instance": "/api/v1/tasks/ERG-142",
  "code": "version_conflict",
  "request_id": "01JF…",
  "current_version": 9,
  "changed_fields": ["scope", "priority"]
}
```

- `code` is the stable, machine-readable name: the refusal codes of `02-domain-model.md`
  section 16.4, unchanged, plus the API's own (marked API below). `type` is the same code as a
  URN, so it needs no web address in a public repo (D-19). `title` is fixed per code; `detail`
  is a sentence for this case that says what to do next.
- **Validation** errors add `errors: [{field, code, message}]`, one per failing field, where
  `field` is a JSON Pointer into the body (`/items/3/title`) or the query parameter's name.
- Internal detail (stack traces, SQL, storage keys) never appears. Anything not mapped below is
  500 `internal` with only the `request_id`.

| Code | Status | Extra members | Retry? |
|---|---|---|---|
| `validation_failed` | 422 | `errors` | no: fix the input |
| `invalid_parameter` (API) | 400 | `errors` | no |
| `field_not_writable` | 422 | `errors` | no |
| `unauthenticated` (API) | 401 | | no: get a valid token |
| `forbidden` | 403 | `capability` | no |
| `not_found` | 404 | `entity` | no |
| `version_required` (API) | 428 | | no: send `expected_version` |
| `version_conflict` | 409 | `current_version`, `changed_fields` omitted for approval decisions and risky answers | ask again for those decisions, otherwise re-read |
| `idempotency_key_required` (API) | 400 | | no: send a key |
| `idempotency_conflict` | 422 | | no: use a new key for a new call |
| `idempotency_in_progress` (API) | 409 | | yes, same key, after `Retry-After` |
| `invalid_transition` | 409 | `status`, `allowed_operations` | no |
| `not_ready` | 409 | `missing` | after fixing what is missing |
| `not_eligible` | 409 | `not_eligible_because` | later, or another task |
| `task_held` | 409 | `holder`, `attempt`, `lease_expires_at` | with `force`, or later |
| `attempt_ended` | 409 | `outcome`, `ended_by`, `ended_at`, `end_note`, `current_holder` | no: stop work on it |
| `actor_held` | 409 | `held_reason` | after the hold is lifted |
| `evidence_required` | 422 | | after adding `verified` |
| `open_children` | 409 | none yet: `detail` names up to 20 keys (W2-36b) | after closing them, or with `cascade` on `task.drop` |
| `cycle` | 422 | `cycle` (keys in order) | no |
| `duplicate` | 409 | `existing` (id and key, or link id) | no: use the existing row |
| `question_closed` | 409 | `state` | as a revision, or not at all |
| `limit_exceeded` | 422; 413 for a body or file | `limit`, `max` | no |
| `redacted` (API) | 410 | | no |
| `unsupported_media_type` (API) | 415 | | no |
| `not_acceptable` (API) | 406 | | no |
| `method_not_allowed` (API) | 405 | | no |
| `rate_limited` (API) | 429 | | yes, after `Retry-After` |
| `internal` (API) | 500 | | yes, same key |
| `unavailable` (API) | 503 | | yes, same key, after `Retry-After` |

**Telling "down" from "refused"** (C-15 criterion 4): a 4xx is Ergon's answer and is final for
that idempotency key (except 409 `idempotency_in_progress` and 429); a 5xx, a timeout or no
connection means the call may or may not have happened, and the client retries with the **same**
key until it gets an answer. That rule is what lets `08-conductor-integration.md` define
behaviour while Ergon is unreachable.

## 11. Limits and rate limits

- **Field and count limits** are `02-domain-model.md` section 18; `GET /meta` returns them.
- **Body size** (API-16): 2 MiB for a JSON body, 8 MiB for `task.create_batch`, 25 MB for an
  upload. Larger: 413 `limit_exceeded`, refused from `Content-Length` where it is sent.
- **Rate limits** are per actor, never per token, so minting tokens does not multiply them
  (`fleet-principles-api-design`): 600 requests a minute for reads, 300 for writes, 30 for
  uploads (provisional; one owner and a handful of agents use a small share of that). Every answer
  carries `RateLimit-Policy` and `RateLimit` headers as in the IETF draft *RateLimit header
  fields for HTTP* (draft-ietf-httpapi-ratelimit-headers, read 2026-12-11); a 429 carries
  `Retry-After`. Unauthenticated calls are limited per client address at 60 a minute, so a bad
  token cannot be tried at speed.
- **Time limits**: a request that runs over 30 seconds is ended with 503 `unavailable` and
  rolled back (OP-3). No operation should come near it; uploads get 120 seconds.

## 12. Versions and the contract file

- **Path version** (API-17): `/api/v1`. Within v1, changes are additive only: new routes, new
  optional request fields, new response fields, new enum values, new error codes. A client must
  ignore response fields it does not know. Until Ergon 1.0 a breaking change may still land in
  v1, but only with a `feat!` commit and a changelog entry that says what a client must do
  (DOD-R-2). From 1.0 on, a breaking change is `/api/v2` served beside v1, with v1 announced
  deprecated (`Deprecation` and `Sunset` headers) for at least one minor release before it goes.
- **The contract file.** `openapi.yaml` (OpenAPI 3.1) is checked in at `docs/openapi.yaml` in
  the repo and served at `GET /api/v1/openapi.yaml`. In build phase 2 it becomes the source of
  truth: route handlers are tested against it (TS-5), the generated `openapi.yaml` is diffed (G8), Redocly
  lints it (A3) and oasdiff fails a breaking change that has no `feat!` (D6). Whether the file
  is written by hand and the code checked against it, or generated from the code, is
  `01-architecture.md`'s choice; either way CI fails on drift.
- **operationId** is the catalogue name and never changes; a renamed operation is a new one.
- **Parity check** (TS-6, DOD-S-12): a test lists `operationId`s from `openapi.yaml`, MCP tool
  names from `05-mcp.md`'s mapping and the catalogue from the core's registry, and fails on any
  difference not listed as intended: `lease.sweep` has no route (section 6), the `view.*` writes
  have no route (surface U only, section 6.1), and `GET /openapi.yaml` carries
  `x-ergon-not-an-operation`. Every operation in `openapi.yaml` also carries
  `x-ergon-capability`, the capabilities section 6 names (any one of them allows the call), so the
  check covers who may call it. Where the row names a role on the row itself (the comment's author,
  who added the attachment, the question's asker, the attempt's actors, a credential's own actor),
  that role is listed apart in `x-ergon-row-role`: it is checked against the row, never against
  token scopes, and an operation whose only rule is a role has an empty `x-ergon-capability`
  (RF-04). Values: `author`, `adder`, `asker`, `attempt_actors`, `own`.

## 13. Not in v1

- **Access from outside the LAN** (D-16). Reaching Ergon from claude.ai or a phone needs a public
  route and OAuth 2.1 on the MCP server (the MCP authorization spec). The API leaves room: tokens
  are already per actor and scoped, and an OAuth access token can map to an actor and scopes the
  same way, so adding it changes the guard, not the routes.
- Webhooks out of Ergon, bulk export, conditional `GET` (`ETag`/`If-None-Match`) on JSON
  resources, field selection beyond `view`. (The Markdown rendering of the bundle is now in v1:
  `format=brief`, section 8.1.)

## 14. Notes for the other docs

1. **`05-mcp.md`** uses the same tokens and scopes (section 3), the same idempotency store and
   rules (section 4), the same `expected_version` and `force` fields, the same bundle cut order
   with its own budget, and the error `code`s of section 10 unchanged.
2. **`01-architecture.md`** chooses: how `seq` is kept gap-free for readers (7.5), the search
   engine (7.6), where bytes live (9), whether `openapi.yaml` is hand-written or generated (12),
   where credentials and idempotency records are stored and pruned, and how the shell mounts the
   REST handlers.
3. **`06-realtime.md`** resyncs through `event.list` and relies on its no-gap rule.
4. **`07-dashboard-views.md`** owns the numbers behind `flow.summary`; the dashboard does not use
   this API.
5. **`08-conductor-integration.md`** builds on the retry rule of section 10 and on the claim and
   attempt answers of section 6.
6. **The catalogue** has no `question.get` or `comment.get`; a client reaches one question or
   comment through `question.list`, `comment.list` or `task.get` with `include`. If a story
   needs a direct read, it is added to all three surfaces (DOR-5).
7. **Stories for T16.** C-14 asks for "every write to carry the version"; here it is required on
   the three operations of OP-5 only (section 5). C-15's "request key" is the `Idempotency-Key`.
   C-16 criterion 2 (a new session is a new identity) is met by `Ergon-Session-Ref` on one actor,
   not by a new actor per session. New system stories: tokens and scopes (section 3), the error
   format (10), rate limits (11) and the contract file (12).
