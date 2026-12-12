# Consumer stories — Ergon

Persona: **Consumer**. Claude working a task. Today that means two roles, and both are covered here:
**Conductor**, which pulls the next task for a model lane and hands it to a worker, and the
**worker**, which reads the task, works it and reports back. Later there may be other agent kinds
(D-10). Which of the two calls Ergon for each step is for `08-conductor-integration.md` (T07) to
decide. These stories say what the Consumer needs, not which process asks.

Written by T03 (`ergon-stories-consumer`), 2026-12-11. The format, ids and INVEST rules are in
`README.md`. Integrated by T16 (2026-12-11): terms follow the enums and glossary of
`02-domain-model.md` (sections 5 and 21), and each "Docs:" line names `<doc number>#<section>`
(`02#4.2` is `02-domain-model.md` section 4.2). What T16 changed, and why, is in
`traceability.md`. Every owner question was answered on 2026-12-11; each story it touched cites
the answer.

## The loop these stories replace
Today Conductor runs the dispatch loop from files and a terminal multiplexer. It keeps tasks in a
local board file and writes a brief file for each task. It picks the first free worker tab for the
task's model (it may move sonnet work up to opus; it never moves work up to fable without the
owner), clears that tab and sends it a one-line pointer to the brief. The worker writes a result
file (STATUS done, partial, blocked or question). Conductor reads it and relays any question to the
owner, tagged with the tab. When the owner answers, Conductor sends the answer back to the same tab.
A tab that has been silent for 20 minutes counts as stale. Conductor probes it ("Are you there?"),
nudges it at most twice, and then marks the task blocked. Conductor itself decides the order of
dependent tasks. When the owner borrows a tab, Conductor leaves it alone. Every story below either
keeps one of these behaviours or replaces it with data in Ergon.

---

### C-01 · Pull the next ready task for my lane
As the Consumer, I want to ask for the next ready task for a model lane and get exactly one task,
or none, so that I can fill a free worker without searching the board.
Priority: must     Size: M
Depends on: none            Docs: 02#6, 02#14, 04#6.1, 05#7.4, 08#5

Acceptance criteria
1. Given ready tasks in lanes fable, opus and sonnet, when I ask for the next opus task, then I get
   the opus task that comes first by priority and then by ordinal, and it is now claimed by me.
2. Given two Consumers asking for the same lane at the same moment and one ready task, when both
   ask, then one gets the task and the other gets "none ready". The task is never claimed twice.
3. Given no ready task in the lane, when I ask, then I get a clear "none ready" answer, not an error.
4. Given a task in the built-in lane `any`, when any lane asks, then it is handed out like a task of that lane.
5. Given a lane name that does not exist, when I ask, then I get an error that names the valid lanes.
Not in this story: moving a task to another lane (C-12), dependencies (C-02).
INVEST: passes.

### C-02 · Never be handed a task that cannot start yet
As the Consumer, I want Ergon to hold back tasks whose dependencies are unfinished or whose
not-before time has not come, so that I no longer keep the order of dependent work in my head.
Priority: must     Size: M
Depends on: C-01            Docs: 02#7, 02#14

Acceptance criteria
1. Given task B depends on task A and A is not done, when I pull for B's lane, then B is not handed out.
2. Given A becomes done, when I pull next, then B can be handed out with no other step.
3. Given A is closed as `dropped` (with any resolution), when I pull, then B is not handed out, and B shows that its
   dependency ended without being done, so someone has to decide what happens to B.
4. Given a task whose not-before time is in the future, when I pull, then it is not handed out until that time.
5. Given a pull for a lane that has only waiting tasks, when I pull, then the answer says how many
   are waiting and on what, not just "none".
Not in this story: filing dependencies (Producer stories).
INVEST: passes.

### C-03 · Claim a task directly by id
As the Consumer, I want to claim a named task even if it is not next in order, so that Conductor
can carry out an owner's "do this one now" or dispatch a task to a chosen worker.
Priority: should     Size: S
Depends on: C-01            Docs: 02#14, 08#5

