# Product brief — Ergon

For the owner. Written 2026-12-12 from the finished doc set (task T18). About ten minutes to read.
Every claim names the doc that backs it, and every screen links to its wireframe. Nothing is built
yet: this is what you are asked to approve.

How to use it: open the [wireframes](wireframes/index.html) beside this page. They are clickable,
use made-up tasks, and run a small simulation so that the board moves while you watch.

## 1. In one paragraph

**Ergon is a small service that holds every task you and Claude agree on.** Claude files tasks
into it from your conversations, Claude pulls tasks out of it to work on them, and you watch all
of it on a live dashboard and step in when something needs a human. The name is Greek: *ergon*,
"the work", and Aristotle's word for a thing's proper function. Both meanings are used. Ergon
does four things with work: it holds it, hands it out, shows it moving and records it done. And
each task states its own function (a goal, and how to check the goal was met), so a task is done
when that work is verified, not when someone says so. The day it is live, "what is Claude doing
right now, and is anything stuck?" becomes a page you glance at instead of a question you ask.

## 2. Why build it

Today a task is a brief file that Conductor (the Claude session you talk to) writes by hand, and
a result file that a worker writes back. The task list, the order and the questions live in files
and in Conductor's head. "Stuck" is found by looking at a terminal tab. Nothing shows work in
motion, and "do this only after that" is something Conductor has to remember.

Ergon replaces that with one record per task, a queue that hands work out in order and respects
dependencies, and a history of every change: when, who, what and, where given, why
(`02-domain-model.md` section 12; `08-conductor-integration.md` section 1).

## 3. Who uses it: three scenes

| Name in the docs | Who | In one line |
|---|---|---|
| **Producer** | Claude in a conversation with you | Files tasks and adds to them |
| **Consumer** | Claude working a task | Pulls the next task, does it, reports |
| **Observer** | You | Watches, and steps in when needed |

### Scene 1: Claude filing

You tell Conductor about three things you want done.

1. Conductor searches Ergon first. One of the three is already covered by an open task, so it
   adds your new remark to that task and files only two.
2. It files each new task at once with **your words, verbatim**, before it writes anything else.
   Your words are never paraphrased away; they stay on the task for good.
3. It then fills in the work contract (goal, scope, what may change, how to verify, what is
   prohibited), picks a lane (a queue, one per model), and links the two tasks: the second
   depends on the first.
4. It marks both ready. Ergon will not hand out the second until the first is done, so Conductor
   no longer holds anything back in its head.
5. It tells you one line per task: key, title, lane, link. The next day you add a thought;
   Conductor records it on the task as a comment in your words.

