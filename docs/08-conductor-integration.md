# Conductor integration — Ergon

Doc 8 of the Ergon doc set. Written 2026-12-11 by task T07 (`ergon-conductor-integration`). State: draft
for the owner's approval. Decisions made here are CI-01 to CI-16 in `decisions.md`; they are worker
defaults, reversible until this doc is approved. Two choices are the owner's and are listed in
section 16; each has a default so that nothing waits.

Ergon is built for any dispatcher. This doc is about the first one: **Conductor**, the control
tower that takes the owner's requests in a conversation and hands small tasks to Claude Code
workers in terminal tabs. It says how Conductor files, pulls, briefs, reports and relays questions
through Ergon, how the move from its brief and result files happens, and what happens when Ergon
cannot be reached. Every operation, rule and status named here is defined in
`02-domain-model.md` (rule ids such as CL-5 and T-17 point there). This doc adds no operation.

Contents: 1 the parts · 2 setup in Ergon · 3 who calls what · 4 filing · 5 pulling · 6 the brief ·
7 results · 8 questions and approvals · 9 liveness, probes and holds · 10 changes made under a
worker · 11 when Ergon is unreachable · 12 cut-over · 13 what changes in Conductor's own files ·
14 not in v1 · 15 notes for other docs · 16 owner questions (answered) · 17 sources ·
18 reporting scheduled runs.

## 1. The parts

| Part | What it is | Persona in Ergon |
|---|---|---|
| **Conductor** | A Claude session the owner talks to. It turns requests into tasks, decides what needs the owner, and never does the work itself | Producer; and Consumer in the role of dispatcher, for the decisions that need judgment |
| **crew** | Conductor's script. It knows the workers: which are held, running or silent, and how many of each model may run (the elastic pool: a cap per model, owner 2026-12-11). It starts a worker for each task, types the one-line pointer and reads its last line | Consumer in the role of dispatcher, for everything that is mechanical |
| **Worker** | A Claude Code session in a tab that crew opens for one task and names by model and slot (for example `opus-2`; before the elastic pool, a fixed tab such as `beta/opus` whose context was cleared between tasks). It is generic: it works from the brief and the task's record alone, never from an earlier session's context (owner, 2026-12-11). It ends every stop with a signal line: `CREW <SIGNAL> <task>: <line>` | Consumer (the holder) |
| **Task folder** | One folder per task on the dispatcher's machine, with the brief file and the result file | Not in Ergon. A mirror, and the outage mode (section 11) |
| **Project folder** | The work's own record across many tasks (plan, handoff, log), kept by the workers | Not in Ergon. A task points to it with `project` (D-10) |

Today the task list, the order, the briefs, the results and the questions live in files on the
dispatcher's machine, and "stuck" is read from a screen. After the cut-over they live in Ergon,
and the files are copies.

**The rule that splits the work (CI-01).** crew makes every call that is about the queue, the
clock or the tab. Words that Claude wrote reach Ergon as Claude's own call (Conductor, through
MCP) or as a document that crew hands in unchanged (a worker's result file). Nothing that needs
judgment is done by the script, and nothing that can be done by the script costs a model turn.

## 2. Setup in Ergon

### 2.1 Actors (CI-04)

| Handle | Kind | Capabilities | Used by |
|---|---|---|---|
| `owner` | human | all | The dashboard |
| `conductor` | agent, `claude-code` | `read`, `produce`, `dispatch`, `relay` | The Conductor session (MCP) and crew (REST). One actor, two credentials, so each can be replaced by itself. The event's `surface` tells them apart |
| `<model>-<n>`, one per worker slot (for example `opus-2`) | agent, `claude-code` | `read`, `consume` | Named as `holder` in every claim. Holds a credential of its own only from stage 3 (section 12) |

- A worker actor is the **slot**, not the session: the slot's name is what the owner sees and can
  walk to, and crew gives a new task's tab the lowest free number of its model, so the set of actors
  stays as small as the caps. Each claim states `worker_label` (`opus-2`) and `session_ref` (the
  Claude session id), so each new session in the same slot is told apart on the attempt (rule A-2,
  story C-16).
- **Workers cannot file or change tasks** (no `produce`) and **cannot speak for the owner** (no
  `relay`). "Never guess for the owner" and "stay inside your brief" are then enforced by
  capability and not only by instruction. A worker that wants follow-up work proposes it
  (section 4.4).
- The first owner credential and the agents' credentials are issued as `04-api.md` and
  `10-hosting-and-deploy.md` describe. On the dispatcher's machine they are kept in the operating
  system's keychain or in a file only the user can read, outside every repository. They are never
  written into a brief, a result, a task folder, a transcript or a log.

### 2.2 Lanes (CI-05)

One lane per model, as in the example of `02-domain-model.md` section 6: `fable` (guarded),
`opus` (accepts from `sonnet`), `sonnet` (accepts from `haiku`) and `haiku`. The lane key is the
model name. The workers are an elastic pool (owner, 2026-12-11): crew keeps a cap per model and
claims from a lane only when the pool may start one more worker of that model. Ergon holds no cap
and counts no tabs; it only hands out the next task (RV-01).

- **Scale out only for priority work.** Below its routine count crew claims the lane's next
  task. Above it, up to the cap, crew first reads `queue.peek` and claims, by id (CL-3), only a
  next task whose `priority` is `urgent` or `high`; routine work waits in the queue (RV-02).

- **Moving a task up to `fable`** needs the owner. Conductor asks, then changes the lane
  `on_behalf_of` the owner (LN-3). Ergon refuses the change without it, so the rule in
  Conductor's routing guide no longer depends on Conductor remembering it.
- **`sonnet` work on an `opus` worker**: crew claims with `include_accepted` only when the
  `sonnet` pool is full (LN-2 already requires that no `opus` task is eligible). The same holds one
  tier down, for `haiku` work on a `sonnet` worker.
- **Lane `any` is not used in this instance.** Under LN-1 a `fable` worker would take an
  `any` task, which is a move up that the owner did not approve. Conductor always names a lane.
- `reasoning_effort` is passed to the tab as its effort setting. `agent_kind` stays null.

### 2.3 Reach

Ergon is LAN-only in v1 (D-16) and the dispatcher's machine is on that network. Clients use the
instance's configured name, never an address, and must trust its certificate
(`10-hosting-and-deploy.md` section 3). crew uses the REST API. Claude sessions use the MCP server.

Only Conductor's tab loads the Ergon MCP server in stages 1 and 2. It is started with its own MCP
configuration file (the `--mcp-config` flag; Claude Code CLI reference, read 2026-12-11) and not from
the project-wide file that every tab reads, so workers carry neither the tools nor a token. The
bearer token comes from an environment variable named in the entry's `headers` (Claude Code MCP
page, read 2026-12-11; the page warns that some credential variables read as empty in `url` and
`headers`, so the first build task that uses it checks this. Not verified by running it).

