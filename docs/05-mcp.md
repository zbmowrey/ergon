# MCP surface — Ergon

Doc 5 of the Ergon doc set. Written 2026-12-11 by task T09 (`ergon-mcp-surface`). State: draft for
the owner's approval. Decisions made here are MCP-01 to MCP-17 in `decisions.md`; they are worker
defaults, reversible until this doc is approved.

This doc is the MCP projection of the operations catalogue (`02-domain-model.md` section 16, D-03).
It adds no behaviour of its own: every tool is one catalogue operation, every write is checked by
the core exactly as over REST, and every change writes the same audit event with `surface` `mcp`.
The REST projection is `04-api.md` (T08, written in parallel); section 14 is the parity table
between the two.

Contents: 1 sources · 2 decisions at a glance · 3 transport · 4 authentication and identity ·
5 conventions for every tool · 6 shapes · 7 write tools · 8 read tools · 9 output size rules ·
10 files over MCP · 11 resources · 12 prompts · 13 errors · 14 parity with the API · 15 client
setup · 16 versioning and the contract lock · 17 tests and observability · 18 not verified ·
19 notes for other docs · sources.

## 1. Sources and what was checked

- The MCP Go SDK `github.com/modelcontextprotocol/go-sdk` **v1.9.1** (pinned, D-26), read from its
  module source on 2026-12-11: `mcp/streamable.go`, `mcp/shared.go`, `mcp/server.go`,
  `mcp/tool.go`, `mcp/protocol.go`, `auth/auth.go`, `docs/protocol.md`, `docs/server.md`. Facts
  below that say "SDK" come from there.
- The current MCP protocol revision is **2026-07-28**; the SDK's newest known version, and the
  version its client asks for first. The SDK also serves 2025-11-25, 2025-06-18, 2025-03-26 and
  2024-11-05 (`mcp/shared.go`).
- `adr/ADR-001-stack.md` section 4 (mounting the handler on Laravel Go) and section 12 (the seam).
- The maintainers' own earlier measurements (internal notes, not published): what tool schemas
  cost an agent, that an agent offered both a shell and tools used the shell, and the practice of
  sizing a listing to the answer (one answer, five rows).
- The spec text itself (modelcontextprotocol.io) was **not** re-read for this doc; where a rule
  below rests on the spec it is the SDK's reading of it, with the SEP number the SDK cites.

## 2. Decisions at a glance

| Id | Decision |
|---|---|
| MCP-01 | Streamable HTTP, stateless, POST only, JSON responses, at `/mcp` |
| MCP-02 | Serve protocol versions 2026-07-28 and 2025-11-25 only |
| MCP-03 | One tool per catalogue operation that section 16.2 marks M, plus every read (except `credential.list`, `view.list` and `run.list`, section 7.5); no other tools |
| MCP-04 | Tool name = operation name with `.` replaced by `_` (`task.create` is `task_create`) |
| MCP-05 | `tools/list` shows a caller only the tools its capabilities allow |
| MCP-06 | Schemas come from the core's operation descriptors; tools are registered with the low-level `Server.AddTool` and validated by the core's validator |
| MCP-07 | One rendering per result: `structuredContent` JSON, and the same JSON, compact, as the one text block |
| MCP-08 | MCP output leaves out null fields; an empty list stays an empty list |
| MCP-09 | Every refusal of section 16.4 is a tool error (`isError: true`) carrying the code; protocol errors only for protocol faults |
| MCP-10 | Output budgets per tool (section 9); lists default to 20 rows, search to 5; the bundle defaults to 64 KB and may be raised to 200 KB |
| MCP-11 | The bundle uses REST's cut order and never-cut parts (`04-api.md` section 8, API-13); only the default budget differs |
| MCP-12 | Bearer tokens, the same as REST; our own guard, not OAuth, in v1 |
| MCP-13 | Session context (A-2) comes from optional HTTP headers set in the client's config, or from tool arguments where the catalogue names them |
| MCP-14 | Files over MCP: text up to 256 KB and base64 up to 1 MB per call; anything larger goes through REST |
| MCP-15 | A few resource templates and five prompts (four, plus `brief` by FX-24), as conveniences over the read tools; no subscriptions in v1 |
| MCP-16 | Owner administration (lanes, actors, settings, redaction, tag styling, soft delete and restore, credentials) is not on MCP |
| MCP-17 | `idempotency_key` required on every write and `expected_version` where OP-5 applies, as on REST |

## 3. Transport

- **MCP-01 Streamable HTTP in stateless mode.** One endpoint, `/mcp`, answering `POST` only.
  Built with `mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{Stateless: true,
  JSONResponse: true})`. Stateless means no `Mcp-Session-Id`, no handshake state kept between
  requests, and `GET` and `DELETE` answer 405 (SDK). JSON responses (not an SSE stream) because
  Ergon never sends a request or a progress notice back to the client: every tool call finishes in
  its own request (section 5.9). Why stateless: the SDK accepts protocol 2026-07-28 **only** on a
  stateless handler (`docs/protocol.md`, "Stateless Mode"); any copy of the pod can answer any
  request; and there is nothing to lose when the pod restarts (D-35 runs one replica with
  `Recreate`).
- **MCP-02 Versions.** `ServerOptions.SupportedProtocolVersions` is `["2026-07-28", "2025-11-25"]`.
  A 2026-07-28 client sends no `initialize`: each request carries its protocol version and client
  capabilities in `_meta` (SEP-2575), mirrored in the `Mcp-Protocol-Version`, `Mcp-Method` and
  `Mcp-Name` headers (SEP-2243; a mismatch is refused with -32020). The SDK answers
  `server/discover` by itself. A 2025-11-25 client does the legacy `initialize`, which the
  stateless handler answers with a throw-away session per request. Older versions are refused, so
  that every client we test is one we serve. Which version Claude Code speaks today was not
  checked (section 18); 2025-11-25 is kept for it.
- **Mounting** (ADR-001 section 4): the handler goes on a `Bare` route with
  `route.Handle("POST /mcp", h)`, so Laravel Go adds no session, CSRF or body parsing. The `mcp`
  package builds the handler and imports nothing from the framework (D-21, D1 role map in
  `09-repo-guard-rails.md`); the shell only mounts it.
- **Wrapping middleware, outermost first:** request id and logging; the bearer guard (section 4);
  `http.CrossOriginProtection` (a browser page must not be able to call `/mcp`); the SDK handler.
- **Localhost protection.** The SDK, by default, refuses with 403 a request that arrives on a
  loopback address with a non-loopback `Host` (DNS-rebinding protection). In the deployed pod the
  TLS proxy forwards to the app over loopback with the public host name, so every real request
  would be refused. Set `DisableLocalhostProtection: true` and rely on the host check the app
  already applies to every route (TrustHosts, ADR-001 section 2) plus the bearer guard. The build
  phase 1 risk check (ADR-001 section 13, item 3) must make its MCP call **through** the TLS
  proxy so that this is proven, not assumed.
- **Limits:** `MaxRequestBodyBytes` stays at the SDK default, 4 MiB (413 above it). A tool call
  has a 10 s server deadline (provisional), counted from the request's arrival, on every protocol
  version. The HTTP request outlives it by 5 s, so that the call is answered `unavailable` (section
  13): the SDK writes nothing once the request's own context has ended.
  `PropagateRequestCancellation: true`, so a client of 2026-07-28 that gives up cancels the work. A cancelled write rolls back whole (OP-3); the client cannot tell
  whether it landed, which is why writes carry an idempotency key (section 5.5).
- Pagination of `tools/list` itself: the SDK pages at 1,000 items; Ergon's set is far below that,
  so `tools/list` is one page.

## 4. Authentication and identity

