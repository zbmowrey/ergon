# Domain model and task schema — Ergon

Doc 2 of the Ergon doc set. Written 2026-12-11 by task T01 (`ergon-domain-model`). State: draft
for the owner's approval. Decisions made here are DM-01 to DM-20 in `decisions.md`; they are
worker defaults, reversible until this doc is approved.

This doc is the contract of Ergon's core: what a task is, what else is stored around it, how a
task moves, how work is claimed, and the list of operations. The REST API (`04-api.md`), the MCP
server (`05-mcp.md`) and the web UI (`07-dashboard-views.md`) are three projections of section 16
(D-03). Nothing here depends on the web framework, on HTTP or on MCP. Types are logical: tables,
indexes and column types are for `01-architecture.md`.

Contents: 1 conventions · 2 the model at a glance · 3 actors · 4 task · 5 enums · 6 tags and lanes ·
7 links · 8 comments · 9 attachments · 10 attempts · 11 questions and approval · 12 audit events ·
13 status state machine · 14 claim, lease and heartbeat · 15 derived values · 16 operations
catalogue · 17 invariants · 18 settings and limits · 19 Conductor's brief and result · 20 seed
names and notes for other docs · 21 glossary · 22 scheduled runs.

## 1. Conventions

**Personas** (the same three in every doc): **Producer** (Claude filing and enriching tasks),
**Consumer** (Claude or another agent pulling and doing tasks, and the dispatcher that pulls for
it), **Observer** (the owner). A persona is a role in a moment, not an identity: one actor can be
a Producer in one call and a Consumer in the next (section 3).

**Field tables** have these columns:

| Column | Values |
|---|---|
| Type | `uuid` (UUIDv7, made by Ergon) · `text` (one line) · `markdown` (multi-line text, stored as written) · `int` · `decimal` · `bool` · `time` (an instant, stored in UTC to the microsecond, written as RFC 3339) · `enum(name)` (section 5) · `ref(entity)` · `list<T>` · `set<T>` · `json` (an object) |
| Null | `req` = never null · `null` = may be null · `null*` = may be null, with a rule in Notes |
| Writes | Who sets the value: **P** Producer, **C** Consumer, **O** Observer, **S** Ergon itself. The Observer can write every field marked P (break-glass), so O is listed only where the Producer cannot write. S fields change only as the effect of an operation and are refused in an update. |
| Reads | Who the field is for: **P** returned to the Producer to find and update tasks, **C** part of the Consumer's context bundle, **O** shown on the dashboard. Every actor with the `read` capability can read every field; this column says who needs it, so that the API, MCP and dashboard docs know what to put first. |