## 3. Who calls what

This answers `02-domain-model.md` section 20 point 4 and the open question in
`requirements/consumer.md`. Rule CL-5 lets the dispatcher or the holder act on an attempt; this
table says which one does, per stage of the cut-over (section 12). Stage 1 makes no claim.

| Step | Operation | Stage 2 (pull) | Stage 3 (direct) |
|---|---|---|---|
| File, enrich, link, order, mark ready | `task.search`, `task.create`, `task.create_batch`, `task.update`, `task.tag`, `link.add`, `comment.add`, `task.move`, `task.ready` | Conductor | Conductor |
| Pull when the pool has room | `queue.claim` with `holder` | crew | crew |
| Read the context | The bundle in the claim's answer; `task.bundle` later | crew saves it as the brief file | crew saves it; the worker may read it again |
| Say the work started | `attempt.start` | crew, once the tab has taken the pointer | crew |
| Keep the lease | `attempt.heartbeat` | crew (section 9) | crew |
| Notes during the work | `comment.add` on the attempt | none; the project folder holds them | the worker, for what the task's next attempt needs |
| Evidence | `attachment.add`, `attachment.upload` | none; CHANGED and COMMITS in the result carry it | the worker |
| Ask the owner | `question.ask` | crew, from the result file | the worker |
| Record the answer | `question.answer` | Conductor for the owner, or the owner on the dashboard | the same |
| Wake the worker with the answer | none (a pointer typed into the tab) | crew | crew |
| Hand in the result | `attempt.finish` | crew, from the result file | the worker; crew from the result file if the call could not be made |
| Stop on purpose, to resume later | `comment.add` (kind `next`), then `attempt.release` | crew | the worker |
| Give back after a failed dispatch | `attempt.release` | crew | crew |
| Record a probe or a nudge | `attempt.nudge` | crew, each time Conductor sends one | the same |
| Give up on a silent worker | `task.block` (`no_response`, `force`) | crew, on Conductor's decision | the same |
| Record usage | `attempt.record_usage` | crew | crew |
| Decide what happens after a result | `task.unblock`, `task.update`, `task.drop`, `task.close`, `task.create`, `link.add` | Conductor | Conductor |
| Hold a borrowed tab | `actor.hold`, `actor.unhold` | crew | crew |

In both stages the same operations carry the same content. Only the caller changes, so going
from stage 2 to stage 3, or back, changes no data.

**Why the worker does not call Ergon in stage 2.** It keeps the worker protocol exactly as it is
while the queue moves, it needs no credential in any worker tab, and a worker with a brief on disk
can finish while Ergon is down. **Why it should in stage 3.** A refusal then reaches the one that
can fix it, in the same turn (`evidence_required` on a `done` without `verified`); a question
carries real options; evidence can be attached; and the worker reads answers and changes from
Ergon and not from text typed at it. Stage 3 has a cost that must be measured first (section 12).

## 4. Filing from a conversation

Conductor is the Producer. It files through MCP, in the conversation, while the owner is still
there.

### 4.1 One request

1. **Search first** (`task.search` with words from the request, open and recently closed tasks).
   If a task already covers it, Conductor adds to that task and files nothing new (story P-04).
2. **File at once, with the owner's words** (`task.create`: `title`, `owner_words` verbatim,
   `source_kind` `conversation`, `source_ref` the Conductor session id). The task is in `inbox`.
   Filing is not delayed until the contract is written: the words are safe first (P-01).
3. **Enrich** (`task.update`): `project`, `repo`, `lane`, `reasoning_effort`, the estimates, and
   the work contract. The contract fields are the ones Conductor writes into a brief today, and
   they stay short: pointers to the project folder, to knowledge-base notes and to earlier tasks
   (as attachments of kind `knowledge` and `path`, and as links), not pasted content.
4. **Order** it if the owner said where it goes (`task.move`), and add `depends_on` links.
   Conductor no longer holds back a task until another is done: it files both, links them, and
   marks both ready. Ergon hands out the second one only when the first is `done` (CL-1).
5. **Mark it ready** (`task.ready`). A `not_ready` refusal lists what is missing, and Conductor
   fills it in. Conductor may mark a task ready without showing it to the owner first, unless
   the owner asked to see it; then it sets `requires_approval` (owner, PQ-1 = A, 2026-12-11).
6. **Tell the owner** in one line per task: the key, the title, the lane and the link (P-20).
7. **Pull** (section 5), if a tab of that lane is free.

Later statements by the owner about a task are comments made `on_behalf_of` the owner, word
for word (rule A-3). Conductor's own notes are plain comments.

### 4.2 A large or unclear request

As today, the first task is a planning task in lane `fable` (filing straight into a guarded lane
is allowed, LN-3). Its children are filed under it (`parent_id`), so the request, its plan and
its pieces are one tree, and the planning task's own result stays on its attempt.

### 4.3 Routing

Conductor's routing guide stays the rule for choosing a lane; Ergon stores the choice. After a
result that says the work was harder than its lane (section 7.3), Conductor changes `lane` and
unblocks the task. The lane the task had and the lane it ran in are both on each attempt.

### 4.4 Follow-up tasks proposed by a worker (CI-15)

A worker does not file. It names the next task under NEXT in its result, as today. When there are
several (a plan), its brief asks for a **batch file** in the project folder, in the input shape of
`task.create_batch` (`04-api.md`), listed in the result. Conductor reads the list, decides, and
has crew file the batch in one call under Conductor's identity, with `parent_id` or
`follow_up_of` links to the task that proposed it. Conductor does not retype a plan, and nothing
enters the queue that the Producer has not seen.

## 5. Pulling by lane

Work is pulled (D-06). `crew pull` replaces "dispatch this task to a tab":

