# Dashboard and flow views — Ergon

Written 2026-12-11 by task T10 (`ergon-dashboard-views`). Builds on `02-domain-model.md` (field,
flag and operation names), `requirements/observer.md` (stories O-01 to O-20) and `04-api.md`.
Decisions are DV-01 to DV-14 in `decisions.md`. Every number here is **provisional** and is a
setting unless it says otherwise; T16 re-checks them against the stories.

What this doc settles: each view the Observer (the owner) uses, with its purpose, data, filters,
sort, grouping, live behaviour and empty, loading, error and offline states; the rules and the
default thresholds for slow and stuck (the values marked † in `02-domain-model.md` sections 15
and 18); saved views and addresses; break-glass edits; and the definitions of lead time, cycle
time, age in status, throughput and work in progress, which are the numbers behind `flow.summary`.

What it does not settle: how signals reach the page (`06-realtime.md`), how the pages are built
and where their code lives (`01-architecture.md`), what they look like (`wireframes/`, T11).

## 1. Rules for every view

- **V-1 One core.** Pages read through the web shell (Inertia page props), not through the REST
  API (`04-api.md` section 14 point 4), but every read answers the same question as a catalogue
  read (`task.list`, `task.get`, `task.history`, `question.list`, `attempt.list`,
  `queue.peek`, `flow.summary`) and calls the same core function (D-03).
- **V-2 Every write is an operation.** A button, a field edit or a drag calls one operation of
  `02-domain-model.md` section 16.2 as the owner, with surface `ui`. The status field is never
  written directly (rule F-2). A control is shown only when the operation is in the task's
  `available_operations`; it is never shown and then refused for a reason the page knew.
- **V-3 The server computes, the page shows.** Flags, `attention`, `lease_state` and every flow
  number come from the server (section 15 of the model). The page only re-renders relative times
  ("14 min") from the timestamps it holds, every 30 seconds.
- **V-4 Every page works with no socket** (D-04, `fleet-principles-realtime`). Live updates are an
  addition: with the socket down, a reload shows the truth.
- **V-5 The address is the state** (O-19). View, filters, sort, grouping and the open task are in
  the URL, so a reload, a link from Conductor and a saved view all restore the same screen.
  On the signed-in pages and sign-in, a path, a query name or value, or a form field's value that
  holds a NUL character or bytes that are not UTF-8 is answered 400, since no stored text has
  either; any other value a view cannot read is the page's problem, in words.
- **V-6 Not by colour alone.** Every marker (stuck, slow, waiting on me, live, changed) has a word
  or a shape as well as a colour (O-08 criterion 6; DOD-S-18, WCAG 2.2 AA).
- **V-7 Nothing stale is shown as current.** When the page cannot reach Ergon, or a pane holds data
  from before a lost connection, it says so on the data itself (O-01 criterion 5, O-03 criterion 4).

## 2. The frame

Every view sits in one frame:

- **Top bar:** the view switcher (Today, List, Board, Waiting on me, Workers, Flow), the saved views menu
  (section 8), a text search box (O-02 criterion 2), and three counts that are always visible:
  **Stuck** (tasks with `attention` = `stuck`), **Slow** (`attention` = `slow`) and **Waiting on
  me** (tasks with `waiting_on_owner`). Each count is a link that filters the current view to those
  tasks (O-08 criterion 4, O-10 criterion 1). A count of zero shows "0", never disappears (O-10
  criterion 4). The counts cover every open task, not only the current filter.
- **Live indicator:** "Live", "Reconnecting" or "Not live — reload to refresh" (section 6).
- **New task** button (`task.create`, 9.1; RF-02).
- **Filter bar** (List and Board): the active filters as removable chips, and "clear all".
- **Detail pane** (section 5): opens on the right over the view, which keeps its scroll position
  and filters (O-03 criterion 1).

## 3. The views

| View | Purpose | Stories | Address |
|---|---|---|---|
| **List** | Every task as a scannable row; find one kind of work fast | O-01, O-02, O-11, O-16 | `/tasks` |
| **Board** | Work moving through the statuses, a column each | O-07, O-11, O-16, O-18 | `/board` |
| **Detail pane** | All of one task: fields, timeline, attempts, history; break-glass edits | O-03 to O-05, O-14, O-15, O-17 | `?task=ERG-142` on any view; `/t/ERG-142` opens the List with it |
| **Waiting on me** | Every question, approval and review that waits for the owner, oldest first | O-10 | `/waiting` |
| **Today** | What one local day finished; now: who works, what waits, what is next | ERG-1628 (owner, 2026-12-22) | `/today` |
| **Workers** | Who holds what, how each lease is doing, which lanes are waiting with nobody pulling | O-18 | `/workers` |
| **Flow** | Throughput, cycle time, lead time, WIP for a period | O-20 | `/flow` |
| **Settings** | Slow and stuck thresholds, lanes, tags | O-13 | `/settings` |

`ERG` is the instance's `instance.key_prefix`. The default landing view is the owner's default
saved view, or the List if none is marked (O-12 criterion 3).

### 3.1 List