Acceptance criteria
1. Given a ready task, when I claim it by id, then it is claimed by me just as if it had been pulled.
2. Given a task already claimed by someone else, when I claim it, then I am refused, told who holds
   it and until when, and nothing changes.
3. Given a task that is not ready (blocked, waiting on a dependency, done), when I claim it, then I
   am refused with the reason.
INVEST: passes.

### C-04 · Hold a lease and keep it alive
As the Consumer, I want my claim to last for a lease that I renew by heartbeat, so that a worker
that dies frees its task by itself and live work is never taken away.
Priority: must     Size: M
Depends on: C-01            Docs: 02#10.1, 02#14, 08#9.1

Acceptance criteria
1. Given a claim, when I look at the task, then it shows the holder (the actor, its `worker_label` and `session_ref`),
   when it was claimed, the lease expiry and the last heartbeat.
2. Given a heartbeat before the lease expires, when it is sent, then the expiry moves forward and
   the heartbeat time is recorded.
3. Given no heartbeat until the lease expires, then the task shows the lease as expired, and it can
   be claimed again, with the attempt number one higher.
4. Given an expired lease that was claimed again by someone else, when the first holder sends a
   heartbeat or a result, then it is refused and told the task is no longer its own.
5. Given default settings, then the lease is 30 minutes and the expected heartbeat is every 5 minutes
   (settings `lease.seconds` and `lease.heartbeat_seconds`, provisional; a lane may set its own lease).
INVEST: passes.

### C-05 · Give a task back without finishing it
As the Consumer, I want to release a claim with a reason, so that a task I could not start (no free
worker, a failed dispatch, the owner took the tab) returns to the queue straight away.
Priority: must     Size: S
Depends on: C-04            Docs: 02#14

Acceptance criteria
1. Given my claim, when I release it with a reason, then the task is ready again, keeps its place
   in order, and the release and its reason are in the task's history.
2. Given a release with no reason, then it is refused.
3. Given a task I do not hold, when I try to release it, then I am refused and nothing changes.
INVEST: passes.

### C-06 · Read everything I need in one read
As the Consumer, I want one read that gives me the whole task with its context, so that a worker
with a cleared context can finish the task with nothing else to look up in Ergon.
Priority: must     Size: M
Depends on: none            Docs: 02#16.3, 04#8, 05#9.3

Acceptance criteria
1. Given a task, when I read its context, then I get in one answer: the work contract (goal,
   scope, allowed changes, verification, prohibited, data handling, known context, escalation), the
   owner's words verbatim, the description, tags, project and repo, comments in order,
   attachments listed with type and size, relations with each related task's title, status and last
   result summary, every question on the task with its options, recommendation and answer, and
   every earlier attempt's result.
2. Given an attachment larger than the size limit, when I read the context, then the attachment is
   listed with a way to fetch it, not inlined. The whole read keeps to a size budget the caller may raise
   up to a cap, and the answer says what was cut, in a fixed order (provisional: 64 KB default and
   200 KB cap over MCP; 256 KiB default and 2 MiB cap over the API).
3. Given a task that does not exist, when I read it, then I get "not found", not an empty task.
4. Given an owner edit after my last read, when I read again, then I see the edit and the task's new version.
INVEST: passes.

### C-07 · Get a brief in Conductor's format, with nothing lost
As the Consumer, I want a task rendered as a brief in the shape Conductor uses today (brief
template: goal, scope, allowed changes, verification, prohibited, data handling, known context,
output (the field `deliverable`), escalation), so that workers keep their current protocol while the queue moves into Ergon.
Priority: must     Size: S
Depends on: C-06            Docs: 02#19, 04#8, 08#6

Acceptance criteria
1. Given a task with every work-contract field set, when I render its brief, then each field
   appears under its usual label, word for word.
2. Given a task with an empty work-contract field, when I render the brief, then the label shows
   "none" and the render does not fail.
