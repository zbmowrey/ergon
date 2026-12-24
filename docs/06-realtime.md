# Realtime design — Ergon

Doc 6 of the set (task T12). It settles how the dashboard learns that something changed: the
transport, the channels, the signal envelope, who may subscribe, how a page catches up after a
lost connection, what a second instance would need, and how this is tested with no socket server.
It builds on rule E-8 and section 20 point 8 of `02-domain-model.md`, sections 7 to 9 and 11 of
`adr/ADR-001-stack.md`, and sections 3, 5.1 (SP-6), 6 (PL-3, PL-4), 7.4 (AR-08) and 9.3 of
`01-architecture.md`. Decisions made here are RT-01 to RT-14 in `decisions.md`.

Nothing here was built or run. Framework behaviour is as read in the Laravel Go v0.3.0 guides on
2026-12-11 (ADR-001); what build phase 1 must prove is listed in section 11.

## 1. The rule in one paragraph

Realtime carries **signals, not data** (D-04). After a write commits, each audit event becomes one
signal that says "task X changed, by this action, at this `seq`, to this version". The browser
does not apply it; it reloads the props that the signal touches, through the same in-process read
operations that built the page (AR-05). A signal that never arrives costs a refetch later, never a
change. Every page works with the socket off. Agents do not use realtime in v1: they learn of
changes from the notices their attempt calls return (rule CL-6; MCP-15).

## 2. Who uses it

| Persona | Uses realtime in v1? | How they learn of changes |
|---|---|---|
| Observer (the owner, in the dashboard) | **Yes**: live props over the WebSocket | Signals, then a props reload; a timed refresh for clock-driven values (section 6) |
| Consumer (an agent working a task) | No | Notices on heartbeat, finish and the other attempt calls (CL-6) |
| Producer (an agent filing work) | No | The write's answer (OP-9); reads when it needs more |

Opening the socket to agents (for example a dispatcher that wants to wake on a new ready task) is
left out of v1 (RT-11). The envelope and channels below would serve it unchanged; what it would
add is token-based channel authorisation (section 5.3).

## 3. Transport and processes

The shell's own stack, used as designed (D-21: live props belong to the shell):

```text
core pipeline --commit--> signals port (SP-6) --> signal adapter (shell, realtime/)
   --> broadcast event, queued --> jobs table (PostgreSQL) --> worker (queue:work)
   --> Reverb HTTP publish API over the pod loopback --> Reverb (reverb:start)
   --> WebSocket (Pusher protocol) --> Echo in the browser --> live prop partial reload
   --> dashboard handler --> read operations in-process --> fresh props
```

- **Server:** Reverb, run by the application binary itself (`ergon reverb:start`), exactly one,
  as its own container in the one pod (D-35; `10-hosting-and-deploy.md` section 1).
- **Publishing:** the signal adapter dispatches one broadcast event per signal. Broadcasts are
  queued by default, so the worker publishes them (ADR section 7). Queued, not `BroadcastNow`,
  so a slow or absent Reverb never slows or fails a write (RT-02). Fallback in section 11.
- **Client:** Inertia 3.11+ with `createInertiaApp({ live: echo() })` and Echo configured for
  Reverb (ADR section 9). Live props are the only consumer of signals in the client, plus the
  small connection hook of section 6.
- **What reaches the browser:** the Reverb app key (public by design), the host and port it
  connects to, and nothing else. The Reverb secret signs publishes and channel auth and stays in
  web, worker and reverb (`fleet-principles-realtime`: never expose a publishing secret).
- **Publish path:** web and worker call Reverb's publish API over the pod's loopback; it is never
  routed from outside (`10-hosting-and-deploy.md` section 4).
- **Client events are off** (Reverb setting client events = `none`). The socket carries nothing
  from the browser but subscriptions and pings; every change goes over HTTP (D-04).

## 4. The signal

### 4.1 Envelope

One broadcast event, named **`signal`**, whose payload is exactly the four fields of rule E-8
and no others (RT-03):

| Field | Type | Null | Meaning |
|---|---|---|---|
| `task_id` | uuid | null* | The task the event is about. Null only for events about no task (a lane, an actor, a setting, a credential, a saved view) |
| `action` | text | req | The event's `action`: the operation name (`task.update`, `attempt.finish`, `lease.sweep`) or `attempt.stale_call` |
| `seq` | int | null* | The event's `seq`. Null only for a beat (section 4.3) |
| `task_version` | int | null* | The task's `version` after the event. Null when `task_id` is null |

Example payload, as Echo hands it to the client:

```json
{"task_id":"0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77","action":"task.move","seq":48213,"task_version":12}
```