Conductor may mark a task ready without showing it to you, unless you asked to see it first; then
the task waits for your approval (your answer PQ-1). In the wireframes, press **File a task** in
the cyan bar and watch it arrive in the [List](wireframes/index.html#list). Stories P-01 to P-22
(`requirements/producer.md`); flow in `08-conductor-integration.md` section 4.

### Scene 2: Claude working

A worker for the opus lane is free.

1. Conductor's script asks Ergon for the next task in that lane. Ergon gives it the top ready
   task whose dependencies are done, and a **lease**: a 30-minute hold that the worker's side
   renews every 5 minutes with a heartbeat (a short "still here" call).
2. With the claim comes the **bundle**: everything needed to do the task in one read. Your words,
   the contract, the parent tasks, results of the tasks it depended on, earlier attempts,
   questions with their answers, comments and attachments.
3. The worker works and reports: done, partial, blocked or failed, with what changed, what was
   verified and what should come next. If the contract names a verification, "done" must say what
   was run and what it showed.
4. If it needs you, it asks a question with options and a recommendation. The task moves to
   "needs owner" and the clock stops. You answer through Conductor or on the dashboard; either
   way the answer is stored on the task in your words.

Two of your decisions shape this scene. **Workers are generic.** Because each question, answer,
result and attachment is on the task, any worker can pick a task up from its Ergon record alone,
with nothing remembered in a terminal tab. A worker that waits for your answer keeps its place
only until its lane needs it; after that any worker of the lane resumes the task, with the
question and answer in front of it. **The pool is elastic.** Workers are not fixed tabs:
Conductor keeps a capped pool per model (for example 3 to 4 haiku, 3 to 4 sonnet, 2 to 3 opus,
1 fable), grows it only for priority tasks, and lets routine work queue. Lanes, claims and
priority are the parts of Ergon this rests on.

See it in the wireframes: [Workers](wireframes/index.html#workers) shows who holds what and how
each lease is doing, with each model's pool of slots against its cap; watch an extra slot open
when urgent work tops a full lane. [Waiting on me](wireframes/index.html#waiting) lists every
question, approval and review that waits for you, oldest first, and you can answer there. Stories C-01 to C-19 (`requirements/consumer.md`); rules in
`02-domain-model.md` section 14.

### Scene 3: you watching

1. You glance at the [Board](wireframes/index.html#board): one column per status, cards moving
   as work moves. A change shows within 2 seconds.
2. One card carries a **stuck** marker. Hover it: "no heartbeat for 14 min". In the wireframes
   this is task ERG-142: one worker starts silent, so the card turns stuck after 10 minutes of
   simulated time, its lease runs out, Ergon frees the task and another worker takes it.
3. You click the card. The detail pane opens over the board with all of that task: your words,
   the contract, the timeline of comments and questions, each attempt with its result, and the
   full history of changes.
4. You step in: add a comment, change the priority by dragging, stop the work, or take the task
   from its holder. This is **break-glass**: your edits are labelled as such in the history, the
   holder is told, and you are prompted for a reason (required only for the forceful actions).

The [Flow](wireframes/index.html#flow) view answers "how is it going overall": tasks finished per
day, how long tasks take, how much is in progress. [Settings](wireframes/index.html#settings)
holds the thresholds for "slow" and "stuck", so what counts as a problem is yours to tune. Stories
O-01 to O-20 (`requirements/observer.md`); screens in `07-dashboard-views.md`.

## 4. What a task holds

A task can be filed with a title and nothing else; every other field can be added later
(`02-domain-model.md` section 4). Grouped as the detail pane shows them:

| Group | What is in it |
|---|---|
| Header | Key (such as ERG-142), title, status, priority, lane, who holds it, markers |
| Your words | What you said, verbatim, then a description |
| Work contract | Goal, scope, allowed changes, verification, prohibited, data handling, known context, deliverable, escalation |
| Facts | Type, project, repository, tags, effort and impact estimates, due date and other times, custom fields |
| Relations | Parent and children; links such as "depends on" and "duplicate of" |
| Timeline | Comments and questions together, by time |
| Attempts | Each try at the task: who, when, the outcome, the result, the usage |
| History | Every change: when, who, what changed from what to what, and why |
| Attachments | Files up to 25 MB each, and pointers to things kept elsewhere |

Nothing is ever hard-deleted. A closed task can be hidden (soft delete) and restored. The one
exception is redaction, for private content filed by mistake.

## 5. How a task moves

```mermaid
flowchart LR
  inbox --> ready --> claimed --> in_progress --> done
  in_progress --> in_review --> done
  in_progress <--> needs_owner
  in_progress --> blocked --> ready
```

| Status | Meaning | Who moves it on |
|---|---|---|
| inbox | Filed, not yet ready to work | Claude filing (or you) |
| ready | In the queue. Needs a title, a goal and a lane, no open blocking question, and your approval if it was asked for | A worker's claim |
| claimed | A worker holds it under a lease | The worker starting |
| in progress | Being worked, heartbeats arriving | The worker's result, or a question |
| needs owner | Waits for your answer or approval. The lease clock is stopped | You |
| in review | Finished, and a review was required | You, or Claude filing |
| blocked | Stopped: a failed or partial result, or three leases that ran out | Claude filing (or you) |
| done, dropped | Closed. Either can be reopened | |

If a worker goes quiet, nobody has to notice: the card is marked stuck at 10 minutes, the lease
ends at 30, and the task returns to the queue. After three such failures it goes to blocked, so a
task that keeps killing its workers is not handed out for ever (`02-domain-model.md` sections 13
and 14).

## 6. The screens

| Screen | What it is for | Wireframe |
|---|---|---|
| List | Every task as a row; filter, sort, search, reorder | [List](wireframes/index.html#list) |
| Board | Work moving through the statuses (kanban); drag to reorder or step in | [Board](wireframes/index.html#board) |
| Detail pane | All of one task, over whichever view you are on | click any row or card |
| Waiting on me | Every question, approval and review that waits for you | [Waiting on me](wireframes/index.html#waiting) |
| Workers | Who holds what; lanes with work that nobody is pulling | [Workers](wireframes/index.html#workers) |
| Flow | Throughput, cycle time, work in progress, for a period | [Flow](wireframes/index.html#flow) |
| Settings | Slow and stuck thresholds, lanes, tags | [Settings](wireframes/index.html#settings) |

**"Live" means** a change shows within 2 seconds with no reload. If the live connection drops,
the page says so and keeps refreshing every 30 seconds, and on reconnect it catches up on what it
missed. Every page works with the live connection off (`06-realtime.md`; `07-dashboard-views.md`
section 6).

**What you can change:** anything Claude can, plus the owner-only actions: answer a question,
approve or decline, accept a review, hold a worker, change settings, hide or redact. You can save
any filtered view under a name and make it your landing page.

## 7. How Claude reaches it

Two doors onto the same operations: a REST API (for scripts) and an MCP server (tools that Claude
calls directly). An operation exists on both or the build fails, so they cannot drift apart
(`04-api.md`, `05-mcp.md`).

| Claude wants to | Operations |
|---|---|
| File and shape work | create (one or a batch), update, tag, link, move in the order, mark ready |
| Add to a task | comment, attach a file or a pointer |
| Find things | search, list, read one task, read the bundle |
| Take work | claim the next task in a lane, start, heartbeat, release |
| Hand work back | finish with a result, ask a question, record usage |
| Close the loop | answer on your behalf in your words, accept a review, close, drop, reopen |

Each agent acts under its own identity and token, so the history always says who did what. A few
owner-only actions (delete, redact, settings) are deliberately not available as MCP tools.

## 8. How it is built and kept honest

- **Stack.** A Go back end. Laravel Go with Inertia is the web shell (pages, sign-in, live
  updates); the task core, the API and the MCP server are plain Go that does not depend on it, so
  a breaking release of the young framework cannot reach the part Claude relies on. React and
  Tailwind in the browser. PostgreSQL for storage (`01-architecture.md`).
- **A public, open-source repository** on GitHub, MIT licence. Nothing private goes into it, and
  a scan enforces that on every change.
- **Guard rails before features.** The first build phase is only the repository, its checks, the
  release automation and a deployed skeleton. Every check is shown to refuse a bad change before
  it is trusted (`09-repo-guard-rails.md`).
- **Your four asks.** Conventional Commits are enforced locally and in CI. History is linear
  (squash only). Version numbers, tags and the changelog come from the commit messages; nobody
  types a version. OpenSSF Scorecard runs on a schedule with a floor that may only rise.
- **Merging.** By your answer Q5, an agent merges its own change when every required check is
  green; you observe and break glass. Scorecard's review check therefore scores low, and the
  README says why.
- **The README leads with the name** and what it means, and the meaning does real work in the
  design (requirement S-01).
- **Definition of done.** 93 user stories, each with testable acceptance criteria, each tied to a
  doc section and a build phase (`requirements/`, `03-definition-of-done.md`).

## 9. Where it runs

One program in one container image, run as four processes (database migration, web, background
worker, live-update server) on a Kubernetes cluster on your private network, with PostgreSQL
beside it. In v1 only devices on that network can reach it. Backups are continuous; every
day the cluster restores the newest one to scratch storage and compares its counts with
production, with provisional targets of at most 5 minutes of data lost and 1 hour to restore.
Only a signed release reaches the cluster, and a new release is rolled back if it is not stable
(`10-hosting-and-deploy.md`).

If Ergon is down, work does not stop: Conductor falls back to its files, keeps a journal, and
replays it when Ergon returns (`08-conductor-integration.md` section 11).

## 10. What v1 is not

| Left out of v1 | What would make it worth adding |
|---|---|
| Reach from outside your network (a phone, claude.ai) | You want to file or check tasks away from home. Needs a public route and stronger sign-in |
| Phone notifications | Questions wait too long because you did not see them |
| More than one human user | Someone else needs to watch or file |
| Workers other than Claude Code (local models, other vendors) | You start using one. The task record already names an agent kind, so nothing has to be reshaped |
| Workers calling Ergon themselves | Measured after v1: it must not cost too much of a worker's context. Until then Conductor's script calls Ergon for them |
| Scheduled jobs as tasks | The scheduler's own log stops being enough |
| Importing the existing roadmap and lab lists | You want one list for everything |
| Replacing project folders | Not planned: a task links to its project folder |
| Time tracking | Not planned: time in each status is computed from the history |

## 11. The road

| # | Phase | What exists at its exit | Your part |
|---|---|---|---|
| 0 | Docs | The doc set, reviewed | **Approve the docs and the roadmap, including the two choices below** |
| 1 | Foundations | Public repository with every guard rail proven, automated releases, a skeleton running on the cluster, the framework risk check passed | Create the repository and its release credentials; run the secrets script once; allow the deploy step to update one file. A failed risk check comes back to you |
| 2 | Task core | The task record, its history, statuses, identities and tokens, over REST and MCP together | |
| 3 | Filing | Search, batches, files, the bundle. Conductor files real tasks in Ergon; files still dispatch them | |
| 4 | Queue and dispatch | Claim, lease, heartbeat, results, questions, review; outage journal; alerts live. Then Ergon starts handing out real work, one lane first | You are told the day of the switch |
| 5 | Dashboard | List, Board, detail pane, Waiting on me, live updates, break-glass edits | |
| 6 | Flow | Stuck and slow markers, Workers, Flow numbers, saved views, thresholds | |
| 7 | v1 | The new way of working has held for 50 tasks; the daily restore test on record; version 1.0.0 | **The yes for 1.0.0** |

Each phase has an exit test that is fixed now and cannot be softened later without a recorded
decision (`11-roadmap.md` sections 3 to 6). Every phase ends in a release that runs on the
cluster.

## 12. Open decisions: two, both at approval

No question is open in `decisions.md`. Approving the roadmap confirms two choices that the
roadmap task made and that differ from the first draft of the plan.

**PH-05: build the MCP tools together with the REST API, from phase 2.**
The draft built REST in phase 2 and MCP in phase 3. The roadmap builds every operation on both in
the same change. Why: your design says the two must always match, and the definition of done
checks that per story; REST first would mean a whole phase that is "done" with an exception. What
it costs: phase 2 is larger. If you say no: MCP moves back to phase 3 and phase 2 gets a written
exception.

**PH-06: Ergon starts running real work after phase 4, not at the very end.**
The draft made Ergon the source of truth only in phase 7, after the dashboard. The roadmap
switches Conductor to pulling work from Ergon as soon as the queue passes its tests (end of phase
4), one lane first, the others once that lane has finished 10 tasks cleanly. Why: the queue is the
riskiest part and should meet real work early, and the proving period then runs while
phases 5 and 6 are built instead of after them. What it means for you: for phases 5 and 6 real
work flows through Ergon before the full dashboard exists; you watch through Conductor as you do
today, and the brief and result files stay as copies and as the fallback. The way back is one
switch. If you say no: the switch moves to the start of phase 7 and nothing else in the roadmap
changes.
