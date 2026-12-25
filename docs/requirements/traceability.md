# Traceability — Ergon requirements

Written by T16 (2026-12-11). Every story in `producer.md`, `consumer.md`, `observer.md` and
`system.md`, the doc sections that specify it, and the build phase (left for T17). "Docs" uses
`<doc number>#<section>`: 10 = `10-hosting-and-deploy.md`, 01 = `01-architecture.md`, 02 = `02-domain-model.md`, 03 = `03-definition-of-done.md`, 04 = `04-api.md`, 05 = `05-mcp.md`, 06 = `06-realtime.md`, 07 = `07-dashboard-views.md`, 08 = `08-conductor-integration.md`, 09 = `09-repo-guard-rails.md`.

## 1. Stories to docs

**Phase 4 is done (2026-12-20).** See [the W4-17 review](../11-roadmap.md#53-phase-4-queue-and-dispatch)
for lease recovery (C-04, S-11), result hand-in (C-09) and the stage 1 exit test.
**Phase 7 is done (2026-12-25).** Its last story, S-18, is proven outside this repository: the
backups, the drill (the cluster's daily restore test, ERG-2063) and the alert belong to the cluster.
Section 8 lists the proof of each criterion (decision ERG-1975b).
Production has run in `pull` since 2026-12-20 (`11-roadmap.md` 5.6.1).

93 stories: 22 Producer, 19 Consumer, 20 Observer, 32 system. "Pending owner" gives the day the
owner answered the question a story waited on (section 5); none is open. "Phase" is the build phase in
which the story is done (`11-roadmap.md`, T17); "(from N)" means a part of it lands in phase N
(`11-roadmap.md` section 7).

| Story | Title | Priority | Size | Docs | Pending owner | Phase (T17) | Status |
|---|---|---|---|---|---|---|---|
| P-01 | File a task from the owner's words in one call | must | M | 02#4.2, 02#16.2, 04#6.1, 05#7.1, 08#4.1 |  | 2 | done |
| P-02 | Retry a filing without creating a duplicate | must | S | 04#4 (IK-1, IK-1a), 05#5.5, 08#11.2 |  | 2 | done |
| P-03 | Record where a task came from | must | S | 02#3, 02#4.2, 04#3.3 |  | 2 | done |
| P-04 | Find existing tasks before filing | must | M | 02#16.3, 04#7.6, 05#8 |  | 3 | done |
| P-05 | File several related tasks in one call | should | M | 02#16.2, 04#6.1, 05#7.1 |  | 3 | done |
| P-06 | Classify a task | must | S | 02#4.3, 02#5, 02#6 |  | 2 | done |
| P-07 | Set priority and place a task in the list | must | M | 02#13.5, 04#5 |  | 2 | done |
| P-08 | Estimate effort, impact, confidence and reversibility | should | S | 02#4.5 |  | 2 | done |
| P-09 | Write the work contract on a task | must | M | 02#4.7, 02#19, 08#6 |  | 3 (from 2) | done |
| P-10 | Add a note while the work is discussed | must | S | 02#8 |  | 2 | done |
| P-11 | Attach a file | must | M | 02#9, 01#8, 04#9, 05#10 | answered 2026-12-11 | 3 | done |
| P-12 | Link a task to things outside Ergon | must | S | 02#9 |  | 2 | done |
| P-13 | Update a task as details emerge, without overwriting someone else | must | M | 02#12, 04#5, 05#5.4 |  | 2 | done |
| P-14 | Relate tasks to each other | must | M | 02#7 |  | 2 | done |
| P-15 | Split a task into smaller ones | should | M | 02#13.6 |  | 3 | done |
| P-16 | Route a task to the right worker | must | S | 02#4.6, 02#6, 02#11, 08#4.3 |  | 2 | done |
| P-17 | Mark a task ready to be pulled | must | S | 02#13.2 | answered 2026-12-11 | 2 | done |
| P-18 | Close a task that will not be worked | must | S | 02#5, 02#13.3, 02#13.7 | answered 2026-12-11 | 4 (from 2) | done |
| P-19 | Record the owner's answer to a question | must | S | 02#11, 08#8 |  | 4 | done |
| P-20 | Confirm to the owner what was filed | must | S | 02#16.3, 05#8, 07#8, 01#10 |  | 2 | done |
| P-21 | Set when work may start and when it is due | could | S | 02#4.9, 02#14 |  | 2 | done |
| P-22 | Store a field Ergon has no name for | could | S | 02#4.10, 02#18 |  | 2 | done |
| C-01 | Pull the next ready task for my lane | must | M | 02#6, 02#14, 04#6.1, 05#7.4, 08#5 |  | 4 | done |
| C-02 | Never be handed a task that cannot start yet | must | M | 02#7, 02#14 |  | 4 | done |
| C-03 | Claim a task directly by id | should | S | 02#14, 08#5 |  | 4 | done |
| C-04 | Hold a lease and keep it alive | must | M | 02#10.1, 02#14, 08#9.1 |  | 4 | done |
| C-05 | Give a task back without finishing it | must | S | 02#14 |  | 4 | done |
| C-06 | Read everything I need in one read | must | M | 02#16.3, 04#8, 05#9.3 |  | 3 | done |
| C-07 | Get a brief in Conductor's format, with nothing lost | must | S | 02#19, 04#8, 08#6 |  | 3 | done |
| C-08 | Say that work has started and how it is going | must | S | 02#8, 02#13.3, 08#3 |  | 4 | done |
| C-09 | Hand in a result | must | M | 02#10.2, 02#13.3, 08#7 |  | 4 | done |
| C-10 | Ask the owner a question and wait without losing the task | must | M | 02#11, 08#8 |  | 4 | done |
| C-11 | Pick up the owner's answer and carry on | must | M | 02#11, 08#8 | answered 2026-12-11 | 4 | done |
| C-12 | Run a task in a different lane, inside the routing rules | should | S | 02#6, 08#4.3 |  | 4 | done |
| C-13 | See stuck claims as data | must | M | 02#14, 02#15, 07#7.2, 08#9.2 |  | 4 | done |
| C-14 | Learn at once when the task changed under me | must | M | 02#14, 04#5, 08#10 |  | 4 | done |
| C-15 | Retry safely after a lost connection | must | S | 04#4, 05#5.5, 08#11 |  | 4 | done |
| C-16 | Act under my own identity | must | S | 02#3, 04#3, 08#2.1 |  | 4 (from 2) | done |
| C-17 | See the queue for each lane | should | S | 02#16.3, 08#5 |  | 4 | done |
| C-18 | Pause handing work to a borrowed worker | could | S | 02#14, 05#7.5, 08#9.3 |  | 4 | done |
| C-19 | Record what an attempt cost | could | S | 02#10.3 |  | 4 | done |
| O-01 | See every task in a list | must | M | 07#3.1, 07#12 |  | 5 | done |
| O-02 | Filter and sort the list | must | M | 04#7.2, 07#3.1 |  | 5 | done |
| O-03 | Open any task in a detail pane | must | M | 07#5 |  | 5 | done |
| O-04 | Read a task's history | must | S | 02#12, 07#5 |  | 5 | done |
| O-05 | Read what each attempt was told and what it reported | must | S | 02#10, 07#5 |  | 5 | done |
| O-06 | Watch views change without reloading | must | M | 06#6, 06#7, 07#6 |  | 5 | done |
| O-07 | Watch work flow across a board | must | M | 07#3.2 |  | 5 | done |
| O-08 | Spot stuck work at a glance | must | M | 02#15, 06#4.3, 07#7 |  | 6 | done |
| O-09 | Spot slow work before it is stuck | should | S | 07#7.3, 07#7.4 |  | 6 | done |
| O-10 | See what is waiting on me | must | S | 02#11, 07#3.3, 07#5, 08#8 | answered 2026-12-11 | 5 | done |
| O-11 | See priority changes as they happen | should | S | 07#6 |  | 5 | done |
| O-12 | Save and reuse a view | should | M | 07#8 |  | 6 | done |
| O-13 | Tune what counts as slow and stuck | should | S | 07#3.6, 07#11 |  | 6 | done |
| O-14 | Comment on any task | must | S | 02#8, 07#5 | answered 2026-12-11 | 5 | done |
| O-15 | Edit a task when it needs a human | must | M | 02#13.3, 02#13.7, 07#9 | answered 2026-12-11 | 5 | done |
| O-16 | Reorder priorities by hand | should | M | 02#13.5, 07#9.3 |  | 5 | done |
| O-17 | Take a task back from the agent holding it | should | S | 02#14, 07#9.1 |  | 6 | done |
| O-18 | See who is working on what | should | S | 07#3.4 |  | 6 | done |
| O-19 | Link straight to a task or a view | should | S | 07#8 |  | 6 (from 5) | done |
| O-20 | Read the flow numbers | could | M | 07#3.5, 07#10 |  | 6 | done |
| S-01 | The README says what Ergon is by saying what the name means | must | S | 09#8 |  | 1 | done |
| S-21 | Nothing private in the public repo | must | S | 03#2, 09#4, 10#3 |  | 1 | done |
| S-24 | The repo refuses bad commits and keeps history linear | must | M | 09#2, 09#5, 09#9 | answered 2026-12-11 | 1 | done |
| S-29 | The core stays free of the framework | must | S | 01#5.3, 09#3 |  | 1 | done |
| S-02 | Issue, rotate and revoke tokens | must | M | 04#3.1, 05#4 |  | 2 | done |
| S-03 | Refuse every call without the identity and capability it needs | must | M | 02#3, 04#3.2, 05#4 |  | 2 | done |
| S-04 | The owner signs in to the dashboard | must | S | 04#3.4, 01#10 |  | 2 | done |
| S-05 | Every change is one audited event | must | M | 02#12, 01#7.4 |  | 2 | done |
| S-06 | Redact private content stored by mistake | should | S | 02#12, 10#8 |  | 3 | done |
| S-07 | One error format with stable codes | must | S | 04#10, 05#13, 02#16.4 |  | 2 | done |
| S-08 | Size, count and rate limits | must | S | 02#18, 04#11 |  | 3 (from 2) | done |
| S-09 | One contract, two surfaces, kept in step | must | M | 01#6, 04#12, 05#14, 05#16, 03#5 |  | 2 | done |
| S-10 | MCP shows each caller only its tools and keeps answers small | must | M | 05#4, 05#9 |  | 3 | done |
| S-11 | Expired leases end on their own, but not because Ergon restarted | must | S | 02#14, 01#3 |  | 4 | done |
| S-28 | A forced stop reaches the holder within one heartbeat interval | must | S | 02#14, 08#10 |  | 4 | done |
| S-12 | Read the events after a sequence number, with no gaps | must | S | 04#7.5, 01#7.4, 06#6.3 |  | 2 | done |
| S-13 | Realtime signals carry no content | must | S | 06#4 |  | 4 (from 2) | done |
| S-14 | Only the owner's session may listen | must | S | 06#5 |  | 2 | done |
| S-15 | Catch up after a gap or a reconnect | must | S | 06#6.3 |  | 5 | done |
| S-16 | Every page works with the socket off | must | S | 06#6.5, 06#8, 03#2 |  | 5 (from 1) | done |
| S-17 | Clock-driven markers refresh with no event | should | S | 06#6.4, 07#6 |  | 6 | done |
| S-18 | Back up continuously and prove a restore | must | M | 10#8, 01#8 |  | 7 (from 1) | done |
| S-19 | Logs, metrics and alerts for the service | must | M | 10#7, 01#12 |  | 4 (from 1) | done |
| S-20 | No secret or owner content in logs, fixtures or diffs | must | S | 03#2, 10#7, 04#3.1 |  | 4 (from 1) | done |
| S-22 | A deploy proves itself in a stability window, or rolls back | must | S | 10#9 |  | 5 (from 1) | done |
| S-23 | Only a signed release reaches the cluster | must | M | 10#6 |  | 1 | done |
| S-25 | The dispatcher reconciles before it pulls | must | S | 08#11.4 |  | 4 | done |
| S-26 | A journalled write is replayed once and in order | must | S | 08#11.2, 04#4 |  | 4 (from 3) | done |
| S-27 | A filing replayed after its key expired is refused as a duplicate | should | S | 08#11.2, 04#4, 02#4.1 |  | 4 | done |
| S-30 | Every view is accessible | must | M | 07#12, 03#2 |  | 5 | done |
| S-31 | Review handed-in work before it is done | should | S | 02#13.3, 02#16.2 |  | 4 | done |
| S-32 | Set up lanes, actors and tags | must | M | 02#3, 02#6, 08#2 |  | 2 | done |

## 2. Operations to stories

Every operation of `02#16` and the stories that need it.
An operation with no story is kept by its rule alone; T17 decides whether it ships in v1.

| Operation | Stories |
|---|---|
| `task.create` | P-01, P-03 |
| `task.create_batch` | P-05 |
| `task.update` | P-06, P-08, P-09, P-13, P-16, P-21, P-22, O-15 |
| `task.move` | P-07, O-16 |
| `task.tag` / `task.untag` | P-06 |
| `task.ready` | P-17 |
| `task.unready` | O-15; T-04 is tested by transition (W2-38, phase 2: `acceptance/t04_t20_t21_test.go`) |
| `task.block` | C-13, O-17; T-20 is tested by transition (W2-38, phase 2: `acceptance/t04_t20_t21_test.go`) |
| `task.unblock` | O-15; T-21 is tested by transition (W2-38, phase 2: `acceptance/t04_t20_t21_test.go`) |
| `task.decide_approval` | P-16, P-17, O-10 |
| `task.close` | P-15, O-15; T-23 is tested by transition (W2-24, phase 2: `acceptance/t23_t24_test.go`) |
| `task.drop` | P-18 |
| `task.reopen` | O-15; T-24 is tested by transition (W2-24, phase 2: `acceptance/t23_t24_test.go`) |
| `task.delete` / `task.restore` | O-15 (criterion 6) |
| `link.add` / `link.remove` | P-14, P-15 |
| `comment.add` | P-10, C-08, O-14 |
| `comment.edit` | O-14 (criterion 5; owner, observer question 2; FX-09) |
| `attachment.add` | P-12 |
| `attachment.upload` | P-11 |
| `attachment.update` / `attachment.remove` | P-11 (implied), S-06 |
| `question.ask` | C-10 |
| `question.answer` | P-19, C-11, O-10 |
| `question.withdraw` | (none; rule Q-7 only) |
| `queue.claim` | C-01, C-03, C-12 |
| `attempt.start` | C-08 |
| `attempt.heartbeat` | C-04, S-11 |
| `attempt.nudge` | C-13 |
| `attempt.release` | C-05, O-17 |
| `attempt.finish` | C-09 |
| `attempt.record_usage` | C-19 |
| `review.accept` / `review.request_changes` | S-31 |
| `actor.hold` / `actor.unhold` | C-18 |
| `lane.save` / `lane.archive` | S-32 |
| `tag.update` | S-32 |
| `actor.save` / `actor.disable` | S-32 |
| `setting.set` | O-13 |
| `admin.redact` | S-06 |
| `lease.sweep` | S-11 |
| `credential.issue` / `credential.list` / `credential.revoke` | S-02 |
| `task.get` | O-03, P-20 |
| `task.list` | O-01, O-02; P-06, P-07, P-16, P-18 filter by it (W2-23, phase 2) |
| `task.search` | P-04 |
| `task.bundle` | C-06, C-07 |
| `task.history` | O-04 |
| `queue.peek` | C-02, C-17 |
| `attempt.get` | O-05 |
| `attempt.list` | C-13, O-18 |
| `question.list` | O-10 |
| `comment.list` | O-03 |
| `attachment.list` / get / download | C-06, P-11 |
| `event.list` | S-12, S-15 |
| `flow.summary` | O-20 |
| `lane.list` | C-17, S-32 |
| `tag.list` | O-02 |
| `actor.list` | O-18 |
| `actor.me` | S-03 |
| `meta.describe` | S-08 |
| `system.health` | S-19, S-22 |
| `view.save` / `view.delete` / `view.set_default` / `view.move` | O-12, O-19 |
| `view.list` | O-12, O-19 |

## 3. INVEST and format check (T16, 2026-12-11)

Checked by script over the four files: every story has a priority, a size of S or M (no L), a
"Docs:" line and at least one numbered criterion, and every numbered criterion starts "Given".
Each story has an unhappy-path criterion, except C-17, O-04, O-07, O-18 and S-01 (found by the
T19 review, 2026-12-11; S-01 is the owner's reserved text). Per story: Producer and Consumer stories carry their
own INVEST line; Observer stories are covered by the file's INVEST section; system stories carry
their own. Terms were aligned with `02#5` and `02#21`: no "(seed)" name is left.

## 4. What T16 changed in the persona stories

| Story | Change | Source |
|---|---|---|
| all | "Docs:" lines filled; seed names replaced by the model's (`owner_words`, `lane`, `reasoning_effort`, `requires_approval`, `created_by`, resolutions, statuses, comment kinds) | 02#20, 02#5 |
| P-01 | Owner's words write-once for agents; the owner may change them, the old text kept | 02#4.2 |
| P-10, C-08, O-14 | Comment kinds are the model's seven; questions and answers are their own record | 02#8, 02#11 (CM-5) |
| P-16, C-12 | The fable rule is a guarded lane (LN-3); approval is `requires_approval` | 02#6, 02#11 |
| P-17 | A task needing approval goes to `needs_owner` when marked ready, not refused | AP-1 |
| P-18, O-17 | Override is `force`; "stop" is a block with force and goes to `blocked` | 02#20, 07#13 |
| P-19 | Depends on P-01, not P-10; answer stored on the question | 02#11 |
| C-04, C-13, O-08 | Late is `lease_state` `late` after 10 minutes; Conductor's 20-minute tab rule is separate | DV-01, 07#7.2 |
| C-06 | Size budget per surface (MCP 64 KB / 200 KB, API 256 KiB / 2 MiB) replaces 32 KB / 200 KB | 04#8, 05#9.3 |
| C-07 | Output is the field `deliverable`; round trip has the B-4 exception; no operation yet (F-01) | 08#6, 08#15 |
| C-08 | A comment no longer counts as a heartbeat (RQ-03) | CL-6, 08#15 point 1 |
| C-09 | Outcomes map to `done`/`in_review` or `blocked` with reason; STATUS failed, approval, checkpoint and REASON kept | T-15 to T-17, 08#7 |
| C-10, C-11 | Question entity; a second answer is a revision (Q-6), not kept beside the first | 02#20 points 1-2 |
| C-13 | Giving up after two nudges is the dispatcher's act, reason `no_response` | CL-12, 08#9.2 |
| C-14 | Version required on task-field changes; attempt calls guarded by the attempt, with notices | OP-5, CL-6, 04#5 |
| C-16 | A new session is a new `session_ref` on the same actor | 04#14 point 7 |
| C-18 | Held worker not late because the dispatcher keeps its lease | 08#9.3, 08#15 point 3 |
| O-09 | Slow is 2 × median of completed stays, bounded; stuck never adaptive | AG-2, AG-3 |
| O-10 | Waiting on me includes `in_review` | 02#15 `waiting_on_owner` |
| O-15 | Reason optional except release, block, close, drop and redact | E-4 |

## 5. Pending owner (all answered 2026-12-11)

The owner answered every question on 2026-12-11 (`owner-answers-2026-12-11.md`, recorded in
`decisions.md` under "Answered by the owner"). Each story now cites its answer; none is pending.

| Question | Stories | Default the stories used | Owner answer, and where it landed |
|---|---|---|---|
| PQ-1 Producer marks ready without owner review | P-17 | A: yes, unless approval is required | **A** (as written). P-17; 08#4.1 |
| PQ-2 Hard delete | P-18, O-15 | Never in v1 | **Never hard delete; soft delete is fine** (`deleted_at`, indexed on live rows). P-18; O-15 criterion 6; 02#4.9, 02#13.7, 02#16.2; 04, 05, 07#9.1, 01#7 |
| PQ-3 Attachment limit | P-11 | 25 MB | **25 MB is fine.** P-11 ("provisional" removed) |
| Q-CI-1 A tab that waits for an answer | C-11 | B: wait until the lane needs the tab | **B.** C-11; 08#8.3, 08#16 |
| Observer Q1 / Q-CI-2 Answer on the dashboard | O-10 | Board shows; Conductor relays | **B: the owner may also answer in the detail pane.** O-10 criterion 5; 07#3.3; 08#8.1 |
| Observer Q2 Editing comments | O-14 | Not in the story | **The owner edits their own comments, old text kept; no deletes.** O-14 criterion 5; 02#8 CM-3 |
| Observer Q3 Reason on every break-glass edit | O-15 | Optional except E-4's list | **Optional, prompted, not required.** O-15 criterion 5; 07#9.2 BG-1 |
| Q5 Merge approval | S-24 | A: no required approval | **A.** S-24; 09#2.2, 09#11 |

## 6. Fix items for other docs (not edited by T16; applied by task 20261212-07)

| Id | Doc, section | Change | From | Status |
|---|---|---|---|---|
| F-01 | 02#16.3, 04#8, 05#8 and 05#12 | `task.bundle` gains a brief form (Markdown in 08#6's shape) on both surfaces, plus a `brief` prompt; C-07 needs it | 05#19.1, 08#15.7 | Done: 02#16.3 (`format` brief), 04#6.1, 04#8.1, 05#7.4, 05#9.3, 05#12 (`brief` prompt), openapi (FX-02, FX-20 to FX-24) |
| F-02 | 02#12 rule E-8 | Add the beat: a heartbeat that moves a lease from late to live sends one signal with `seq` null; `task_id` and `task_version` are null for events about no task | 06#13.1 | Done: 02#12 E-8 (FX-10) |
| F-03 | 02#14, 02#17, 02#18 | Setting `attachments.max_total_bytes`; CL-8 gets the grace of one heartbeat interval after a start; CL-2 "neither waits" applies to choosing a task (commits take turns); I-8 reads "the first eligible task not being changed at that instant" | 01#14.3, 08#15.8 | Done: 02#14 CL-2, CL-8; 02#17 I-8; 02#18 `attachments.max_total_bytes` (FX-05) |
| F-04 | 02#5, 02#16, 04#6, 05#8 | Entity enum gains `view` and `credential`; the `view.*` operations (save, delete, list) join the catalogue and both surfaces | 07#13.2-3, 04#3.1 | Done: 02#5 entity enum; 02#16.2, 16.3 `credential.*`, `view.*`; 04#6, 04#12; 05#2, 05#7.5, 05#14; openapi (FX-03, FX-04, FX-12) |
| F-05 | 02#19 | Add STATUS `failed`, `approval`, `checkpoint` and the REASON line (08#7 holds the mapping) | 08#15.5 | Done: 02#19 (FX-11) |
| F-06 | 07#6 (DV-07), 07#12 | Clock-driven refresh is 30 s, as RT-09 (07 says 60 s); recommended 30 s | 01#14.6, 06#13.3 | Done: 07#6 LV-4, LV-5, LV-7; 07#11; 07#12 (30 s; FX-06) |
| F-07 | 10#7 | The "leases expiring" alert must not fire when the only consumer machine sleeps with open attempts | 08#15.9 | Done: 10#7 alert and why, 10#10 runbook (FX-30) |
| F-08 | 10#3, 10#7, 10#8 | Env table gains `SESSION_DRIVER`, `CACHE_STORE`, `SERVER_HOST`, `SERVER_PORT` (sessions are in the database only when set); attachment-bytes metric and alert; how long redacted or removed bytes stay in backups; Reverb ping 30 s, client events none, a queue-age alert for signal jobs | 01#14.2, 06#13.4 | Done: 10#1, 10#3 env and Reverb settings; 10#7 metrics and alerts; 10#8 retention; 10-deployment-record backups (FX-31 to FX-33) |
| F-09 | 09#3 | Add roles `transport` and `harness`; drop "pages import the generated API client" (AR-05, API-03); add the closure check of 01#5.3 | 01#14.1 | Done: 09#3 roles `transport`, `harness`, closure check, no generated API client; 09#4 D6, G8 |
| F-10 | 05#4 | The token guard is the one in `transport` that REST shares, not in the `mcp` package | 01#14.5 | Done: 05#4 |
| F-11 | 03#5 | TS-6 parity reads "the same change, event and refusal"; TS-4 runs on the plain side with its own pool; TS-12 shortens leases by setting; TS-6 lives in the harness | 05#19.2, 01#14.7 | Done: 03#5 TS-4, TS-6, TS-12; 03#2 DOD-S-12 (FX-35). TS-4's E2.4 run: `internal/store/postgres/e24_test.go` (W2-42) |
| F-12 | 04#7.5 | `event.list` is also read in-process by the dashboard for resync, limit 200 | 06#13.5 | Done: 04#7.5 |
| F-13 | 04#7, 05#8 (check) | Confirm `attempt.list` filters by `claimed_by` and lease state, as 08#11.4 needs | 08#15.7 | Done: 04#6.2, 05#8, openapi: `attempt.list` filters by `claimed_by` and `lease_state` (FX-25) |

## 7. Decisions (RQ-, also in `decisions.md`)

- **RQ-01** Story files stay split by persona; T16 merged by reconciling terms and conflicts, not by
  joining files, so ids and authorship stay readable.
- **RQ-02** Where a story and `02-domain-model.md` disagreed, the story was reworded to the model;
  where the model lacks something a story needs, it is a fix item here (section 6).
- **RQ-03** A comment does not renew the lease (CL-6 kept; 08#15 point 1's alternative not taken):
  crew keeps leases by heartbeat (08#9.1), so nothing depends on it.
- **RQ-04** Thirty-one system stories (S-02 to S-32) from docs 01 to 10 and DOD-S-18 to DOD-S-22;
  brief reversibility, saved views and flow definitions stay in persona stories.
- **RQ-05** Review (`in_review`) and instance set-up (lanes, actors, tags) had no story; added as
  S-31 and S-32. `question.withdraw` stays without a story; `comment.edit` is O-14 criterion 5
  since the owner's answer (FX-09).

## 8. Status, read by the story checks

The story checks of `11-roadmap.md` section 4.4 (`tools/stories`, run by `just stories` inside
`just check`) read this file and the four story files.

- **Story status** is the last column of section 1: empty (not started), `in work` or `done`. The
  task that starts a story marks it `in work` in its pull request; from then on every numbered
  criterion needs a test named with the story id and the criterion number (`C04_AC2`, DOD-S-7).
- **Outside proofs** are the last table: a criterion met by something outside this repository has a
  row with its proof and the decision that accepts it, in place of a test (ERG-1975b). The check
  reads that the row is whole; whether the proof holds is for the review of the pull request.
- **Phase status** is the table below: `open` or `done`. A phase may be marked `done` only when
  every story whose phase it is, is `done` (DOD-P-1).
- **Dependency exceptions** are the only stories allowed to depend on a story of a later phase
  (DOR-4). Each row names the decision that allows it. P-17 on P-09 is open (P2-d: P-17 needs only P-09 criterion 1, which phase 2 builds). PH-08's exception ended when
  S-28's dependency line was corrected to C-04, C-05.

Rule ids the checks report: TR-1 a story missing from section 1; TR-2 a row for an unknown story,
or a story twice; TR-3 a row with no phase; TR-4 a dependency on a later phase, or on an unknown
story; TR-5 an unknown status; TR-6 a phase marked done with a story not done; CT-1 a criterion of
a story in work or done with no test and no outside proof; CT-2 a test or an outside proof that names
a criterion that does not exist; CT-3 an outside proof without its one criterion, proof or decision.

| Phase | Status |
|---|---|
| 1 | done |
| 2 | done |
| 3 | done |
| 4 | done |
| 5 | done |
| 6 | done |
| 7 | done |

| Story | Depends on | Decision |
|---|---|---|
| P-17 | P-09 | P2-d |

| Criterion | Proof outside this repository | Decision |
|---|---|---|
| S18_AC1 | The cluster's PostgreSQL archives its changes continuously and takes a base backup daily at 03:00Z. The restore of 2026-12-25 05:15Z replayed changes up to its own start and took 117 s | ERG-1975b |
| S18_AC2 | The scheduled restore test of 2026-12-25, 05:15Z: tasks 2241, comments 2234 and events 12402, each equal in the live and the restored database | ERG-1975b |
| S18_AC3 | The deployment record's drill table: date, restore point, time taken and data gap of the runs of 2026-12-24 and 2026-12-25 | ERG-1975b |
| S18_AC4 | The cluster's alert on the age of the newest backup: critical over 26 hours, held for 30 minutes, and when the measurement itself is missing | ERG-1975b |