The schema is exhaustive and nullable on purpose (the owner's request): a field with no value is
null, never an empty string, a zero or a made-up default. An empty list and null are different
things only where a table says so.

Numbers for sizes and times are provisional and collected in section 18.

## 2. The model at a glance

```mermaid
erDiagram
    ACTOR ||--o{ TASK : files
    TASK ||--o{ TASK : "parent of"
    TASK ||--o{ LINK : "from / to"
    TASK }o--o{ TAG : tagged
    TASK }o--|| LANE : "routed to"
    TASK ||--o{ COMMENT : has
    TASK ||--o{ ATTACHMENT : has
    TASK ||--o{ ATTEMPT : "worked in"
    TASK ||--o{ QUESTION : raises
    ATTEMPT ||--o{ QUESTION : asks
    ATTEMPT ||--o{ COMMENT : "written during"
    ATTEMPT ||--o{ ATTACHMENT : "evidence"
    ACTOR ||--o{ ATTEMPT : holds
    ACTOR ||--o{ EVENT : causes
    TASK ||--o{ EVENT : "history"
```

| Entity | What it is | Section |
|---|---|---|
| **Actor** | Someone or something that calls Ergon: the owner, an agent, Ergon itself | 3 |
| **Task** | One piece of work the owner and Claude agreed on, with its contract | 4 |
| **Tag** | A label on tasks | 6 |
| **Lane** | A queue that tasks are routed to and consumers pull from (for example one per model) | 6 |
| **Link** | A typed relation between two tasks (depends on, duplicate of, and so on) | 7 |
| **Comment** | A dated note on a task; never changes the task's fields | 8 |
| **Attachment** | A file, or a pointer to something outside Ergon, on a task | 9 |
| **Attempt** | One consumer's try at a task: the claim, the lease, the result and the usage | 10 |
| **Question** | A question for the owner with options, a recommendation and, later, the answer | 11 |
| **Event** | The audit record of one change: when, who, what, why | 12 |
| **Setting** | An instance-wide value (lease length, thresholds) | 18 |

Three more entities belong to other docs and are only named here: **Credential** (tokens and
sessions, `04-api.md`), **Idempotency record** (`04-api.md`) and **Saved view**
(`07-dashboard-views.md`).

Rules that hold for every entity:

- **Nothing is deleted.** Tasks are dropped, comments are edited, attachments are removed from
  view, actors are disabled. Every one of those keeps the old value in an event. The one
  exception is redaction (section 12), for private content filed by mistake.
- **Every change is one operation, and every operation writes one event** in the same
  transaction (D-05). There is no other way to change stored data.
- **Ids.** Every row has a `uuid` id. A task also has a number and a short key for people.

## 3. Actors and identity

An **actor** is an authenticated identity. How it proves who it is (token, session) is
`04-api.md`; what it is, and what it may do, is here.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | |
| `handle` | text | req | O | P C O | Unique, lower-case slug, never changed. Examples: `owner`, `conductor`, `worker-1`, `system` |
| `display_name` | text | req | O | O | |
| `kind` | enum(actor_kind) | req | O | P C O | `human`, `agent` or `system` |
| `agent_kind` | text | null* | O | P C O | For agents: what runs it, as a slug (`claude-code`). Null for humans. An open list, so other kinds can be added later (D-10) |
| `capabilities` | set<enum(capability)> | req | O | P C O | What the actor may do (below) |
| `is_owner` | bool | req | S | P C O | True for exactly one human actor in v1 (D-10) |
| `held_at` | time | null | P O | C O | Set while the owner has borrowed this worker: no claim is given to it or made for it. (Story C-18, a "could"; `08-conductor-integration.md` may drop it) |
| `held_by` | ref(actor) | null | S | O | Who set the hold |
| `held_reason` | text | null | P O | C O | At most 500 characters |
| `created_at` | time | req | S | O | |
| `disabled_at` | time | null | O | O | A disabled actor cannot call Ergon. It is never deleted, because events point at it |
| `last_seen_at` | time | null | S | O | Time of its last call |

**Capabilities.** `04-api.md` maps them to token scopes.

| Capability | Allows | Persona |
|---|---|---|
| `read` | Every read operation | all |
| `produce` | File, change, order, link, ready, block, close and drop tasks; comment; attach; ask | Producer |
| `consume` | Claim a task for itself and work its own attempts; comment; attach; ask | Consumer (worker) |
| `dispatch` | Claim a task for another actor, act on attempts it claimed, record nudges, hold a worker | Consumer (dispatcher) |
| `relay` | Record the owner's words, answers, approvals and review decisions on the owner's behalf | Producer talking with the owner |
| `admin` | Answer, approve and review in its own name; manage actors, lanes and settings; redact | Observer |
| `report` | Report the runs of a scheduler (section 22), and nothing else: not even `read` comes with it | none: a scheduler |

Rules:

- **A-1** Every call is made by exactly one actor. Its id is on the event.
- **A-2** A call may also carry a **session context** the caller states about itself:
  `session_ref` (the agent session's id) and `worker_label` (where the work runs, for example a
  worker's name). It is recorded on events and attempts as stated, and is never used to decide
  whether a call is allowed.
- **A-3 Speaking for the owner.** An actor with `relay` may make a call `on_behalf_of` the owner
  when it passes on what the owner said in a conversation. The event stores both the actor and
  the owner, and the words are stored verbatim. Nobody can act on behalf of any other actor.
- **A-4** `system` is the actor for what Ergon does by itself (the lease sweep). No credential
  can be issued for it.
- **A-5** In v1 there is one human, the owner, with every capability (D-10).

## 4. Task

A task is created with a title and nothing else if need be; every other field can be added later.

### 4.1 Identity

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | |
| `number` | int | req | S | P C O | Next in one sequence for the instance; never reused |
| `key` | text | req | S | P C O | Derived: `<prefix>-<number>`, for example `ERG-142`. The prefix is a setting. Accepted wherever a task id is |
| `title` | text | req | P | P C O | One line, at most 200 characters |
| `description` | markdown | null | P | P C O | What the task is about, in full. Editable; the history keeps each version |
| `type` | enum(task_type) | req | P | P C O | Default `task` |
| `external_ref` | text | null* | P | P O | The caller's own stable id for this work in another system (a roadmap item id, a ticket). Unique when set: filing a second task with the same value is refused and names the first |

### 4.2 Origin

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `created_by` | ref(actor) | req | S | P C O | The filer |
| `source_kind` | enum(source_kind) | null | P | P O | Where the task came from |
| `source_ref` | text | null | P | P O | The id of that conversation, session or schedule, as the caller knows it |
| `source_url` | text | null | P | O | A link to it, if one exists |
| `owner_words` | markdown | null* | P | P C O | What the owner said, word for word. An agent may set it once; after that only the owner changes it, and the old text stays in the history. Later statements by the owner are comments made on the owner's behalf (section 8) |

### 4.3 Classification

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `tags` | set<text> | req | P | P C O | May be empty. Tag rules: section 6 |
| `project` | text | null | P | P C O | Slug of the project this work belongs to in the caller's own system. A task points to its project; it does not replace it (D-10) |
| `repo` | text | null | P | P C O | The repository or app the work is in (`owner/name` or a short name) |
| `area` | text | null | P | P C O | The part of that repo or product |

### 4.4 Workflow

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `status` | enum(status) | req | S | P C O | Changes only through the operations of section 13 |
| `status_reason` | enum(status_reason) | null | S | P C O | Why the task is in this status, as a code set by the operation that put it there |
| `status_note` | text | null | P C O | P C O | The words given with that operation (at most 500 characters) |
| `blocked_on` | text | null* | P C | P C O | While blocked: what the task waits for, in words. Cleared on leaving `blocked`. Waiting for another task is a `depends_on` link, not this field |
| `resume_status` | enum(status) | null* | S | P O | While in `needs_owner` or `blocked`: where the task goes when that ends (`inbox`, `ready` or `in_progress`) |
| `resolution` | enum(resolution) | null* | S | P C O | Null until the task is closed. `completed` with status `done`; one of the others with `dropped` |
| `priority` | enum(priority) | req | P | P C O | Default `normal` |
| `ordinal` | text | req | S | P O | The task's place in the one ordered list: an opaque sort key that always leaves room between two neighbours. Callers never compute it; they call `task.move` (section 13.5) |
| `version` | int | req | S | P C O | Starts at 1 and goes up by one each time a field of the task changes. Used to refuse a change based on a stale read (section 16.1) |

### 4.5 Estimates

All set by the Producer, all nullable, all shown to the Consumer and the Observer.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `effort` | int | null | P | P C O | 1 to 5: how much work. 1 minutes, 2 under an hour, 3 one session, 4 several sessions, 5 should be split |
| `impact` | int | null | P | P O | 1 to 5: how much it matters when done. 1 nice to have, 5 changes how the owner works |
| `confidence` | int | null | P | P O | 1 to 5: how sure the estimates are |
| `risk` | enum(risk) | null | P | P C O | How bad a mistake would be |
| `reversible` | bool | null | P | P C O | Whether the work can be undone cheaply |
| `expected_minutes` | int | null | P | C O | How long one attempt should take, at most 525600 (365 days). One stored before that bound counts as it. Used by the "over expected" flag (section 15) |

### 4.6 Routing

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `lane` | ref(lane) | null* | P | P C O | The lane that should work it. Required before a task can be `ready`, except for a parent. Moving a task into a guarded lane has a rule (section 6) |
| `reasoning_effort` | enum(reasoning_effort) | null | P | C O | Passed to the agent as it is; an agent kind that has no such setting ignores it |
| `agent_kind` | text | null | P | C O | If set, only an actor of this agent kind may claim the task |
| `requires_approval` | bool | req | P | P C O | Default false. If true, the task cannot become `ready` until the owner approves it (section 11) |
| `approved_at` | time | null | S | P C O | |
| `approved_by` | ref(actor) | null | S | P O | The owner, or the actor that relayed the approval |
| `review_required` | bool | req | P | P C O | Default false. If true, a finished attempt puts the task `in_review`, not `done` |

### 4.7 Work contract

What the Consumer is asked to do and how to tell it is done. These are the fields of Conductor's
brief (D-07; mapping in section 19). All `markdown`, nullable, written by the Producer, read by
all three personas. A Consumer never edits the contract it is working to: it comments, asks or
finishes.

| Field | Meaning |
|---|---|
| `goal` | One sentence, specific and testable. Required before a task can be `ready` |
| `scope` | The files, repositories or addresses the work may read or touch |
| `allowed_changes` | What it may modify, or "read-only" |
| `verification` | The commands or checks that must pass, and how to run them. If set, a result of `done` must say what was run and what it showed (rule R-2, section 10) |
| `prohibited` | What it must not do |
| `data_handling` | The data, secrets or routes touched and the rules that apply |
| `known_context` | What is already settled, so that it is not rediscovered |
| `deliverable` | What to hand back besides the result fields, and any limit on its size |
| `escalation` | What to do when blocked or when a decision is the owner's |

### 4.8 Structure and claim

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `parent_id` | ref(task) | null | P | P C O | The task this one is a piece of. Rules: section 13.6 |
| `current_attempt_id` | ref(attempt) | null* | S | P C O | The open attempt, if any. A task has at most one. The holder, lease and heartbeat are on the attempt (section 10) |
| `attempt_count` | int | req | S | P C O | How many attempts the task has had |
| `result_attempt_id` | ref(attempt) | null* | S | P C O | The attempt whose result closed the task. Null if it was closed by hand or dropped |
| `last_event_seq` | int | req | S | P C O | The `seq` of the latest event about this task or anything on it. Clients compare it to know whether to fetch again (D-04) |

### 4.9 Times

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `created_at` | time | req | S | P C O | |
| `updated_at` | time | req | S | P O | Last change to a field of the task |
| `last_activity_at` | time | req | S | P O | Last event about the task or anything on it (a comment, a heartbeat with a note, an answer) |
| `status_changed_at` | time | req | S | P C O | When it entered its current status |
| `first_ready_at` | time | null | S | O | |
| `ready_at` | time | null | S | O | The latest time it entered `ready` |
| `first_claimed_at` | time | null | S | O | |
| `first_started_at` | time | null | S | O | The first time any attempt started |
| `closed_at` | time | null* | S | P O | When it became `done` or `dropped`. Cleared by a reopen; the history keeps it |
| `due_at` | time | null | P | P C O | When the owner wants it done. Never stops a claim. Never before `not_before` (P-21, W2-39b). Its year in UTC is 0000 to 9999 |
| `not_before` | time | null | P | P C O | The task is not handed out before this time. Its year in UTC is 0000 to 9999 |
| `deleted_at` | time | null | S | O | Set by `task.delete`, cleared by `task.restore` (section 13.7). Null on every live task. Storage keeps a partial index on live rows (`deleted_at` null) so lists and the board stay fast (owner, PQ-2; FX-01) |

These times are copies kept for fast reads. The events are the truth: each can be recomputed from
the task's history, and a test does so (invariant I-9).

### 4.10 Custom

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `custom` | json | req | P | P C O | Default `{}`. Keys and values Ergon has no name for. Ergon stores and returns them and never reads meaning into them. At most 16 KB, its numbers written out in full (ERG-1794), and 50 keys; a key may not be a field's name, in any case (P-22, W2-40a) |

## 5. Enums

Values are lower-case with underscores, the same in the API, in MCP and in storage. An enum
grows by adding values; a value is never renamed or reused.

**status** (the state machine is section 13)

| Value | Group | Meaning |
|---|---|---|
| `inbox` | backlog | Filed, not yet agreed as ready to work |
| `ready` | queued | Meets the ready rule; waits to be pulled |
| `claimed` | active | A consumer holds it and has not started |
| `in_progress` | active | A consumer is working it |
| `needs_owner` | waiting | Waits for the owner: an answer or an approval. The lease clock is stopped |
| `blocked` | waiting | Cannot go on until someone acts; nobody holds it |
| `in_review` | waiting | Work handed in; waits for a review decision |
| `done` | closed | Finished, with the work verified |
| `dropped` | closed | Closed without being done |

"Open" means any status that is not in the closed group.

**status_reason**

| Status | Reasons |
|---|---|
| `inbox` | null (new) · `unreadied` · `approval_declined` · `reopened` |
| `ready` | null (first time) · `released` · `lease_expired` · `changes_requested` · `unblocked` · `answered` · `approved` · `reopened` |
| `claimed` | null |
| `in_progress` | null · `answered` · `revived` |
| `needs_owner` | `question` · `approval` |
| `blocked` | `manual` · `no_response` · `attempt_blocked` · `attempt_partial` · `attempt_failed` · `attempts_exhausted` |
| `in_review`, `done`, `dropped` | null (for closed tasks the reason is `resolution`) |

**Other enums**

| Enum | Values |
|---|---|
| `resolution` | `completed` (status `done`) · `wont_do` · `duplicate` · `superseded` · `obsolete` (status `dropped`) |
| `task_type` | `task` · `bug` · `research` · `chore` · `decision` (the deliverable is a decision) · `group` (a container for other tasks) |
| `priority` | `urgent` · `high` · `normal` · `low`, in that order |
| `risk` | `low` · `medium` · `high` |
| `reasoning_effort` | `low` · `medium` · `high` · `xhigh` · `max` |
| `source_kind` | `conversation` · `agent_session` · `schedule` · `dashboard` · `import` · `api` |
| `actor_kind` | `human` · `agent` · `system` |
| `capability` | `read` · `produce` · `consume` · `dispatch` · `relay` · `admin` · `report` |
| `link_kind` | `depends_on` · `duplicate_of` · `supersedes` · `follow_up_of` · `related_to` |
| `comment_kind` | `note` · `decision` · `tried` · `failed` · `worked` · `learned` · `next` |
| `attachment_kind` | `file` · `link` · `path` · `commit` · `pull_request` · `knowledge` |
| `attachment_role` | `context` (input for the Consumer) · `evidence` (output of an attempt) · `other` |
| `attempt_state` | `claimed` · `running` · `waiting` (for the owner) · `ended` |
| `attempt_outcome` | `done` · `partial` · `blocked` · `failed` · `released` · `expired` · `cancelled` |
| `question_state` | `open` · `answered` · `withdrawn` |
| `surface` | `api` · `mcp` · `ui` · `system` |
| `entity` | `task` · `comment` · `attachment` · `link` · `attempt` · `question` · `actor` · `lane` · `tag` · `setting` · `view` · `credential` (FX-04) · `run` |
| `run_state` | `running` · `waiting` · `succeeded` · `failed` · `cancelled` · `lost` (section 22) |

## 6. Tags and lanes

**Tag.** A tag is created the first time it is used.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `name` | text | req | P | P C O | Unique. Lower-case letters, digits and `- _ . : /`, starting with a letter or digit, at most 50 characters. Stored lower-case, so `Bug` and `bug` are one tag |
| `description` | text | null | P | O | |
| `color` | text | null | P | O | For the dashboard only |
| `created_at` | time | req | S | O | |

A task holds at most 30 tags. Tags are added and removed one at a time (`task.tag`,
`task.untag`), so two writers cannot overwrite each other's set.

**Lane.** A lane is a queue. A task is routed to one lane; a consumer pulls from the lane it
serves. Lanes are data, set up per instance. One lane is built in: `any`, for work that any
consumer may take.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `key` | text | req | O | P C O | Unique slug, never changed |
| `name` | text | req | O | P C O | |
| `description` | text | null | O | P C O | What kind of work belongs here; shown to the Producer when it routes |
| `accepts_from` | set<ref(lane)> | req | O | P C O | Other lanes whose tasks a consumer of this lane may also take when it asks to (may be empty) |
| `guarded` | bool | req | O | P C O | Default false. If true, an existing task can be moved into this lane only by the owner or on the owner's behalf (rule LN-3) |
| `lease_seconds` | int | null | O | C O | Lease length for claims in this lane, from 1 to 86400 (a day); null means the instance setting |
| `position` | int | req | O | O | Display order |
| `archived_at` | time | null | O | P O | An archived lane takes no new tasks and gives no claims |

Rules:

- **LN-1** A claim for lane L can be given a task whose lane is L or `any`.
- **LN-2** A claim for lane L that says `include_accepted` can also be given a task whose lane
  is in L's `accepts_from`, but only when no task from LN-1 is eligible. The attempt records
  both lanes.
- **LN-3** Filing a new task straight into a guarded lane is allowed. Changing an existing
  task's lane to a guarded lane needs `admin`, or `relay` with `on_behalf_of` the owner; the
  event is the record of the owner's consent. A guarded lane is never in another lane's
  `accepts_from`, and its own `accepts_from` may hold anything.

Example (an instance that routes by model, as Conductor does): lanes `fable` (guarded),
`opus` (accepts from `sonnet`), `sonnet` (accepts from `haiku`) and `haiku`. An `opus` worker may
take `sonnet` work when asked to; nothing moves up to `fable` without the owner.

How many consumers serve a lane, and when one more may start, is the dispatcher's business. Ergon
holds no cap and no tab: a pool with a cap per model that starts an extra worker only for
`urgent` or `high` work fits as it is, since priority orders the pull (13.5) and `queue.peek`
shows the next task before a claim (`08-conductor-integration.md` section 2.2).

## 7. Links between tasks

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | |
| `from_task_id` | ref(task) | req | P | P C O | |
| `to_task_id` | ref(task) | req | P | P C O | |
| `kind` | enum(link_kind) | req | P | P C O | |
| `note` | text | null | P | P C O | Why the link exists |
| `created_by` | ref(actor) | req | S | O | |
| `created_at` | time | req | S | O | |

| Kind | Reads as | Seen from the other side | Effect |
|---|---|---|---|
| `depends_on` | from cannot start until to is done | to **blocks** from | From is not eligible for a claim until to is `done` (section 14) |
| `duplicate_of` | from is the same work as to | to has a duplicate | Required when from is dropped as `duplicate` |
| `supersedes` | from replaces to | to is superseded by from | Required when to is dropped as `superseded` |
| `follow_up_of` | from was filed because of to | to has a follow-up | None. Used when a result's "next" becomes a task |
| `related_to` | the two are related | the same | None |

Rules:

- **LK-1** A task cannot link to itself, and one pair of tasks has at most one link of each kind.
  `related_to` has no direction: A related to B is the same link as B related to A.
- **LK-2** `depends_on` links never form a cycle. A link that would close one is refused and the
  error lists the cycle.
- **LK-3** A dependency counts as met only when the other task is `done`. If it is `dropped`,
  the dependant stays not eligible and carries the flag `dependency_dropped` (section 15) until
  a Producer removes the link or drops the dependant. Ergon does not guess which.
- **LK-4** Links may point at closed tasks. Removing a link deletes the row; the event keeps what
  it was.
- **LK-5** Parent and child are not links: a child has `parent_id` (section 13.6).

## 8. Comments

A comment adds to a task's record without changing any of its fields. "Notes" in the owner's
request are comments of kind `note`.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | |
| `task_id` | ref(task) | req | S | P C O | |
| `attempt_id` | ref(attempt) | null | S | P C O | Set when the author held or claimed the task's open attempt as they wrote it. Null for a comment stored before Ergon kept it (migration 0028) |
| `author` | ref(actor) | req | S | P C O | |
| `on_behalf_of` | ref(actor) | null | P | P C O | Set to the owner when the body is the owner's own words, recorded by an agent (rule A-3) |
| `kind` | enum(comment_kind) | req | P C O | P C O | Default `note`. The kinds mirror a work log: what was decided, tried, what failed, what worked, what was learned, what comes next |
| `body` | markdown | req | P C O | P C O | Never empty; at most 64 KB |
| `reply_to` | ref(comment) | null | P C O | P C O | A comment on the same task |
| `created_at` | time | req | S | P C O | |
| `edited_at` | time | null | S | P C O | |
| `version` | int | req | S | P C O | |

Rules:

- **CM-1** Anyone who may write to Ergon may comment on any task, open or closed.
- **CM-2** Only the author may edit a comment. The old body stays in the history. A comment made
  on the owner's behalf is edited only by the owner.
- **CM-3** Comments are not deleted (redaction: section 12). The owner confirmed CM-2 and CM-3
  for their own comments on 2026-12-11 (O-2): edit with the old text kept, no deletes.
- **CM-4** A comment does not change the task's `version`. It moves `last_activity_at` and
  `last_event_seq`.
- **CM-5** Questions for the owner are not comments. They are their own entity (section 11),
  because a question has a state, options and an answer, and moves the task. A reader shows
  comments and questions in one timeline, by time.

## 9. Attachments

An attachment is either bytes that Ergon stores (`file`) or a pointer to something outside it.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | |
| `task_id` | ref(task) | req | S | P C O | |
| `comment_id` | ref(comment) | null | P C O | P C O | If it belongs to one comment |
| `attempt_id` | ref(attempt) | null | S | P C O | Set when it was added while working that attempt |
| `kind` | enum(attachment_kind) | req | P C O | P C O | Fixed once created |
| `role` | enum(attachment_role) | req | P C O | P C O | Default `evidence` when `attempt_id` is set, else `context` |
| `title` | text | null* | P C O | P C O | Defaults to the file name for a `file`, cut to 200 characters |
| `description` | text | null | P C O | P C O | Why it is attached and what to look at |
| `url` | text | null* | P C O | P C O | |
| `repo` | text | null* | P C O | P C O | |
| `path` | text | null* | P C O | P C O | A path inside `repo`, or on the machine where the work runs |
| `ref` | text | null* | P C O | P C O | A branch, tag or commit id |
| `locator` | text | null | P C O | P C O | A place inside the target: a line range, a heading, a page |
| `external_system` | text | null* | P C O | P C O | For `knowledge`: the name of the knowledge base or tracker |
| `external_id` | text | null* | P C O | P C O | The id there (a note id, a ticket number, a pull request number) |
| `file_name` | text | null* | P C O | P C O | |
| `media_type` | text | null* | S | P C O | For a `file`: detected from the bytes, not taken from the caller |
| `size_bytes` | int | null* | S | P C O | |
| `sha256` | text | null* | S | P C O | Checksum of the bytes |
| `storage_key` | text | null* | S | none | Where the bytes are. Internal; never returned |
| `added_by` | ref(actor) | req | S | P C O | |
| `created_at` | time | req | S | P C O | |
| `removed_at` | time | null | S | P O | Set by `attachment.remove`: hidden from the bundle and the default lists; the row and the bytes stay |
| `removed_by` | ref(actor) | null | S | O | |

What each kind needs (everything else is optional):

| Kind | Required | Use |
|---|---|---|
| `file` | the bytes; `file_name`, `media_type`, `size_bytes`, `sha256` and `storage_key` follow | A document, image or log |
| `link` | `url` | A web page |
| `path` | `path` (with `repo`, `ref` and `locator` when known) | A file the Consumer should read where the work runs |
| `commit` | `repo` and `ref` | A commit |
| `pull_request` | `repo` and `external_id`, or `url` | A pull request |
| `knowledge` | `external_system` and `external_id` | A note in a knowledge base, a ticket in a tracker |

Rules:

- **AT-1** A `file` is at most 25 MB and a task holds at most 100 attachments (provisional).
- **AT-2** Two files with the same checksum on one task are one attachment: the second upload
  returns the first.
- **AT-3** Bytes are served only through Ergon, to actors with `read`. What types may be shown
  in the browser and what must be downloaded is for `04-api.md`.

## 10. Attempts: claim, result and usage

An **attempt** is one consumer's try at a task. A claim creates it. It carries the lease while it
is open, and the result and usage once it has ended. A task can have many attempts and at most
one open one. Attempts are a record: once ended, only usage can be added.

### 10.1 Claim and lease fields

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | Every attempt operation names it. This is what stops a former holder from writing (rule CL-9) |
| `task_id` | ref(task) | req | S | P C O | |
| `number` | int | req | S | P C O | 1 for the task's first attempt, then 2, and so on |
| `state` | enum(attempt_state) | req | S | P C O | |
| `outcome` | enum(attempt_outcome) | null* | S | P C O | Null until `state` is `ended` |
| `claimed_by` | ref(actor) | req | S | P C O | The actor that made the claim (a dispatcher, or the worker itself) |
| `holder` | ref(actor) | req | S | P C O | The actor that does the work. The same as `claimed_by` unless a dispatcher claimed for a worker |
| `worker_label` | text | null | C | P C O | Where the work runs, as the caller states it (rule A-2) |
| `session_ref` | text | null | C | P C O | The agent session doing the work, as the caller states it |
| `agent_kind` | text | null | S | P C O | Copied from the holder |
| `model` | text | null | C | P C O | The model that did the work, if the caller says |
| `lane` | ref(lane) | req | S | P C O | The lane the claim was made for |
| `task_lane` | ref(lane) | req | S | P C O | The task's lane at that moment. Differs from `lane` under rule LN-2 or for an `any` task |
| `task_version_at_claim` | int | req | S | O | |
| `contract_snapshot` | json | req | S | O | The work contract, routing and estimates as they were at the claim: what this attempt was told |
| `claimed_at` | time | req | S | P C O | |
| `started_at` | time | null | S | P C O | |
| `lease_expires_at` | time | null* | S | P C O | Null while `waiting` or `ended` |
| `last_heartbeat_at` | time | null | S | P C O | |
| `heartbeat_count` | int | req | S | O | |
| `progress_note` | text | null | C | P C O | The latest "how it is going" line sent with a heartbeat (at most 500 characters) |
| `progress_at` | time | null | S | P C O | |
| `nudge_count` | int | req | S | C O | Nudges recorded by the dispatcher on this attempt (`attempt.nudge`) |
| `last_nudge_at` | time | null | S | C O | |
| `notified_seq` | int | req | S | none | The last event `seq` the holder has been told about (rule CL-6) |
| `ended_at` | time | null* | S | P C O | |
| `ended_by` | ref(actor) | null* | S | P C O | Who ended it: the holder, the dispatcher, the owner, or `system` for an expiry |
| `end_note` | text | null | P C O | P C O | The reason given for a release or a cancel |
| `stale_call_at` | time | null | S | O | The first time a call arrived for this attempt after it had ended (rule CL-9) |
| `stale_call_count` | int | req | S | O | |

### 10.2 Result fields

Written by the Consumer in `attempt.finish`. These are the fields of Conductor's result (D-07;
mapping in section 19). All null until then.

| Field | Type | Notes |
|---|---|---|
| `summary` | markdown | What is now true, in a sentence or two. Required for every finish |
| `changed` | list<{`repo`, `path`, `note`}> | One item per file touched. An empty list means "none"; null means not reported |
| `commits` | list<{`repo`, `sha`, `url`, `title`}> | Same rule for empty and null |
| `verified` | markdown | The commands run and what they showed |
| `findings` | list<markdown> | What the next reader should know |
| `next` | markdown | The recommended next task, if any |
| `result_raw` | markdown | The result exactly as the Consumer wrote it, when it was written as one document |

Rules:

- **R-1** `summary` is required for the outcomes `done`, `partial`, `blocked` and `failed`.
- **R-2 Done needs evidence.** If the task's `verification` is set, an outcome of `done` is
  refused without `verified`. A task is done when its work is verified, not when someone says so.
- **R-3** Result fields are not edited after the attempt has ended. A correction is a comment.
- **R-4** A question is not a result. `question.ask` keeps the attempt open (section 11).

### 10.3 Usage fields

Written by the Consumer or the dispatcher, with the finish or later (`attempt.record_usage`).
All nullable; a figure that is not known stays null and is never stored as zero.

| Field | Type | Notes |
|---|---|---|
| `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_write_tokens` | int | Not negative |
| `cost_usd` | decimal | Not negative |
| `tool_calls`, `turns` | int | Not negative |
| `active_seconds` | int | Time the agent spent working, as it reports it. Wall time is derived (section 15) |
| `usage_detail` | json | Anything else the agent kind reports |

## 11. Questions and approval

A **question** is what a Consumer or Producer needs the owner to decide.

| Field | Type | Null | Writes | Reads | Notes |
|---|---|---|---|---|---|
| `id` | uuid | req | S | P C O | |
| `number` | int | req | S | P C O | Next in one sequence for the instance's questions; never reused |
| `key` | text | req | S | P C O | Derived: `Q-<number>`, for example `Q-17`. Accepted wherever a question id is, so the owner can answer a digest as "Q-17: B" (RF-09) |
| `task_id` | ref(task) | req | S | P C O | |
| `attempt_id` | ref(attempt) | null | S | P C O | Set when the asker holds the task's open attempt |
| `asked_by` | ref(actor) | req | S | P C O | |
| `body` | markdown | req | P C | P C O | The exact question. Never empty |
| `options` | list<{`key`, `label`, `detail`}> | null | P C | P C O | The choices, if there are any (at most 8) |
| `recommendation` | markdown | null | P C | P C O | What the asker would choose, and why |
| `blocking` | bool | req | P C | P C O | Default true: the task waits in `needs_owner`. False: the question is listed for the owner and the work carries on |
| `risky` | bool | req | P C | P C O | An answer lets something risky go on: a deletion, money, keys, permissions, a deploy outside the standing grants. The asker may raise the mark, never lower it: a question that is an approval (rule PK-2) reads true whatever was sent. It matters with 11.1 on |
| `state` | enum(question_state) | req | S | P C O | |
| `answer` | markdown | null* | O P | P C O | The owner's words, verbatim. Set with the answer |
| `chosen_option` | text | null | O P | P C O | The `key` of the option chosen, if one was |
| `answered_by` | ref(actor) | null* | S | P C O | The owner, or the actor that relayed the answer |
| `answered_on_behalf_of` | ref(actor) | null | S | P C O | The owner, when relayed (rule A-3) |
| `answered_at` | time | null* | S | P C O | |
| `answer_revision` | int | req | S | P C O | 0 until answered, 1 for the first answer, more if it was revised |
| `withdrawn_note` | text | null | P C | P C O | |
| `created_at` | time | req | S | P C O | |
| `closed_at` | time | null | S | P C O | When it was answered or withdrawn |

Rules:

- **Q-1** A task can have several open questions. Each is answered by itself.
- **Q-2** Asking a blocking question moves the task to `needs_owner` (reason `question`) and
  records in `resume_status` where it came from. If the asker holds the open attempt, the
  attempt becomes `waiting` and its lease clock stops: `lease_expires_at` is null, and no
  heartbeat is expected (rule CL-7).
- **Q-3** The task leaves `needs_owner` when its last open blocking question is answered or
  withdrawn and no approval is pending. It goes to `resume_status`: back to `in_progress`
  under the same attempt, with a fresh lease, if that attempt is still open; else to `ready`
  or `inbox`.
- **Q-4** The holder may release its attempt while it waits. The task stays in `needs_owner`,
  `resume_status` becomes `ready`, and the next attempt's context holds the question and
  the answer.
- **Q-5** Only the owner answers: an actor with `admin`, or one with `relay` on the owner's
  behalf, with the owner's words kept verbatim.
- **Q-6** Answering a question that is already answered is refused, unless the call says it is
  a revision. A revision replaces `answer`, adds one to `answer_revision`, and the earlier
  answer stays in the history. The holder is told (rule CL-6).
- **Q-7** A question can be withdrawn by its asker or by a Producer, with a note. Dropping or
  closing a task withdraws its open blocking questions; a non-blocking one stays open.
- **Q-8** A non-blocking question may be answered after its task is closed. The answer does not
  reopen the task. Acting on it is the Producer's: it files a task linked `follow_up_of` the closed
  one, or records in a `decision` comment why nothing follows (`08-conductor-integration.md` 8.1;
  RF-09).

**Approval** is the other thing only the owner can give. It needs no entity of its own:

- **AP-1** A task with `requires_approval` and no `approved_at` cannot enter `ready`. When a
  Producer marks it ready it goes to `needs_owner` (reason `approval`, `resume_status` `ready`).
  Turning the requirement on for a ready task sends it to the same wait, with or without
  passkeys. With passkeys off, a holder may read a revised goal and finish the current
  attempt even after that edit clears approval. The edit does not revoke the lease.
  It gates the next attempt, including review rework and revival after expiry (T-26, CL-10).
  Where cancellation is allowed, cancelling returns to inbox. An open blocking
  question waits for closure first, with inbox replacing ready as its resume target.
- **AP-2** `task.decide_approval` with `approved` sets `approved_at` and `approved_by` and moves
  the task on (rule Q-3). With `declined` it moves the task to `inbox` (reason
  `approval_declined`) with the owner's note. Only an approval wait accepts a decision (Q-5). A blocking question on a held attempt must be answered or withdrawn first.
- **AP-3** A change to any producer field in `ApprovedFields` clears `approved_at` and
  `approved_by`, even after a claim. This includes the full brief and `requires_approval`.
  Only planning changes (`priority`, `ordinal`, `tags`, `effort`, `impact`, `confidence`,
  `expected_minutes`, `due_at`, `not_before`) preserve approval. A ready task that still
  requires approval returns to `needs_owner` (T-25). PK-5 also restricts which edits
  are allowed when passkeys are on.

### 11.1 The owner's passkey (decision ERG-2543)

With the setting `ERGON_APPROVAL_PASSKEY=on` (`10-hosting-and-deploy.md` section 3; off by default) the
owner approves a risky request with a **passkey**: the device's own key, used after a fingerprint, that
signs that one request and that one decision. A token, whatever its capabilities, and the owner's
session by itself are refused. With the setting off nothing of this section applies, and `risky` is only
shown.

- **PK-1 What needs it.** `task.decide_approval`, both decisions, always; and `question.answer` on a
  risky question, a revision included. Anything that does not carry the owner's passkey is refused
  `forbidden`, with words that send the owner to Waiting on me. The refusal rolls everything back.
- **PK-2 What is risky.** A question marked `risky`, and every question that is an approval: one with an
  option whose key or label contains "approv" or "decline". No caller can lower that. A task's
  approval has no mark: it is always risky.
- **PK-3 One request, one decision.** The page asks for a challenge for the decision it is about to send
  (`POST /waiting/{key}/passkey`, `POST /questions/{key}/passkey`). The challenge is a hash of a fresh
  random value and of the operation, the task or question, its version or answer revision, what the
  owner saw of it, the decision and the owner's words. It works once, for 3 minutes. When the decision
  arrives Ergon builds the hash again from what it is about to do, so an answer made for another
  request, another decision, other words, or a task that changed since, does not fit.
- **PK-4 What Ergon checks.** The statement's type, origin and site; that it was not made in another
  site's frame; that the device verified the user (not only a touch); the ES256 signature with a
  registered key; and that the key's counter, where it has one, went up. The used challenge keeps
  which passkey decided what.
- **PK-5 One approval, for what was approved, once.** `requires_approval` cannot be turned off. A change
  of any field but the planning ones (`priority`, `ordinal`, `tags`, `effort`, `impact`, `confidence`,
  `expected_minutes`, `due_at`, `not_before`) clears the approval, however often the task was claimed, and
  a ready task goes back to `needs_owner` (T-25); so does turning `requires_approval` on. While the task is
  claimed, in progress, waiting or in review such a change is refused. No task that needs an approval and
  has none is claimed or started (`not_eligible`, reason `approval`) or revived (`attempt_ended`). The
  approval lasts until the task is closed, over several attempts if it takes them; `task.reopen` clears it,
  and so does redacting a field it covers, which is refused `task_held` while someone works on the task
  or it is in review: take it back with `task.unready` first. The page shows every field an approval covers, and after a
  change it takes no approval until the owner says they read it again.
- **PK-6 Passkeys come from the console.** `ergon passkey:enrol` prints a one-time code, good for 10
  minutes; the owner gives it to the page `/passkeys` and the device makes the key. Without the code the
  session adds none. A new code or a removal ends the code before it. `passkey:list` and `passkey:remove`
  are console commands too. A code, a new key and a removal are each an event on the owner's actor. No key registered
  means nobody can approve: enrol first, then switch the setting on.

What it does not stop, so that nobody counts on it:

- **Whoever administers the cluster gets round it**: they can run the console commands
  (`user:owner-login`, `passkey:enrol`), change the setting, the image or the database. Rights on the
  cluster must therefore be taken from workers first.
- The device's prompt names the site, not the request. A program that drives the owner's browser can
  start a prompt of its own, or change what the page shows. **Touch the sensor only right after pressing
  the button yourself.** Such a program could also try to use an enrolment code: enrol with none
  running, and check `passkey:list` afterwards.
- The signature covers the task's own fields. A worker also reads the task's parent, attachments, links and
  comments, and those can change after the approval: what an approved task may do has to stand in the task.
- An approval a token gave before the setting was on stays valid until its task is closed or changed.
- A producer can file the same work again without `requires_approval`, as an asker can word a question
  plainly (below). The setting protects the approval, not the choice to ask for one.
- The device decides how it verifies the user: some take the computer's password in place of a finger.
- It covers these two operations. A relay token can still answer a question that is neither marked nor
  an approval, write a `decision` comment, accept a review, consent to a guarded lane (LN-3) and
  withdraw a question; an asker can word a risky request as a plain question. Whoever acts on an answer
  reads `risky` and does not take a plain answer for an approval.

## 12. Audit events

Every change is recorded as one event: when, who, what, and why if a reason was given (D-05).
The events are the history the Observer reads, the source of every flow number, and what the
realtime channel signals from (D-04).

| Field | Type | Null | Notes |
|---|---|---|---|
| `seq` | int | req | One counter for the instance. Gives every event a place in one order |
| `id` | uuid | req | |
| `occurred_at` | time | req | |
| `actor` | ref(actor) | req | Who made the call (`system` for Ergon itself) |
| `on_behalf_of` | ref(actor) | null | The owner, when relayed (rule A-3) |
| `session_ref`, `worker_label` | text | null | The session context the caller stated (rule A-2) |
| `surface` | enum(surface) | req | How the call arrived |
| `action` | text | req | The name of the operation in section 16 (`task.update`, `attempt.finish`). Not operations: `attempt.stale_call`, which records a refused call (rule CL-9), and `passkey.enrol`, `passkey.register` and `passkey.remove`, which the console and the passkey page do (11.1) |
| `entity` | enum(entity) | req | What kind of row changed |
| `entity_id` | uuid | req | Which row |
| `task_id` | ref(task) | null* | Set for every event about a task or anything on it, so that one task's history is one lookup |
| `attempt_id` | ref(attempt) | null | Set when the call was made as part of an attempt |
| `changes` | list<{`field`, `before`, `after`}> | req | One item per field that changed, with the whole old and new value. For a new row, `before` is null for each field set |
| `reason` | text | null | The "why" given with the call |
| `from_status`, `to_status` | enum(status) | null* | Set together when the event changed the task's status |
| `task_version` | int | null* | The task's `version` after the event |
| `request_id` | text | null | The id of the call, shared by every event it caused |
| `idempotency_key` | text | null | The caller's key for the call, if it sent one (`04-api.md`) |

Rules:

- **E-1 One operation, one event.** A call that changes something writes exactly one event, in
  the same transaction as the change. (The one event written for a call that changes nothing
  else is `attempt.stale_call`.) A call that changes several tasks (a batch, a cascade)
  writes one event per task, all with the same `request_id`.
- **E-2** A call that changes nothing writes no event and moves no version. A repeated call
  that is recognised by its idempotency key writes nothing either.
- **E-3 Events are never changed or removed**, with one exception, redaction (E-7).
- **E-4** A reason is optional on every operation except where section 16 says it is required
  (release, block, close, drop, redact, delete).
- **E-5** Heartbeats are not events, unless they carry a progress note or revive an attempt.
  Reads are not events.
- **E-6 Status history is events.** The time a task spent in each status, its age in the
  current one, and every flow number in `07-dashboard-views.md` are computed from the events
  where `to_status` is set. Nobody types them in.
- **E-7 Redaction.** If private content was stored by mistake (a secret pasted into a
  comment), the owner can redact one field of one row. The value is replaced by a fixed marker
  in the row and in every event that holds it, any stored file bytes are destroyed, and one
  `admin.redact` event records who, when, which field and why, without the value.
- **E-8** After the transaction commits, each event becomes one realtime signal of
  `task_id`, `action`, `seq` and `task_version`, and nothing else (D-04). `task_id` and
  `task_version` are null for an event about no task (a setting, an actor, a view). One signal is
  not an event: the **beat**, sent once when a heartbeat moves a lease from late back to live
  (E-5 writes no event for it), carries `seq` null so that readers do not take it for a gap
  (`06-realtime.md`; F-02). The envelope and the channels are for `06-realtime.md`.

## 13. Status state machine

### 13.1 The picture

```mermaid
stateDiagram-v2
    [*] --> inbox: task.create
    inbox --> ready: task.ready
    inbox --> needs_owner: task.ready (approval pending)
    ready --> inbox: task.unready
    ready --> claimed: queue.claim
    claimed --> in_progress: attempt.start
    claimed --> ready: release / lease expired
    in_progress --> ready: release / lease expired
    in_progress --> needs_owner: question.ask
    needs_owner --> in_progress: answered (attempt still open)
    needs_owner --> ready: answered / approved
    needs_owner --> inbox: answered / approval declined
    in_progress --> in_review: attempt.finish done (review required)
    in_progress --> done: attempt.finish done
    in_progress --> blocked: attempt.finish partial, blocked, failed
    in_review --> done: review.accept
    in_review --> ready: review.request_changes
    blocked --> ready: task.unblock
    blocked --> inbox: task.unblock
    done --> inbox: task.reopen
    dropped --> inbox: task.reopen
    done --> [*]
    dropped --> [*]
```

Not drawn, to keep it readable: `task.block` (to `blocked` from `inbox`, `ready`, `claimed`,
`in_progress`), `task.drop` (to `dropped` from any open status) and `task.close` (to `done` from
any open status but `in_review`). The table in 13.3 is complete and is the one that binds.

### 13.2 The ready rule

A task may enter `ready` only when all of these hold. If one does not, the call is refused with
`not_ready` and the list of what is missing.

1. `title` and `goal` are set.
2. `lane` is set and names a lane that is not archived. (A parent needs no lane: 13.6.)
3. It has no open blocking question.
4. If `requires_approval` is true, `approved_at` is set. If it is not, the task goes to
   `needs_owner` and is not refused (rule AP-1).

This is the rule for one task in Ergon. The team's definition of ready for a user story is a
different thing and lives in `03-definition-of-done.md`.

### 13.3 Transitions

"Attempt's actors" means the attempt's `holder` or its `claimed_by`. A star means the call needs
`force` when someone else holds the task (rule F-1).

| # | From | To | Operation | Who | Conditions and effects |
|---|---|---|---|---|---|
| T-01 | (new) | `inbox` | `task.create` | produce | `task.create` takes no `ready`: making the task ready is a second call (T-02, T-03) |
| T-02 | `inbox` | `ready` | `task.ready` | produce | The ready rule holds |
| T-03 | `inbox` | `needs_owner` | `task.ready` | produce | Approval is pending (AP-1). Reason `approval`, `resume_status` `ready` |
| T-04 | `ready`, `claimed`*, `in_progress`* | `inbox` | `task.unready` | produce | Reason `unreadied` |
| T-05 | `ready` | `claimed` | `queue.claim` | consume, dispatch | The task is eligible (CL-1). Creates the attempt |
| T-06 | `claimed` | `in_progress` | `attempt.start` | attempt's actors | Sets `started_at`. `attempt.finish` and `question.ask` start a claimed attempt by themselves |
| T-07 | `claimed`, `in_progress` | `ready` | `attempt.release` | attempt's actors; produce* | Reason required. Attempt outcome `released`. The task keeps its place in order |
| T-08 | `claimed`, `in_progress` | `ready` | `lease.sweep` | system | The lease ran out (CL-8). Attempt outcome `expired`. Reason `lease_expired` |
| T-09 | `claimed`, `in_progress` | `blocked` | `lease.sweep` | system | As T-08, when the task has reached the limit of expired attempts. Reason `attempts_exhausted`, `resume_status` `ready` |
| T-10 | `ready`, `blocked` | `claimed`, `in_progress` | `attempt.heartbeat`, `attempt.finish` | attempt's actors | Revival of an expired attempt (CL-10). Reason `revived` |
| T-11 | `claimed`, `in_progress` | `needs_owner` | `question.ask` (blocking) | attempt's actors | Attempt state `waiting`, lease stopped. Reason `question`, `resume_status` `in_progress` |
| T-12 | `inbox`, `ready` | `needs_owner` | `question.ask` (blocking) | produce | `resume_status` is the status it came from |
| T-13 | `needs_owner` | `resume_status` | `question.answer`, `question.withdraw`, `task.decide_approval` (approved) | admin, relay; withdraw: the asker, produce | When nothing is left to wait for (Q-3). To `in_progress`: same attempt, state `running`, fresh lease. To `ready`: the ready rule is checked again; if it fails the task goes to `inbox` |
| T-14 | `needs_owner` | `inbox` | `task.decide_approval` (declined) | admin, relay | Reason `approval_declined` |
| T-15 | `in_progress` | `done` | `attempt.finish` (`done`) | attempt's actors | `review_required` is false. Rules R-1, R-2, PC-4. Sets `resolution` `completed`, `result_attempt_id`, `closed_at` |
| T-16 | `in_progress` | `in_review` | `attempt.finish` (`done`) | attempt's actors | `review_required` is true |
| T-17 | `in_progress` | `blocked` | `attempt.finish` (`partial`, `blocked`, `failed`) | attempt's actors | Reason `attempt_partial`, `attempt_blocked` or `attempt_failed`; `resume_status` `ready`. A Producer decides what happens next: reroute, split, or unblock |
| T-18 | `in_review` | `done` | `review.accept` | admin, relay; produce if not the attempt's holder | As T-15 |
| T-19 | `in_review` | `ready` | `review.request_changes` | as T-18 | A note is required. Reason `changes_requested`. The next claim is a new attempt |
| T-20 | `inbox`, `ready`, `claimed`*, `in_progress`* | `blocked` | `task.block` | produce | Reason required; reason code `manual` or `no_response`. `resume_status`: `inbox` if it came from there, else `ready` |
| T-21 | `blocked` | `resume_status` | `task.unblock` | produce | Reason `unblocked`. To `ready` only if the ready rule holds, else `inbox` |
| T-22 | any open status* | `dropped` | `task.drop` | produce | Reason and `resolution` required (not `completed`). `duplicate` and `superseded` need the other task and create the link. Open blocking questions are withdrawn (Q-7) |
| T-23 | any open status* but `in_review` | `done` | `task.close` | produce | Done without an attempt's result: a parent, or work finished outside Ergon. Reason required. `result_attempt_id` stays null |
| T-24 | `done`, `dropped` | `inbox`, or `ready` if asked and the ready rule holds | `task.reopen` | produce | Reason `reopened`. Clears `resolution`, `closed_at` and `result_attempt_id`; attempts and history stay |
| T-25 | `ready` | `needs_owner` | `task.update` | produce | Only as the effect of rule AP-3 (an approved contract was changed) |
| T-26 | As T-07, T-08 or T-19 | `needs_owner` | `attempt.release`, `lease.sweep` or `review.request_changes` | As for the original operation | Approval pending instead of returning to ready. Keep the attempt outcome and note. Reason `approval`, resume `ready` |

Any other change of status is refused with `invalid_transition`, and the error lists the
operations that are allowed from the current status for that caller.

### 13.4 Rules

- **F-1 Taking a held task needs force.** An operation that would end an open attempt, called
  by anyone but that attempt's actors (T-04, T-07, T-20, T-22, T-23), is refused with
  `task_held`, naming the holder and the lease expiry, unless the call says `force: true`. With
  force, the attempt ends with outcome `cancelled` and the caller's reason, in the same event.
  The former holder learns of it on its next call (rule CL-9).
- **F-2** The status field is never written directly. The dashboard's status control and
  drag between board columns call the operation that makes that move, and offer only the
  moves the table allows.
- **F-3** A closed task accepts comments, attachments, tags, links and usage, and nothing else,
  until it is reopened.
- **F-4** Every transition sets `status_reason`, `status_note` (the reason text, if given),
  `status_changed_at` and, on leaving `blocked` or `needs_owner`, clears `blocked_on` and
  `resume_status`.

### 13.5 Order: priority and ordinal

There is one ordered list of tasks: by `priority` (`urgent` first), then by `ordinal`, then by
`number`. Every list, every board column and the pull order use it, so what the owner sees at
the top of `ready` is what is pulled next.

- **OR-1** A new task goes to the end of its priority band.
- **OR-2** `task.move` puts a task just before or just after another task, or at the top or
  bottom of a band. If the neighbour has a different priority, the moved task takes it. One
  event holds both changes.
- **OR-3** Changing `priority` with `task.update` puts the task at the end of the new band.
- **OR-4** A change of status never changes `ordinal`. A released or expired task is back where
  it was.

### 13.6 Parents and children

- **PC-1** A task with `parent_id` set is a child; a task with at least one child, or of type
  `group`, is a **parent**. A chain of parents is at most 5 deep and never loops.
- **PC-2** A parent is worked through its children. It is never eligible for a claim, needs no
  lane, and uses only the statuses `inbox`, `ready` (read as "open"), `needs_owner`, `blocked`,
  `done` and `dropped`.
- **PC-3** A task with an open attempt cannot be given a child, nor be made a `group` with
  `task.update` (`task_held`). Release it first.
- **PC-4** `task.close` on a parent is refused with `open_children` while any child is open. So
  are `review.accept` and an `attempt.finish` that would make the task `done`: a child can be
  filed while the task waits in review, or once its attempt expired (ERG-2525).
  `task.drop` on a parent with open children is refused unless the call says `cascade: true`,
  which drops every open child, their open children and so on, deepest first, with the same
  resolution and reason, one event each, all or none. A held task below refuses the whole call
  (`task_held`), with `force` or without: `force` takes only the task the call names (ERG-2372).
- **PC-5** A child's status never moves its parent. The counts of children by status, and
  whether a parent could now be closed, are derived (section 15).
- **PC-6** A new child can copy `project`, `repo`, `area`, `tags`, `lane` and the work contract
  from its parent when the call asks for it. They are copied once; later edits to either do
  not reach the other.
- **PC-7** An open task is never put under a closed (`done`, `dropped`) or deleted parent: filing,
  moving or reopening it there is refused with `validation_failed` (`parent_id`, `not_allowed`),
  naming the parent and the way out. So is a `task.restore` of a task that was reopened while it
  was deleted (ERG-2525). These writes, and those of PC-4, take the graph lock first (01#7.3), so two of them at the same moment run one after the other. A closed task may
  be moved there, and an open one that was there before this rule stays, and can be edited and
  closed (ERG-2433).

### 13.7 Deletion (owner, PQ-2)

A task is never hard deleted. It can be hidden with a soft delete, which the owner answered
"fine" on 2026-12-11 (FX-01).

- **DL-1** `task.delete` (admin, reason required) sets `deleted_at`. Only a closed task (`done`
  or `dropped`) can be deleted; any other is refused with `invalid_transition`, so the way out
  for open work stays `task.drop`. The status does not change. One event, entity `task`.
- **DL-2** A deleted task is left out of `task.list`, `task.search`, `flow.summary`, the queue
  and every view. `task.list` takes `deleted` = `exclude` (default), `include` or `only`; the
  last two need `admin`. `task.get` and `task.history` still return it, with `deleted_at` set,
  and links to it still show its key and title.
- **DL-3** `task.restore` (admin) clears `deleted_at`. The task comes back as it was; one that is
  open does not come back under a closed or deleted parent (PC-7). Deleting a deleted task or
  restoring a live one changes nothing and writes no event (E-2).
- **DL-4** Nothing is removed. Redaction (E-7) stays the one way content is erased (DM-11).

## 14. Claim, lease and heartbeat

Work is pulled, never pushed (D-06). A consumer asks for work in a lane; Ergon gives it the first
task it may have, and a lease on it. The lease is the consumer's promise that it is still there.

- **CL-1 Eligible.** A task can be claimed when all of these hold: its status is `ready`; it is
  not a parent; every task it `depends_on` is `done`; `not_before` is null or past; its lane
  fits the claim (LN-1, LN-2); its `agent_kind` is null or equals the holder's; the holder is
  not on hold.
- **CL-2 Pull.** `queue.claim` for a lane gives the first eligible task in the order of 13.5.
  If there is none, the answer says so; that is not an error. Two claims made at the same
  moment never get the same task, and neither waits for the other to choose a task: a task
  being claimed at that instant is passed over, not waited on. Their commits still take turns
  for the event counter (`01-architecture.md` AR-08; F-03).
- **CL-3 Claim by id.** `queue.claim` can name a task. It must be eligible. If it is not, the
  call is refused with the reason: `task_held` with the holder and the lease expiry, or
  `not_eligible` with what is in the way.
- **CL-4 What a claim does.** It creates the attempt (`number` is one more than the task's last),
  with `state` `claimed` and `lease_expires_at` set to now plus the lease length (the lane's, or
  the setting; 30 minutes). It stores the contract snapshot, moves the task to `claimed`, and
  returns the attempt, the lease expiry, the heartbeat interval to keep (5 minutes) and the
  task's context bundle (section 16.3), so that one call is enough to start work.
- **CL-5 Claiming for a worker.** A dispatcher (`dispatch`) may name another actor as the
  `holder`. Either of the two may then call the attempt's operations.
- **CL-6 Heartbeat.** `attempt.heartbeat` sets `last_heartbeat_at` and moves `lease_expires_at`
  to now plus the lease length. It may carry a progress note. Its answer holds the new expiry,
  the task's `version` and **notices**: what others have done to the task since the holder was
  last told (fields changed, an answer arrived, a comment was added), taken from the events
  after `notified_seq`. Any other attempt operation gives the same notices; a read of the bundle gives none.
- **CL-7 Waiting stops the clock.** While the attempt is `waiting` for the owner, there is no
  lease to keep, no heartbeat is expected and nothing expires. When the answer arrives the
  attempt is `running` again with a full lease from that moment.
- **CL-8 Expiry.** A lease that has run out shows at once: reads compute the lease state from
  the clock, never from a stored flag. `lease.sweep`, run by Ergon every 30 seconds, then ends
  each such attempt with outcome `expired`. It returns to `ready` (T-08) or waits for approval
  (T-26). If the task now has 3 expired attempts
  (the setting), it goes to `blocked` (T-09), so that a task that kills its workers is
  not handed out for ever. The sweep changes each attempt at most once, however many copies of
  it run. After Ergon starts, the sweep ends nothing for one heartbeat interval
  (`lease.heartbeat_seconds`), so that leases that ran out while Ergon itself was down are not
  shown as failed workers; reads still show them as expired (`01-architecture.md` AR-10; F-03).
- **CL-9 A former holder cannot write.** Every attempt operation names the attempt. If that
  attempt has ended, the call is refused with `attempt_ended` and says how it ended, who ended
  it, why, and who holds the task now. The first such call is recorded as an
  `attempt.stale_call` event, and all of them are counted on the attempt, so the owner can
  see a worker that is still running after it lost its task.
- **CL-10 Revival.** One exception to CL-9. If an attempt ended as `expired`, is still the
  task's latest attempt, and the task's status has not changed since the sweep, then a heartbeat
  or a finish from the attempt's actors reopens it: the outcome is cleared, the task returns
  to `in_progress` (or `claimed`) with reason `revived`, and the call goes on as usual. A
  machine that slept through its lease loses nothing, unless the task was given to someone else
  or became a parent since (it was given a child, deleted or not, or made a `group`). A parent
  is worked through its children (PC-2), so a heartbeat on it is refused `attempt_ended`. A
  finish still reopens the attempt, so that the result can be handed in, but it does not make
  the task `done` over an open child (PC-4).
  An expired attempt that never started cannot revive while a dependency is open or dropped.
  A first blocking question also checks dependencies under the graph lock. An open claim
  may start or finish after a dependency is added. Already started work may still be
  handed in after expiry.
- **CL-11 Release.** The attempt's actors may give the task back at any time, with a reason.
  It returns to `ready` in its old place unless approval is pending (T-26).
- **CL-12 Nudges.** A dispatcher may record that it probed or nudged a silent holder
  (`attempt.nudge`). Ergon counts them and does nothing else. Giving up is the dispatcher's
  call: `task.block` with reason code `no_response` and `force`.
- **CL-13** A task has at most one open attempt. An actor may hold attempts on several tasks;
  how many a worker should have at once is the dispatcher's business, not Ergon's.
- **CL-14** Only Ergon's clock counts. No time sent by a caller is used for a lease.

## 15. Derived values

Computed when read, from stored fields, events and the clock. Never stored as typed-in values,
never accepted in a write.

| Value | On | Definition |
|---|---|---|
| `age_in_status` | task | now minus `status_changed_at` |
| `time_in_status` | task | For each status, the total time the task has spent in it, from its status events |
| `lease_state` | attempt | `live`: the lease has not run out and the last heartbeat (or the claim) is newer than the late threshold · `late`: the lease has not run out, the heartbeat is older than that, and the holder is not held (a held holder's lease reads `live` until it runs out, C-18, W4-11c) · `expired`: the lease has run out and the sweep has not ended the attempt yet · `stopped`: the attempt is `waiting` · `none`: the attempt has ended |
| `wall_seconds` | attempt | `ended_at` (or now) minus `started_at`; null if it never started |
| `eligible` | task | Rule CL-1, without the parts that depend on who asks |
| `not_eligible_because` | task | Why not, as codes: `status`, `parent`, `dependency_open`, `dependency_dropped`, `not_before`, `lane_archived`, `approval` (11.1) |
| `waiting_on` | task | The tasks it `depends_on` that are not `done` |
| `blocks` | task | The open tasks that `depends_on` it |
| `children` | parent | Count of children in total and by status group |
| `closable` | parent | True when it has children and none is open |
| `open_questions` | task | Count of questions in state `open` |
| `waiting_on_owner` | task | True when the status is `needs_owner` or `in_review`, or any question is open |
| `usage_total` | task | Each usage figure summed over the task's attempts; null where no attempt reported it |
| `changed_since(v)` | task | The fields changed after version `v`, from the events |
| `available_operations` | task | The operations of section 16 that would be accepted now from this caller. It lets an agent or the dashboard see the allowed next steps without knowing the state machine. As built, the task, comment, attachment and link operations, by capability and state (ERG-2348) |
| `flags` | task | The list of problem flags below, each with `code`, `level`, `since` and a sentence in words |
| `attention` | task | `stuck` if any flag is at that level, else `slow` if any is, else `none` |

**Flags.** A flag is a fact about a task that the owner should see without opening it. Each is
computed from recorded data, so it clears by itself when the data changes. Thresholds are
settings; the defaults marked † are for `07-dashboard-views.md` to fix.

| Code | Level | True when |
|---|---|---|
| `lease_expired` | stuck | The open attempt's `lease_state` is `expired` |
| `heartbeat_late` | stuck | The open attempt's `lease_state` is `late` (no heartbeat for 10 minutes) |
| `attempts_exhausted` | stuck | Status `blocked` with that reason |
| `dependency_dropped` | stuck | The task is open and a task it `depends_on` is `dropped` |
| `stale_calls` | stuck | The task is open and its latest ended attempt has `stale_call_count` above zero: a worker is still going after losing the task |
| `aging` | slow or stuck | `age_in_status` is past the slow or the stuck threshold for that status † |
| `not_started` | slow | Status `claimed` for longer than the start threshold (5 minutes †) |
| `over_expected` | slow | Status `in_progress` and the attempt's `wall_seconds` is more than `expected_minutes` times a factor (1.5 †) |
| `retried` | slow | The task is open and has had at least `flow.retried_after_attempts` attempts (2 †; `07-dashboard-views.md` section 11) |
| `overdue` | slow | The task is open and `due_at` is past |

A task in `needs_owner` never carries `lease_expired`, `heartbeat_late` or `not_started`: it is
waiting for the owner, not stuck (rule CL-7). Whether a long wait for the owner counts as
`aging` is a threshold like any other.

Lead time, cycle time and throughput are defined in `07-dashboard-views.md` from the times of
section 4.9 and the status events.

## 16. Operations catalogue

These are all the things that can be done to Ergon. The REST API, the MCP server and the
dashboard each offer them under their own shapes and names, and add nothing of their own (D-03).
`04-api.md` and `05-mcp.md` each carry a parity table against this list.

### 16.1 Rules for every operation

- **OP-1 Names.** The name here (`task.create`) is the event's `action` and the name the docs
  use, whatever a route or a tool is called.
- **OP-2 Task references.** Wherever a task is named, its `id` or its `key` is accepted.
- **OP-3 All or nothing.** An operation happens completely or not at all, with its event.
- **OP-4 Safe to repeat.** Every write accepts an idempotency key. The same key with the same
  content returns the first answer and does nothing twice; the same key with different content
  is refused (`idempotency_conflict`). How long a key is remembered is for `04-api.md`.
- **OP-5 Stale reads.** `task.update`, `task.move` and `comment.edit` accept `expected_version`.
  If the stored version differs, nothing is written and the error (`version_conflict`) carries
  the current version and the fields that changed since. Which surfaces must send it is for
  `04-api.md`; the dashboard always does. Other writes do not need it: they add to the task
  (tags, comments, attachments, links, questions), are guarded by the state machine, or are
  guarded by the attempt id (CL-9).
- **OP-6 Partial updates.** An update changes only the fields it names. Null clears a field.
  A field marked S is refused (`field_not_writable`, naming it).
- **OP-7 Why.** Every write accepts a `reason`, stored on the event. It is required only where
  the table says so.
- **OP-8 For the owner.** A caller with `relay` may add `on_behalf_of` the owner where the
  table lists `relay` (rule A-3), and nowhere else: REST and MCP accept it on exactly those
  operations (RF-01). The owner's wish to close, drop or reopen a task is recorded as a comment
  `on_behalf_of` the owner, and the call cites it in its `reason`.
- **OP-9 Answers.** A write returns the changed row with its new `version` and the task's
  `last_event_seq`, so the caller does not have to read again. An error names the rule broken
  (16.4) and, for a field, the field.

### 16.2 Writes

"Who" is the capability needed, or a role in the row itself. Surfaces: **A** REST API, **M** MCP,
**U** dashboard; this is the least each surface must offer.

| Operation | Who | Main input | What it does | Surfaces |
|---|---|---|---|---|
| `task.create` | produce | `title`; any field marked P (`parent_id` among them); `inherit` (PC-6); `reason` | Files one task (T-01). Returns `id`, `key` and status | A M U |
| `task.create_batch` | produce | Up to 50 items, each with `task.create`'s fields (not `inherit`), a local name, and optionally `parent` and `links`, which may use the local names; one `reason` | Files all of them or none. Returns each local name with its `id` and `key` | A M |
| `task.update` | produce; relay with `on_behalf_of` (LN-3, `owner_words`) | Any fields marked P; `expected_version` | Changes the named fields. Rules LN-3, AP-3, OR-3, PC-1, PC-3, PC-7 | A M U |
| `task.tag`, `task.untag` | produce | Tag names | Adds or removes tags, one event per call | A M U |
| `task.move` | produce | `before` or `after` a task, or top or bottom of a priority | Places the task in the list (OR-2) | A M U |
| `task.ready` | produce | | T-02 or T-03 | A M U |
| `task.unready` | produce | `force` | T-04 | A M U |
| `task.block` | produce | `reason` (required); `reason_code`; `blocked_on`; `force` | T-20 | A M U |
| `task.unblock` | produce | | T-21 | A M U |
| `task.decide_approval` | admin, relay | `approved` or `declined`; note | AP-2 (T-13, T-14) | A M U |
| `task.close` | produce | `reason` (required); `force` | T-23; PC-4 | A M U |
| `task.drop` | produce | `resolution` and `reason` (required); the other task for `duplicate` and `superseded`; `cascade`; `force` | T-22; PC-4 | A M U |
| `task.reopen` | produce | `ready` | T-24, PC-7 | A M U |
| `link.add` | produce | The two tasks, `kind`, `note` | Section 7 | A M U |
| `link.remove` | produce | The link | LK-4 | A M U |
| `comment.add` | produce, consume; relay for `on_behalf_of` | Task; `body`; `kind`; `reply_to` (Ergon records the attempt, if written during one) | Section 8 | A M U |
| `comment.edit` | the author | `body`; `expected_version` | CM-2 | A M U |
| `attachment.add` | produce, consume | Task; a kind other than `file` with its fields; `role`; comment; attempt | Section 9 | A M U |
| `attachment.upload` | produce, consume | Task; the bytes; `file_name`; `role`; `title`; `description`; `reason` | AT-1, AT-2. How bytes travel on each surface is for `04-api.md` and `05-mcp.md` | A M U |
| `attachment.update` | who added it; produce | `title`, `description`, `role` | | A M U |
| `attachment.remove` | who added it; produce | | Sets `removed_at` | A M U |
| `question.ask` | produce; the attempt's actors | Task; `body`; `options`; `recommendation`; `blocking`; `risky` | Q-2 (T-11, T-12). On a task someone else holds, a Producer's question cannot be blocking | A M |
| `question.answer` | admin, relay | `answer`; `chosen_option`; `revision` | Q-3, Q-5, Q-6 (T-13) | A M U |
| `question.withdraw` | the asker; produce | Note | Q-7 (T-13) | A M U |
| `queue.claim` | consume; dispatch to name another `holder` | `lane`; `include_accepted`; a task (CL-3); `holder`; `worker_label`; `session_ref`; `model` | CL-1 to CL-5 (T-05). Returns the attempt and the bundle, or "nothing to claim" | A M |
| `attempt.start` | the attempt's actors | Attempt; `worker_label`; `session_ref`; `model` | T-06 | A M |
| `attempt.heartbeat` | the attempt's actors | Attempt; `progress_note` | CL-6; CL-10 | A M |
| `attempt.nudge` | dispatch | Attempt; probe or nudge; note | CL-12 | A M |
| `attempt.release` | the attempt's actors; produce with `force` | Attempt; `reason` (required) | T-07; Q-4 | A M U |
| `attempt.finish` | the attempt's actors | Attempt; `outcome` (`done`, `partial`, `blocked`, `failed`); the result fields; usage; `blocked_on` | T-15 to T-17; R-1, R-2; CL-10; PC-4 | A M |
| `attempt.record_usage` | the attempt's actors; produce | Attempt; usage fields | Sets the figures named, on an open or ended attempt. A figure already set is replaced and the old one stays in the event | A M |
| `review.accept` | admin, relay; produce if not the attempt's holder | Task; note | T-18, PC-4 | A M U |
| `review.request_changes` | as `review.accept` | Task; note (required) | T-19 | A M U |
| `actor.hold`, `actor.unhold` | dispatch, admin | Actor; `reason` | Sets or clears the hold (section 3) | A M U |
| `lane.save`, `lane.archive` | admin | The lane's fields | Section 6 | A U |
| `tag.update` | produce | `description`, `color` | | A U |
| `actor.save`, `actor.disable` | admin | The actor's fields | Section 3 | A U |
| `setting.set` | admin | Key and value | Section 18 | A U |
| `admin.redact` | admin | Entity, row, field; `reason` (required) | E-7 | A U |
| `task.delete` | admin | `reason` (required) | DL-1, DL-2: sets `deleted_at` on a closed task (owner, PQ-2) | A U |
| `task.restore` | admin | | DL-3: clears `deleted_at`; PC-7 | A U |
| `credential.issue` | admin | Actor, `name`, `scopes`, `expires_at` | Issues a token and returns its secret once (`04-api.md` section 3.1) | A U |
| `credential.revoke` | admin; any actor for its own | Credential; `reason` | Sets `revoked_at` (`04-api.md` section 3.1) | A U |
| `run.report` | report | A whole report of one run (section 22) | Creates or moves on a scheduled run (RU-2 to RU-5); touches no task | A |
| `view.save` | admin | The view's fields (`07-dashboard-views.md` section 8); `expected_version` when replacing | Creates or replaces a saved view | A U |
| `view.delete`, `view.set_default`, `view.move` | admin | The view; for `move`, its new `position` | `07-dashboard-views.md` section 8 (SV-4: built-in views are hidden, not deleted) | U |
| `lease.sweep` | system | | CL-8. Not callable from outside | none |

The `credential.*` family (tokens, `04-api.md` section 3.1) and the `view.*` family (saved
views, `07-dashboard-views.md` section 8) are defined in those docs and listed here so that the
catalogue is complete (F-04). Saved views are the dashboard's: they are not on MCP, and the API
only reads them.

### 16.3 Reads

All need `read`. Shapes, filters, paging and size limits are for `04-api.md` and `05-mcp.md`;
this table says what must be answerable.

| Operation | Answers |
|---|---|
| `task.get` | One task with its fields and derived values, and on request its comments, attachments, links, attempts, questions and children |
| `task.list` | Tasks filtered by any stored field of section 4, by tag, link, parent, holder, flag, `attention` and `waiting_on_owner`; in the order of 13.5 unless another is asked for. Closed tasks are left out unless asked for; deleted tasks are left out unless an admin asks for them (DL-2) |
| `task.search` | Tasks whose title, description, owner's words, contract, comments or questions hold the words given. Used by a Producer before it files, to avoid a duplicate |
| `task.bundle` | The context bundle (below), as data or, with `format` `brief`, as one Markdown document in the shape of `08-conductor-integration.md` section 6. The brief is a representation of the bundle, not another operation: same content, same budget and cut order (F-01) |
| `task.history` | One task's events in order |
| `queue.peek` | For a lane: how many tasks are eligible, which would be pulled next, and the open attempts with their lease state. Claims nothing |
| `attempt.get`, `attempt.list` | Attempts by task, holder, state, outcome and lease state (for example: every late claim, oldest first) |
| `question.list` | Questions by state and task. With no filter: the open ones, oldest first, which is what waits for the owner |
| `comment.list`, `attachment.list`, `attachment.get`, `attachment.download` | A task's comments and attachments; one attachment's fields; its bytes |
| `event.list` | Events after a given `seq`, in order, for catching up after a lost connection (`06-realtime.md`) |
| `flow.summary` | Counts of tasks by status and lane, counts by flag, and the tasks that need attention. The numbers themselves are defined in `07-dashboard-views.md` |
| `lane.list`, `tag.list`, `actor.list`, `actor.me` | The lanes, tags and actors; who the caller is and what it may do |
| `credential.list` | Credentials without secrets, newest first; an actor sees its own, an admin all (`04-api.md` section 3.1) |
| `run.list` | Scheduled runs, newest start first, by source, state and when they ended, with when the last report came (section 22) |
| `view.list` | The owner's saved views and the built-in ones, in menu order (`07-dashboard-views.md` section 8) |
| `meta.describe` | The enums, the fields with their rules, the limits and the settings, so that an agent can learn what is valid without this doc |
| `system.health` | Whether Ergon is up, and when the lease sweep last ran |

**The context bundle** is everything a Consumer needs to do a task, in one read. `queue.claim`
returns it and `task.bundle` returns it again at any time. It holds, in this order:

1. The task: identity, the owner's words, classification, routing, estimates, the work
   contract, times, custom fields, `version`.
2. The open attempt: its number, the lease expiry, the heartbeat interval.
3. The chain of parents: each one's key, title and goal.
4. What it depended on: each `depends_on` task's key, title and status, and for those that
   are done, the summary, findings, changed files and commits of the result.
5. Its other links: kind, key, title, status.
6. Earlier attempts: number, outcome, summary, findings, what was verified, the recommended
   next step and how each ended.
7. Questions with their answers, open ones first.
8. Comments, oldest first.
9. Attachments with role `context` that are not removed: their fields, and the text of small
   text files.
10. `available_operations`. Notices (CL-6) and the open attempt (2) come with the claim and the
    attempt operations, not with a read of the bundle.

What is cut when a bundle is too large, and in what order, is for `04-api.md` and `05-mcp.md`.
The order above is the order of importance: the task and its contract are never cut.

### 16.4 Named refusals

| Code | Refused because |
|---|---|
| `validation_failed` | A field has a wrong type, value or size. Names each field |
| `field_not_writable` | The field is set by Ergon, or the caller may not set it |
| `not_found` | No such row |
| `forbidden` | The caller lacks the capability. Names it |
| `version_conflict` | The task changed since `expected_version` (OP-5) |
| `idempotency_conflict` | The key was used with different content (OP-4) |
| `invalid_transition` | The state machine does not allow it. Lists what is allowed |
| `not_ready` | The ready rule fails. Lists what is missing |
| `not_eligible` | The task cannot be claimed. Lists why (`not_eligible_because`) |
| `task_held` | Someone holds the task, and `force` was not given or does not apply. Names the holder and the lease expiry |
| `attempt_ended` | The attempt is over (CL-9). Says how, by whom, why, and who holds the task now |
| `actor_held` | The holder is on hold |
| `evidence_required` | `done` without `verified` on a task that has `verification` (R-2) |
| `open_children` | A parent with open children (PC-4) |
| `cycle` | The link or parent would make a loop. Lists it |
| `duplicate` | The `external_ref` or the link already exists. Names the existing row |
| `question_closed` | The question is answered or withdrawn, and the call is not a revision |
| `limit_exceeded` | A count or size limit of section 18 |

How these become HTTP statuses and problem documents is for `04-api.md`; how they become tool
errors is for `05-mcp.md`. Both keep the codes.

## 17. Invariants

Each is a statement a test can check against the store after any sequence of operations.

- **I-1** Every stored change has exactly one event, written in the same transaction. Applying a
  task's events in order to nothing gives its current fields.
- **I-2** No event is ever changed or removed, except by a redaction, which leaves its own event.
- **I-3** A task has at most one open attempt, whatever the order in which claims, sweeps,
  revivals and forced operations arrive. No task is ever held by two holders.
- **I-4** `current_attempt_id` is set exactly when the status is `claimed` or `in_progress`, or
  `needs_owner` with an attempt in state `waiting`.
- **I-5** `resolution` is set exactly when the task is closed: `completed` with `done`, any
  other value with `dropped`.
- **I-6** A task entered `ready` only when the ready rule held.
- **I-7** A task in `needs_owner` has an open blocking question or a pending approval.
- **I-8** The task that a claim returns is the first eligible task in the order of 13.5 that
  is not being changed at that instant (CL-2; F-03).
- **I-9** The times of section 4.9, `attempt_count` and `version` equal what the events give.
- **I-10** `version` goes up by exactly one for each event that changes a field of the task,
  and not otherwise.
- **I-11** An ended attempt's result fields never change.
- **I-12** A task that is `done` with `verification` set either has a result with `verified` or
  was closed by hand with a reason.
- **I-13** `depends_on` links and parent chains have no loops; no parent chain is deeper than 5.
- **I-14** A parent has no attempts made after it became a parent.
- **I-15** The owner's words, answers and comments made on the owner's behalf are stored and
  returned exactly as received.
- **I-16** No write sets a derived value or a field marked S.
- **I-17** An attempt that is not `ended` and not `waiting` has a lease expiry; one that is
  `waiting` or `ended` has none.

## 18. Settings and limits

All provisional. Settings are changed with `setting.set`; limits are fixed per release.

| Setting | Default | Used by |
|---|---|---|
| `instance.key_prefix` | `ERG` | Task keys (4.1) |
| `lease.seconds` | 1800 (30 minutes) | CL-4; a lane may override it |
| `lease.heartbeat_seconds` | 300 (5 minutes) | The interval a claim tells the consumer to keep (CL-4) |
| `lease.late_after_seconds` | 600 (10 minutes, two missed heartbeats) | `lease_state` `late`, flag `heartbeat_late` |
| `lease.sweep_seconds` | 30 | CL-8 |
| `lease.max_expired_attempts` | 3 | CL-8 |
| `attachments.max_total_bytes` | 5368709120 (5 GiB) | AT-1: an upload that would take the instance's stored file bytes over it is refused with `limit_exceeded` (`01-architecture.md` AR-09; F-03) |
| `flow.start_after_seconds` | 300 | Flag `not_started` |
| `flow.over_expected_factor` | 1.5 | Flag `over_expected`. A setting that is a number takes at most 16383 digits after the point |
| `flow.retried_after_attempts` | 2 | Flag `retried` |
| `flow.aging.<status>.slow_seconds`, `.stuck_seconds` | per status (`07-dashboard-views.md` 7.3); 0 means off | Flag `aging`, attention |
| `flow.aging.mode` | `adaptive` | Slow thresholds (07 section 7.4) |
| `flow.aging.adaptive_factor`, `.min_samples`, `.window_days` | 2, 20, 30 | Adaptive slow (07 section 7.4) |
| `flow.min_samples` | 5 | Flow percentiles (07 section 10) |
| `instance.time_zone` | `UTC` | Days in the flow numbers (07 section 10) |
| `dashboard.closed_window_days` | 7 | Board's done and dropped columns (07 section 3.2) |
| `dashboard.idle_window_hours` | 24 | Idle workers (07 section 3.4) |
| `dashboard.refresh_seconds` | 30 | Dashboard refresh (07 section 6) |

A `lease` setting, and a `flow` setting that becomes a duration or is a factor of one, has an upper bound, which `meta.describe` gives as `max`
(ERG-2287, ERG-2321): `lease.seconds` 86400 (24 hours); `lease.heartbeat_seconds` 3600 (one hour, because
the sweep ends nothing for one interval after a start); `lease.max_expired_attempts` 100; `lease.late_after_seconds`,
`lease.sweep_seconds`, `flow.start_after_seconds` and the `flow.aging` seconds 31536000 (365 days);
`flow.aging.window_days` 365; `flow.over_expected_factor` and `flow.aging.adaptive_factor` 100. A higher value is refused with `out_of_range`. One stored before the
bound is still shown as it is, and counts as the bound.

The flow and dashboard values are fixed in `07-dashboard-views.md` section 11; the two tables
are kept the same (RF-11).

| Limit | Value |
|---|---|
| `title` | 200 characters |
| One-line text fields (`status_note`, `progress_note`, notes on links); an actor's `held_reason` | 500 characters |
| Each markdown field; a comment body | 64 KB |
| `custom`; `usage_detail` | 16 KB, numbers written out in full |
| Keys in `custom` | 50 |
| Tags on a task; length of a tag | 30; 50 characters |
| Attachments on a task; size of a file | 100; 25 MB |
| Tasks in one `task.create_batch` | 50 |
| Options on a question | 8 |
| Depth of a parent chain | 5 |

## 19. Conductor's brief and result

D-07 says a brief can be made from a task and a result stored on it with nothing lost. This is
the proof. How Conductor uses it is `08-conductor-integration.md`.

| Brief line | Comes from |
|---|---|
| Task id and title | `key`, `title` |
| Model | `lane` (in an instance with one lane per model) |
| Effort | `reasoning_effort` |
| Project, Project folder | `project` (the folder is Conductor's convention on top of it) |
| Result file | Not stored. The result is the attempt (10.2) |
| Goal, Scope, Allowed changes, Verification, Prohibited, Data handling, Known context, Escalation | The field of the same name in 4.7 |
| Output | `deliverable` |

| Result line | Goes to |
|---|---|
| STATUS `done`, `partial`, `blocked`, `failed` | `attempt.finish` with that `outcome` |
| STATUS `question` and QUESTION | `question.ask`: `body`, `options`, `recommendation` (as fields from stage 3; inside `body` in stage 2, `08-conductor-integration.md` 7.2). The attempt stays open and waits (Q-2) |
| STATUS `approval` and QUESTION | `question.ask`, blocking, with the options `approve` and `decline`. Not the task approval of AP-1 to AP-3: only the owner answers it (Q-5) |
| STATUS `checkpoint` | `comment.add` (kind `next`: where to resume), then `attempt.release`; the task goes back to `ready` in its old place |
| REASON | The call's `reason` (the event's reason and the task's `status_note`); for `blocked` also `blocked_on`; for `checkpoint` the comment and the release reason |
| SUMMARY, VERIFIED, NEXT | `summary`, `verified`, `next` |
| CHANGED (one `{repo, path, note}` per line; `none` is an empty list, a missing line is null; 08 7.2) | `changed` |
| COMMITS | `commits` |
| FINDINGS | `findings` |
| OWNER (one item per bullet) | `question.ask` with `blocking` false, one per item; the attempt carries on or ends as STATUS says (08 7.2, RF-09) |
| The whole file | `result_raw` |

Conductor's own record of a dispatch maps as: worker tab to `worker_label`, session to
`session_ref`, dispatched time to `claimed_at`, its task id to `external_ref` during the cut-over.

## 20. Seed names, and notes for the other docs

The story files were written against seed names. These are the final ones; T16 aligns the
stories.

| Seed | Final |
|---|---|
| model lane | `lane` |
| effort level (routing) | `reasoning_effort` |
| needs the owner's approval first | `requires_approval`, `approved_at`, `approved_by` |
| the owner's words verbatim | `owner_words`; later statements are comments `on_behalf_of` the owner |
| project slug | `project` |
| reason for the status | `status_reason` (code) and `status_note` (words) |
| blocked on | `blocked_on` (words); another task is a `depends_on` link |
| resolution: done, dropped, duplicate, superseded | `completed`, `wont_do`, `duplicate`, `superseded`, `obsolete` |
| type `question` | type `decision` ("question" now means only the entity of section 11) |
| claim, holder identity (workspace, tab, session) | The open **attempt**: `holder`, `claimed_by`, `worker_label`, `session_ref` |
| attempt number | `attempt.number` |
| result: files changed, recommended next task | `changed`, `next` |
| comment kinds `question` and `answer` | The **question** entity (section 11) |
| request key | Idempotency key (OP-4) |
| "stop" a claimed task (the owner) | `task.block` with `force` |
| late or stale claim | `lease_state` `late`, flag `heartbeat_late` |
| wall time (usage) | `wall_seconds` (derived) and `active_seconds` (reported) |
| custom key-value field | `custom` |

Points where this doc had to choose between, or differs from, the story files. Each is for T16
to settle in the stories, or for the named doc:

1. **A question is an entity, not two kinds of comment** (rule CM-5). Stories C-10 and C-11 say
   "a comment of kind question" and "of kind answer".
2. **A second answer.** C-11 criterion 4 keeps a second answer beside the first; P-19 criterion
   3 refuses it unless it is sent as a revision. This doc follows P-19 (rule Q-6).
3. **When a heartbeat is late.** C-13 says 20 minutes and O-08 says 10. This doc uses 10 (two
   missed heartbeats of 5 minutes). `07-dashboard-views.md` fixes it. Done: C-13 now says 10 (T16).
4. **Blocking after two nudges** (C-13 criterion 3) is the dispatcher's act, not Ergon's
   (rule CL-12). `08-conductor-integration.md` confirms who does it, and which calls the
   worker makes itself and which the dispatcher makes for it; rule CL-5 allows either.
5. **"Every write carries the version"** (C-14). Here the version check covers changes to task
   fields (OP-5). A Consumer's own writes are guarded by the attempt id, and it learns of
   changes under it through notices (CL-6).
6. **A refusal in the history** (O-17 criterion 3) is the `attempt.stale_call` event (CL-9).
7. **A reason on break-glass edits** is optional (O-15), but required on release, block, close,
   drop and redact (E-4). Answered: the owner chose optional and prompted (O-3); E-4's list stays
   (FX-07).
8. **Event order.** `seq` is given inside the transaction, so two events can become visible
   out of order for a moment. `06-realtime.md` and `04-api.md` must make "events after seq N"
   safe against that.
9. **Where file bytes live**, how the sweep is run, and the storage mapping are for
   `01-architecture.md`. D-36 keeps no durable state outside the database in v1, so the 25 MB
   file limit (AT-1) has to be weighed against that there. Retention of removed attachments is
   for `10-hosting-and-deploy.md`.

## 21. Glossary

| Term | Meaning |
|---|---|
| **Actor** | An authenticated identity that calls Ergon: the owner, an agent, or Ergon itself (section 3) |
| **Agent kind** | What runs an agent, as a slug (`claude-code`). Lets other kinds of worker be added later |
| **Attempt** | One consumer's try at a task: the claim, the lease, the result and the usage (section 10) |
| **Attempt's actors** | The attempt's holder and the actor that claimed it for the holder |
| **Attention** | The worst level among a task's flags: none, slow or stuck |
| **Audit event** (event) | The record of one change: when, who, what, why (section 12) |
| **Blocked** | The status of a task that cannot go on until someone acts and that nobody holds |
| **Break-glass** | The owner changing something by hand on the dashboard. The same operations as everyone else, recorded the same way |
| **Brief** | The text a worker is given for a task, made from the work contract (section 19) |
| **Capability** | What an actor may do: read, produce, consume, dispatch, relay, admin |
| **Claim** | Taking a ready task to work on it. It creates an attempt and a lease |
| **Close** | Mark a task done by hand, without an attempt's result (`task.close`) |
| **Closed / open** | Closed: `done` or `dropped`. Open: any other status |
| **Consumer** | The persona that pulls and does tasks: a worker, and the dispatcher that pulls for it |
| **Context bundle** | Everything a Consumer needs for a task, in one read (section 16.3) |
| **Dispatcher** | A Consumer that claims tasks for workers and watches their leases (Conductor today) |
| **Drop** | Close a task without doing it, with a resolution and a reason |
| **Eligible** | Can be claimed now (rule CL-1) |
| **Flag** | A derived fact about a task that the owner should see: late heartbeat, overdue, and so on (section 15) |
| **Force** | The explicit word needed to take a task away from its holder (rule F-1) |
| **Heartbeat** | The holder's regular call that renews its lease |
| **Holder** | The actor doing the work of an open attempt |
| **Inbox** | The status of a task that is filed but not yet ready |
| **Key** | A task's short name for people, such as `ERG-142` |
| **Lane** | A queue that tasks are routed to and consumers pull from (section 6) |
| **Lease** | The time a holder has before it must send a heartbeat, after which the task can be claimed by someone else |
| **Link** | A typed relation between two tasks (section 7) |
| **Notice** | What a holder is told about changes others made to its task (rule CL-6) |
| **Observer** | The persona that watches and steps in: the owner |
| **Operation** | One named thing that can be done to Ergon (section 16). The unit of the API, of MCP and of the audit trail |
| **Ordinal** | A task's place in the one ordered list |
| **Owner** | The one human user of an instance |
| **Parent / child** | A task split into pieces, and its pieces (section 13.6) |
| **Persona** | Producer, Consumer or Observer: a role in a moment, not an identity |
| **Producer** | The persona that files and enriches tasks |
| **Question** | Something the owner must decide, with options, a recommendation and, later, the answer (section 11) |
| **Ready rule** | What must hold before a task can be pulled (section 13.2) |
| **Redaction** | Replacing private content stored by mistake with a marker, everywhere (rule E-7) |
| **Relay** | Recording what the owner said on the owner's behalf (rule A-3) |
| **Release** | A holder giving its task back without finishing it |
| **Resolution** | How a closed task ended: completed, won't do, duplicate, superseded, obsolete |
| **Result** | What an attempt reports when it finishes: summary, changed files, commits, verification, findings, next |
| **Revival** | An expired attempt carrying on because nobody else took the task (rule CL-10) |
| **Signal** | The realtime message that says a task changed; it carries no content (rule E-8) |
| **Sweep** | Ergon's regular pass that ends attempts whose lease ran out |
| **Version** | A task's change counter, used to refuse a change based on a stale read |
| **Work contract** | The fields that tell a Consumer what to do and how to prove it is done (section 4.7) |

## 22. Scheduled runs

A scheduler outside Ergon starts jobs on a timetable. A run of one is recorded here so the owner
can see it beside the tasks; it is not work Ergon hands out (ERG-1637).

| Field | Type | Null | Meaning |
|---|---|---|---|
| `id` | uuid | req | Ergon's id of the run |
| `reporter` | ref(actor) | req | The actor whose reports made the run |
| `source` | slug | req | The scheduler's instance, such as one per machine |
| `run_id` | text, 200, printable ASCII without spaces | req | The run's stable id in that source |
| `seq` | int, from 1 | req | Rises with every new report of the run |
| `job` | one line, 200 | req | The job's name; never changes for a run |
| `title`, `model`, `outcome` | one line, 200, 100, 500 | null | What people read |
| `state` | `running` · `waiting` · `succeeded` · `failed` · `cancelled` · `lost` | req | `waiting`: it needs somebody. The last four are ends |
| `started_at`, `ended_at` | time | req, null* | `started_at` never changes; `ended_at` is set exactly when the state is an end. The year of each in UTC is 0000 to 9999 |
| `observed_at` | time | req | The scheduler's clock when it saw what the report says. Its year in UTC is 0000 to 9999 |
| `first_reported_at`, `last_reported_at` | time | req | Ergon's clock at the first and at the last applied report |

- **RU-1 Not a task.** A run has no task, attempt, lease or heartbeat, and is in no queue, count or
  flow number. A job whose work belongs on the board is filed as a task.
- **RU-2 Whole reports.** A report states everything known of the run, so a lost one costs nothing
  once a later one arrives. A run is found by `reporter`, `source` and `run_id` together: two
  schedulers never write one run, whatever ids they use.
- **RU-3 Order is `seq`, not arrival.** A lower `seq` than the stored one is `stale`, and the same
  one with the same content is a `duplicate`; neither changes anything, however late it comes.
- **RU-4 An end stays.** Once a run has ended every later report is answered `ended` and ignored.
- **RU-5 Collisions are refused** (`idempotency_conflict`): the same `seq` with other content, or a
  known run with another `job` or `started_at`. A run id was used twice, or two schedulers share a
  source.
- **RU-6 Age.** How old a run's news is counts from `last_reported_at`, so it does not depend on the
  scheduler's clock. Silence is not an end: Ergon never closes a run by itself.
- **RU-7 A run's text can be removed.** `admin.redact` (E-7) takes the `job`, `title`, `model` or
  `outcome` of a run, by its `id`, ended or not. From then on the marker stays: a later report changes
  the rest of the run but does not bring that text back, and is compared (RU-3, RU-5) as if it held
  the marker. A field with no value takes the marker too, so no later report fills it. A run's events
  never hold its `title` or `outcome`, nor the report's `reason` (unlike OP-7: it is checked and not
  kept): every reader may list events, over MCP too. The scheduler's own idempotency records keep
  their answers until they expire (W3-09d); the hourly housekeeping tick then deletes them (IK-7).