1. **Reconcile first.** If crew has not talked to Ergon since its last run (a restart, the
   machine woke up, an outage ended), it sends a heartbeat for every attempt it believes is open
   and deals with the answers (section 11.4) before it claims anything. Without this rule crew
   could claim, for a second tab, a task whose first worker is still running.
2. For each lane where the pool may start a worker (section 2.2): `queue.claim` with `lane`,
   `holder` (the slot's actor), `worker_label` and, for `opus`, `include_accepted` under the rule of 2.2.
   "Nothing to claim" ends the turn for that lane; it is not an error. The answer to a pull that
   finds only waiting tasks says what they wait for (story C-02), and `queue.peek` gives the
   same view without claiming.
3. On a claim: save the brief (section 6) into the task folder, open the slot's tab and start a
   fresh Claude with its effort set, and give it the one-line pointer:
   `Task ERG-142: read <brief file> and do it. Finish by writing <result file>.`
4. When the tab has taken the pointer (a new prompt is seen in that session): `attempt.start`
   with `session_ref` and `model`.
5. If the tab cannot be made ready or does not take the pointer: `attempt.release` with the
   reason (story C-05). The task is back in its place and the next pull may give it to another worker.

**Claim by id.** "Do this one now" from the owner is `task.move` to the top, then a pull; or
`queue.claim` naming the task and a chosen tab (CL-3, story C-03).

**Who starts a pull (CI-14).** In stage 2 Conductor runs `crew pull` at the moments it
dispatches today: after it marks a task ready, after a worker finishes, and on its sweep. Once
stage 2 has passed its exit test, crew's own watch loop may pull by itself whenever a tab falls
free, so that ready work flows without a model turn; that is a switch in crew, off by default.

**The task id.** From stage 2 the id in the pointer, the signal line, the folder name and
Conductor's messages to the owner is the Ergon key: **[Workers/opus-2 · ERG-142]**. The task folder is
`<tasks>/<key>/<attempt number>/`, so a second attempt never overwrites the first one's files.

## 6. The brief

**The brief is Ergon's rendering of the context bundle as one markdown document (CI-06).** It is a
representation of `task.bundle`, not another operation: `04-api.md` and `05-mcp.md` offer the
bundle as data and in this form. The dispatcher saves it and appends its own footer. Rendering
belongs to Ergon so that every dispatcher, and the dashboard when it shows what an attempt was
told (story O-05), produce the same text, and so that stories C-07 and P-09 are tested against
Ergon and not against one dispatcher's script.

Layout, in the order of the bundle (`02-domain-model.md` section 16.3):

```text
# ERG-142 · <title>
Attempt 2 · Lane: opus · Effort: high · Project: <project> · Repo: <repo> · Priority: high · Due: none

## Owner's words
## Goal
## Scope
## Allowed changes
## Verification
## Prohibited
## Data handling
## Known context
## Output
## Escalation
## Description
## Part of                  (the chain of parents: key, title, goal)
## Depends on               (key, title, status; for done ones: summary, findings, changed, commits)
## Other links
## Earlier attempts         (number, outcome, summary, findings, verified, next, how it ended)
## Questions and answers    (open ones first)
## Comments                 (oldest first)
## Attachments              (role context; small text files inline)
## Changed since you last read
```

Rules:

- **B-1** The ten sections from Owner's words to Escalation are always present, in this order,
  under exactly these labels. "Output" is the field `deliverable`. The text under a label is
  the field as stored, byte for byte.
- **B-2** A field that is not set shows the single word `none`. The render never fails on a
  missing field.
- **B-3** The sections after Escalation appear only when they have content.
- **B-4** A line inside a field that is itself one of the ten labels as a level-2 heading is
  written with a backslash before the `##`. With B-1 and B-2 this makes the render reversible:
  parsing the ten sections gives back each field exactly, with one stated exception (a field
  whose whole text is the word `none` comes back as not set). The reverse direction exists as
  a test of the render (C-07 criterion 3); it is not a way to write tasks.
- **B-5** Size limits and what is cut first are those of the bundle (`04-api.md`, `05-mcp.md`).
  The header and the ten sections are never cut.
- **B-6 The footer is the dispatcher's.** crew appends "Report" lines that Ergon knows nothing
  about: the project folder convention, the result file path and its shape, the signal line. In
  stage 3 the footer also names the attempt id the worker must quote.

"Project folder" in today's brief is Conductor's convention on top of `project`; it stays in the
footer. "Result file" is not stored in Ergon: the result is the attempt.

## 7. Writing the result back

### 7.1 Signals

The signal line stays. It is how crew learns that a turn ended and with what, it needs no
network, and it works when Ergon is down. Each signal becomes one or two operations (CI-07):

| Signal and result STATUS | Operation | Task afterwards |
|---|---|---|
| DONE · `done` | `attempt.finish`, outcome `done` | `done`, or `in_review` if review is required (T-15, T-16) |
| PARTIAL · `partial` | `attempt.finish`, outcome `partial` | `blocked` (`attempt_partial`), for Conductor to triage (T-17) |
| FAILED · `failed` | `attempt.finish`, outcome `failed` | `blocked` (`attempt_failed`) |
| BLOCKED · `blocked` | `attempt.finish`, outcome `blocked`, with `blocked_on` | `blocked` (`attempt_blocked`) |
| QUESTION · `question` | `question.ask`, blocking | `needs_owner`; the attempt waits (T-11) |
| APPROVAL · `approval` | `question.ask`, blocking, with the two options `approve` and `decline` | `needs_owner`; the attempt waits |
| CHECKPOINT · `checkpoint` | `comment.add` (kind `next`: where to resume), then `attempt.release` | `ready`, in its old place; the next pull is a new attempt with a clear context |
| WORKING (the reply to a probe) | `attempt.heartbeat` with the line as `progress_note` | unchanged |
| No signal at the end of a turn | Nothing yet. Conductor reads the screen and nudges (section 9) | unchanged |

An APPROVAL is a question, not the approval of section 11 of the domain model (AP-1 to AP-3
approve a task before it starts). A worker that wants to do something outside its brief asks, and
only the owner can answer (Q-5): Conductor cannot say yes for the owner, because it can only
relay. That is today's rule, now enforced.

### 7.2 The result document (CI-06)

The result file keeps its shape. crew reads it, picks the operation from STATUS, and sends the
fields; the whole file goes in `result_raw`, so nothing the worker wrote is lost even where a
line does not parse (story C-09 criterion 5). Parsing is the dispatcher's job and its tests live
with crew: the document is this dispatcher's protocol with its workers, and Ergon's own contract
stays typed.

| Line | Goes to |
|---|---|
| STATUS | The operation and `outcome` (7.1) |
| SUMMARY | `summary` |
| REASON | The call's `reason` (it becomes the event's reason and the task's `status_note`); for `blocked` also `blocked_on`; for `checkpoint` the comment and the release reason |
| CHANGED | `changed`: one `{repo, path, note}` per line; the word `none` is an empty list; a missing line is null |
| COMMITS | `commits`, by the same rule |
| VERIFIED | `verified` |
| QUESTION | The question's `body`, whole. Options and recommendation stay inside it in stage 2; in stage 3 the worker sends them as fields |
| FINDINGS | `findings`, one item per bullet |
| NEXT | `next` |
| OWNER | One `question.ask` with `blocking` false per item: a question for the owner that does not stop the work. crew sends it from the result in stage 2; the worker asks it itself in stage 3 (RF-09) |
| The whole file | `result_raw` |

A label is one of these ten words in capitals at the start of a line, followed by a colon. What
follows, up to the next label, belongs to it. `02-domain-model.md` section 19 holds the same
mapping, including `failed`, `approval`, `checkpoint` and REASON.

**A refused result.** If Ergon refuses the finish (`evidence_required`, `validation_failed`), the
attempt stays open. crew reports one line on Conductor's feed with the refusal's code and
sentence, and Conductor sends it to the worker, whose context is still there: "Ergon refused your
result: <reason>. Fix the result file and signal again." This counts as a nudge. In stage 3 the
worker gets the refusal itself.

**Signal and record disagree.** A stop signal with no result file (stage 2), or with the attempt
still open and no finish (stage 3), is handled as "no signal": Conductor asks the worker to hand
in its result.

**Usage (CI-16).** After a finish, crew reads the session's transcript and sends
`attempt.record_usage`: tokens by kind, turns, tool calls and active time, with the `model`.
`cost_usd` stays null where the work ran on a subscription; it is never sent as zero (story C-19).

### 7.3 After a result: Conductor's triage

A `partial`, `failed` or `blocked` finish leaves the task in `blocked` on purpose (DM-06). crew
reports it; Conductor decides, as it does today:

| What the result says | Conductor does |
|---|---|
| Partial: the rest is the same goal | `task.unblock`. The next attempt's brief holds the first result |
| Partial: the rest is a different, smaller piece | `task.create` for the rest with a `follow_up_of` link, then `task.close` the first with a reason that names it |
| Failed: too hard for its lane | `task.update` the lane (`sonnet` to `opus` freely; to `fable` only for the owner, section 2.2), then `task.unblock` |
| Failed: the approach is wrong | Tell the owner. Rewrite the contract, split it (children), or `task.drop` |
| Blocked on another task | `link.add` `depends_on`, then `task.unblock`. It is handed out when that task is done |
| Blocked on something outside | Tell the owner. The task stays `blocked` with `blocked_on` saying what it waits for |

## 8. Questions and approvals

### 8.1 The path

1. The worker stops with QUESTION or APPROVAL. The question is recorded (`question.ask`). The task
   is in `needs_owner`, the attempt is `waiting`, and its lease clock is stopped (Q-2, CL-7). The
   worker saved its state first (worker protocol), so the task can be resumed by any worker; a
   tab kept waiting (8.3) only saves a fresh start.
2. Conductor tells the owner, as today: where the worker sits, the task key, the question, the
   options and the worker's recommendation. `question.list` with no filter is "what waits for the
   owner", and Conductor reads it on start and on each sweep, so a question is never lost in a
   long conversation.
3. The owner answers Conductor. Conductor records the answer with `question.answer`
   `on_behalf_of` the owner, in the owner's words (Q-5). A change of mind is a revision (Q-6).
4. **The answer reaches the worker by one path (CI-08).** Recording the answer moves the task back
   to `in_progress` with a fresh lease (T-13). crew sees that event, writes the question and
   the answer into the task folder, and types a one-line pointer into the waiting tab: "The
   answer to your question is in <file>: read it and carry on." If that tab is gone, the attempt
   was released (8.3) and the answer returns the task to `ready`; any worker of the lane resumes
   it, with the question and the answer in its brief. Conductor does not also type the
   answer. One path means the worker acts on exactly what Ergon holds.

Because the path starts from the record, it does not matter where the answer was given. The
owner may also answer on the dashboard, in Waiting on me or the detail pane (owner, Q-CI-2 = B,
2026-12-11; `07-dashboard-views.md` 3.3), and nothing here changes: crew sees the same event.
Conductor and the owner may name a question by its key (`Q-17`, `02-domain-model.md` section 11),
so a digest can be answered as "Q-17: B" without a mapping kept outside Ergon (RF-09).

**An answer to a question on a closed task** (Q-8). A non-blocking question can be answered after
its task is `done` or `dropped`. crew sees the `question.answer` event like any other; Conductor
then either files a task linked `follow_up_of` the closed one, carrying the answer, or adds a
`decision` comment on the closed task saying why nothing follows. A closed task whose answered
question has neither is found by a `task.list` query on Conductor's sweep, not by a flag. crew learns of events by asking for those after the last `seq` it has seen
(`event.list`) on a short timer; it needs no socket (D-04).

### 8.2 When the owner answers in the worker's tab

The owner may walk to the tab and answer there. The worker has no `relay`, so nothing records
those words as the owner's own, and the task cannot stay in `needs_owner` while the worker works
on (a finish would be refused). The question is therefore **withdrawn with a note** (Q-7), which
returns the task to `in_progress` under the same attempt: in stage 2 by crew, when it sees the
waiting tab take a prompt that crew did not send and no answer is on record; in stage 3 by the
worker, which also adds a comment of kind `decision` that quotes the owner. The worker's result
says what was decided. The history then shows truthfully that the answer was given outside
Ergon and who wrote it down.

A session that the owner drives from the start (the tab is held for it) asks its questions in
the chat and does not use `question.ask` at all.

### 8.3 A tab that waits (CI-09)

A waiting tab cannot take other work. The owner chose B (Q-CI-1, 2026-12-11): **the tab is kept
for its task until its lane needs it.** When a pull finds eligible work for that lane
and the pool is at its cap, crew releases the attempt that has waited longest (Q-4) and closes its
tab to make room. crew also releases it when it closes a waiting tab for its own reasons (a
waiting time it sets, or memory pressure). The worker saved its state before it stopped, as the worker protocol requires before every
stop. The released task stays in `needs_owner`; when the answer comes it returns to `ready`,
and the next attempt's brief holds the question and the answer (C-11 criterion 3).

## 9. Liveness, probes and holds

### 9.1 The dispatcher keeps the lease (CI-02)

A worker cannot keep time, and a lease that depends on a model remembering to call every five
minutes will lapse on live work. crew already knows whether each tab is alive, so crew sends the
heartbeats for the attempts it claimed (CL-5, CL-6):

- **L-1** On each tick of its watch loop, for each open attempt that is not `waiting`: if the
  heartbeat interval the claim gave has passed and the tab has shown **evidence of life** since
  the last heartbeat, send `attempt.heartbeat`.
- **L-2 Evidence of life** is any of: a hook event from that session (a tool call began or
  ended, a prompt was taken, a turn ended with a signal); the session's transcript grew; a
  command started by the session is still running. A turn that was interrupted or is wedged
  shows none of these, so its heartbeats stop and its lease runs out by itself.
- **L-3** No evidence, no heartbeat. crew never renews a lease on the clock alone, with one
  exception (L-5).
- **L-4** The answer to a heartbeat carries notices and may be a refusal; both are handled as
  section 10 says.
- **L-5** For a held tab that has an open attempt (the owner is working with that worker), crew
  renews on the clock. The hold is the owner's word that the tab is in use, and the owner may
  pause for longer than a lease.

The worker itself never sends a heartbeat in stage 2. In stage 3 it may send one with a
`progress_note` when it has something to say; the lease does not depend on it.

Today's rule calls a tab stale after 20 minutes with no hook event. `07-dashboard-views.md`
section 7.2 fixes late at 10 minutes, on the ground that a heartbeat sent on a timer is not missed
by chance. Here the timer is gated by evidence (L-3), so that ground holds only because of L-2's
third source: a running command counts as life, and a long build does not look late. Whether 10
minutes then gives false alarms is measured in stage 2 (section 12); the threshold is a setting
and can be raised. crew reads it from Ergon's settings, so its own "stale" mark and the board's
`heartbeat_late` flag are the same fact.

### 9.2 Probes, nudges and giving up (CI-03)

Stuck is now data: `attempt.list` by lease state gives every late claim, oldest first (story
C-13), and the owner sees the same flag on the board. What to do about it still needs a look at
the screen, so it stays Conductor's:

1. A late attempt whose tab still claims to be running: Conductor sends the probe ("Are you
   there?"). crew records `attempt.nudge` (probe). A reply of WORKING becomes a heartbeat with
   the worker's line as the progress note.
2. Silence after a minute: Conductor sends "continue". crew records `attempt.nudge` (nudge).
   At most two nudges per attempt, as today.
3. Still silent: Conductor tells crew to give up. crew calls `task.block` with reason code
   `no_response`, `force` and the words "no response after two nudges". The attempt ends as
   `cancelled`, the task is `blocked`, and Conductor tells the owner which tab is wedged.

**Ergon never blocks a task for silence by itself.** It counts nudges and it expires leases
(CL-8, CL-12); the judgment "this worker is gone" is the dispatcher's, and within the dispatcher
it is Conductor's decision and crew's call. This confirms `02-domain-model.md` section 20 point 4;
story C-13 criterion 3 is reworded by T16 (section 15).

If nobody acts, the lease runs out, the sweep returns the task to `ready` and the next pull
gives it to another tab. crew does not pull a task back into the tab whose attempt just expired
until Conductor has looked at that tab.

A permission prompt on a worker's screen is not Ergon's business. Conductor answers it or takes
it to the owner, as today. While the prompt waits, the tab shows no life, so the attempt goes
late and the board shows it, which is true.

### 9.3 Holds (CI-12)

The hold stays crew's: it is about a terminal tab, and crew must refuse to type into a held tab
whether or not Ergon answers. crew mirrors it with `actor.hold` and `actor.unhold`, so the board
shows a borrowed worker and a claim for it is refused (story C-18, kept as a "could"). If the
mirror call fails, the hold still binds locally and the call is retried from the journal.

## 10. Changes made under a worker

The owner can edit, stop or take back a task that a worker holds (stories O-15, O-17, C-14). The
worker is in the middle of a turn and reads nothing, so crew is the one that hears of it: from
the notices on each heartbeat (CL-6) and from the events it follows.

| What happened | crew learns it from | What happens next |
|---|---|---|
| A comment, a tag, a link, a new attachment | Notices | Nothing is typed. The next brief or bundle read holds it |
| A contract field, the lane or the priority changed | Notices | crew saves a fresh brief and reports one line to Conductor. When the turn ends, Conductor decides whether the result still answers the task. Nothing is typed into a running turn |
| The attempt was ended by force (block, drop, close, unready, release by another) | `attempt_ended` on the next heartbeat (CL-9), within one interval | crew reports it. Conductor stops the worker: one interrupt, then "Your task was stopped by the owner: <reason>. Save your state to the project folder and end with CREW CHECKPOINT." The checkpoint is not handed in; the attempt is already over |
| The task was given to someone else after an expiry | `attempt_ended`, naming the new holder | The same. If the first worker has a result, crew adds it to the task as a comment with the document, so the work is not lost |
| The task became a parent after an expiry (it was given a child, or made a `group`) | `attempt_ended`, naming no holder | crew records that the attempt ended. Nothing is typed: no forced operation ended it |

Stopping a running worker is the one new case where Conductor types into a tab that is not idle.
It is allowed only on an `attempt_ended` whose cause is a forced operation.

## 11. When Ergon is unreachable

Ergon runs on one pod in one place (D-35) and the dispatcher's machine sleeps. Both will be
apart from each other regularly. The rules (CI-10):

### 11.1 Principles

1. **Work in flight does not stop.** A worker has its brief on disk and writes its result to
   disk. It needs Ergon for neither in stage 2.
2. **Nothing the owner said is lost.** What cannot be sent is written down first and sent later.
3. **No new claim.** Pulling needs Ergon. There is no second queue to fall back on, because a
   second queue is a second truth.
4. **A refusal is not an outage.** A refusal has a code from `02-domain-model.md` section 16.4 and
   is never retried as it stands. Failing to connect, a timeout and a gateway error are outage
   (stories C-15 criterion 4, P-02 criterion 3). A rejected credential is neither: crew stops
   calling, reports it once, and behaves as in an outage until someone fixes it.

### 11.2 The journal

Every write crew makes goes through a journal on disk: write the entry (operation, input, an
idempotency key made at that moment, the local time), make the call, mark the entry done. When
Ergon answers, the journal is empty within a second. When it does not, entries wait.

- **J-1** Entries for one task are sent in the order they were written. A refusal stops that
  task's entries and is reported to Conductor; other tasks go on.
- **J-2** A retry uses the entry's key, so a call whose answer was lost is not made twice (OP-4).
- **J-3** A filing made while Ergon was down also sets `external_ref` to the entry's id. A key
  is remembered only for a time (`04-api.md`); `external_ref` is unique for ever, so a filing
  replayed after a long outage is refused as `duplicate` and names the first.
- **J-4** A claim is never queued. If the claim call fails, crew retries it with the same key a
  few times and then gives up. An attempt that was made but whose answer never arrived is found
  at the next reconcile (11.4) and released.
- **J-5** Heartbeats are not journalled. A missed heartbeat is simply missed.

Conductor files through MCP while Ergon is up. When an MCP call fails to connect, Conductor
hands the same content to crew, which journals it: the owner's words in a file, word for word,
with the title. Conductor tells the owner the task is written down and not yet filed.

### 11.3 While it is down

| Activity | Behaviour |
|---|---|
| Detecting | Each call has a short timeout (5 s, provisional). After three failures in a row, or 60 s, crew reports "Ergon unreachable since `<time>`" once on Conductor's feed, and Conductor tells the owner once. crew then tries `system.health` on a slowing timer (up to once a minute) |
| Workers in flight | Carry on. Results and questions land in the task folder; crew journals the calls |
| A question | Conductor relays it from the result file, as today. The owner's answer is journalled, and crew wakes the worker from the journal entry. Ergon sees the question, the answer and the result later, in that order |
| Leases | Heartbeats fail. If Ergon is up but cut off, attempts expire and tasks return to `ready`; nobody else pulls them in this instance |
| New work | Not pulled. Filed into the journal |
| Urgent work | On the owner's word only, Conductor dispatches one task the old way, from a brief file. When Ergon is back, crew files it with its `external_ref` and closes it with `task.close` ("done outside Ergon", T-23), with the result file attached |
| The owner's view | `crew status`, as today. The dashboard is Ergon's and is down with it |

### 11.4 When it is back

In this order, and before any pull:

1. **Reconcile.** A heartbeat for each attempt crew holds. An expired attempt that nobody took
   revives (CL-10) and nothing is lost, unless its task became a parent since: that is
   refused `attempt_ended`, which is handled as in section 10. Then crew
   lists the open attempts claimed by `conductor` and releases any it has no tab for (J-4).
2. **Replay** the journal (J-1 to J-3).
3. **Report** one line to Conductor: how many entries were sent, which were refused and why.
4. **Pull.**

The same four steps run after the dispatcher's machine wakes and after crew restarts. They are
what makes a night's sleep cost nothing: every lease has expired by morning, every attempt
whose task was not taken and is no parent since revives, and no status history is left that says a worker failed.

Known limits: an entry replayed late is recorded at the time Ergon received it, so the flow
numbers of a task that finished during an outage include the outage. And a machine asleep with
open attempts will trip an alert that counts lease expiries (section 15, point 9).

### 11.5 In stage 3

A worker whose Ergon call fails to connect tries twice, then writes the same content to its
result file and stops with its signal as usual. crew journals it. A refusal is different: the
worker reads the code, fixes what it sent and calls again.

## 12. Cut-over

The move is made in three stages, each with a switch in crew's configuration
(`off`, `register`, `pull`, `direct`), a test fixed in advance, and a way back (CI-11). `11-roadmap.md`
places the stages in build phases; the column "needs" says what each waits for.

| | Stage 1: register | Stage 2: pull | Stage 3: direct |
|---|---|---|---|
| **In one line** | Ergon holds the tasks; files still dispatch them | Ergon is the truth for work in motion; workers do not notice | Workers read from and write to Ergon themselves |
| **Needs from Ergon** | Filing and enriching over MCP, `task.search`, the brief rendering, `task.close`, `task.drop`, attachments | Claim, lease, heartbeat, finish, questions, `queue.peek`, `event.list`, notices, idempotency keys | Worker credentials; the MCP tool list cut to what a `consume` actor may call |
| **Task list and order** | crew's board file | Ergon | Ergon |
| **Brief** | Written once, in Ergon; crew saves the rendering as the brief file | The same, from the claim | The same; the worker may read the bundle again |
| **Dispatch** | `crew dispatch`, as today | `crew pull` | `crew pull` |
| **Result** | Result file. On finish crew closes the Ergon task (`task.close`, or `task.block` / `task.drop`) and attaches the file | Result file, handed in by crew as the attempt's result | The worker's own `attempt.finish`; the file is the fallback |
| **Questions** | Files and chat, as today | Ergon (section 8) | Ergon, asked by the worker with options |
| **Stuck** | The screen, as today | Leases and flags, with the same probes | The same |
| **Task id** | crew's id; the Ergon task carries it in `external_ref` | The Ergon key | The Ergon key |
| **Way back** | Set the switch to `off`. Nothing depended on Ergon | Set the switch to `register` when no attempt is open. Open Ergon tasks get a crew task each, with their brief files | Set the switch to `pull`. No data changes |

**Tests, fixed in advance.**

- *Stage 1 exit:* 20 tasks in a row filed in Ergon and worked from files. For each: the brief
  file equals Ergon's rendering; the owner's words read back equal what was said; the Ergon task
  is closed with the result attached within a minute of crew's finish. No task exists in only
  one of the two places.
- *Stage 2 entry:* in a scratch instance, the loop of sections 5 to 9 runs end to end with a
  made-up task for each signal of 7.1; a forced stop reaches the tab; the four steps of 11.4
  restore every attempt after Ergon is stopped for longer than a lease, and after the machine
  sleeps for longer than a lease.
- *Stage 2 exit:* 50 tasks (decision E7.1a), with: no task worked twice; no
  result or owner's answer lost; every outage replayed with no entry refused for a reason of
  crew's making; fewer than 1 in 50 attempts flagged late while its worker was alive (this
  settles the threshold of 9.1); Conductor's turns per task no higher than before.
- *Stage 3 entry (a measurement, not a date):* the Ergon tools a worker needs add a known,
  accepted number of tokens to its context; workers started at different times still share
  their prompt cache; in a trial of 10 tasks every result arrives as the worker's own call or
  through the fallback, and none is missing. If the cost is not accepted, stage 2 is the end
  state and nothing is lost by staying there.

**The day of the switch to stage 2.**

1. Choose a quiet moment: no question open, and let running tasks finish under the old path.
2. Tasks that crew holds as queued are already in Ergon from stage 1. Check each has its
   contract and lane, and mark it ready in the order Conductor meant to dispatch them, with
   `depends_on` links where Conductor was holding one back for another.
3. Set the switch to `pull`. Run `crew pull`.
4. A task that could not finish before the switch is released in the old system and re-queued; it
   is then pulled as attempt 1 with its project folder as the record of what was done.

**What does not move.** Finished tasks are not imported: their folders stay where they are as
the archive (D-10 leaves imports out of v1). Only open tasks cross. **What stays for good:**
the task folder as a mirror and as the outage mode; the signal line; the project folders; the
tab layout and the holds; Conductor's own log of the conversation.

A pilot inside stage 2 is allowed and recommended: switch one lane first (`sonnet`, whose tasks
are the most mechanical), then the rest. crew's switch is per lane for that reason.

## 13. What changes in Conductor's own files

These live in the dispatcher's home repository, not in Ergon's. They are listed so that the build
phase that does the cut-over can size them.

| File | Change (from stage 2 unless marked) |
|---|---|
| The `conduct` skill | On start: also read `queue.peek` per lane and `question.list`. Taking a request: section 4 replaces "task new, fill in the brief, dispatch" (stage 1). Worker events: the same list of signals, with the triage of 7.3 in place of "finish with a status". Sweep: late attempts come from Ergon; add "Ergon unreachable" and "journal refused" lines. Talking to the owner: the key in place of the dated id. New "never": answer or approve for the owner; file lane `any` |
| `crew` | A small REST client with the journal (stage 1). `task new --from <key>` (stage 1). `pull`, the reconcile step, heartbeats in the watch loop, the event follower, `resume` (the answer pointer), `giveup` (block for no response), `file-batch`, result-file parsing beyond STATUS, usage from the transcript. `dispatch`, `send --probe`, `hold` and `release` gain their Ergon calls. The board file keeps only what is about tabs: holds, and which attempt each tab has. Command names are proposals |
| The worker protocol | Stage 2: the task id is a key; nothing else. Stage 3: read the bundle, report with the Ergon tools, quote the attempt id, and the fallback rule of 11.5 |
| The brief template | Retired at stage 1: the brief is Ergon's rendering plus crew's footer (section 6) |
| The result template | Unchanged |
| The routing guide | Unchanged, plus one line: lane `any` is not used |

## 14. Not in v1

- **Scheduled jobs stay outside Ergon (CI-13).** crew's scheduler starts its runs in tabs of
  their own, with its own run log and catch-up rules. A run is not an Ergon task. A run that
  finds work to do reports it, and Conductor files it with `source_kind` `schedule`. Moving
  runs into Ergon (a task with `not_before`, filed by the scheduler) is a later step. What Ergon can
  hold is a record of each run, for the owner to see (section 18, ERG-1637).
- **Ergon does not start, clear or type into tabs.** It hands out work and records it. Anything
  about a terminal is the dispatcher's.
- **A second dispatcher or a second machine.** The rules here (reconcile before pull, revival
  always succeeding) lean on there being one. The model already fences a former holder
  (CL-9), so a second one can be added, but its outage rules need writing first.
- **Other Claude sessions filing tasks.** Any session that talks with the owner could be given
  a Producer identity. In v1 only Conductor has one.
- **Phone notifications** when a question is raised (D-10, D-16).

## 15. Notes for other docs

For T16 unless another doc is named. None of these was changed by this task.

1. **Stories C-08 to C-11: who calls** is settled by section 3. C-08 criterion 2 says a note
   "counts as a heartbeat"; rule CL-6 renews the lease only on `attempt.heartbeat`. This design
   does not depend on it (crew keeps the lease), but the two should agree. Suggestion: any call
   by an attempt's actors that names the attempt renews its lease.
2. **Story C-13 criterion 3** has Ergon block the task after two nudges. It becomes: "given two
   nudges recorded and no heartbeat, when the dispatcher gives up, then the task is blocked with
   reason code `no_response` and the attempt ends" (9.2, CL-12).
3. **Story C-18 criterion 2** (a held worker's task is never listed as late) is not covered by
   the lease rules or the flags of the domain model: a held holder's attempt can go late and
   expire. Here crew renews it on the clock (L-5). Decided in W4-11c: section 15 of the domain
   model says a held holder's lease reads `live` until it runs out.
4. **Story C-07** says the brief has the label "output"; the field is `deliverable` (B-1). C-07
   criterion 3 (round trip) holds with the one exception in B-4.
5. **`02-domain-model.md` section 19** lacked STATUS `failed`, `approval` and `checkpoint` and the
   REASON line. Done: section 19 has them.
6. **A worker's APPROVAL is a question** with the options `approve` and `decline` (7.1). The
   domain model has no field that tells such a question from any other; the dashboard may want
   to show it differently (`07-dashboard-views.md`).
7. **`04-api.md` and `05-mcp.md`** need: the bundle in brief form (section 6), on both surfaces; more
   than one live credential for one actor (2.1); `event.list` after a `seq`, cheap enough to ask
   every few seconds, and safe against the out-of-order point in the domain model's section 20
   point 8; `attempt.list` by `claimed_by` and state (11.4); an outage that can be told from a
   refusal on every call; how long an idempotency key is remembered, stated, since J-3 leans on
   `external_ref` beyond it. `05-mcp.md`: a tool list cut to the caller's capabilities, so a
   worker's context holds only the consumer tools (stage 3).
8. **`01-architecture.md`:** after Ergon itself restarts, the first sweep should wait one
   heartbeat interval before it expires anything. Otherwise every lease that ran out during the
   restart flips its task to `ready` and back, and the status history shows failures that did
   not happen.
9. **`10-hosting-and-deploy.md`:** the "leases expiring" alert will fire each time the only
   consumer machine sleeps with open attempts. It needs a condition that tells that apart from
   agents dying, or a higher threshold.
10. **`07-dashboard-views.md`** section 7.2 fixes late at 10 minutes and assumes a heartbeat on a
    plain timer. Here crew sends one only on evidence of life (L-1 to L-3). The two fit as long
    as a running command counts as evidence; the stage 2 exit test in section 12 checks it, and
    20 minutes is today's working number if it fails.
11. **Observer open question 1** (answer on the board) is Q-CI-2 below, answered B. The relay
    path of 8.1 already works for it.
12. **New system stories** this doc gives rise to: the dispatcher reconciles before it pulls;
    a journalled write is replayed once and in order; a filing replayed after the key has
    expired is refused as a duplicate; the brief rendering is reversible (B-4); a forced stop
    reaches the holder within one heartbeat interval.

## 16. Owner questions (answered 2026-12-11)

Both were answered by the owner on 2026-12-11; this doc is written to the answers (section 8.1,
8.3; `decisions.md`, "Answered by the owner"). The options as they were put:

- **Q-CI-1 A tab that waits for your answer** (answered **B**). **A:** it waits
  for as long as it takes, as today; the answer always goes back to the worker that asked.
  **B (default, recommended):** it waits until its lane needs the tab, then the task is released
  and any worker of the lane resumes it later with the question and answer in its brief (8.3).
  **C:** it is released at once. B costs a re-read only when capacity is short.
- **Q-CI-2 Answering on the dashboard** (answered **B**; from `requirements/observer.md`, open question 1).
  **A:** answers go through Conductor only; the board shows what waits. **B (recommended):** you
  may also answer in the detail pane. The answer reaches the worker by the same path either way
  (8.1), so B adds a button and no second route.

## 17. Sources

| Source | Read |
|---|---|
| The dispatcher's own files in its home repository: the `conduct` skill, the `crew` script and its manifest, the worker protocol, the routing guide, the brief and result templates, the Conductor project plan | 2026-12-11 |
| `02-domain-model.md` (sections 3, 6, 10, 11, 13 to 16, 19, 20), `requirements/consumer.md`, `producer.md`, `observer.md`, `adr/ADR-001-stack.md` sections 3 and 4, `10-hosting-and-deploy.md` sections 3, 4 and 7 | 2026-12-11 |
| <https://code.claude.com/docs/en/cli-reference> (the `--mcp-config` flag) | 2026-12-11 |
| <https://code.claude.com/docs/en/mcp> (environment variables in an HTTP server's `url` and `headers`; the caveat on credential variables) | 2026-12-11 |

Not checked: nothing here was run. How long a Claude Code session can go without a hook event
during one long command is not stated on the pages read; rule L-2 and the stage 2 exit test
exist because of that.

## 18. Reporting scheduled runs

The contract for crew's scheduler, or any other, to show its runs in Ergon (`02-domain-model.md`
section 22). Nothing in crew does this yet.

- **SR-1 Its own identity.** One actor per scheduler with the capability `report` alone, and a
  credential with that one scope, made by the owner. It is never a dispatcher's or a worker's.
- **SR-2 One source per scheduler instance.** `source` names the machine's scheduler and never changes
  while its run ids go on. `run_id` is the scheduler's own id of the run.
- **SR-3 `seq` comes from the journal.** The scheduler writes the report to its own run log first, with
  a number that rises by run and survives a restart, and only then sends it. A clock is not a number.
- **SR-4 Send until answered.** Each report is `POST /runs` with the idempotency key
  `run:<source>:<run_id>:<seq>` (a hash of it past the 200 characters a key may have). No answer,
  429, 502, 503, 504 or 409 `idempotency_in_progress`: send the same again later, for as long as it
  takes. Any other 5xx: the same again, five times at most, then a fault. Any 200 or 201 is final,
  whatever its verdict. Any other 4xx is a fault at once, such as the 422 for a text with a NUL
  character. A fault is shown to the owner and that report is not sent again; the run's next one is. After an outage only the newest report of each run needs sending.
- **SR-5 A run never waits for Ergon.** A report that fails neither delays nor fails a run.
- **SR-6 Say that you live.** While a run is open the scheduler reports it again, with a new `seq`,
  at least every 15 minutes. With no run open, an old last report does not tell an idle scheduler
  from a dead one.
- **SR-7 Titles are read by people.** `title` and `outcome` are one line each: no secret, no path, no
  text of the brief or of the result.
- **SR-8 A run ends when its work does.** For `succeeded`, `ended_at` is when the result was recorded
  (crew's `done_at`), not when the tab closed, which can be hours later. For every other end it is
  the time of the `end` line. `observed_at` is the time of the `end` line in both.

| crew's run log | Report |
|---|---|
| `start` | `running` |
| `status` running | `running` |
| `status` done-awaiting-close | `running`, with the outcome "Finished, tab still open". Not an end: such a run can go back to blocked, and an end stays (RU-4) |
| `status` exited, blocked, question, approval, checkpoint, partial, failed, stalled, failed-to-start, or any other | `waiting`: the run is open and needs somebody |
| `end` done | `succeeded` |
| `end` closed | By the last `status` before it: `succeeded` after done-awaiting-close, `failed` after failed or failed-to-start, else `cancelled` |
| `end` gone | `lost` |
| any other event | none |

**The Today page's section** (`07-dashboard-views.md` 3.8) needs, besides these operations: `run.list` on
the surface U; the runs open now (`state=running,waiting`) and those that ended in the page's local
day, with the day's bounds in UTC as `ended_from` and `ended_before`; and the age of the last report
in words, or "no report yet". Runs stay out of the page's task counts (RU-1).