Rules:

- **RT-E1 Allow-list, not a record.** The broadcast event names its four fields explicitly. It
  never serialises a task, an event row or a caller, and `BroadcastProps()` is never used: a
  payload goes to every subscriber, and a field added to a struct must not leak by default.
  No title, no owner's words, no actor name, no reason: redacted content can never be in a signal
  (E-7), because no content is.
- **RT-E2 One event, one signal, after the commit.** The pipeline hands committed events to the
  signals port (SP-6) after the outermost commit. A refusal, a rollback, a retried unit of work's
  discarded runs (PL-3) and an idempotent replay (E-2) send nothing. A batch that changed 30
  tasks sends 30 signals with consecutive `seq`.
- **RT-E3 Order is a hint.** Signals are queued jobs; two may be published out of `seq` order.
  The client never relies on arrival order: it compares `seq` with what it has seen (section 6).
- **RT-E4 Versioned by name.** A change to the envelope is a new event name (`signal.v2`)
  published beside the old one until the client is moved, never a changed meaning under the
  same name. Adding a field is a change, because RT-E1 is an allow-list.

### 4.2 Why a signal carries `seq` and `task_version`

- `task_version` lets an open detail pane skip a reload when it already shows that version (its
  own break-glass edit's answer, for example).
- `seq` lets a page tell "already reflected" (seq at or below the page's `as_of_seq`) from
  "new", and lets it see that it missed something (section 6.3). Commit order is `seq` order and
  `seq` has no gaps (AR-08), so a gap on the instance channel means a missed signal, never a
  rolled-back transaction.

### 4.3 Beats: the one signal that is not an event

Some things the owner watches change with no event: a heartbeat is not an event (E-5), yet a
heartbeat that arrives after the late threshold clears `heartbeat_late` (O-08 criterion 5 asks
for that live). For that one case the core sends a **beat**: a signal with `action`
`attempt.heartbeat`, the task's `task_id` and `task_version`, and `seq` null (RT-04).

- A beat is sent only when a heartbeat moves the attempt's `lease_state` from `late` to
  `live`. Ordinary heartbeats send nothing, so a working fleet does not chatter.
- A beat is never counted in gap detection and never moves the page's `as_of_seq`.
- A heartbeat that revives an expired attempt (CL-10) or carries a note is already an event and
  sends an ordinary signal, not a beat.
- E-8 reads "each event becomes one signal"; it does not say that only events do. T16 is asked to
  add the beat to E-8's wording so the two docs say the same (section 13).

## 5. Channels and authorisation

### 5.1 Channels

Two private channels (RT-05). Names are given without Pusher's `private-` prefix, which Echo
adds; on the wire they are `private-ergon.instance` and `private-ergon.task.{task_id}`.

| Channel | Carries | Subscribed by |
|---|---|---|
| `ergon.instance` | **Every** signal, task or not, beats included | Every dashboard page: list, board, flow view, waiting-on-me, settings. The source of gap detection, because it alone sees every `seq` |
| `ergon.task.{task_id}` | The signals whose `task_id` is that task | The open detail pane, so its props reload only for its own task |

- A task's signal is published to both its channels. Events with no task go to the instance
  channel only.
- No presence channels: the roster of who is watching is not a feature. No public channels:
  nothing in Ergon is served anonymously. No `cache-` channels: Reverb loses them on restart, and
  the page's `as_of_seq` does that job.
- **A departure, recorded:** `fleet-principles-realtime` asks for channels scoped to a resource,
  never a global one. `ergon.instance` is instance-wide on purpose: v1 has one human user (D-10),
  who may see every task, and the gap check needs one stream that sees every `seq`. It carries no
  content (RT-E1), so it reveals no more than the list page already shows. The same departure as
  `folio-realtime-events` (single owner). If Ergon ever has more than one human with different
  rights, this channel splits by what each may see, and the gap check moves to `event.list`
  filtered by the same rule.

### 5.2 Who may subscribe

Channel authorisation is the shell's (`routes/channels.go`; `01-architecture.md` section 5.2),
at `POST /broadcasting/auth`, signed with the Reverb secret. Every check calls the core; none
reads the channel name as a source of identity (RT-06):

| Channel | Allowed when |
|---|---|
| `ergon.instance` | The request has a dashboard session, its login maps to an actor (SP-10), and that actor holds capability `read` (`actor.me`) |
| `ergon.task.{task_id}` | As above, **and** `{task_id}` parses as a UUID **and** `task.get` for that id succeeds as that caller |

Refused, each with a deny-case test (section 10): no session; an expired session; a bearer token
(the REST and MCP tokens never open a socket in v1, API-03); a session whose actor lacks `read`;
a malformed or unknown task id; any other channel name. Refusal is 403 with no detail.

### 5.3 If agents subscribe later

Out of v1 (RT-11). It would need: a channel-auth route that accepts a bearer token, checked by
`transport` like every other token use (AR-04); the same capability rule; and a decision on
whether an agent's own writes are excluded from its stream. Nothing in the envelope changes.

## 6. The client: live, catching up, offline

### 6.1 What each page holds

Every dashboard page gets, besides its own props, a prop **`as_of_seq`**: the highest `seq`
committed when the page's read transaction began (PL-1), so the page's data and `as_of_seq`
describe one moment (RT-07). The client keeps **`seen_seq`**, starting at `as_of_seq`.

Props that show tasks are live props bound to the `signal` event: on `ergon.instance` for list,
board, flow and waiting-on-me pages, on `ergon.task.{id}` for the detail pane. Live props reload
by partial reload, at most once a second per prop (ADR section 9), so a batch of 30 signals costs
one reload, not 30.

### 6.2 On each signal

1. If `seq` is not null and `seq <= seen_seq`: ignore it (already reflected).
2. If `seq` is not null and `seq > seen_seq + 1` on the instance channel: a gap. Do a resync
   (6.3) instead of a normal reload.
3. Otherwise the live prop reloads as usual. The reload answers with a new `as_of_seq`; the
   client sets `seen_seq` to the larger of the two.
4. The detail pane skips its reload when `task_version` equals the version it shows.
5. Rows and cards whose `task_id` came in a signal are highlighted briefly (O-06 criterion 3);
   a moved card shows up or down for a minute (O-11). Which ones moved is known from the signals
   received; after a resync it is known from `event.list` (6.3).

### 6.3 Resync

A resync runs when the connection comes back after a drop, after a gap, when the browser tab
becomes visible again after being hidden for more than 60 seconds, and once right after the first
subscription succeeds (to cover signals sent between the page's read and its subscription) (RT-08):

1. Ask the page's handler for `event.list` after `seen_seq` with limit 200, in-process (the
   browser does not call `/api`, AR-05; the handler returns the events' `task_id`, `action`
   and `seq` only).
2. If it returns nothing: done; nothing was missed.
3. If it returns events: reload every live prop of the page, highlight the tasks named, and set
   `seen_seq` to the last `seq` returned.
4. If it returns a full page of 200 (more were missed): reload every live prop with no
   highlighting. The page's new `as_of_seq` becomes `seen_seq`.

This relies on `event.list`'s promise that once `seq` S is returned no event at or below S
appears later (API-12), which AR-08 makes true with no reader-side guard. No guard is added here
(`01-architecture.md` section 14 note 4: one mechanism, not two).

### 6.4 Clock-driven values

`age_in_status`, `lease_state` (`live` to `late` to `expired`), the flags `heartbeat_late`,
`lease_expired`, `aging`, `not_started`, `over_expected` and `overdue`, and every age shown
on screen change with the clock and send no signal (`02-domain-model.md` section 15). They are
kept current by (RT-09):

- **Ages shown as text** ("in progress 14 min") are rendered in the browser from the timestamps
  in the props and re-rendered every 30 seconds. No request.
- **Flags and counts** (the stuck count visible from every view, O-08 criterion 4; markers) are
  recomputed by the core. Each page reloads its flag-bearing props every 30 seconds while it is
  visible (Inertia polling, `usePoll`), aligned with the lease sweep's interval
  (`lease.sweep_seconds`). A lease that expires is also an event the moment the sweep ends it
  (CL-8), so `lease_expired` is on screen within one sweep interval either way.
- The poll stops while the tab is hidden and a resync runs when it is shown (6.3).

### 6.5 Offline

The connection state comes from Echo's connector. When it is not `connected` for more than 3
seconds (provisional), every page shows a "not live" marker that is told apart without colour
alone, with the time of the last update; the page keeps working by normal navigation and form
posts (O-06 criterion 4; DOD-S-18 "no-live-connection state"). Echo reconnects by itself with
backoff; on reconnect, a resync (6.3) runs and the marker clears. The 30-second poll of 6.4 keeps
running while offline, so flags stay current even with no socket.

### 6.6 The owner's own edits

A break-glass edit is a form post; its answer redirects with fresh props, so the editing tab
already shows the change. The post sends Echo's socket id, and the signal adapter marks
broadcasts from `ui` writes with the framework's `ToOthers`, so the editing tab does not reload
twice; other tabs and windows still get the signal (RT-10). A missing socket id (the tab is
offline) changes nothing: the signal goes to everyone, and the extra reload is harmless.

## 7. Timing

O-06 criterion 1 asks for a change to show within 2 seconds (provisional). The budget, from
commit to fresh props on screen, at the 95th percentile on the LAN:

| Step | Budget | Set by |
|---|---|---|
| Commit to job enqueued | 10 ms | The signal adapter, after commit |
| Job enqueued to picked up by the worker | 500 ms | The database queue's polling interval (1 s as built, `queue:work --sleep=1`, W1-17c; this row is 1,000 ms, not 500) |
| Worker to Reverb to browser | 50 ms | Loopback, then the LAN |
| Live prop throttle | up to 1,000 ms | Live props' default (one reload a second per prop) |
| Partial reload | 300 ms | The read operations; O-01 criterion 3 sets 1 s for a first screen of 1,000 tasks |
| **Total** | **under 2 s** | |

The throttle is the largest step and is deliberately kept: it is what turns a burst of signals
into one reload. If it measured more than 2 seconds, the order of remedies was (phase 1 measured p95 1.02 s with the first remedy taken, W1-17c): shorten the
queue's polling interval; throttle to 500 ms on the list and board props only; then the
fallback of section 11.

Keepalive: Reverb's ping interval stays shorter than the idle timeout of every proxy on the path,
including the TLS proxy in the pod (`fleet-principles-realtime`). Default ping 30 seconds; the
proxy's socket route has no read timeout (`10-hosting-and-deploy.md` section 4).

## 8. Failures and what the owner sees

| Failure | Writes | Pages | Recovery |
|---|---|---|---|
| Reverb down or restarting | Unaffected | "Not live" marker; pages work by reload; flags still refresh by poll | Echo reconnects; resync. Queued signals that the worker could not publish fail as jobs and are not retried (RT-12): the resync covers them |
| Worker down | Unaffected | Socket is up but silent; signals wait in the jobs table | When the worker returns it publishes the backlog; signals older than 60 s are dropped unpublished (RT-12) and pages resync on their next gap, poll or reconnect. A queue-age alert is `10-hosting-and-deploy.md`'s |
| Process stops between commit and enqueue | The change is stored | No signal for it (PL-4) | The next signal on the instance channel shows a gap, or the next resync finds it |
| Deploy (`Recreate`) | Short gap; agents retry (D-35) | Every socket drops; "not live" for the gap | Reconnect and resync; the new pod's `seq` carries on, so the resync is exact |
| Laptop sleeps | n/a | Socket drops silently | On wake: visibility resync, then reconnect and resync |
| Burst (a batch of 200 tasks) | n/a | One reload per prop per second | Throttle; highlighting by signals received |

A missed signal is never a lost change: the database holds every change, `seq` makes a miss
visible, and a reload repairs it (D-04, PL-4).

## 9. A second instance

v1 runs one pod with one of each process (D-35). What more than one would take, piece by piece:

| Piece | More than one copy | What it would need |
|---|---|---|
| web | Possible | Sessions and cache in the database (AR-11). The sweep tick would run in each copy: the sweep changes each attempt at most once however many run (CL-8), so it is safe, but only one copy should run it, which the framework's tick guard or an advisory lock gives. The one clock (AR-12) needs a database-backed clock first |
| worker | Possible | Nothing for signals: the jobs table hands each job to one worker. Order across workers is already only a hint (RT-E3) |
| Reverb | **No** | Reverb keeps connections and channels in memory and has no backplane (ADR section 8). Two copies would each see only their own browsers, and a publish to one would miss the other's: some pages would silently miss signals. The `seq` gap check would catch it on the instance channel, so a page would resync rather than be wrong, but the cost is a resync per missed signal |
| The signal itself | Unchanged | The envelope, channels and resync do not depend on the transport |

Ways forward if one Reverb ever is not enough, or if Laravel Go removes or changes it (it is
documented for local use only): (a) a managed Pusher-protocol service, which changes only
configuration and puts signals (no content) outside the LAN, against D-16 today; (b) server-sent
events from each web copy, fed by PostgreSQL `LISTEN/NOTIFY` with `seq` as the payload, which
gives fan-out across copies with no new component but replaces live props with a small client
store; (c) Inertia polling only. Each changes only the signal adapter, the client hook and this
doc (`01-architecture.md` section 5.4); the signals port and the envelope stay.

## 10. Tests, with no socket server

TS-8 (`03-definition-of-done.md`) is met in four places. None starts Reverb.

| What | Where (`01-architecture.md` section 11) | How |
|---|---|---|
| One signal per event, after commit, nothing on refusal, rollback, retry or replay; a batch's signals have consecutive `seq`; a beat only on `late` to `live` | Core, `internal/core/...` | The signals port's recorder over the memory store and the test clock. Each case asserts the exact list of signals |
| The envelope is exactly four fields; the channels each signal goes to; `ToOthers` on `ui` writes; no content on a signal for a redacted field | Shell, `tests/` | The framework's broadcast fake (`broadcasttest`); a golden file of the serialised payload, so an added field fails |
| Channel authorisation, allow and every deny case of 5.2 | Shell, `tests/` | The test client against `/broadcasting/auth`, with and without a session, with a bearer token, with unknown and malformed ids |
| The client: ignore `seq <= seen_seq`; gap triggers resync; resync with 0, some and 200 events; beat not counted; offline marker after 3 s; reconnect clears it; 30 s poll stops when hidden | Front end, `resources/js` | Unit tests with a fake Echo connector and a fake clock; made-up tasks |
| Every page works with the socket off (DOD-S-19) | Shell, `tests/`, and the browser suite | `BROADCAST_CONNECTION=discard` (the test default) and a browser run with the socket blocked; every page loads and every break-glass post works |

The whole path with a real socket is proven twice, not on every change: build phase 1's risk check
A2 (a live prop updates within its throttle after a REST change; reconnect and refetch after a
Reverb restart), and one TS-10 end-to-end test in which the Observer sees a task move after a
Consumer's call, with Reverb running as in production.

Gate canaries (D-25, D-32): an envelope with a fifth field, a channel callback that authorises
without a session, and a page that throws with the socket off must each turn the suite red.

## 11. What build phase 1 must prove

Beyond Part A of `01-architecture.md` section 13 (A2 is the realtime one):

| # | Check | Fallback |
|---|---|---|
| R1 | Commit to fresh props within 2 s at p95 on the LAN, measured with the queued broadcast (section 7) | Shorten the queue's polling interval; then publish with `BroadcastNow` from the signal adapter after the commit, with a short timeout and the error logged, never returned to the caller |
| R2 | Live props reload a prop bound to `ergon.task.{id}` only for that task's signals | Bind the pane to the instance channel and filter on `task_id` in the client hook |
| R3 | Echo exposes connection state and the socket id to the client hook, and Inertia live props can be told to reload all live props on demand | A small client store of our own beside live props |
| R4 | The worker can drop a signal job older than 60 s, and a failed publish is not retried | A check of the job's age in the broadcast event's handler |
| R5 | Reverb behind the pod's TLS proxy on its documented path keeps a connection open past the proxy's idle timeout with the 30 s ping | Lower the ping; set the proxy's timeout on that route |

A failed R item is handled by its fallback and recorded as a decision; none returns to the owner
unless its fallback fails too. If A2 fails, the question returns to the owner (D-21), with
section 9's options as the alternatives.

## 12. Observability

What the signal path should report (where instruments attach: `01-architecture.md` section 12;
what is alerted on: `10-hosting-and-deploy.md`): signals published by action class and outcome;
the age of a signal job when the worker picks it up; publishes that failed; signal jobs dropped
as too old; channel authorisations allowed and refused. Reverb's own connection count is
available only with its debug log (ADR section 8); phase 1 decided that a TCP probe is all it
gets (`ergon_reverb_up`, W1-16g).

## 13. Notes for other docs (for T16 or the doc's owner; not edited here)

1. `02-domain-model.md` rule E-8: add the beat (section 4.3, RT-04): "and a heartbeat that moves
   a lease from `late` to `live` sends one beat with `seq` null". Also E-8's "nothing else"
   should say `task_id` and `task_version` are null for events about no task.
2. `02-domain-model.md` section 20 point 8 is settled by AR-08 and section 6.3 here; nothing else
   is needed.
3. `07-dashboard-views.md`: the 30-second refresh of flags (6.4), the "not live" marker after 3 s
   (6.5), the highlight and moved-up-or-down rules (6.2) and the `as_of_seq` prop on every page.
4. `10-hosting-and-deploy.md`: Reverb's ping 30 s and client events `none`; a queue-age alert
   for signal jobs; the queue's polling interval as a setting phase 1 tunes (R1).
5. `04-api.md`: `event.list` is also read in-process by the dashboard for resync, with limit 200.
6. `requirements/`: system stories for T16: the envelope allow-list (RT-03), channel
   authorisation with its deny cases (RT-06), resync after a gap or reconnect (RT-08), pages with
   the socket off (DOD-S-19). O-08 criterion 5 is met by the beat; O-06 criterion 1's 2 s by the
   budget of section 7.
7. `docs/README.md`: this doc's State row should read "written (T12)".