3. Given a brief rendered from a task and parsed back, then each field comes back identical (round trip), with
   the one exception of rule B-4 in `08-conductor-integration.md` (a line inside a field that looks
   like one of the labels).
Not in this story: the cut-over from brief files (08#12).
INVEST: passes.
Note: no operation renders a brief yet; fix item F-01 in `traceability.md` (the bundle in brief form).

### C-08 · Say that work has started and how it is going
As the Consumer, I want to mark a claimed task in progress and add notes as I go (`tried`, `decision`,
`learned`, `failed`, `worked`, `next`), so that the owner and the next worker can see where the work stands.
Priority: must     Size: S
Depends on: C-04            Docs: 02#8, 02#13.3, 08#3

Acceptance criteria
1. Given my claim, when I mark it in progress, then its status changes, the first-started time
   (`started_at`) is set once and never moved, and the change is an audit event with me as actor.
2. Given my claim, when I add a comment of any kind, then it is stored in order with me as author.
   It does not renew the lease: only a heartbeat does, and a heartbeat may carry a short progress
   note (CL-6).
3. Given a note of an unknown kind or an empty note, then it is refused.
4. Given a task I do not hold, when I add a progress note, then it is refused. (Comments by others
   are the Producer's and Observer's stories.)
INVEST: passes.

### C-09 · Hand in a result
As the Consumer, I want to write a result on my attempt, in the fields of Conductor's result
template, so that the outcome is stored on the task and the task moves to the right status.
Priority: must     Size: M
Depends on: C-04            Docs: 02#10.2, 02#13.3, 08#7

Acceptance criteria
1. Given my claim, when I hand in a result (outcome, summary, `changed`, commits,
   verification output, findings, `next`), then it is stored on this attempt and the
   claim ends.
2. Given outcome `done`, then the task becomes `done` with resolution `completed` and its done
   time set, or `in_review` when the task requires review (S-31). Given `partial`, `blocked` or
   `failed`, the task becomes `blocked` (reason `attempt_partial`, `attempt_blocked` or
   `attempt_failed`), leaves the queue and shows the recommended next step for a Producer.
3. Given a result with no outcome or no summary, then it is refused and the claim stays.
4. Given the same result sent twice because of a lost connection, then it is stored once (C-15).
5. Given a result in the result-file shape, including STATUS `failed`, `approval` or `checkpoint`
   and the REASON line, when it is parsed and handed in, then no field is lost (mapping: 08#7).
INVEST: passes.

### C-10 · Ask the owner a question and wait without losing the task
As the Consumer, I want to raise a question for the owner on my task, with the options and my
recommendation, so that the question reaches the owner and the task waits for the answer instead of
looking stuck.
Priority: must     Size: M
Depends on: C-04            Docs: 02#11, 08#8

Acceptance criteria
1. Given my claim, when I raise a question with its text, options and recommendation, then the task
   is in `needs_owner`, the question is stored as a question with its options and recommendation,
   my attempt is `waiting`, and the task is listed among those waiting for the owner.
2. Given a task in `needs_owner`, then its lease does not expire and it is not counted as stuck while
   it waits.
3. Given a question with no text, then it is refused.
4. Given two questions on one task, then both are listed and each is answered separately.
5. Given a worker asks for approval (STATUS approval), then it is a question with the options
   `approve` and `decline` (08#8).
INVEST: passes.

### C-11 · Pick up the owner's answer and carry on
As the Consumer, I want to see the owner's answer as soon as it is given and resume the task, so
that the answer reaches the worker that asked, or the next worker if that one has gone.
Priority: must     Size: M
Depends on: C-10            Docs: 02#11, 08#8

Acceptance criteria
1. Given an answered question, when I next read the task or send a heartbeat, then I am told that an
   answer arrived, and the answer is stored on the question, word for word.
2. Given the answer, when I resume, then the task is back in progress under the same claim, with a fresh lease.
3. Given the asking worker's claim was released while waiting (C-05), when the answer arrives, then
   the task is ready again, and the next Consumer's context (C-06) holds the question and answer.
4. Given an answer to a question that was already answered, then it is refused unless it is sent
   as a revision; a revision replaces the answer, the first stays in the history, and the holder is
   told (Q-6).
INVEST: passes.
Owner answer: Q-CI-1 = B, 2026-12-11 (criterion 3; `decisions.md`, 08#8.3).

### C-12 · Run a task in a different lane, inside the routing rules
As the Consumer, I want to move a task up a lane when its own lane is full or it proved too hard,
so that work keeps moving without breaking the rule that only the owner sends work up to fable.
Priority: should     Size: S
Depends on: C-01            Docs: 02#6, 08#4.3

Acceptance criteria
1. Given a sonnet task and a free opus worker, when I claim it for opus, then the claim records both
   the task's lane and the lane it ran in.
2. Given a guarded lane such as `fable`, when I try to move a task into it without the owner's
   consent, then I am refused (LN-3).
3. Given the move made by the owner, or relayed on the owner's behalf, then it is allowed and the
   event records the owner's consent.
Not in this story: which rules apply to which lanes, beyond the fable rule (Conductor's routing guide).
INVEST: passes.

### C-13 · See stuck claims as data
As the Consumer, I want to list claims whose heartbeat is late, and record each probe and nudge I
send, so that stuck handling is something I read from Ergon, not something I guess from a screen.
Priority: must     Size: M
Depends on: C-04            Docs: 02#14, 02#15, 07#7.2, 08#9.2

Acceptance criteria
1. Given claims with heartbeats of various ages, when I list late claims, then I get each claim
   whose lease state is `late` (no heartbeat for 10 minutes, setting `lease.late_after_seconds`,
   provisional; Conductor's own 20-minute tab rule is separate, 07#7.2), oldest first, with holder
   and age.
2. Given a late claim, when I record a probe or a nudge, then it is stored on the task with its time,
   and the count of nudges on this attempt is visible.
3. Given two nudges recorded on one attempt and no heartbeat since, when the dispatcher gives up,
   then the task is `blocked` with reason code `no_response` and the attempt ends. Giving up is
   the dispatcher's act, not Ergon's (CL-12).
4. Given a task waiting in `needs_owner`, then it never appears as late (C-10).
INVEST: passes.

### C-14 · Learn at once when the task changed under me
As the Consumer, I want my changes to a task's fields to carry the version I last read, and to be
told when the task has changed since then, so that an owner's break-glass edit or cancel is never silently overwritten.
Priority: must     Size: M
Depends on: C-06            Docs: 02#14, 04#5, 08#10

Acceptance criteria
1. Given I read version 7 and the owner then edits the task, when I change a field with version 7, then my
   change is refused with the current version and a list of the fields that changed.
2. Given the owner blocks with `force`, closes or drops a task I hold, when I next send a heartbeat or a note, then I
   am told to stop, and my claim ends.
3. Given my change with the current version, then it succeeds and the version goes up by one.
4. Given my attempt's own calls (heartbeat, comment, result), then they are guarded by the attempt,
   not by the version, and their answers carry notices of what others changed (CL-6).
INVEST: passes.

### C-15 · Retry safely after a lost connection
As the Consumer, I want to repeat any claim, note, question or result with the same idempotency key
and get the same outcome, so that a dropped connection never makes a double claim or a double result.
Priority: must     Size: S
Depends on: C-01, C-09      Docs: 04#4, 05#5.5, 08#11

Acceptance criteria
1. Given a claim sent twice with the same key, then one claim exists and both answers name the same task.
2. Given a result sent twice with the same key, then one result is stored and the second answer
   says it was a repeat.
3. Given the same key reused with a different body, then it is refused.
4. Given Ergon cannot be reached, when I call, then I get a failure I can tell apart from a refusal,
   so that I know to retry and not to change the task.
Not in this story: what Conductor does while Ergon is down (T07).
INVEST: passes.

### C-16 · Act under my own identity
As the Consumer, I want each Conductor and each worker to act under its own identity (an actor with its
agent kind; a worker's tab is its `worker_label`, its session its `session_ref`), so that the audit trail and the board show which agent did what.
Priority: must     Size: S
Depends on: none            Docs: 02#3, 04#3, 08#2.1

Acceptance criteria
1. Given a claim, note or result, then the audit event names the acting identity, not a shared account.
2. Given a worker tab that starts a new session, then its calls carry the new session reference, and
   the audit trail tells the two sessions apart.
3. Given an unknown or missing identity, then every write is refused.
Not in this story: how identities get credentials (S-02, S-03).
INVEST: passes.

### C-17 · See the queue for each lane
As the Consumer, I want a count of ready, waiting and claimed tasks for each lane, with the oldest
ready task's age, so that Conductor knows where to send capacity and what to tell the owner.
Priority: should     Size: S
Depends on: C-01, C-02      Docs: 02#16.3, 08#5

Acceptance criteria
1. Given tasks in several lanes and statuses, when I ask for the queue, then I get per lane: ready,
   waiting on dependencies or time, claimed, needs owner, and the age of the oldest ready task.
2. Given an empty lane, then it is listed with zeros, not left out.
3. Given 1,000 open tasks, then the answer comes back within 200 ms (provisional).
4. Given a lane whose ready tasks have several priorities, when I peek at it, then the next tasks
   come in pull order with their priority, so Conductor can tell whether the head is `urgent` or
   `high` work and scale the pool out only then, while routine work waits (elastic pool, RV-02;
   RF-06).
5. Given a lane name that does not exist, when I ask for its queue, then the call is refused as
   not found, naming the lane, and no other lane's counts are returned in its place.
INVEST: passes.

### C-18 · Pause handing work to a borrowed worker
As the Consumer, I want to mark a worker identity as held, with a reason, so that while the owner
uses that worker nothing is handed to it, probed or nudged.
Priority: could     Size: S
Depends on: C-13, C-16      Docs: 02#14, 05#7.5, 08#9.3

Acceptance criteria
1. Given a held worker, when a pull or claim is made on its behalf, then it is refused with the reason.
2. Given a held worker with an open attempt, then the dispatcher keeps that attempt's lease alive
   while the hold lasts, so it is not listed as late (C-13; 08#9.3).
3. Given the hold is released, then the worker can claim again, and the hold and release are both audited.
INVEST: passes. Note: T07 kept holds in Ergon (`actor.hold`, CI-12).

### C-19 · Record what an attempt cost
As the Consumer, I want to attach usage to an attempt (tokens, cost, active time
(wall time is derived), tool calls; each may be empty), so that the owner can compare lanes and spot expensive tasks.
Priority: could     Size: S
Depends on: C-09            Docs: 02#10.3

Acceptance criteria
1. Given a result, when I add usage, then it is stored on that attempt, and missing figures stay empty, not zero.
2. Given negative or non-numeric figures, then they are refused.
3. Given an attempt that already has usage, when I send it again with the same request key, then it
   is not added twice (C-15).
INVEST: passes.

---

## Not in v1
- Workers other than Claude Code (local models, other vendors). The identity has an agent kind so
  they can be added later; no story here (D-10).
- Notifying the owner's phone when a question is raised (D-10, D-16).
- Ergon starting, clearing or typing into worker tabs. That stays with Conductor's own tooling.
- Replacing project folders. A task links to its project (`project`), and the worker still
  reads the folder (D-10).

## Open questions
- For T01 (answered): `needs_owner` is a status, and it stops the lease clock (02#11, CL-7).
- For T07 (answered): the dispatcher (crew) makes the queue, clock and tab calls; workers keep the
  brief file, result file and signal line (08#3). The stories hold either way.
- **Answered by the owner, Q-CI-1 = B (2026-12-11):** when an answer arrives after the asking
  worker was given other work, any worker of the lane resumes the task. C-11 criterion 3 is
  written to it: the tab waits until its lane needs it, then the
  task is released and any worker of the lane resumes it with the question and answer in its context.