**Data.** `task.list` with `view=summary` fields (`04-api.md` 7.3): key, title, type, status,
priority, lane, tags, project, holder, `lease_state`, `attention` and `flags`, open questions,
due date, `age_in_status`. Paged 50 rows at a time with a "load more" at the end that keeps rows
already shown; the cursor guarantees no row twice (O-01 criterion 2).

**Row.** Key · title · status (word, plus reason code when it has one: "blocked · attempt_failed")
· priority · lane · tags (first 3, then "+n") · holder and lease state when an attempt is open ·
age in status · markers: stuck (a filled warning shape + "stuck"), slow (a clock shape + "slow"),
waiting on me (a hand shape), overdue. Hovering or focusing a marker shows each flag's sentence
from the server ("no heartbeat for 14 min", O-08 criterion 3).

**Filters** (all combinable, ANDed; O-02 criterion 1): status (default: every open status), status
group, priority, type, tag, project, repo, lane, holder, parent (`none` = top level), flag,
attention, waiting on me, due before, created after, closed after (closed tasks appear
only when a closed status or "closed after" is chosen). Text search covers key, title and
description in the List; the full `task.search` (comments, contract, questions) is "search
everything" in the search box's menu.

**Sort** (O-02 criterion 3): `order` (priority, then ordinal: the pull order, default), last
change (`updated_at`), time in status (`status_changed_at` ascending = longest first), created,
due. Ties break by `number`.

**Grouping:** none (default), status, lane, holder, project, parent. Each group header shows its
count.

**Reorder** (O-16): only when sorted by `order` and not grouped by anything but priority-preserving
groups (none, lane, project). A drag handle on each row, and the keys Alt+Up and Alt+Down on a
focused row (O-16 criterion 4), call `task.move` (section 9.3).

**Empty:** "No tasks match these filters" with "clear filters" (O-01 criterion 4); with no filters
and no tasks at all, "No tasks yet. Producers file tasks through the API or MCP."
**Loading:** the frame and filter bar at once, rows as a skeleton; never a blank page.
**Error:** "Ergon could not be reached" with Retry, and no rows (O-01 criterion 5). A filter value
that no longer exists (a deleted tag, an archived lane) shows as an "unknown" chip that can be
removed; the list still loads (O-02 criterion 4).

### 3.2 Board

**Columns** (O-07 criterion 1): one per status in the order inbox, ready, claimed, in progress,
needs owner, blocked, in review, done, dropped. Each header shows the count for the current filter.
Cards are in the one order (13.5) within a column. Done and dropped show the last 7 days by
`closed_at` (`dashboard.closed_window_days`) with "show older" (O-07 criterion 3); dropped is
collapsed to its header by default. A column scrolls on its own; its count is the server's, not the
number of cards drawn (O-07 criterion 4).

**Card.** Key, title, priority, lane, up to 3 tags, holder and lease state, age in status, markers
as in the List. A parent card (type `group` or with children) shows its children by status group
("2 active · 3 done of 7") and is marked "group"; it is never shown as claimable.

**Filters** are the List's (O-07 criterion 5), except status, which the columns replace.
**Swimlanes** (O-18): none (default), lane, holder, project. Each swimlane is a row of the board
with its own column counts. Grouping by lane shows every lane that is not archived, even with no
cards, so an empty lane is visible.