- **MCP-12 Bearer tokens.** A client sends `Authorization: Bearer <token>` on every request. The
  token is the same kind REST uses, issued, scoped, hashed and revoked as `04-api.md` says. The
  guard is the one in the plain-Go `transport` package that REST shares (`01-architecture.md`
  AR-02, AR-04), not one in the `mcp` package. It calls the core's token verifier, turns the token into its actor and
  scopes, and puts them in the request context. No token, an unknown, revoked or expired token,
  or a disabled actor: HTTP 401 with `WWW-Authenticate: Bearer`, before any MCP processing. The
  SDK's `auth.RequireBearerToken` would also work, since every token expires (API-05), but it only
  checks the token; our guard has to resolve the actor and its capabilities anyway. A later move
  to it is a change in `transport` only, and moves REST with it.
- **No OAuth in v1.** MCP authorization is optional for HTTP servers, and Ergon is LAN-only (D-16).
  OAuth (with the protected-resource metadata that `RequireBearerTokenOptions.ResourceMetadataURL`
  points to) is what reach from claude.ai would need (Q4); it would sit in the same guard.
- **Capabilities and scopes.** A call is made by exactly one actor (A-1). Each tool needs the
  capability its operation names in section 16.2 or 16.3; the token's scopes narrow the actor's
  capabilities (the mapping is `04-api.md`'s). A call to a tool the caller may not use is refused
  with `forbidden` (section 13), even if the client skipped `tools/list`.
- **MCP-05 Tools filtered by capability.** `tools/list` holds only the tools the caller's
  capabilities allow: its actor's, narrowed by its token's scopes, as `actor.me` reports them.
  As built (MCP-05a): one server holds every tool, and a middleware filters the `tools/list`
  answer by `ops.Entry.Allows` and marks it `cacheScope: private`; so a tool left out of the
  list still answers `forbidden` when called, never "unknown tool". A worker token with `read` and `consume` sees 35 tools
  instead of 57, about 40% less to carry (section 9.1). Rules that depend on the
  row (the comment's author, the attempt's actors) are checked at call time, so a tool can be
  listed and still refuse.
- **MCP-13 Session context (A-2).** The caller may state where it runs in two optional HTTP
  headers, set once in its MCP client config: `Ergon-Worker-Label` and `Ergon-Session-Ref` (at
  most 100 characters each, as `04-api.md` section 2). Where the catalogue names them as inputs (`queue.claim`,
  `attempt.start`) a tool argument wins over the header. They are recorded as stated and never
  decide access.
- **Speaking for the owner (A-3).** Tools whose operation lists `relay` accept
  `on_behalf_of: "owner"` (the owner's handle). It is **required** when the caller has `relay` but
  not `admin`, so a relayed answer or approval is never recorded in the agent's own name.

## 5. Conventions for every tool

### 5.1 Names and descriptions
- **MCP-04** A tool's name is its operation's name with the dot replaced by an underscore:
  `task.create` is `task_create`, `attempt.record_usage` is `attempt_record_usage`. The mapping is
  mechanical both ways, so the audit event's `action` (OP-1) names the tool that caused it. Why
  not keep the dot: the SDK and the MCP spec allow it, but the Claude API's tool names allow only
  letters, digits, `_` and `-` (not re-checked for this doc), and an MCP client that passes tool
  names to a model would have to rewrite them.
- Every tool has a `title` and a description of at most 300 characters: what it does, when to use
  it, and the rule ids that govern it. Each input property has a description of at most 120
  characters. Enums are listed inline in the schema. No examples in schemas (they cost tokens on
  every request and go stale; `meta_describe` has them).
- **MCP-03** One tool per operation; no tool that is not an operation, and no generic "call any
  operation" tool. Parity (section 14) and the audit trail stay one-to-one.

### 5.2 Task references
Every argument that names a task is called `task` (or `parent`, `before`, `after`, `other_task`,
`depends_on` where the operation needs two) and accepts the task's `id` or its `key` (OP-2).
Every other entity is named by its uuid (`attempt`, `question`, `comment`, `attachment`,
`link`); actors and lanes by handle and key.

### 5.3 Arguments every write accepts

| Argument | Type | Use |
|---|---|---|
| **`idempotency_key`** | string, at most 200; **required on every write** | OP-4, with REST's rules (`04-api.md` section 4, API-07, API-08): one key space per actor shared by both surfaces, kept 24 h. Same key and same arguments: the first answer comes back and nothing is done twice. Same key, different arguments: `idempotency_conflict`. Same key while the first call still runs: `idempotency_in_progress` |
| `reason` | string, at most 500 | OP-7, the event's "why". Required where section 16.2 says so; the schema marks it required there |

These are listed once here and left out of the tables in section 7. Where an operation takes
`force` (F-1), `expected_version` (OP-5), `on_behalf_of` (A-3), the table says so.

### 5.4 Versions
For `task_decide_approval` and risky `question_answer` calls, send the task version shown to
the owner as `expected_version`. If it changed, show the new brief and ask for a new decision.
Never retry an old decision with a newer version.

`expected_version` is also **required** on `task_update`, `task_move` and `comment_edit`, as on REST
(API-09 settles DM-13 the same way for both surfaces). Every write and every `task_get` returns
the current `version`, so an agent that just filed or read a task already has it. A missing value
is refused by the schema (`validation_failed`).

### 5.5 Idempotency in practice
A 2026-07-28 client whose response stream breaks must re-send the call as a new request (the SDK,
citing SEP-2575), and a cancelled call may or may not have committed (section 3). That is why the key is
required on every write: a retry with the same key is always safe. The agent makes a fresh key for
each new intent and reuses it only to retry that intent. A 5xx-style failure (`internal`,
`unavailable`) is not stored against the key, so the retry runs afresh (API-08).

### 5.6 Results
- **MCP-07 One rendering.** A successful call returns `structuredContent`, a JSON object valid
  against the tool's `outputSchema`, and one text block holding the same JSON, compact (no
  indentation). The spec asks for the text copy for older clients; there is no second, "friendly"
  rendering, because a client that shows the model both would pay twice.
- **MCP-08 Nulls are left out.** A field whose value is null is omitted from MCP output; the
  output schemas mark every nullable field optional. An empty list is sent as `[]`, so "reported
  none" and "not reported" stay different (section 10.2 of the domain model). REST may send nulls;
  the values are the same.
- **What a write returns** (OP-9): the shape named in its row, which always includes `task`, a
  TaskRef (section 6) with the new `version` and `last_event_seq`, so the caller need not read
  again. `actor_hold` and `actor_unhold` act on no task and return the actor; `task_create_batch`
  returns a TaskRef for each item. The attempt tools also return `notices`. No write returns
  `available_operations` itself: it comes with `task_get` (view `full`) and in the bundle
  (`task_bundle`, `queue_claim`).
- **`available_operations`** (section 15 of the domain model) is given as **tool names** on MCP:
  what this caller may call on this task now, by its capabilities and the task's state. An agent
  does not need the state machine to know its next step. What the state does not tell (the ready
  rule, who holds the task, open children) is still refused by the call (ERG-2348).
- **`notices`** (CL-6): what others did to the task since the holder was last told, at most 50, as
  Notice shapes. Returned by every attempt tool and by `queue_claim` (empty on a new claim);
  `task_bundle` and `task_get` carry none.

### 5.7 Annotations
Every tool sets `openWorldHint: false` (Ergon's world is closed). Reads set `readOnlyHint: true`.
Writes set `destructiveHint` true or false as the tables say: false where the write only adds
(a comment, a tag, a link, an attachment, a question, usage), true where it changes
or ends something. `idempotentHint: true` only where repeating the same arguments changes nothing
even without a key: `task_tag`, `task_untag`, `task_update`, `task_move`, `comment_edit`,
`attachment_upload`, `attachment_update`, `attachment_remove`, `actor_hold`, `actor_unhold`. A test
holds the tables' Hint column and the published hints together.
Hints are advice to clients; the core enforces every rule regardless.

### 5.8 Times and numbers
Times are RFC 3339 in UTC, as stored. Durations derived on read (`age_in_status`, `wall_seconds`)
are whole seconds. Sizes are bytes.

### 5.9 No waiting
Every call returns as soon as its operation is done. `queue_claim` with nothing eligible answers
`{claimed: false}` at once (CL-2); there is no long poll and no server push over MCP. An agent
that wants to know when something changes polls a read, or relies on the notices its attempt
calls already return. Live updates are the dashboard's (`06-realtime.md`).

### 5.10 Server instructions
The server's `instructions` (sent with `server/discover` and `initialize`) are at most 1,500
characters and say, in this order: search before filing (`task_search`); keep the owner's words
verbatim in `owner_words`; a worker claims with `queue_claim`, reads the returned bundle, calls
`attempt_heartbeat` at the interval the claim gives, and ends with `attempt_finish` or
`question_ask`; never edit the contract of a task you hold; make a fresh `idempotency_key` for each
write and reuse it only to retry; follow `available_operations`.

## 6. Shapes

Output shapes, named once and used by the tool tables. Field names and enums are the domain
model's; nulls are left out (MCP-08). The JSON Schemas are generated from the core (MCP-06); this
section is what they must say.

| Shape | Fields |
|---|---|
| **TaskRef** | `id`, `key`, `status`, `version`, `last_event_seq` |
| **TaskRow** | TaskRef + `title`, `type`, `priority`, `lane`, `attention`, `age_in_status`, `holder` (handle, if claimed), `parent` (key), `due_at`, `open_questions`. About 250 bytes |
| **TaskSummary** | TaskRow + `status_reason`, `status_note`, `blocked_on`, the last 3 comments (each `kind`, `author`, `created_at`, the first 200 characters of `body`), `url` (the detail pane). At most 1,500 characters (P-20). As built in phase 2: W2-37a |
| **TaskFull** | Every field of the domain model's section 4 that is set; `flags` and `attention` of its section 15; from `task_get` on a parent, `child_counts` (W3-08a) and `closable`; and the lists asked for with `include` (as built: `comments`, with `comments_next_cursor` when more follow, `attachments`, `links`, `questions`, `children`); and from `task_get`, `available_operations` (ERG-2348). The section's other derived values are not built here (ERG-2356) |
| **AttemptAnswer** | `attempt` (AttemptView), `task` (TaskRef and `status_reason`), `lease` (`{expires_at, heartbeat_seconds, late_after_seconds}`, null once the attempt has none), `notices` (Notices, `[]` when there are none), `revived` (bool: the call revived an expired attempt, CL-10) |
| **AttemptView** | `id`, `number`, `state`, `outcome`, `holder`, `claimed_by`, `lane`, `worker_label`, `session_ref`, `model`, `claimed_at`, `started_at`, `lease_expires_at`, `lease_state`, `heartbeat_seconds`, `last_heartbeat_at`, `progress_note`, `nudge_count`; once ended: `ended_at`, `ended_by`, `end_note`, the result fields (domain model 10.2) and usage (10.3) |
| **Comment** | The fields of the domain model's section 8 |
| **Attachment** | The fields of section 9 except `storage_key` |
| **Link** | `id`, `kind`, `from` and `to` (each key, title, status), `note` |
| **Question** | The fields of section 11 |
| **Event** | The fields of section 12; each `before` and `after` value over 200 characters is cut, with `cut: true`, unless `full_values` was asked for |
| **Notice** | `seq`, `occurred_at`, `actor`, `on_behalf_of`, `action` (tool name), `fields` (names only), `summary` (one sentence) |
| **Bundle** | The parts of section 16.3 except the open attempt and notices (they come with the claim), as `task` (TaskFull without `include`), `parents`, `dependencies`, `links`, `earlier_attempts`, `comments`, `attachments` (role `context`), `questions` and `available_operations`; plus `truncated`; null fields and empty sections left out |
| **Truncation** | `section` (or field), `omitted` (what was left out, as a count or bytes), `fetch` (the tool and arguments that return it whole); the same entry as REST's `truncated` (`04-api.md` section 8) |
| **Page** | `items`, `next_cursor` (absent on the last page), `truncated` (true when the byte budget, not the limit, ended the page) |
| **ToolError** | `code` (section 16.4 of the domain model), `message`, `rule` (the rule id, such as `CL-9`), `fields` (for validation), `details` (what the code carries: the holder and lease expiry for `task_held`, the allowed operations for `invalid_transition` as tool names, the current version and changed fields for `version_conflict`, and so on), `retryable` |

## 7. Write tools

Columns: **Tool**; **Who** (capability, or the role in the row, as in section 16.2); **Hint**
(A: adds, `destructiveHint: false`; D: changes or ends something, `destructiveHint: true`; I:
`idempotentHint: true`); **Input** beyond the common arguments of 5.3, required ones in bold;
**Returns**. Every rule the operation follows is the domain model's; the rule ids are there.

### 7.1 Filing and enrichment (Producer)

| Tool | Who | Hint | Input | Returns |
|---|---|---|---|---|
| `task_create` | produce | A | **`title`**; any field the domain model marks P (sections 4.1 to 4.7, 4.9, 4.10: `description`, `type`, `external_ref`, `owner_words`, `source_kind`, `source_ref`, `source_url`, `tags`, `project`, `repo`, `area`, `priority`, `status_note`, `blocked_on`, the estimates, the routing fields, the nine contract fields, `due_at`, `not_before`, `custom`); `parent_id` (the parent's `id`, a UUID: a key such as `ERG-12` is refused `wrong_type`; a closed or deleted parent is refused `validation_failed`, PC-7); `inherit` (list of `classification`, `tags`, `lane`, `contract`; PC-6). Links and attachments are not taken here: add them afterwards with `link_add` and `attachment_add` | `task` (TaskRef), `url` (the task's detail pane) |
| `task_create_batch` | produce | A | **`items`**: 1 to 50 items, each the input of `task_create` (but not `inherit`) plus **`local_name`**, `parent` and `links` (`[{kind, to, note}]`); `parent` and a link's `to` may name another item as `@name` (W3-07a) | `created`: list of `{local_name, task: TaskRef}` in input order. All or none |
| `task_update` | produce; relay with `on_behalf_of` for `owner_words` once set and for a move into a guarded lane (LN-3) | D I | **`task`**; any field marked P, null to clear (OP-6); **`expected_version`**; `on_behalf_of` | `task`, `changed` (field names), `approval_cleared` (bool, AP-3) |
| `task_tag` | produce | A I | **`task`**, **`tags`** (1 to 30 names) | `task`, `tags` (the whole set after) |
| `task_untag` | produce | D I | **`task`**, **`tags`** | `task`, `tags` |
| `task_move` | produce | D I | **`task`**; exactly one of `before` (task), `after` (task), `top` (priority), `bottom` (priority); **`expected_version`** | `task`, `priority` (OR-2 may change it) |
| `link_add` | produce | A | **`from`**, **`to`** (tasks), **`kind`**, `note` | `link` (Link), `task` (the `from` task) |
| `link_remove` | produce | D | **`link`** | `task` |
| `comment_add` | produce, consume; relay with `on_behalf_of` | A | **`task`**, **`body`**, `kind` (default `note`), `reply_to`, `on_behalf_of` (Ergon finds the attempt itself) | `comment`, `task` |
| `comment_edit` | the author | D I | **`comment`**, **`body`**, **`expected_version`** (the comment's), `on_behalf_of` | `comment`, `task` |
| `attachment_add` | produce, consume | A | **`task`**, **`kind`** (any but `file`), the fields that kind needs (domain model section 9: `url`, `repo`, `ref`, `path`, `external_system`, `external_id`), `role`, `title`, `description`, `locator` | `attachment`, `task` |
| `attachment_upload` | produce, consume | A I | **`task`**, **`file_name`**, exactly one of **`text`** or **`content_base64`** (section 10), `role`, `title`, `description` | `attachment`, `task`, `deduplicated` (AT-2) |
| `attachment_update` | who added it; produce | D I | **`attachment`**, `title`, `description`, `role` | `attachment`, `task` |
| `attachment_remove` | who added it; produce | D I | **`attachment`** | `attachment`, `task` |

### 7.2 Status (Producer)

| Tool | Who | Hint | Input | Returns |
|---|---|---|---|---|
| `task_ready` | produce | D | **`task`** | `task`. Status `needs_owner` when approval is pending (T-03); `not_ready` lists what is missing |
| `task_unready` | produce | D | **`task`**, `force` | `task` |
| `task_block` | produce | D | **`task`**, **`reason`**, `reason_code` (`manual` or `no_response`), `blocked_on`, `force` | `task` |
| `task_unblock` | produce | D | **`task`** | `task` (to `ready` or `inbox`, T-21) |
| `task_close` | produce | D | **`task`**, **`reason`**, `force` | `task` |
| `task_drop` | produce | D | **`task`**, **`resolution`** (`wont_do`, `duplicate`, `superseded`, `obsolete`), **`reason`**, `other_task` (required for `duplicate` and `superseded`), `force`, `cascade`. A task with open children is refused `open_children` unless `cascade` is true, which drops every open task below it too, all or none; a held one refuses the call `task_held`, with `force` or without (PC-4) | `task`; with `cascade`, `dropped_children` (TaskRefs, deepest first) |
| `task_reopen` | produce | D | **`task`**, `ready` | `task` |

### 7.3 Questions, approval and review

| Tool | Who | Hint | Input | Returns |
|---|---|---|---|---|
| `question_ask` | produce; the attempt's actors | A | **`task`**, **`body`**, `options` (up to 8 `{key, label, detail}`), `recommendation`, `blocking` (default true), `risky` (default false; an approval is risky anyway, 02#11.1), `attempt` | `question` (`{id, key, state, answer_revision}`; `question_list` reads the rest), `task`. A blocking question stops the lease (CL-7) |
| `question_answer` | admin; relay with `on_behalf_of`; a risky question: no token with the owner's passkey on (02#11.1) | D | **`question`**, `expected_version` (task version shown to the owner, required if risky), **`answer`** (the owner's words, verbatim), `chosen_option`, `revision` (bool, Q-6), `on_behalf_of` | `question` (as `question_ask`), `task` |
| `question_withdraw` | the asker; produce | D | **`question`**, **`note`** | `question` (as `question_ask`), `task` |
| `task_decide_approval` | admin; relay with `on_behalf_of`; no token with the owner's passkey on (02#11.1) | D | **`task`**, **`expected_version`** (task version shown to the owner), **`decision`** (`approved` or `declined`), `note` (the owner's words), `on_behalf_of` | `task` |
| `review_accept` | admin; relay with `on_behalf_of`; produce if not the holder | D | **`task`**, `note`, `on_behalf_of`. Refused `open_children` over an open child (PC-4) | `task` |
| `review_request_changes` | as `review_accept` | D | **`task`**, **`note`**, `on_behalf_of` | `task` |

### 7.4 Queue and attempts (Consumer)

| Tool | Who | Hint | Input | Returns |
|---|---|---|---|---|
| `queue_claim` | consume; dispatch to name another `holder` | D | `lane` (required unless `task` is given, CL-3), `include_accepted` (LN-2), `task` (claim this one, CL-3), `holder`, `worker_label`, `session_ref`, `model`, `max_bytes` and `format` (as `task_bundle`) | Nothing eligible: `{claimed: false, eligible_count: 0, waiting}` (not an error; `waiting` counts the ready tasks that cannot be claimed yet, by why, among the first 200 ready tasks only). Else `claimed: true`, `accepted` (bool), `attempt`, `task`, `lease` and `notices` as in AttemptAnswer, and `bundle` (Bundle), or with `format: "brief"` `brief` (the Markdown brief, a string) in its place (FX-22) |
| `attempt_start` | the attempt's actors | D | **`attempt`**, `worker_label`, `session_ref`, `model` | AttemptAnswer |
| `attempt_heartbeat` | the attempt's actors | D | **`attempt`**, `progress_note` | AttemptAnswer |
| `attempt_nudge` | dispatch | A | **`attempt`**, **`kind`** (`probe` or `nudge`), `note` | AttemptAnswer |
| `attempt_release` | the attempt's actors; produce with `force` | D | **`attempt`**, **`reason`**, `force` | AttemptAnswer |
| `attempt_finish` | the attempt's actors | D | **`attempt`**, **`outcome`** (`done`, `partial`, `blocked`, `failed`), **`summary`**, `changed`, `commits`, `verified` (required for `done` when the task has `verification`, R-2; `done` over an open child is refused `open_children`, `partial` is not, PC-4), `findings`, `next`, `result_raw`, `blocked_on` (usage is not taken here: record it with `attempt_record_usage`, W4-04f) | AttemptAnswer, its `attempt` with the result fields |
| `attempt_record_usage` | the attempt's actors; produce | A | **`attempt`**, any usage field of 10.3 | AttemptAnswer, its `attempt` with the usage fields and, once finished, the result fields |

### 7.5 Holds (dispatcher)

| Tool | Who | Hint | Input | Returns |
|---|---|---|---|---|
| `actor_hold` | dispatch, admin | D I | **`actor`** (handle), **`reason`** | The actor's fields themselves, not under `actor`: `id`, `handle`, `display_name`, `kind`, `agent_kind`, `capabilities`, `is_owner`, `created_at`, `disabled_at`, `last_seen_at`, `held_at`, `held_by`, `held_reason` |
| `actor_unhold` | dispatch, admin | D I | **`actor`** | as `actor_hold` |

**MCP-16** `lane.save`, `lane.archive`, `tag.update`, `actor.save`, `actor.disable`, `setting.set`
and `admin.redact` are not MCP tools, as section 16.2 allows (surfaces A U). Nor are the soft
delete writes `task.delete` and `task.restore` (owner answer PQ-2; A U only, like `admin.redact`). They are the owner's
own administration; an agent token that could redact or change settings would widen what a leaked
token can do, for no workflow that needs it. `credential.*` and `view.*` are not on MCP either
(`04-api.md` section 3.1, `07-dashboard-views.md` section 8), the reads `credential.list` and
`view.list` included: credentials are the owner's administration, and saved views are the
dashboard's (`view.list` is on REST so a caller can link to a view by name). `run.*` is not either
(`02-domain-model.md` section 22).

## 8. Read tools

All need `read`; all carry `readOnlyHint: true`. Default and maximum sizes are in section 9.

| Tool | Input | Returns |
|---|---|---|
| `task_get` | **`task`**; `view` (`summary`, or `full`, the default: W2-37a); `include` (with `full`; as built: any of `comments`, `attachments`, `links`, `questions`, `children`, the first 50 of each, comments within 32 KB as in `comment_list`; the output schema names each question as an object, as a `question_list` row, to keep within the budget of section 9.1) | TaskSummary, or TaskFull. Unknown key: `not_found` with up to 3 close keys (P-20) |
| `task_list` | Filters, all optional and combined with AND: `status` (list), `status_group` (`backlog`, `queued`, `active`, `waiting`, `closed` or `open`; default `open`), `lane`, `tags` (all of), `project`, `repo`, `area`, `type`, `priority`, `reasoning_effort`, `agent_kind` (W2-34b), `holder`, `parent`, `flag`, `attention`, `waiting_on_owner`, `created_after`, `created_before`, `updated_after`, `due_before`; `order` (default the one list of 13.5; or `updated_at`, `created_at`, `age_in_status`, `due_at`, each with `direction`); `fields` (extra fields on each row); `limit`; `cursor` | Page of TaskRow. Soft-deleted tasks (PQ-2) are left out; there is no `deleted` argument (FX-26) |
| `task_search` | **`q`**; `status`; `status_group` (default `open`); `lane`; `project`; `tags`; `created_after`; `limit` (W3-06c) | `{items, truncated}`: rows of `{key, title, status, project, lane, updated_at, score, matched_field, snippet}`, best first; `snippet` at most 200 characters; under 4,000 characters unless `limit` is named. Soft-deleted tasks are left out |
| `task_bundle` | **`task`**; `max_bytes`; `format` (`json`, default, or `brief`) | Bundle (section 9.3), or with `brief` the same bundle as one Markdown document (9.3, FX-23) |
| `task_history` | **`task`**; `after_seq`; `actions` (tool names); `full_values`; `limit`; `cursor` | Page of Event, oldest first |
| `queue_peek` | `lane` (optional; omitted: every lane, empty ones included, C-17); `include_accepted`; `limit` | `eligible_count`, `counts` (`ready`, `waiting`, `claimed`, `needs_owner`, `oldest_ready_age_seconds` or null; zeros for an empty lane), `next` (TaskRows in pull order), `open_attempts` (AttemptViews without result fields) |
| `attempt_get` | **`attempt`** | AttemptView, `task` (TaskRef) |
| `attempt_list` | `task`, `holder`, `claimed_by` (FX-25), `lane`, `state`, `outcome`, `lease_state`; `order` (default `last_heartbeat_at` oldest first); `limit`; `cursor` | Page of AttemptView; result fields cut to `summary` unless one `task` is named |
| `question_list` | `state` (default `open`), `task`, `asked_by`, `limit`, `cursor` | Page of Question; open ones oldest first, the rest newest first |
| `comment_list` | **`task`**, `kinds`, `attempt` (written in it), `after` (a time: added later than it), `order` (`oldest`, the default, or `newest` first), `limit`, `cursor` | Page of Comment |
| `attachment_list` | **`task`**, `role`, `kind`, `include_removed`, `limit`, `cursor` | Page of Attachment |
| `attachment_get` | **`attachment`** | Attachment |
| `attachment_download` | **`attachment`**; `offset` and `length` (bytes, for text) | Section 10.2 |
| `event_list` | **`after_seq`**; `task`; `limit` | Page of Event in `seq` order, with no gaps: once `seq` S is returned, no event at or below S appears later (API-12) |
| `flow_summary` | `status`, `lane`, `project`, `priority`, `limit`, `days`, `from` | The counts of section 16.3 (by status, lane, group and flag; slow, stuck, waiting on the owner), the tasks needing attention as short rows with their flags (20 unless `limit` says up to 50), the thresholds in use, and with `days` the period's flow numbers as counts (W6-04c). Definitions: `07-dashboard-views.md` |
| `lane_list` | `include_archived` | Lanes (all fields of section 6) |
| `tag_list` | `prefix`, `limit`, `cursor` | Page of `{name, description}` |
| `actor_list` | `kind`, `include_disabled` | Actors (section 3 fields; `held_by` as handle) |
| `actor_me` | none | The caller's actor, its capabilities, its token's scopes, its hold, and the session context Ergon read from the headers |
| `meta_describe` | `part` (`index`, default; `enums`, `fields`, `limits`, `settings`, `rules`, `tools`) | `index` lists the parts with their sizes; each part is the matching content of the domain model, generated from the core |
| `system_health` | none | `ok`, the release version, the protocol versions served, `last_sweep_at`, whether the database answered |

Count: 36 write tools and 21 read tools, 57 in all. A token with only `read` and `consume` sees 35
(the 21 reads, the four `consume` writes and the ten whose right comes from the row: the
attempt's actors, the author, the asker, who added it). A tool whose "Who" is only a role in the
row is listed for any caller that has `produce` or `consume`. The counts are unchanged by the soft
delete (PQ-2), the `credential.*` family and the `view.*` family: none of them is a tool
(section 14).

## 9. Output size rules

An agent pays for every byte Ergon returns, and for every tool schema it carries. These rules keep
answers sized to the question (`retrieval-tactics`: one answer, five rows) and make the cost of the
tool list a number a test checks. Byte figures assume about 4 bytes a token. Build phase 3 measured
them (E3.2, `just mcp-budgets`, evidence/e3/mcp-budgets.md, rerun at W3-13 on the exit release):
every tool is within its budget for ordinary answers, and the budgets stand. Decision W3-13a: the
byte caps of 9.2 (a page that ends early with `truncated`, a long field cut) are not built yet, so an
answer made of fields near their 64 KB limit can exceed its cap (`task_list`, `task_get` `full`,
`task_history`, `comment_list`, `event_list`, `comment_add`, a heavy `task_bundle`); the recipe
records those rows as known and fails on any new one. The caps are owed to a later roadmap row.

### 9.1 What the tool list costs
- In the maintainers' earlier measurement (internal, not published), two small tool schemas cost
  about 1,000 tokens a request, a shell tool's schema about 2,500, and Claude Code's default tool
  set about 28,000 in the first request. Ergon's 57 tools would cost about 12,000 tokens unfiltered.
- Budgets, checked by a test on the serialized `tools/list` answer: **168 KB** for the full set
  (48 KB until W2-24d, 80 KB until W3-05d, 112 KB until W4-04c, 136 KB until W4-09e, 152 KB until W4-11c: a budget is friction, not a stop; near it, trim first, then raise it with headroom),
  **96 KB** for a `read` token (MCP-05; 28 KB until W2-37b, 40 KB until W3-05d, 56 KB until W4-01f, 64 KB until W4-04c, 80 KB until W4-11c; `consume` joins it in phase 4), on average **850 bytes** a tool.
  The golden of `tools/list` (section 16) shows every change in size in review.
- Some clients load MCP tool schemas only when a tool is searched for; Ergon does not rely on it.
- The same experiment found that an agent offered both a shell and tools used the shell every
  time. So nothing may exist only on MCP: an agent that chooses `curl` against REST must be able to
  do the same work (section 14).

### 9.2 Defaults and caps

| Tool | Default | Maximum | Byte cap per answer |
|---|---|---|---|
| `task_list` | 20 rows | 100 | 32 KB; the page ends early with `truncated: true` and a `next_cursor` |
| `task_search` | 10 (W3-06c) | 25 | 4,000 characters unless `limit` is named, then 8 KB |
| `task_get` `summary` | one task | | 1,500 characters (P-20) |
| `task_get` `full` | 50 per list in `include`; no argument changes it | 50 | 64 KB; a comment, result or attachment field over 32 KB is cut |
| `task_bundle`, `queue_claim` | `max_bytes` 64 KB | 200 KB (C-06) | as asked; see 9.3 |
| `task_history` | 50 events | 200 | 64 KB; values over 200 characters cut unless `full_values` |
| `comment_list`, `attachment_list`, `attempt_list`, `question_list` | 20 | 100 | 32 KB; a field over 32 KB is cut |
| `event_list` | 100 | 500 | 128 KB |
| `queue_peek` | 5 | 20 | 8 KB |
| `tag_list` | 50 | 200 | 16 KB |
| `flow_summary` | 20 attention rows | 50 | 16 KB |
| `attempt_heartbeat` | | | 1 KB plus at most 50 notices |
| `attachment_download` | | | 256 KB of text, or 1 MB of bytes (section 10) |
| Any write | | | 8 KB, except `queue_claim` (its bundle) and `task_create_batch` (one TaskRef a task) |

No answer exceeds 1 MB. A `limit` above the maximum is refused (`validation_failed`), not quietly
lowered, so an agent learns the rule once.

### 9.3 The bundle
- **MCP-10** `max_bytes` defaults to 64 KB on MCP and may be raised to 200 KB (C-06's limit for one
  read). REST defaults to 256 KiB (API-13). The MCP default is lower because a worker's context is
  the scarce resource and most tasks need far less; a worker that sees `truncated` asks again with
  a larger budget, or fetches only the part it needs.
- **MCP-11 Same cut order as REST** (`04-api.md` section 8): one order, kept in the core, so the
  two surfaces cut the same way. When the bundle is over budget, sections are cut in this order
  until it fits:
  1. `attachments`: inline `text` dropped, fields kept.
  2. `comments`: the oldest dropped; the latest 20 always kept.
  3. `earlier_attempts`: only the latest 3 kept.
  4. `links`: left out.
  5. `dependencies`: results trimmed to `summary`.
- **Never cut:** `task` (with its contract; section 16.3 says so), `parents`,
  `questions`, `available_operations`. A bundle exceeds its budget only by these.
- Every cut adds a Truncation entry naming the tool and arguments that return the rest
  (`attachment_download`, `comment_list`, `attempt_list` with `task`, `task_get` with `include`).
- **`format: "brief"`** (on `task_bundle` and `queue_claim`) renders the same bundle as one
  Markdown document, in the layout and under the rules B-1 to B-5 of
  `08-conductor-integration.md` section 6, with the same budget and cut order (measured on the
  Markdown's bytes). The header and the ten contract sections are never cut. The cuts are listed
  at the end of the document under `## Left out`, as on REST (`04-api.md` section 8.1). It is a
  representation of `task.bundle`, not another operation.
- **As built (W3-04).** A cut's `fetch` is the tool call that returns the rest (`comment_list`,
  or `task_get` with `include`); the output schema lists the bundle's sections and names each
  row by its members, not field by field (decision W3-04d).
- **FX-23** For `task_bundle` with `brief`, the one text block is the Markdown itself, not JSON,
  and `structuredContent` is `{key, brief, truncated}`: a model reads the brief as written. Like
  `attachment_download`, an exception to MCP-07.

### 9.4 How text is cut
A text value is cut at a UTF-8 boundary and ends with `[…]`, so a model reading it sees the cut.
The Truncation entry (or the Event's `cut` flag) says how much was kept and how to get the rest.
A cut never happens inside `owner_words` or a question's answer: both sit in never-cut sections.

### 9.5 Paging
Cursors are opaque, follow the list's order (keyset, so a page is stable while tasks change), and
are valid with the same filters only; a cursor used with other filters is refused
(`validation_failed` on `cursor`), except where the cursor is the last row's id alone
(`comment_list`, `attachment_list`): those go on from the row it names.

## 10. Files over MCP

**MCP-14.** MCP carries files as JSON text, base64 for bytes; the request body limit is 4 MiB
(section 3), and a model that writes base64 into a call pays for every character. So MCP carries
small files and REST carries the rest. The rules of the domain model (AT-1 to AT-3) are the same
on both.

### 10.1 Upload (`attachment_upload`)
- `text`: UTF-8, at most 256 KB. `content_base64`: at most 1 MB once decoded.
- Larger: refused with `limit_exceeded`, whose `details` name the REST upload (`04-api.md`) and the
  25 MB limit there. A large log a worker produced is better attached as kind `path` or uploaded by
  REST.
- `media_type`, `size_bytes` and `sha256` are computed by Ergon from the bytes (section 9).

### 10.2 Download (`attachment_download`)
- A text file (a `text/*` media type, JSON, YAML or Markdown): up to 256 KB per call, with
  `offset` and `length` for more. `structuredContent` is `{attachment, offset, length,
  total_bytes, text}`.
- Other bytes up to 1 MB: an embedded resource block with the bytes (base64 `blob`, its media
  type and the URI `ergon://attachments/{id}`), plus the structured metadata. This is the one tool
  whose content is more than its JSON (an exception to MCP-07).
- Larger, or a non-file kind: `limit_exceeded` or `validation_failed`, with the REST route or the
  pointer's own `url`, `repo` and `path`.

## 11. Resources

**MCP-15.** A few reads are also offered as resources, for clients that attach context by URI.
They are conveniences: each returns exactly what the named read tool returns with default
arguments, as `application/json`; reading one is a read and writes no event; they do not count
for parity.

| URI | Kind | Same as |
|---|---|---|
| `ergon://tasks/{task}` | template | `task_get`, `view: summary` |
| `ergon://tasks/{task}/bundle` | template | `task_bundle` with the default budget |
| `ergon://attachments/{id}` | template | `attachment_download` |
| `ergon://questions/open` | static | `question_list` with no filter |
| `ergon://meta` | static | `meta_describe`, `part: index` |

As built (W3-11a, W3-11b, W3-05, ERG-2371): all five. The attachment resource is the file's bytes, as
`attachment_download` carries them with no offset (text or a base64 blob, its own media type). The lists are
filtered by the caller's capabilities like `tools/list`, and a refusal is a JSON-RPC error
(not_found is "Resource not found"; another refusal carries the ToolError as `data`). Tool
outputs do not carry resource links yet.

Tool outputs point at these URIs with resource links where a client may want to follow them (an
attachment, a truncated bundle). Not in v1: resource subscriptions (`subscriptions/listen`, which
2026-07-28 uses in place of `resources/subscribe`, per the SDK) and list-change notices. An agent
learns of changes from notices (CL-6) and the dashboard from `06-realtime.md`.

## 12. Prompts

Prompts are templates a person picks in their client; they never write. Each fills itself with
reads made with the caller's token, capped at 32 KB, and asks the model to act through the tools.
`file_task` refuses words that do not fit, since it keeps them verbatim (ERG-1794).

| Prompt | Arguments | What it gives the model |
|---|---|---|
| `file_task` | **`words`** (the owner's request), `project` | The filing steps: `task_search` for a duplicate (10 rows); if none, `task_create` with `owner_words` verbatim, in `inbox` (T-01; then `task_ready` if the owner said it is ready, W4-17a); then `task_get` (summary) to confirm in one line (P-01, P-20) |
| `work_task` | `task` or `lane` | The worker loop: `queue_claim`, read the bundle, `attempt_heartbeat` at the given interval, finish with evidence (R-2) or `question_ask` |
| `owner_queue` | none | The open questions and the tasks waiting for approval or review, each with its options and recommendation, and the instruction to put them to the owner and record each answer verbatim with `question_answer`, `task_decide_approval` or `review_accept` on the owner's behalf |
| `triage` | `lane` | The `blocked` tasks with their reason and their last attempt's summary, and the choices for each: unblock, reroute (`task_update` of `lane`), split (`task_create` with `parent_id`) or drop |
| `brief` | **`task`** | The brief of that task (C-07): `task_bundle` with `format: "brief"`, as one user message holding the Markdown. Rendered with a 32 KB budget, the prompt cap, in the same cut order; the never-cut parts may take it over. It does not advance `notified_seq`, since prompts never write (FX-24) |

As built (W3-11a, W3-11b, ERG-2371): all five. A prompt is listed only to a caller holding what it
needs: `file_task` produce; `work_task` consume; `triage` and `brief` read; `owner_queue` read, and
admin or relay, since only those record the owner's answer (Q-5). `work_task` takes a task or a lane,
not both. `owner_queue` says that an answer is recorded only in the owner's own words. It shows up to
20 questions, oldest first, each cut at 6 KB with a mark. It and `triage` leave whole rows out at
the cap, and say so. In both lists a last attempt is its outcome and its summary (the note it ended
with, if it was never finished), on one line of at most 600 bytes.

## 13. Errors

**MCP-09.** A refusal is an answer the model must see and act on, so every code of the domain
model's section 16.4 comes back as a tool result with `isError: true`, `structuredContent` a
ToolError (section 6) and the same JSON as text. Input that fails the schema is also a tool error
(`validation_failed` naming each field), from the core's own validator (MCP-06), so the message
is the same as over REST and the model can correct itself; the SDK reports its own validation
failures the same way (`mcp/server.go`).

| Code | `retryable` | What `details` carries |
|---|---|---|
| `validation_failed` | no | `fields`: each field and what is wrong |
| `field_not_writable` | no | the field |
| `not_found` | no | for a task key, up to 3 close keys |
| `forbidden` | no | the capability needed |
| `version_conflict` | no for approval decisions and risky answers, otherwise yes after a re-read | no details for those decisions, otherwise current `version` and fields changed since |
| `idempotency_conflict` | no | the key |
| `invalid_transition` | no | current status; `allowed` as tool names |
| `not_ready` | no | `missing` (the ready rule's failed items) |
| `not_eligible` | later | `not_eligible_because` |
| `task_held` | later | holder, `lease_expires_at`, whether `force` would apply |
| `attempt_ended` | no | how, by whom, why, who holds the task now (CL-9) |
| `actor_held` | later | the hold's reason |
| `evidence_required` | no | the task's `verification` text |
| `open_children` | no | nothing yet: `message` names up to 20 open children by key (W2-36b) |
| `cycle` | no | the loop, as keys |
| `duplicate` | no | the existing row |
| `question_closed` | no | the question's state and answer |
| `limit_exceeded` | no | the limit, its value, and for files the REST route |
| `invalid_parameter` | no | the unknown argument (API code, `04-api.md` section 10) |
| `idempotency_in_progress` | yes, same key, shortly | the key (API-08) |
| `internal` | yes, same key | the request id only (API code) |
| `unavailable` | yes, same key | the request id; the database is down or the deadline passed (API code) |
| `rate_limited` | yes, after `retry_after_seconds` | the rate (`limit`, `max`) and `retry_after_seconds` (API code; decision W2-15c) |

The last five are the API's own codes, used unchanged so a client sees one vocabulary.

Protocol faults are JSON-RPC errors, as the SDK produces them: an unknown tool or prompt, a
malformed request, an unsupported protocol version, a header that does not match the body
(-32020). HTTP answers come before MCP: 401 (no valid token), 403 (cross-origin), 405 (`GET`,
`DELETE`), 413 (body over 4 MiB).

A bug that panics inside a request costs that request only (ERG-2225): a tool answers `internal`,
a resource, a prompt or a list the JSON-RPC internal error (-32603), and the server goes on. The
log line has the method, the tool and the stack, never the text of an argument.

## 14. Parity with the API

Every operation of section 16 is on both surfaces unless 16.2 says otherwise (D-03). The REST
routes and their names are `04-api.md`'s (T08, written in parallel); the column "On REST" says only
that the catalogue requires the operation there. The parity suite (TS-6) drives this table through
both adapters.

**What parity means here.** For the same actor and input, the two surfaces make the same change,
write the same event (apart from `surface` and `request_id`) and refuse with the same code. Their
answers are not byte-equal: MCP returns the projections of section 6 and leaves nulls out (MCP-08).
TS-6 compares the state read back afterwards and the event, not the response bodies
(section 19, point 2). Shared without exception: tokens and scopes, the idempotency store and its
rules, `expected_version` and `force`, the bundle's cut order, and every error code.

| Operation | MCP tool | Kind | On REST | Surface difference |
|---|---|---|---|---|
| `task.create` | `task_create` | write | yes |  |
| `task.create_batch` | `task_create_batch` | write | yes |  |
| `task.update` | `task_update` | write | yes |  |
| `task.tag` | `task_tag` | write | yes |  |
| `task.untag` | `task_untag` | write | yes |  |
| `task.move` | `task_move` | write | yes |  |
| `task.ready` | `task_ready` | write | yes |  |
| `task.unready` | `task_unready` | write | yes |  |
| `task.block` | `task_block` | write | yes |  |
| `task.unblock` | `task_unblock` | write | yes |  |
| `task.decide_approval` | `task_decide_approval` | write | yes |  |
| `task.close` | `task_close` | write | yes |  |
| `task.drop` | `task_drop` | write | yes |  |
| `task.reopen` | `task_reopen` | write | yes |  |
| `link.add` | `link_add` | write | yes |  |
| `link.remove` | `link_remove` | write | yes |  |
| `comment.add` | `comment_add` | write | yes |  |
| `comment.edit` | `comment_edit` | write | yes |  |
| `attachment.add` | `attachment_add` | write | yes |  |
| `attachment.upload` | `attachment_upload` | write | yes | MCP: 256 KB text or 1 MB bytes; REST: 25 MB (MCP-14) |
| `attachment.update` | `attachment_update` | write | yes |  |
| `attachment.remove` | `attachment_remove` | write | yes |  |
| `question.ask` | `question_ask` | write | yes |  |
| `question.answer` | `question_answer` | write | yes |  |
| `question.withdraw` | `question_withdraw` | write | yes |  |
| `queue.claim` | `queue_claim` | write | yes | Bundle `max_bytes` default 64 KB, at most 200 KB (REST: 256 KiB, at most 2 MiB) |
| `attempt.start` | `attempt_start` | write | yes |  |
| `attempt.heartbeat` | `attempt_heartbeat` | write | yes |  |
| `attempt.nudge` | `attempt_nudge` | write | yes |  |
| `attempt.release` | `attempt_release` | write | yes |  |
| `attempt.finish` | `attempt_finish` | write | yes |  |
| `attempt.record_usage` | `attempt_record_usage` | write | yes |  |
| `review.accept` | `review_accept` | write | yes |  |
| `review.request_changes` | `review_request_changes` | write | yes |  |
| `actor.hold` | `actor_hold` | write | yes |  |
| `actor.unhold` | `actor_unhold` | write | yes |  |
| `task.get` | `task_get` | read | yes | `view`: `full` is the default on both surfaces, `summary` on request (W2-37a) |
| `task.list` | `task_list` | read | yes | 20 rows by default, 100 at most (REST: 50 and 200). No `deleted` argument: soft-deleted tasks always left out (REST: admin may ask for them, FX-26) |
| `task.search` | `task_search` | read | yes | default 10 rows on both (W3-06c) |
| `task.bundle` | `task_bundle` | read | yes | as `queue.claim`; with `format: "brief"` the text block is the Markdown (FX-23), on REST a `text/markdown` answer |
| `task.history` | `task_history` | read | yes |  |
| `queue.peek` | `queue_peek` | read | yes |  |
| `attempt.get` | `attempt_get` | read | yes |  |
| `attempt.list` | `attempt_list` | read | yes |  |
| `question.list` | `question_list` | read | yes |  |
| `comment.list` | `comment_list` | read | yes | 20 rows by default, 100 at most (REST: 50 and 200); `kinds` is a list where REST repeats `kind` |
| `attachment.list` | `attachment_list` | read | yes |  |
| `attachment.get` | `attachment_get` | read | yes |  |
| `attachment.download` | `attachment_download` | read | yes | MCP: 256 KB of text a call, 1 MB of bytes (MCP-14) |
| `event.list` | `event_list` | read | yes |  |
| `flow.summary` | `flow_summary` | read | yes |  |
| `lane.list` | `lane_list` | read | yes |  |
| `tag.list` | `tag_list` | read | yes |  |
| `actor.list` | `actor_list` | read | yes |  |
| `actor.me` | `actor_me` | read | yes |  |
| `meta.describe` | `meta_describe` | read | yes |  |
| `system.health` | `system_health` | read | yes |  |
| `lane.save` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `lane.archive` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `tag.update` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `actor.save` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `actor.disable` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `setting.set` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `admin.redact` | none (MCP-16) | write | yes | REST and dashboard only (section 16.2: A U) |
| `task.delete` | none (MCP-16) | write | yes | Not on MCP (A U only, like `admin.redact`) |
| `task.restore` | none (MCP-16) | write | yes | Not on MCP (A U only, like `admin.redact`) |
| `credential.issue` | none (MCP-16) | write | yes | REST and dashboard only (`04-api.md` section 3.1) |
| `credential.revoke` | none (MCP-16) | write | yes | REST and dashboard only (`04-api.md` section 3.1) |
| `credential.list` | none (MCP-16) | read | yes | REST and dashboard only (`04-api.md` section 3.1) |
| `run.list` | none | read | yes | REST only (`GET /runs`): runs are for the owner's page, not for agents at work. `event_list` shows that a run changed state, its job and its model, never its title or outcome (RU-7) |
| `run.report` | none | write | none | REST only (`POST /runs`): a scheduler reports, an agent does not (`02-domain-model.md` section 22) |
| `view.save` | none | write | none | Dashboard and REST (`POST /views`, W6-03d); no MCP tool: views are the dashboard's (`07-dashboard-views.md` section 8) |
| `view.delete` | none | write | none | Dashboard only (U), as `view.save` |
| `view.set_default` | none | write | none | Dashboard only (U), as `view.save` |
| `view.move` | none | write | none | Dashboard only (U), as `view.save` |
| `view.list` | none | read | yes | REST (`GET /views`) and dashboard; no MCP tool, views are the dashboard's |
| `lease.sweep` | none | system | none | Not callable from outside |

Session context (A-2) arrives on MCP in headers or arguments (MCP-13); `04-api.md` should accept
the same two headers so that a client can switch surfaces without changing what is recorded.

## 15. Client setup

A generic example for an MCP client that reads a JSON config with environment expansion, such as
Claude Code's `.mcp.json` (the expansion is from Claude Code's docs, not re-checked here). The
host name is a placeholder; real values live in the deployment record, never in this repo (D-19).

```json
{
  "mcpServers": {
    "ergon": {
      "type": "http",
      "url": "https://ergon.example/mcp",
      "headers": {
        "Authorization": "Bearer ${ERGON_TOKEN}",
        "Ergon-Worker-Label": "${ERGON_WORKER_LABEL}"
      }
    }
  }
}
```

- One token per agent identity (a dispatcher, each worker), each scoped to what that identity
  does: a worker `read` and `consume`; a dispatcher adds `dispatch`, `produce` and `relay`. The
  owner's own token is for break-glass and is not put in an agent's config.
- A worker's session reference can be passed as `session_ref` on `queue_claim` and
  `attempt_start` when the client cannot put it in a header.
- The longest tool name, `review_request_changes` (22 characters), stays within a 64-character
  limit even with a client prefix such as `mcp__ergon__`.

## 16. Versioning and the contract lock

- **The contract is the `tools/list` answer** for the full capability set, plus `prompts/list` and
  `resources/templates/list`, kept as a golden file and diffed in CI (D6 in
  `09-repo-guard-rails.md`). A change to a tool's name, schema, annotations or description shows
  in review.
- **Breaking** (needs `feat!`, a major release, minor while 0.x, and a changelog line saying what a
  client must do; DOD-R-2): removing or renaming a tool, prompt, resource or argument; making an
  optional argument required; narrowing a type, an enum or a limit; removing an output field or
  changing what one means.
- **Not breaking:** a new tool, a new optional argument, a new output field, a new enum value, a
  higher limit. Clients must accept enum values they do not know (enums only grow, domain model
  section 5).
- `serverInfo.version` is the release version. Serving a new MCP revision, or dropping one, is a
  deliberate change that comes with an SDK bump (D-26) and is called out in the changelog.

## 17. Tests and observability

| Test | What it proves | Doc 3 id |
|---|---|---|
| Adapter contract | Each tool, called in-process through the SDK's in-memory transport and over `httptest` with the SDK's client, at both protocol versions, returns output valid against its `outputSchema`; errors are ToolErrors with the right code | TS-5 |
| Parity | The table of section 14 through REST and MCP gives the same post-state, event and refusal code; an operation in the catalogue with no tool, or a tool with no operation, fails | TS-6 |
| Size budgets | `tools/list` per capability set within 9.1; each list tool at its maximum, over fixtures of maximum-size fields, within its byte cap; an over-budget bundle is cut in the order of 9.3 and keeps every never-cut part | DOD-S-17 |
| Refusals | Generated from the tool list: no token gives 401; a token without the capability gives `forbidden` and the tool is absent from its `tools/list` | TS-14, DOD-S-20 |
| Fuzzing | Tool arguments and cursors through the core's validator do not panic and do not pass garbage | TS-13 |
| Black-box acceptance | Story criteria driven through the SDK's client against a built Ergon | TS-12 |
| Risk check | `/mcp` on a `Bare` route answers discovery, `initialize` and one tool call, behind the bearer guard, **through the TLS proxy** (section 3) | ADR-001 section 13, item 3 |
| Deploy smoke | One MCP call after each deploy | TS-15 |

Observability: the metrics of `10-hosting-and-deploy.md` (MCP tool calls by tool and outcome, with
latency). Each call logs the request id, actor id, tool name, outcome code, protocol version and
bytes returned; never arguments or results, which hold the owner's words (DOD-S-21). As built
(W2-47a): no per-call log line is written yet, on the cluster or locally (W2-46b); the metrics carry
the tool and outcome, and the no-leak suite (W2-43) checks every line that is written. The SDK's
`OnRequestSummary` hook gives redacted metadata for requests refused before dispatch.

## 18. Not verified, and open

- Nothing was built or run. SDK behaviour above is from reading its v1.9.1 source and docs.
- The MCP spec text was not read; its rules here are the SDK's reading (SEP-2575 stateless
  requests, SEP-2243 headers, SEP-2322 multi-round-trip results, which Ergon does not use).
- Claude Code as a client, not checked: which protocol version it sends; whether it shows the
  model `structuredContent` or the text block; environment expansion in `headers`; whether it
  offers prompts as commands and resources as mentions; its tool-name limit. Build phase 3 checks
  these against a real session before the MCP surface is called done.
- The Claude API's tool-name character set (the reason for MCP-04), from memory.
- Every byte budget and limit in section 9 and 10 is provisional, to be measured in phase 3.

## 19. Notes for other docs (for T16 and the named task)

1. **C-07 is settled.** The brief is a representation of `task.bundle` (`format: "brief"`, F-01):
   `task_bundle` and `queue_claim` take `format` (section 9.3) and the `brief` prompt is in
   section 12. REST has the same (`04-api.md` section 8.1).
2. **TS-6 wording.** `03-definition-of-done.md` says parity is "the same result". REST sends
   nulls (API-01) and MCP leaves them out and returns projections (MCP-07, MCP-08); parity is the
   same change, event and refusal (section 14). T16 (or T05's owner) should word TS-6 that way.
3. **C-06 sizes** (32 KB per item, 200 KB per read) are read here as maxima; the MCP default is
   64 KB, and REST allows up to 2 MiB (API-13). T16 should settle C-06's numbers against both.
4. **A URL for the detail pane.** P-20 wants a link the owner can open. The domain model's
   settings (section 18) have no base URL; T13 should add one as configuration, never as a
   hostname in the repo.
5. **Heartbeats from a busy worker.** A Claude worker in the middle of a long tool call cannot
   heartbeat. CL-5 lets the dispatcher do it; T07 decides who does.
6. **Shell or tools.** An earlier internal measurement found that an agent with a shell used it
   instead of tools. T07
   decides whether Conductor and workers use MCP or REST; parity keeps either correct.
7. **Schemas from one source.** MCP-06 generates tool schemas from the core's operation
   descriptors; `04-api.md` section 12 leaves open whether `openapi.yaml` is hand-written or
   generated. T13 should pick one source for both, or the D6 contract checks will drift apart.

## Sources

| Source | Read |
|---|---|
| `github.com/modelcontextprotocol/go-sdk` v1.9.1 module source (`mcp/streamable.go`, `mcp/shared.go`, `mcp/server.go`, `mcp/tool.go`, `mcp/protocol.go`, `auth/auth.go`, `docs/protocol.md`, `docs/server.md`), via the Go module proxy | 2026-12-11 |
| <https://github.com/modelcontextprotocol/modelcontextprotocol/pull/2575> (SEP-2575), /pull/2243 (SEP-2243), /pull/2567 (SEP-2567): cited by the SDK, not opened | not read |
| `adr/ADR-001-stack.md` sections 2, 3, 4, 12, 13 | 2026-12-11 |
| `02-domain-model.md` (all), `03-definition-of-done.md`, `09-repo-guard-rails.md` (D6, D1), `10-hosting-and-deploy.md`, `requirements/` (C-06, C-07, P-19, P-20) | 2026-12-11 |
| The maintainers' internal notes on tool surfaces, on what Laravel Go lacks, and on sizing listings (not published; RF-10) | 2026-12-11 |