**Moving a card** is section 9.3: drag within a column reorders; drag to another column is offered
only for the moves the owner can make in one operation from that status, and the columns that
would refuse are dimmed while dragging. Every drag has a keyboard and a menu equivalent ("Move
to…").

**Empty, loading, error:** as the List; a column with no cards shows "none" under its header.

### 3.3 Waiting on me

**Purpose** (O-10): the owner is never the hidden reason work stops.

**Data.** Every open task where `waiting_on_owner` is true, and every open non-blocking question on
a closed task (`02-domain-model.md` Q-8), one item per thing that waits:
- an open **question** (`question.list`, state `open`): the body in full, its options with
  details, the recommendation, who asked, during which attempt, blocking or not, how long it has
  waited (O-10 criterion 2);
- an **approval** (`needs_owner` with reason `approval`): the goal, scope, allowed changes, lane
  and estimates that the approval covers (AP-3);
- a **review** (`in_review`): the attempt's result (summary, verified, changed, findings).

**Order:** oldest first by when it started waiting (question `created_at`; for approval and
review, `status_changed_at`). Blocking questions and approvals before non-blocking questions
when their ages tie within one minute.

**Actions** (each is the operation, as the owner): `task.decide_approval` (approve or decline with
a note), `review.accept`, `review.request_changes` (note required), `question.withdraw` (Withdraw…,
with a note, for a question that no longer needs an answer; RF-02), and opening the task. The
**answer form** for a question (`question.answer` with `chosen_option` and the owner's words)
ships in v1: the owner may answer here or in the detail pane, as well as through Conductor (owner,
Q-CI-2 = B, 2026-12-11). The answer reaches the worker by the same path either way
(`08-conductor-integration.md` 8.1). With the owner's passkey on (`02-domain-model.md` 11.1), an approval
and a risky answer first ask the device for the passkey, here and on the task page. The approval then shows
the whole brief, and says so when it changed after the page was opened; the Board cannot
give an approval then, and its refusal points here. `/passkeys` adds a passkey with the console's code.
When a question was closed elsewhere before the form was sent,
the refusal stays above the list, with the question's key, after its form is gone.

**Live:** an answer, approval or review decision made anywhere removes the item live (O-10
criterion 3). **Empty:** "Nothing is waiting on you." with the count 0.

### 3.4 Workers

**Purpose** (O-18): see each worker's load and which lanes have work nobody is pulling.

**Data.** `actor.list` (agents and the owner), `attempt.list` for open attempts, and
`queue.peek` per lane.

**Workers table**, one row per actor of kind `agent` that is not disabled: handle, agent kind,
the `worker_label` of its latest attempt, its open attempts (task key, status, lease state, time
since last heartbeat, latest progress note, nudges), last seen. An agent with no open attempt is
**idle** if it ended an attempt in the last 24 hours (`dashboard.idle_window_hours`), and listed
under "Not seen recently" otherwise (O-18 criterion 3). A held worker shows "held" with who and
why, and the owner can `actor.hold` or `actor.unhold` it here.

**Lanes table**, one row per lane that is not archived, in `position` order: eligible count, the
task that would be pulled next, open attempts in the lane by lease state. A lane with eligible
tasks and no open attempt carries the marker **"waiting — nobody pulling"** (O-18 criterion 2).

**Empty:** "No agents yet." **Error and offline:** as the List.

### 3.5 Flow

**Data:** `flow.summary` and the flow numbers of section 10, for a period (default the last 7
days, choices 7, 30, 90 days or a date range) and for the List's filters (O-20 criterion 2).

**Shows:** throughput per day (a bar per day and the period total); cycle time and lead time as
median and 85th percentile with the count they were computed from; WIP now, per status; time in
status per status (median and 85th percentile of completed stays); the counts by flag. Each number
links to the List filtered to the tasks it was computed from (O-20 criterion 3). A percentile from
fewer than 5 values (`flow.min_samples`) shows "too few (n = 3)" instead of a value (O-20 criterion
4). One simple trend line per number, comparing with the previous period of the same length; no
other charts in v1.

**Live:** the numbers refresh at most once a minute while the page is open, not on every signal.

### 3.6 Settings

Thresholds (section 7) with their current value and, beside each, the measured median and 85th
percentile time in that status over the last 30 days, so the owner can tune them from data (O-13).
An ageing threshold (7.3) takes a whole number of minutes, 0 or more, and 0 turns that flag off for
that status (section 11); every other threshold takes a positive whole number of minutes. Any
other value is refused with the reason and the old value stays (O-13 criterion 2; RF-07). Each save is `setting.set`, an audited event (O-13 criterion 3), and
every open view applies it on its next refresh (criterion 1). Lanes (`lane.save`, `lane.archive`)
and tag colours (`tag.update`) are edited here too, and deleted tasks are listed, each with Restore
(`task.restore`, 9.1).

**Agents and tokens** (RF-02). One row per actor: handle, kind, capabilities, disabled or not, and
its tokens (name, scopes, expiry, last used; never the secret). Add or change an agent is
`actor.save`; Disable (with a reason) is `actor.disable`. Issue a token is `credential.issue`: the
secret is shown once, with Copy and the sentence "This is the only time it is shown"; closing the
dialog forgets it. Revoke (with a reason) is `credential.revoke`. A token cannot get a scope its
actor lacks; the scope boxes the actor lacks are disabled, not hidden (`04-api.md` section 3).

### 3.7 No such task, no such view

An address with an unknown key shows "No task ERG-999" with a link to the List (O-19 criterion 3);
an unknown saved view shows "No saved view named …". Neither is an error page.

### 3.8 Today

**Purpose** (ERG-1628, owner 2026-12-22): one page that says what was done today and what is next.

**Data.** One local day, today by default: `date` (YYYY-MM-DD) and `zone` (an IANA name) in the
address, `instance.time_zone` when no zone is named. A day runs from its first instant to the next
day's, so it has 23 or 25 hours when the clocks change; a day that has not begun is refused.
- **Done:** tasks that are `done` with `closed_at` inside the day (`task.list`), latest first, with
  the result that stands (`attempt.get`). A task counts once however many attempts it took; one in
  review or reopened since does not count, nor does a task of type `group`. Dropped tasks are a
  separate count. This list and Waiting show 50 rows and say how many more there are. Flow (3.5) leaves out every
  parent and reads the history of moves, so its number for the day can differ.
- **Active work:** the open attempts (`attempt.list`, at most the 200 oldest claims) with holder, tab,
  model, time since the claim and lease state. Only a live lease counts as working; a model not recorded is said to be so.
- **Waiting or blocked:** tasks in `needs_owner`, `in_review` or `blocked`, longest wait first, each
  with its reason and open questions. A task that has an open question but waits for nothing (it
  moves, or is closed: Q-8) is listed apart, under "Open questions on other tasks", and not counted.
- **Next in the queue:** the first 10 tasks a claim would take (`queue.peek` over every lane, each
  task once, in the order of 02#13.5).

- **Scheduled jobs** (ERG-1639): what an outside scheduler reported of its runs (`run.list`,
  02#22), in a section of its own: the runs open now (at most the 200 latest started) and those whose
  `ended_at` falls in the day, latest end first, 50 listed and all counted by their end. A run is not
  a task and is in none of the page's totals (RU-1). Each shows job, title, model, state and outcome.
  An open run with no report for 30 minutes, two missed under SR-6, is counted as "silent", not as running.
  One that waits for somebody stays counted as such, and the count says how many of those are also
  silent: "2 needs somebody (1 also silent)". No run is counted twice (ERG-2347).
  The section gives the age of the last report, judged at the time the page was read: "no scheduler
  has ever reported", or that the feed may be disconnected when a run is open and nothing came for 30
  minutes. With no run open an old report proves nothing, and the page says that.
  When a read of the runs fails, its list says "The scheduled jobs could not be loaded.", the error is
  logged and the rest of the page stands (ERG-2088).

All but Done and the runs that ended say how things stand now, so a past day does not show them.

**Not shown:** a job that is due but has not started, which no scheduler reports, and a plan
Conductor keeps elsewhere, which is not the queue's order. The page says so (decision ERG-1628).

**Live:** as section 6: on a signal, and every 30 seconds while shown. With no `date` the server
works out the day at each read, so a page left open moves to the next day. A past day refreshes
only the frame's counts. **Empty, error and
offline:** each list says it is empty or why it could not be read, never 0 for a failed read; a page
that cannot reach Ergon is marked not current, with the time it was read.

## 4. Markers and words

| Marker | Shown when | Word and shape |
|---|---|---|
| Stuck | `attention` = `stuck` | "stuck" + filled warning triangle |
| Slow | `attention` = `slow` | "slow" + clock |
| Waiting on me | `waiting_on_owner` | "waiting on you" + hand |
| Overdue | flag `overdue` | "overdue" + calendar |
| Changed | a signal touched the row in the last 3 s | a brief outline; screen readers hear nothing (polite region announces only stuck changes) |
| Moved | priority or order changed in the last minute | "↑ moved" or "↓ moved" with who, for 60 s (O-11 criterion 1) |
| Default threshold | a slow flag computed from a fixed default | "slow (default threshold)" in the flag's sentence (O-09 criterion 2) |

## 5. Detail pane

**Data:** `task.get` with every include, `task.history`, and the open attempt's lease state.

**Sections**, in this order; empty fields are hidden and listed under one "Empty fields" line
(O-03 criterion 2):
1. **Header:** key, title, status and reason, priority, lane, holder and lease state, markers with
   their sentences, and the actions the owner may take now (`available_operations`).
2. **The owner's words** (`owner_words`) verbatim, then description.
3. **Work contract:** goal, scope, allowed changes, verification, prohibited, data handling, known
   context, deliverable, escalation.
4. **Facts:** type, project, repo, area, tags, estimates, routing, times (due, not before, created,
   ready, first started, closed), custom fields.
5. **Relations:** parent chain, children with their statuses, links by kind with key, title and
   status. Clicking one shows that task in the pane, with Back to return (O-03 criterion 3).
6. **Timeline:** comments and questions together, by time (rule CM-5), with the comment box.
7. **Attempts** (O-05): one entry per attempt, newest first: number, holder, worker label, model,
   claimed, started, ended, outcome, summary. Expanding one shows its `contract_snapshot` (what it
   was told) and its full result (changed, commits, verified, findings, next), its questions with
   answers, its usage, nudges and any stale calls. An open attempt shows "running" or its lease
   state with the last heartbeat and progress note, and no result (criterion 3). An expired or
   cancelled attempt says so in words: "Lease expired at 14:32; no result" (criterion 4).
8. **History** (O-04): the task's events, newest first: when, who (and "for the owner" when
   relayed), surface, the action in words, each changed field from → to, and the reason. A long
   text field shows a line diff, not two copies (criterion 3). A status change shows how long the
   task spent in the status it left (criterion 2). Changes made by the owner on the dashboard
   (actor the owner, surface `ui`) carry the label **break-glass** (criterion 4). A refused call
   from a former holder appears as its `attempt.stale_call` event (O-17 criterion 3).
9. **Attachments:** by role (context, evidence), with removed ones behind "show removed". A stored
   file links to its bytes: a type the browser may show opens in a new tab, any other is saved, and
   the row says which. A path is plain text and says it is not stored in Ergon.

**Keys:** Escape closes the pane and returns focus to the row or card it came from (O-03 criterion
5). **Lost connection or deleted task:** the pane keeps what it showed, greyed, with "Not current —
connection lost at 14:32" or "This task no longer exists" (criterion 4).

## 6. Live behaviour

The mechanism (channels, envelope, reconnect) is `06-realtime.md`. What each view does with a
signal of `task_id`, `action`, `seq` and `task_version` (rule E-8):

- **LV-1 Refetch, never patch.** A signal carries no content. The page asks the server again for
  what the signal may have changed; it never edits its rows from the signal.
- **LV-2 What to refetch.** List and Board: the task's summary, if the task is on the page or the
  current filter could now include it; the filter is evaluated on the server, so a task that enters
  or leaves the filter appears or disappears (O-06 criterion 2). Column and frame counts: refetched
  with it. Detail pane: the task, if it is the open one and `task_version` or `seq` is newer than
  what the pane holds. Waiting on me: the list, if the action is a question, approval, review or
  status change. Workers: the actor and lane rows on attempt actions. Flow: on its own minute timer
  only.
- **LV-3 Settle, do not jump.** Signals that arrive within 500 ms of each other are handled as one
  refetch, so many reorders end in the final order without row-by-row jumps (O-11 criterion 3).
  The view shows a change within 2 seconds of the commit (O-06 criterion 1).
- **LV-4 Time-driven flags.** Some flags change with the clock and no event (`heartbeat_late`,
  `lease_expired`, `aging`, `not_started`, `overdue`). Every view that shows them refetches
  its rows and the frame counts every 30 seconds (`dashboard.refresh_seconds`) while it is
  visible, aligned with the lease sweep, so a marker appears at most 30 seconds after its
  threshold. A heartbeat that clears `heartbeat_late` is not an event (rule E-5); the beat of
  `06-realtime.md` usually clears it at once, and this refetch catches any miss within 30 seconds,
  which O-08 criterion 5 accepts as "live" (DV-07, aligned with RT-09 by F-06 and FX-06).
- **LV-5 Lost and found.** When the socket drops, the indicator turns to "Reconnecting", then after
  10 seconds to "Not live — reload to refresh"; the 30-second refetch of LV-4 keeps running, so the
  page still moves. On reconnect the page reads `event.list` after the last `seq` it handled; if
  the gap is larger than 500 events, or the server says the cursor is too old, it reloads the whole
  view. Nothing missed while offline stays missing (O-06 criterion 4).
- **LV-6 Never under the cursor.** A refetch does not move a row the owner is dragging or a field
  the owner is editing. A conflicting change to an open edit is handled by section 9.2.
- **LV-7 Hidden tab.** A tab the browser reports hidden stops the 30-second refetch and handles
  signals by marking the view stale; when it is shown again it refetches once.
- **LV-8 A refetch never answers a form.** A refused form's words wait in the session for the form's
  own page read. Every refetch says it is one (`X-Ergon-Background`), and the server saves nothing to
  the session for it but the time of last use. So a refetch that lands between the refusal and that
  read cannot use the refusal up, and the editor stays open with the owner's text (O-15 criterion 3).
  A refusal shown as a page message (Waiting on me, Workers, Settings) stays through every refetch
  until the owner sends another change or leaves the page.

## 7. Slow and stuck

### 7.1 Flags and their defaults

These fix the values marked † in `02-domain-model.md` sections 15 and 18. Flag definitions stay in
section 15 of the model; this table adds the thresholds and the one refinement of 7.3.

| Flag | Level | Threshold (setting) | Default | Why this value |
|---|---|---|---|---|
| `heartbeat_late` | stuck | `lease.late_after_seconds` | **600 s (10 min)** | Two missed heartbeats of 5 minutes (section 7.2) |
| `lease_expired` | stuck | `lease.seconds` | 1800 s (model) | Unchanged |
| `not_started` | slow | `flow.start_after_seconds` | **300 s** | A claim is normally followed by `attempt.start` within seconds; five minutes means the worker did not come up |
| `over_expected` | slow | `flow.over_expected_factor` | **1.5** | Half again the Producer's own estimate |
| `retried` | slow | `flow.retried_after_attempts` | 2 attempts | The model's value, made a setting |
| `aging` | slow, stuck | `flow.aging.<status>.slow_seconds`, `.stuck_seconds` | table 7.3 | Per status |

### 7.2 The late-heartbeat threshold (the C-13 and O-08 conflict)

C-13 says a claim is late after 20 minutes without a heartbeat; O-08 says 10. **Ergon uses 10
minutes** (DV-01). The 20 minutes in C-13 is Conductor's rule today for a tab with no hook event,
which watches a different signal: a Claude tab is often quiet for longer than that between tool
calls, while an Ergon heartbeat is sent every 5 minutes by the holder or the dispatcher for it (crew sends
it only on evidence of life, a running command included: `08-conductor-integration.md` 9.1).
Ten minutes is two missed heartbeats, which a timer does not miss by chance, and leaves 20 minutes
of a 30-minute lease in which to probe before the sweep frees the task. When a dispatcher probes a
late claim is its own policy (`08-conductor-integration.md`); it reads late claims from
`attempt.list` by `lease_state` and is free to wait longer. C-13 criterion 1 should read "whose
`lease_state` is `late`", with the threshold the setting (T16).

### 7.3 Ageing per status

| Status | Clock | Slow after | Stuck after | Notes |
|---|---|---|---|---|
| `inbox` | age in status | 2 days | 7 days | Filed but never triaged |
| `ready` | age in status | 1 day | 3 days | Nobody pulls it: a lane with no worker, or a task nobody can do |
| `claimed` | — | (`not_started`) | (lease expiry) | Covered by other flags |
| `in_progress` | age in status | 2 hours | 8 hours | One session is normally under an hour. Catches a holder that keeps heartbeating but never finishes; per task, `over_expected` is sharper |
| `needs_owner` | — | off | off | Waiting on the owner is shown by Waiting on me, with its age, not as slow (O-09 criterion 3) |
| `blocked` | quiet time | 1 day | 3 days | See below |
| `in_review` | age in status | 1 day | 3 days | |
| `done`, `dropped` | — | off | off | |

**Quiet time for `blocked`** (DV-04). O-08 criterion 2 marks a blocked task stuck when nothing has
changed "on it, or on what blocks it". So for `blocked` the clock is the time since the latest of:
`status_changed_at`, the task's `last_activity_at`, and the `last_activity_at` of each task it
`depends_on`. A comment or a change on a dependency restarts it. Every other status uses
`age_in_status`.

### 7.4 Adaptive slow thresholds

O-09 asks for "slow" to follow how long work really takes. Rule (DV-03):

- **AG-1** For each status with ageing on, Ergon looks at the **completed stays** in that status (an
  entry and its exit, from the status events) that ended in the last 30 days
  (`flow.aging.window_days`), leaving out parents.
- **AG-2** With at least 20 such stays (`flow.aging.min_samples`), the slow threshold is 2 times
  their median (`flow.aging.adaptive_factor`), but never more than the stuck threshold and never
  less than 10 minutes. With fewer, it is the fixed default of 7.3 and the flag's sentence says
  "(default threshold)" (O-09 criterion 2).
- **AG-3** **Stuck thresholds are never adaptive.** A stuck line that moved with history would
  get looser exactly when work gets slower, which is when it is needed.
- **AG-4** The thresholds in use are recomputed at most every 10 minutes and are shown on the
  Settings page beside the fixed values. `flow.aging.mode` = `fixed` turns adaption off.
- **AG-5** "Grows with time" (O-09 criterion 1) is shown by the flag's sentence ("in progress 3 h,
  slow after 2 h") and by the level rising from slow to stuck; there is no third level.

## 8. Saved views and addresses

A saved view is the state of the List or the Board (filters, sort, grouping or swimlanes, columns
shown, period for Flow) under a name. It is owner data, so it is written through operations and
audited like anything else (DV-08; the `view.*` family named in `02-domain-model.md` 16.2).

| Field | Type | Null | Notes |
|---|---|---|---|
| `id` | uuid | req | |
| `slug` | text | req | From the name; unique; used in the address `/views/<slug>` |
| `name` | text | req | Unique among the owner's views, at most 80 characters |
| `kind` | enum | req | `list`, `board`, `flow`, `waiting`, `workers` |
| `query` | text | req | The URL query string of the view, exactly as V-5 writes it |
| `is_default` | bool | req | At most one view is the default |
| `position` | int | req | Order in the menu |
| `created_at`, `updated_at` | time | req | |
| `version` | int | req | For `expected_version` on save |

Operations (surface **U**; read also on **A** so Conductor can link to a view by name):
`view.save` (create or replace; `expected_version` when replacing; a name in use is refused with
`duplicate`, and the page offers to replace it or choose another, O-12 criterion 4),
`view.delete`, `view.set_default`, `view.move`, and the read `view.list`.

- **SV-1** Opening a saved view loads its query exactly (O-12 criterion 1). Changing filters after
  opening marks it "modified" with Save and Save as.
- **SV-2** A saved view that names something that no longer exists still opens, with that filter
  shown as an unknown chip (O-12 criterion 5).
- **SV-3** Addresses: `/tasks?…`, `/board?…`, `/waiting`, `/workers`, `/flow?…`,
  `/views/<slug>`, `/t/<key>`; any of them with `task=<key>` opens the detail pane. Filter
  values in the query use names (tag names, lane keys, actor handles, keys), never internal ids,
  so an address can be read and written by hand.
- **SV-4** Three views ship built in and cannot be deleted, only hidden: **Stuck** (`attention` =
  `stuck`, sorted by time in status), **Active** (Board, statuses claimed to in review, swimlanes
  by lane), **All open** (List, default order).

## 9. Break-glass edits

The owner changes things on the dashboard with the same operations as every other actor, recorded
the same way (glossary: break-glass). The history labels them (section 5 point 8).

### 9.1 What each control calls

Facts and these editors show and take times in `instance.time_zone`, named beside them; the history keeps UTC. A
text that is not the field's kind (a whole number, a time) is refused in words, and nothing is written.

| Control in the detail pane | Operation |
|---|---|
| Title, description, priority, lane, type, project, repo, area, estimates, due, not before, work contract, requires approval, review required, custom | `task.update` with `expected_version` |
| Add or remove a tag | `task.tag`, `task.untag` |
| Status menu | the transition operation for the chosen target (9.3); only targets reachable from the current status are listed (O-15 criterion 2) |
| Add or remove a link, set the parent | `link.add`, `link.remove`; `task.update` (`parent_id`) |
| Comment box, kind menu (note, decision, tried, failed, worked, learned, next) | `comment.add`; editing one of the owner's own comments is `comment.edit` |
| Attach a file, link or path; remove one | `attachment.upload`, `attachment.add`, `attachment.remove` |
| Edit an attachment's title, description or role | `attachment.update` |
| Withdraw an open question (under its answer form in the task page's Questions, or Waiting on me 3.3), with a required note | `question.withdraw` |
| New task (button in the frame, section 2; title required, every other field optional; lands in `inbox` unless Ready is ticked) | `task.create` |
| Release (O-17) | `attempt.release` with `force` and a reason |
| Stop (O-17) | `task.block` with `force`, reason code `manual` and a reason |
| Redact a field | `admin.redact`, with a confirmation that names the field |
| Delete or restore a closed task | `task.delete` with a reason, `task.restore` (`02-domain-model.md` 13.7, owner PQ-2). A deleted task leaves every view; Settings lists deleted tasks for restore |

Not editable anywhere: an attempt's result, contract snapshot and times (rule R-3), events, and
fields Ergon sets. They render as text, never as inputs (O-15 "not in this story").

### 9.2 Rules

- **BG-1 Reason.** Every edit dialog has a reason box. It is required for release, stop (block),
  close, drop, redact and delete (rule E-4), and optional but shown for everything else: the owner
  is prompted, never made to give one (owner, observer question 3, 2026-12-11; O-15 criterion 5).
- **BG-2 Stale edits are never silent** (O-15 criterion 3, O-06 criterion 5). An edit sends the
  `version` the pane loaded. On `version_conflict` the pane shows, field by field, what changed
  since it loaded (from `changed_since(v)`) next to the owner's edit, and offers "apply mine on top"
  (resend with the new version) or "discard mine". The edit text is kept until one is chosen.
- **BG-3 Held tasks.** Editing a field of a task someone holds is allowed and the holder hears of
  it through notices (rule CL-6; O-15 criterion 4); the dialog says "ERG-142 is held by worker-2;
  they will be told". An action that would end the attempt (unready, block, drop, close) asks for
  `force` in words: "This takes ERG-142 from worker-2 (lease until 14:52). Reason:" (rule F-1).
- **BG-4 Approval is cleared by contract edits.** Changing goal, scope, allowed changes or lane on
  an approved, unclaimed task warns first that the approval will be cleared (rule AP-3).
- **BG-5 Someone got there first.** If the operation is refused because the state moved
  (`invalid_transition`, `attempt_ended`, `task_held`), the dialog shows the refusal in words and
  the current state, not a generic error (O-17 criterion 4).
- **BG-6 Failed writes keep the text.** A comment or an edit that fails to send stays in its box
  with the error and a Retry (O-14 criterion 3).

### 9.3 Moving cards and rows

| Gesture | Operation | Offered when |
|---|---|---|
| Drag within a column, or within the List in `order` sort | `task.move` before or after the neighbour | always; a drop next to a task of another priority takes that priority (OR-2), and the card says so while dragging |
| Board: inbox → ready | `task.ready` | the ready rule holds; otherwise the drop is refused with the missing items listed (`not_ready`) |
| Board: ready → inbox | `task.unready` | always |
| Board: blocked → ready or inbox | `task.unblock` | always (it may land in inbox if the ready rule fails, and says so) |
| Board: in review → done | `review.accept` | always; asks for an optional note |
| Board: in review → ready | `review.request_changes` | asks for the required note |
| Board: needs owner → ready | `task.decide_approval` approved | only when the reason is `approval` |
| Board: any open → dropped | `task.drop` | asks for resolution and reason; `force` if held |
| Board: done or dropped → inbox | `task.reopen` | asks for a reason |
| Board: claimed or in progress → ready | `attempt.release` with `force` | asks for the reason (O-17 criterion 1) |
| Board: inbox, ready, claimed or in progress → blocked | `task.block` | asks for the reason; `force` if held (O-17 criterion 2) |
| Board: anything → claimed, in progress, needs owner | none | never by drag: claiming, starting and asking are the Consumer's acts |

A drop that the server refuses puts the card back where it was and shows the refusal in words.
If the order changed while dragging, the move is sent relative to the neighbours under the drop,
so the card lands next to them (O-16 criterion 2).

## 10. Flow numbers

The numbers behind `flow.summary` and the Flow view (the model leaves them to this doc). All are
computed from status events (rule E-6); none is stored or typed in.

**Population.** Leaf tasks only: parents (type `group` or with children) are left out of every
flow number, because their children are counted already (DV-10). The List's filters narrow the
population. A task's `type`, `lane` and `project` are their values now, not at the time.

**Time zone.** Days are counted in `instance.time_zone` (default UTC; a new setting, DV-11).

| Number | Definition |
|---|---|
| **Age in status** | Now minus `status_changed_at` for the current status (model section 15) |
| **Time in status** | For one status, the sum of the task's stays in it. A **stay** is the time between an event whose `to_status` is that status and the next event whose `from_status` is that status |
| **Done** (for counting) | A task that entered `done` in the period and is still `done` at the end of it. A task done, reopened and done again in one period counts once |
| **Throughput** | The number of tasks done (as above) per day of the period, and the period total. Dropped tasks are not throughput; they are counted beside it as "dropped" |
| **Lead time** | For a done task: the time of its last entry into `done` minus `created_at`. From the owner's point of view: asked to finished |
| **Cycle time** | For a done task that was ever worked: the time of its last entry into `done` minus `first_started_at`. Tasks closed by hand without ever starting (`task.close`) have no cycle time and are counted as "closed without an attempt" |
| **Wait before work** | For a task that was claimed: `first_claimed_at` minus `first_ready_at`. Shows queues that wait for a worker |
| **WIP (now)** | The number of open tasks in each status at this moment; "active WIP" is `claimed` plus `in_progress` |
| **WIP (per day)** | For each day of the period, the number of tasks in `claimed` or `in_progress` at the end of that day, rebuilt from the events |
| **Percentiles** | Median and 85th percentile by the nearest-rank method over the done tasks of the period. Fewer than 5 values: "too few" with the count (O-20 criterion 4) |

**`flow.summary`** answers, for the open tasks matching the filter: the count per status and per
lane, the count per status group, the count per flag code, the counts of `attention` slow and stuck,
the count of `waiting_on_owner`, and the up to 50 tasks that need attention, stuck first, then by
age in status. With a period it adds throughput, lead and cycle time, wait before work, and WIP
per day as above, each with its count. The frame counts of section 2 come from it.

## 11. Settings this doc adds or fixes

All changed with `setting.set` (`admin`), audited. The `lease` and `flow` ones
that are times, or factors of one, have an upper bound (`02-domain-model.md` section 18).

| Setting | Default | Section |
|---|---|---|
| `lease.late_after_seconds` | 600 | 7.2 (value confirmed) |
| `flow.start_after_seconds` | 300 | 7.1 |
| `flow.over_expected_factor` | 1.5 | 7.1 |
| `flow.retried_after_attempts` | 2 | 7.1 (new; the model fixed 2) |
| `flow.aging.<status>.slow_seconds`, `.stuck_seconds` | table 7.3; 0 means off | 7.3 |
| `flow.aging.mode` | `adaptive` | 7.4 |
| `flow.aging.adaptive_factor`, `.min_samples`, `.window_days` | 2, 20, 30 | 7.4 |
| `flow.min_samples` | 5 | 10 |
| `instance.time_zone` | `UTC` | 10 |
| `dashboard.closed_window_days` | 7 | 3.2 |
| `dashboard.idle_window_hours` | 24 | 3.4 |
| `dashboard.refresh_seconds` | 30 (F-06; was 60) | 6 |

## 12. Speed and accessibility targets (provisional)

| Target | Value | Story |
|---|---|---|
| First screen of the List with 1,000 open tasks, on the LAN | under 1 s to rows shown | O-01 criterion 3 |
| Board with 1,000 open tasks and 7 days of closed ones | under 1.5 s | O-07 |
| A committed change shown on an open view | under 2 s (with the socket) | O-06 criterion 1 |
| A clock-driven marker appearing or clearing | within 30 s of its threshold | LV-4 |
| Detail pane of a task with 500 events | under 1 s; history paged by 100 | O-03, O-04 |

Every view meets DOD-S-18 (WCAG 2.2 AA, keyboard use, empty, loading, error and offline states) and
is covered by TS-9 tests with made-up tasks. Every drag has a keyboard and a menu equivalent.

## 13. Notes for the other docs

1. **T16, stories.** C-13 criterion 1: 20 minutes becomes `lease_state` = `late` (10 minutes,
   DV-01). O-09 criterion 1: adaptive slow is "2 × median of completed stays" with the bounds of
   AG-2, and stuck is never adaptive (AG-3). O-14 criterion 2: comment kinds are the model's
   (`note`, `decision`, `tried`, `failed`, `worked`, `learned`, `next`); questions and answers are
   the question entity. O-17 criterion 2: "stop" is `task.block` with `force` and goes to
   `blocked`, not `needs_owner`. O-18 criterion 1: "holder (workspace and tab)" is the actor
   handle and `worker_label`. New system stories: saved views (section 8) and the flow numbers'
   definitions (section 10) if O-20 is kept.
2. **`02-domain-model.md`.** The `entity` enum needs `view` for the `view.*` events (section 8);
   the `aging` flag for `blocked` uses quiet time (7.3), a refinement of section 15; new settings
   in section 11 of this doc; `retried` reads its threshold from a setting.
3. **`04-api.md`, `openapi.yaml`.** `view.list` is a read on the API (section 8); the
   `flow.summary` response shape follows section 10 of this doc.
4. **`06-realtime.md`.** LV-1 to LV-7 are what the pages need: a signal for every event (including
   `view.*` and `setting.set`), resync by `event.list` after a `seq`, and no event for a plain
   heartbeat, which LV-4's refetch covers.
5. **`01-architecture.md`.** Adaptive thresholds (AG-4) and the per-day WIP need cached
   aggregates from the event table; where they are computed and refreshed is for T13.
6. **`08-conductor-integration.md`.** Conductor's probe policy reads late claims from
   `attempt.list` by lease state; its own 20-minute tab rule is separate (7.2). Links Conductor
   sends the owner use the addresses of SV-3.
7. **T11, wireframes.** Every view of section 3, the pane of section 5, the conflict dialog of BG-2,
   the force dialog of BG-3, and the empty, error and offline states.
8. **Owner questions** (in `observer.md`), all answered 2026-12-11: answering questions on the board
   (Q-CI-2 = B, section 3.3), editing one's own comments (O-2, O-14 criterion 5), and the reason on
   break-glass edits (O-3: optional and prompted; E-4's list still requires one, FX-07).
