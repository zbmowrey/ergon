# Roadmap: build phases — Ergon

Doc 11 of the Ergon doc set (task T17, 2026-12-11). It fixes the build phases, the exit test of
each, the phase of every story, and the task cut of phase 1. It moves into the public repo's
`docs/` in build phase 1 (D-02), so it holds nothing private (D-19).

**Nothing here starts until the owner has approved the doc set and this roadmap (D-00).**

## 0. How to read this doc

- Ids: `E<phase>.<n>` is a line of a phase's exit test. `G1`, `G2` are the cut-over gates.
  `W1-nn` is a phase 1 task. `M1`…`M5` are the measures of roadmap item R-84. `PH-nn` is a
  decision made here (section 13, also in `decisions.md`). Ids are never reused.
- Doc references use `<doc number>#<section>`, as in `requirements/traceability.md`.
- Story ids: P Producer, C Consumer, O Observer, S system. The phase of each story is in
  `requirements/traceability.md` section 1; section 7 here groups them.
- An exit test is fixed now. Changing one needs a decision in `decisions.md` with its reason,
  made before the phase's work is judged against it (DOD-P-2).

## 1. The phases at a glance

| # | Phase | What exists at its exit | Stories | Gate after it |
|---|---|---|---|---|
| 0 | Docs | The doc set, reviewed, and the owner's approval | none | Build may start |
| 1 | Foundations | A public repo with every guard rail proven to bite, automated releases, a signed image running on a cluster, and a walking skeleton that has passed the framework risk check | 5 | |
| 2 | Task core on both surfaces | The task record with its audit events, state machine, identities and tokens, reachable over REST and MCP in step | 24 | |
| 3 | Filing | Everything the Producer needs: search, batches, files, the context bundle and the brief. The dispatcher files real tasks in Ergon | 10 | **G1**: cut-over stage 1 (register) |
| 4 | Queue and dispatch | Claim, lease, heartbeat, results, questions, review; the dispatcher's pull loop, outage journal and reconcile; continuous backups and alerts live | 29 | **G2**: cut-over stage 2 (pull), one lane first |
| 5 | Dashboard | List, board, detail pane, waiting-on-me, live updates, break-glass edits, accessible | 16 | |
| 6 | Flow observability | Stuck and slow markers, workers view, flow numbers, saved views, thresholds | 9 | |
| 7 | v1 | Stage 2 has held under real work; hardening is on record; `1.0.0` is tagged | none | Stage 3 (direct) by its own measurement, after v1 |

The order is the draft's (`../plan.md` section 7) with two changes, both decided here and both for
the owner to confirm with the roadmap: MCP is built with REST from phase 2 (PH-05), and Ergon
becomes the source of truth for work in motion after phase 4, not in phase 7 (PH-06).

**Fast track (2026-12-15, FT-a):** phase 3's tail, phase 4 and phase 5's core (the dashboard) now
run side by side, and several rules below are lightened; see section 5.4.1.

## 2. Rules for every phase

1. **Standing exit conditions.** Every phase from 1 on must also meet DOD-P-1 to DOD-P-9
   (03#3): its stories are done, the full CI run with the scheduled jobs is green on the last
   commit, floors were ratcheted, every gate added was seen to refuse something, the phase is
   released and the cluster runs that release, Observer stories were looked at once on the
   running build, and the roadmap, the traceability table and the handoff say so. The exit
   tests below add to these and never replace them.
2. **A story has one phase: the one in which its last criterion can hold (PH-02).** Some stories
   are started earlier because a part of them is needed earlier; section 7 lists each with what
   lands when. A story is not counted done before its phase.
3. **Dependencies run forward.** No story is in an earlier phase than a story it depends on
   (DOR-4). The one exception is S-28 (PH-08).
4. **From phase 2, an operation lands on REST and on MCP in the same change (PH-05).** The
   parity suite (TS-6) fails a change that adds it to one surface only.
5. **Tasks are cut at the start of a phase, not before (PH-13).** The first task of phases 2 to 7
   cuts that phase's stories into tasks that meet the definition of ready (03#1), using what the
   phase before it learned. Phase 1 is cut now (section 4.5) because nothing has to be learned
   first.
6. **Provisional numbers are settled by the phase that can measure them (section 9).** A number
   is changed by a decision, and a floor only moves toward its target (G10).
7. **Every phase exit is at least one release.** A phase's last release is a minor version
   while Ergon is 0.x; nobody types a version (DOD-R-1).
8. **Work on the dispatcher's side** (Conductor's skill, crew, the worker protocol: 08#13) is
   part of phases 3, 4 and 7 but lives in the dispatcher's home repository and follows that
   repository's gates. Ergon's definition of done applies to Ergon's repository (PH-15).

## 3. Phase 0: docs

**Scope.** The doc set of `../plan.md` section 4, the review (T19), the product brief (T18).

**Exit test E0** (fixed 2026-12-11):

- **E0.1** Every doc in `README.md`'s table is written, and the review (T19) has no finding left
  open: each is fixed or recorded as a decision.
- **E0.2** Every line of the owner's request has a doc, a story and a phase (measure M1).
- **E0.3** Every story id in the four story files appears exactly once in the traceability table
  with a phase from 1 to 6, and no dependency points to a later phase, S-28 excepted. Checked by
  script; phase 1 turns the script into a gate (DOR-3).
- **E0.4** Fix items F-01 to F-13 are applied (traceability section 6 records each), and the
  notes in section 14 here are applied to their docs or each has a decision saying which phase
  applies it.
- **E0.5** The owner approves the doc set and this roadmap, including PH-05 and PH-06.

## 4. Phase 1: foundations

Rails before feature code (D-12). The repo, its controls, CI, release automation, the route to a
cluster, and a walking skeleton. **No story about tasks is built in this phase.**

### 4.1 What ships

- The public repository in the day-one state of 09#6, wired in the order of 09#9.
- Every control of 09#4 in one of the standard's four states, and each gated one proven to bite.
- Releases made only by the release workflow: tag, changelog, image, SBOM, signature, provenance.
- The route from a release to a private-network cluster: the pin poller of 10#6 (D-33), the
  deploy smoke (TS-15), the stability window and the rollback (10#9).
- The walking skeleton (4.2), deployed as four processes from one image (10#1).
- The three custom checks the definition of done names (4.4).
- Stories: **S-01** (README), **S-21** (nothing private), **S-23** (only a signed release reaches
  the cluster), **S-24** (commit format, linear history, releases from commits, Scorecard floor),
  **S-29** (the core stays free of the framework). Started here and finished later: S-16, S-18,
  S-19, S-20, S-22 (section 7).

### 4.2 The walking skeleton (PH-03, PH-04)

The skeleton is the thinnest thing that makes every risk check in 4.3 runnable. It is a
**probe**, not a slice of a story: it implements no acceptance criterion, holds no task table,
and everything named `probe` is deleted by the first task of phase 2.

- The scaffold with the package layout and role map of 01#4, the roles empty except as below.
- One probe operation pair in the core: a write that stores one row holding each column type
  Ergon will use (01#13 B6), optionally with a streamed file, and publishes one signal; and a read.
  It runs through the operation pipeline's order (01#6), the unit-of-work bridge, the PostgreSQL
  store and the in-memory store, both under the store contract suite.
- The write and the read mounted on REST under `/api/v1` and as one MCP tool at `/mcp`, behind
  a bearer check in `transport` (one value from the environment; real tokens are S-02 in phase 2),
  with `transport`'s own size limits.
- The signal adapter, the queued broadcast, the socket server, and **one page behind the
  framework's sign-in** with one live prop.
- The two ticks of 01#3, registered where they will run, each with a working query.
- The health route, JSON logs and the metrics listener.

**The page stays after phase 1 (PH-04).** From phase 2 its live prop is the number of tasks, so
it carries no task content. It is the standing proof that realtime still works (check A2) and it
stands in for "the Observer's list" in the deploy smoke (TS-15), the stability window (DOD-R-8)
and S-22 until O-01's list replaces it in phase 5.

### 4.3 The framework risk check, with fallbacks

The checks are fixed in 01#13 (Parts A and B) and 06#11 (R1 to R5); this table only places them
and repeats who decides. Each result is a recorded run (D-25).

| Check | In short | Task | If it fails |
|---|---|---|---|
| A1 | The pinned framework version builds reproducibly in CI | W1-06 | **Owner** (D-21) |
| A2 | The socket server runs from the same image; a live prop updates after a change made over REST; reconnect and refetch after its restart | W1-09, W1-17 | **Owner**, with 06#9's options |
| A3 | `/mcp` on a bare route answers `initialize` and one tool call, stateless, behind a bearer; also through the TLS proxy (05#3) | W1-08, W1-17 | **Owner** |
| A4 | A package with no framework import runs a query inside the shell's transaction, and the test rollback undoes it | W1-07 | **Owner** |
| A5 | The import rule fails the build when the core imports the framework | W1-06 | **Owner** |
| B1 | A handler on a bare route reaches the services built at start | W1-08 | A holder that `services.New` fills |
| B2 | One wildcard route passes every method and path to the plain handler untouched | W1-08 | Register each route from the catalogue; then a second listener in the same binary |
| B3 | With the framework's limits lifted, `transport`'s limits hold and a 25 MB file goes in and out with flat memory | W1-08 | The second listener; then lower the file limit to what holds |
| B4 | The lease-sweep tick runs in the server only, housekeeping in the worker only, each by name in a test; the sweep waits out its grace | W1-09 | A long-running command as one more container |
| B5 | The unit-of-work bridge: a retry after a deadlock re-runs the operation; the signal is published once, after the outermost commit | W1-07 | Publish from the framework's after-commit hook in the bridge |
| B6 | Generated SQL code runs on the framework's handle with Ergon's column types | W1-07 | Hand-written queries for the types that fail |
| B7 | The module path can be the repository's path | W1-06 | Keep the scaffold's module name |
| B8 | The upgrade drill: a framework bump changes no file under `internal/` | when a release exists (PH-09) | None: the seam is leaking; fix it in the shell or the bridge |
| B9 | Every route is reached by the instance's name through the TLS proxy; requests by address get the documented 400; health is exempt | W1-17 | A deployment matter (10#4) |
| R1 | Commit to fresh props within 2 s at the 95th percentile on the LAN | W1-17 | Shorten the queue's polling interval; then publish at once after the commit |
| R2 | A prop bound to one task's channel reloads only for that task | W1-09 | Bind to the instance channel and filter in the client |
| R3 | The client can read connection state and reload all live props on demand | W1-09 | A small client store beside live props |
| R4 | The worker drops a signal job older than 60 s and does not retry a failed publish | W1-09 | Check the job's age in the handler |
| R5 | The socket stays open past the proxy's idle timeout with the 30 s ping | W1-17 | Lower the ping; set the proxy's timeout on that route |

**Rule.** A failed A item stops the phase and returns the question to the owner; phase 2 does not
start. A failed B or R item is handled by its fallback and recorded as a decision; it returns to
the owner only if the fallback also fails or would put framework code under `internal/` (01#13).

### 4.4 The custom checks (03, "script")

| Check | For | What it does | Canary (4.5: W1-10, W1-01) |
|---|---|---|---|
| Story-id traceability | DOR-3, DOD-P-1 | Reads the four story files and the traceability table: every story id appears once with a phase; no dependency in a later phase except the listed exception; a phase is "done" only when each of its stories is marked done | A story removed from the table; a story with no phase |
| Criterion-to-test match | DOD-S-7 | Lists the numbered criteria of every story marked done or in work, and fails when a criterion has neither a test named with its story id and number (`C04_AC2`) nor a row in the table of outside proofs (ERG-1975b) | A done story with one criterion untested |
| Private-string scan | DOD-S-22, S-21, D-19 | Scans the change (and, on schedule, the tree and history) for entries of a private list that is kept outside the repo and supplied at run time; a finding names file and line, never the value; "could not read the list" is a failure, not a pass | A planted private hostname |

Two more scripts come with the deploy route, in W1-15: "the running image is the released one,
read from the cluster" (DOD-P-6) and the stability window (DOD-R-8).

### 4.5 Phase 1 cut into tasks

One worker session each. "Lane" is a proposal for the dispatcher's routing guide. Every task's
brief names the DOD and TS ids in its "Done when", and every task that adds a gate ends by
running that gate's canaries (09#10) and linking the refused runs.

| Task | Lane | After | Goal | Done when |
|---|---|---|---|---|
| **W1-00** | owner | E0 | Outward acts (09#9 step 0): create the public repo or approve its creation; confirm MFA; create the GitHub App for release automation; enable private vulnerability reporting, secret scanning with push protection and Dependabot alerts | The repo exists, empty; the App's credentials are stored as repo secrets |
| **W1-01** | opus | W1-00 | The private list (kept outside the repo) and the private-string scan as a local command; scrub the public docs with it | The scan fails on a planted private hostname and names file and line only (S-21.1 to S-21.3); the doc set passes |
| **W1-02** | opus | W1-01 | The bootstrap commit of 09#9 step 1: licence, README draft to the S-01 spec (09#8), security policy, contributing guide, the entry point (`check`, `doctor`), hooks, commit lint, and the scrubbed `docs/` (D-02) | The one direct push to the empty `main`; scan clean over every file |
| **W1-03** | opus | W1-02 | Rulesets and repo settings from committed JSON (09#9 step 2), per Q5 = A: no required approval, squash only | Canaries G3-direct-push, G3-force-push, G3-merge-commit refused |
| **W1-04** | opus | W1-03 | `ci.yml` with `check` and `commit-format`; both required (step 3) | Canaries G1-bad-title, G1-hook, G1-edited, G4-red-check, G4-stale |
| **W1-05** | opus | W1-04 | The `security` job (secrets, dependency audit, licences, the private-string scan in CI), CodeQL, Scorecard, Dependabot (step 4) | Canaries E3-secret, E4-vuln, E5-gpl, E6-unpinned, D19-private; a scanner that cannot run fails as "scan failed" |
| **W1-06** | opus | W1-04 | The framework scaffold at the pinned version, the role map of 01#4 with its three checks, the front-end dependency rules (step 5); confirm what the front-end checker runs (09#11) | A1, A5, B7; canary D1-core-imports-framework names the rule (S-29.1, S-29.3) |
| **W1-07** | opus | W1-06 | Skeleton, core side: the probe operation through the pipeline's order, the ports (clock, ids, store, signals, unit of work), the PostgreSQL store with generated SQL, the in-memory store, the store contract suite | A4, B5, B6; TS-1 and TS-3 run on the probe |
| **W1-08** | opus | W1-07 | Skeleton, surfaces: the REST mount and the MCP mount on bare routes, the bearer check and the limits in `transport`, a 25 MB file in and out | A3 (in process), B1, B2, B3 |
| **W1-09** | opus | W1-07 | Skeleton, realtime and clock: the signal adapter, the queued broadcast, the signed-in page with one live prop, the two ticks | A2 (locally), R2, R3, R4, B4; the page's tests run with no socket server (starts S-16) |
| **W1-10** | opus | W1-07 | The test frame: strict runners, coverage and diff-coverage floors, isolation, test lint (03#6); the black-box acceptance package and the harness with their import rules; the scheduled mutation and fuzz jobs; the two story checks of 4.4 | A removed assertion shows as a surviving mutant; coverage under the floor fails; canaries of both story checks fail as expected (03#7) |
| **W1-11** | opus | W1-06 | Dockerfile and the `image` job; required (step 6) | The image builds from pinned bases, passes lint, scan and the size budget; non-root, read-only root filesystem |
| **W1-12** | opus | W1-11, W1-00 | `release.yml` (step 7): release PR by the App, binaries, image push, SBOM, signature, provenance. Merge the first release PR | `v0.1.0` exists; both verification commands of 10#6 pass with the exact flags recorded; canaries G6-bump, G6-token, G1-bots |
| **W1-13** | sonnet | W1-12 | `scheduled.yml` (step 8): full-history secret scan, image rescan, fuzzing, outside links, the Scorecard floor from the first result, the OSPS report, settings drift, the weekly gate self-test | Canary SC-floor on a branch scan; first Scorecard and OSPS Level 1 reports stored |
| **W1-14** | opus + owner | W1-12 | The cluster side, by the checklist of 10#5 and the private deployment record: name and certificate, database with continuous archiving (starts S-18), secrets (the owner runs the secrets script from a terminal), manifests, network policy, quota | The four processes run from `v0.1.0`'s digest; `/up` is green through the TLS proxy |
| **W1-15** | opus + owner | W1-14 | The pin poller (10#6), the deploy smoke TS-15 in its skeleton form, the stability-window script and the rollback; the "running image is the released one" script. The owner allows the poller's credential to change the one pin file | A new release is pinned by digest with no hand on the cluster; an unsigned image and a pre-release are not pinned and the failure is reported (S-23.1 to S-23.3); reverting the pin restores the previous digest |
| **W1-16** | opus | W1-14 | Observability, first part (starts S-19): JSON logs with request id, metric names fixed and served on the separate listener, the alert rules that can already fire (down, error burst, server errors, queue failing, socket server down, backup stale), first runbook entries | Each of those alerts is seen to fire once from an induced condition or a rule test; no token in any log line of the run |
| **W1-17** | opus | W1-09, W1-15 | The risk check on the cluster: A2 and A3 through the TLS proxy, B9, R1, R5; measure the processes' requests and limits; B8 if a framework release exists | Each result recorded with its numbers; fallbacks taken are decisions |
| **W1-18** | sonnet | all above | Exit evidence: every canary's link; the control-state table for 09#4; the names marked "(phase 1)" in 01, 06, 09 and 10 confirmed, and the docs corrected where a run disagreed; the README finished | The evidence file is complete; the docs' changes are listed in `decisions.md` |
| **W1-19** | fable | W1-18 | Exit review by a worker that built none of it: E1 line by line from the evidence, S-01 read against its criteria 1 to 4, no author's notes | A verdict per E1 line; any A failure is written as the owner's question |

W1-05, W1-06 and W1-11 can run in parallel after W1-04; W1-08, W1-09 and W1-10 after W1-07;
W1-13 and W1-14 after W1-12.

### 4.6 Exit test E1 (fixed 2026-12-11)

- **E1.1 Release route, end to end, untouched by hand.** A pull request titled as a `fix:` is
  squash-merged onto a linear `main`; the release PR proposes the next patch version and the
  changelog entry; merging it creates the tag, the release and the image with SBOM, signature and
  provenance; both verification commands pass; the poller pins the digest; the cluster runs that
  digest, read from the running pod (DOD-P-6); the deploy smoke and the 15-minute window pass.
- **E1.2 Refusals on record.** Every canary of 09#10 has a linked refused run with the expected
  message; the gate self-test passes with each bad input failing on its expected rule id; the
  bullets of 03#7 that concern gates existing in phase 1 each have a refused run (the parity
  canary belongs to E2).
- **E1.3 Risk check.** A1 to A5 pass. B1 to B7, B9 and R1 to R5 pass, or their fallback is in
  place and recorded. B8 has passed, or no framework release exists yet and PH-09 applies.
- **E1.4 Rollback.** Reverting the pin returns the previous digest to the cluster and the window
  passes again. An unsigned image and a pre-release were each offered to the poller and not pinned.
- **E1.5 Custom checks.** The three checks of 4.4 run inside `check`, and each failed on its canary.
- **E1.6 Control states.** Every control of 09#4 is gated, ratcheting, advisory with an end date,
  or absent with a scheduled fix; none is unlisted (03#3, "Phase 1 adds").
- **E1.7 Scorecard and Baseline.** The result is published; every check is at or above its Day 1
  target in 09#2.4; the floor file is committed; the OSPS Level 1 report is stored.
- **E1.8 Stories.** S-01 criteria 1 to 4 hold by W1-19's reading; S-21, S-23 and S-24 are done;
  S-29 is done on criteria 1 and 3, with criterion 2 under PH-09.
- **E1.9 Docs.** The public doc set is in the repo and the private-string scan is clean over the
  tree and the history; every "(phase 1)" marker is resolved; the PostgreSQL version, the metric
  names and the measured requests and limits are written into 10.
- **E1.10 No task code.** The repo holds no task table and no catalogue operation except
  `system.health`.

**Status (2026-12-15): phase 1 is done.** Judged at the phase 1 line, main `4ed7e84` on 0.3.2
(P2-a; scheduled run 49022750564, every job green), by the W1-19 review and its closing pass
(decisions CP-a, CP-b).

## 5. Phases 2 to 7

Each phase lists its stories, the operations that first ship in it (from traceability section 2),
the order of work, and its exit test. "Made-up" means test data invented for the purpose (03#5.3).

### 5.1 Phase 2: task core on both surfaces

**Goal.** A task can be filed, changed, related, marked ready and closed by an identified actor,
with every change audited, over REST and MCP with the same effect.

**Stories (24).** Identity and access: S-32, S-02, S-03, S-04, S-14. Audit and contract: S-05,
S-07, S-09, S-12. Producer: P-01, P-02, P-03, P-06, P-07, P-08, P-10, P-12, P-13, P-14,
P-16, P-17, P-20, P-21, P-22. Started here: S-08 (limits other than files), S-13 (the
signal allow-list), S-20 (no token or owner's words in logs), C-16 (actors, worker label, session
reference), P-09 (criteria 1 and 4; done in phase 3) and P-18 (criteria 1 to 3; done in phase 4)
(P2-d). P-17 depends on P-09 criterion 1 only, a listed exception.

**Operations.** `task.create`, `task.update`, `task.move`, `task.tag`, `task.untag`, `task.ready`, `task.unready`, `task.block`, `task.unblock`, `task.decide_approval`, `task.close`, `task.drop`, `task.reopen`, `link.add`, `link.remove`, `comment.add`, `comment.list`, `attachment.add` (references),
`task.get`, `task.list`, `task.history`, `event.list`, `lane.*`, `tag.*`, `actor.*`, `setting.set`, `meta.describe`, the credential operations.

**Order of work.** (a) In series: delete the probe; the domain and the full pipeline with the
event store and its sequence (S-05, S-12); actors, lanes and tags (S-32); tokens and refusals
(S-02, S-03); the error format (S-07); the generated schemas, the MCP adapter and the parity
harness (S-09); the owner's sign-in and channel authorisation (S-04, S-14). (b) Then in parallel,
one task per Producer story. P-21 and P-22 ("could") go last and may move to phase 3 by decision.

**Exit test E2** (fixed 2026-12-11):

- **E2.1** The black-box acceptance suite (TS-12) holds a passing test for every criterion of the
  phase's stories, and drives each operation through REST and through MCP.
- **E2.2 Parity.** TS-6 covers every operation shipped; the list of gaps is exactly the intended
  gaps of 05#14. A canary that adds an operation to REST only was refused (03#7).
- **E2.3 Invariants.** The long property run (TS-2) over the shipped operations has passed on
  three scheduled runs in a row with no failing seed: no transition outside the table of 02#13,
  exactly one event per change, none for a refused or replayed call.
- **E2.4 Two writers, replays, order.** With 8 concurrent writers making 1,000 changes each
  against real PostgreSQL: every stale-version write is refused and none is lost; a replayed
  idempotency key returns the first answer and writes no second event; `event.list` read during
  the run never returns a sequence number below one already returned, and the final sequence has
  no gap (S-12).
- **E2.5 Refusals.** The generated refusal suite (TS-14) covers every route and tool: no
  identity, missing capability, expired and revoked token, oversized body.
- **E2.6 Contract.** `openapi.yaml` and the MCP tool schemas are generated from the catalogue,
  committed and served; from this release the contract is locked against the last release (D6),
  and a canary that removes a response field without a breaking-change commit was refused.
- **E2.7 The probe is gone.** No operation, route, tool or table named `probe` remains; the page's
  live prop is the task count and still updates within 2 s of a change made over REST (A2 holds).
- **E2.8 On the cluster, with made-up tasks.** A script files a task with the owner's words over
  MCP, enriches it over REST, relates it to a second task, marks it ready and closes it;
  `task.history` shows one event per change with the actor and the fields before and after.
- **E2.9 Nothing leaks.** The logs of the E2.8 run contain none of the run's tokens and none of
  the made-up owner's words (starts S-20).
- **E2.10 Test strength.** Mutation scores meet the floors of 03#6 on the core and the adapters.

**Status (2026-12-15): phase 2 is done on 0.10.0.** Judged by the W2-48 exit review (decision W2-48a); E2.1 was met once #295 drove the seven undriven surfaces. Phase 3 starts from main as of the merge of this change.

### 5.1.1 Phase 2 cut into tasks

Cut on 2026-12-12 by the phase's first task (PH-13; know task 20261212-121), before phase 1's
closing pass, because the owner wants building to go on while phase 1's last owner items are
open. One worker session each; a task may be more than one pull request. "Lane" is a proposal
for the dispatcher's routing guide, as in 4.5: opus builds, sonnet does mechanical work.
`W2-nn` is a phase 2 task. `P2-x` is a decision made by this cut (table at the end of this
section); W2-01 copies those rows to `decisions.md`.

**What the cut starts from.**

- **Fix items re-read (PH-16).** F-04: `credential` is in the catalogue for REST and the
  dashboard only, so W2-14 builds no MCP tool for it. F-10: the token guard is the one in
  `internal/transport`, shared by REST and MCP, so W2-14 extends it there. F-11: TS-6 lives in
  `internal/harness` and compares the change, the event and the refusal, not the bytes (W2-17);
  TS-4 runs on the plain side with its own pool (W2-42); TS-12 shortens leases with
  `setting.set`, which W2-15 ships. None of the three changes a story.
- **Version.** Phase 1 exits on 0.3.x (the owner's exit-release decision A, 2026-12-12), so the
  first `feat:` of phase 2 makes the release pull request propose **0.4.0**
  (`bump-minor-pre-major`). Nobody types it (DOD-R-1).
- **Workflow files.** The agents' credential cannot change `.github/workflows`; the owner merges
  those pull requests. Phase 1's one such pull request (#53) waited hours for that, so phase 2
  batches them (P2-g).
- **The story check.** A story marked `in work` or `done` needs a named test for every criterion
  (CT-1), so a story is marked by the pull request that lands its last criterion's test, not
  before.
- **The deploy smoke signs in to MCP with the skeleton's environment token**, and the cluster's
  database holds the probe's tables. Tokens and the probe's removal therefore need an overlap
  and a forward migration (P2-h, W2-12, W2-19).
- **What phase 1's gates taught.** A wired gate is not a proven one: every gate added here ends
  with a canary in `tools/selftest` whose values are read from the committed config, never typed
  into the test (the floor canary of phase 1 showed why). A branch that conflicts with main shows no checks at all; update it.

**When a task may start.** Three classes, in the "Start" column (P2-a):

- **now**: adds no task table, no catalogue operation and no `feat:` or `fix:` commit. It may
  start and merge at once, beside phase 1's last gap tasks.
- **line**: may be started now, on its branch. It merges only after W2-00 has recorded the
  phase 1 line, the last commit of main that holds no task code, so that phase 1 is judged at
  that commit and not at a main that phase 2 has changed. It does not wait for the closing pass.
- **closing pass**: waits for phase 1's closing pass (W1-19 gap 9) to mark phase 1 done.

**Rules for every phase 2 task**, on top of those of 4.5 (the brief names the DOD and TS ids in
its "Done when"; a task that adds a gate ends by running its canaries):

1. **Both surfaces in one change** (rule 4 of section 2). Until W2-16 generates the routes and
   tools, an operation is registered on REST and on MCP by hand, as the probe was.
2. **An operation task brings its whole kit:** the catalogue entry with its types, the adapter
   contract test (TS-5), its parity row (TS-6, from W2-17), the operation in the property model
   (TS-2, from W2-41), a fuzz target for any new parser (TS-13), a query count for a list or read
   path (DOD-S-17), the audit event asserted (DOD-S-13) and the unhappy cases (DOD-S-14). The
   refusal suite (TS-14) and the no-leak suite (W2-43) are generated from the catalogue and cover
   it with no extra code.
3. **Acceptance tests are black-box** (`acceptance/`, TS-12), named `P01_AC1` and so on, and
   drive REST and MCP. A criterion that cannot be seen from outside (a hash in a table, a log
   line) is tested at the layer the brief names (DOR-9; P2-f).
4. **No pull request touches `.github/workflows`** except those of W2-08 and W2-45. Workflows
   only call `just` recipes, so a new gate is a recipe inside `check` or inside a recipe a
   scheduled job already calls. A task that finds it needs a workflow change adds a line to the
   batch list below, in its own pull request, and goes on without it.
5. **Releases.** A `feat:` merge opens or updates the release pull request; leave it open. It is
   merged at W2-19 and W2-46, with the owner's yes, and in between only when the dispatcher
   chooses. During a release's 15-minute window nothing changes the pod template (phase 1's
   rollback on 0.3.0).
6. **Migrations** are SQL files that may be reshaped until the first release that carries them;
   from then on, new files only (F8, W2-07).
7. **At most three Ergon tasks in flight at once.** Every merge makes the other open pull
   requests update and run again; `justfile`, `decisions.md` and `traceability.md` are shared.
8. **The diff budget** (G5, from W2-04) is 400 changed lines. A task that cannot fit splits into
   pull requests that each leave main green; the few that cannot (the store's first schema, the
   generator) carry the `size-exception` label, which the check records.

**Opening and guard rails.** These place the phase 2 picks of decisions CO-a, CO-c and OA-g.
W2-02 to W2-07 are independent of each other.

| Task | Lane | Start | After | Covers | Goal | Done when |
|---|---|---|---|---|---|---|
| **W2-00** | sonnet | now | Phase 1's open pull requests (#53, the private-list scan of history) merged, or set aside by the dispatcher | P2-a; DOD-P-3 and DOD-P-6 for phase 1 | The phase 1 line: dispatch `scheduled.yml` on the head of main while it holds no task code; read the running digest from the pods | The commit, the linked run with every job green (a red job is written up as a phase 1 gap) and the 0.3.x digest are on record for the closing pass; the handoff names the commit |
| **W2-01** | sonnet | now | | P2-a to P2-k; PH-02, DOR-4 | Apply this cut to the other docs: the P2 rows in `decisions.md`; P-09 and P-18 in `traceability.md` with the dependency exception for P-17; the story lists and counts of sections 1, 5.1, 5.2, 5.3 and 7 | `just stories` is green; no section still counts 26 stories for phase 2 |
| **W2-02** | sonnet | now | | H1 Node half (CO-c) | The early canary: `engineStrict: true` in `pnpm-workspace.yaml`, the dead `.npmrc` line removed, canary H1-node in `tools/selftest/controls.sh` | On the pinned pnpm 12, an install under a Node that `engines` excludes is refused and the message names the engine; the good input passes. If pnpm does not refuse: a preflight in `check` compares the running Node with `.node-version`, by a decision |
| **W2-03** | sonnet | now | | A1, A6, D7 (CO-a) | gofumpt and goimports through `golangci-lint fmt` in `fmt-check` and the hook; shfmt and shellcheck on scripts; `sqlc vet`; the `reflect` allow-list in depguard | A canary for each in `tools/selftest/linters.sh`, refused by name; the tree passes |
| **W2-04** | sonnet | now | | G5, G10, B7 (CO-a) | The pull request template; the 400-line diff budget script in `check` with the `size-exception` label read from the event; a guard for `tools/testframe/coverage.json` and every other threshold file, on the floor-guard pattern; lychee `--offline` over the docs in `check` | Canaries: an over-budget diff, a lowered coverage floor, a dead relative link, each refused by name. Hands the `labeled` trigger to W2-08 |
| **W2-05** | opus | now | | B6, G9 (CO-a) | ast-grep with rule tests in `check`. First rules: no clock read outside the clock port in `internal/` and no database clock in a query (PL-2); the caller never read from a context (03#5.2); a suppression without a reason | Each rule has a test that fails on its bad example, and a canary in the self-test |
| **W2-06** | sonnet | now | | A3 Redocly (OA-g, API-17) | Redocly lint of `docs/openapi.yaml` in `check`, the tool pinned as a dev dependency | A canary (a dangling reference) is refused by rule id; the draft passes |
| **W2-07** | opus | now | | F8, G8; TS-11; DOD-S-16, DOD-R-5 | Migration safety: squawk over the store's SQL files; released schema files unchanged against the last tag (append-only); every migration run up from empty; the store-built and the migrate-built schema compared; the last release's schema upgraded and held to TS-3 | Canaries: a locking statement, an edited released file, a file missing from the migration list, each refused. The last tag is fetched by the recipe, so no workflow changes |
| **W2-08** | opus + owner | now | | P2-g; E2.3 (the job) | **Workflow batch 1**, one pull request the owner merges: a daily `property-long` job in `scheduled.yml` with PostgreSQL, calling `just property-long` (the recipe comes with it and runs the properties that exist); `labeled` and `unlabeled` added to the pull request triggers of `ci.yml` | The owner has merged it; a dispatched run shows the job green; a planted failing property turns it red (self-test case) |

**Series (a), in order.** W2-18 may run beside W2-15 to W2-17. The probe goes third, not first
(P2-c).

| Task | Lane | Start | After | Covers | Goal | Done when |
|---|---|---|---|---|---|---|
| **W2-10** | opus | line | | S-05 (the rules); E2.3 (the table) | The domain, pure: the task with every field of 02#4 as one field table (type, null rule, who may write it, limit; P2-j), the enums of 02#5, the refusal codes of 02#16.4, validation, the transition table of 02#13 as data with the phase 2 transitions (T-01 to T-04, T-13, T-14, T-20 to T-25), the ready rule, the version rule | TS-1 tables pass for every field rule and every transition; a transition outside the table is refused in a property test; nothing outside `internal/core/domain` changes |
| **W2-11** | opus | line | W2-10 | S-05, S-12; E2.4 (the mechanism); starts S-13 | The pipeline in full, in the order of 01#6, and the stores: `tasks`, `events` (append-only by trigger), `event_counter` (commit-ordered `seq`, AR-08), `idempotency_keys`, `settings`; the memory store and the contract suite; `task.create` (T-01), `task.get`, `task.history` and `event.list` in the core; signals made from committed events through the allow-list | TS-1 and TS-3 pass on both stores, rollback included; one event per change and none for a refusal, a no-op or a replay; the database refuses an update or delete of an event row; `seq` has no gap under parallel writers (TS-4, small run); the probe still runs |
| **W2-12** | opus | line | W2-11 | S-05, S-12; E2.7 (repository half) | The switch: the four operations on REST and MCP; the page's live prop becomes the task count; then the probe goes: its operations, routes, tools and tests, and its tables by a forward migration | `S05_AC1` to `S05_AC4` and `S12_AC1` to `S12_AC3` pass through REST and MCP; no operation, route, tool or table named probe is left; locally the live prop changes within 2 s of a `task.create` over REST (A2); S-05 and S-12 `done` |
| **W2-13** | opus | line | W2-12 | S-32; starts C-16 | Actors (kind, capabilities, the one owner), lanes with accepts-from and the guarded flag, the built-in lane `any`, tags: `actor.save`, `actor.disable`, `actor.list`, `actor.me`, `lane.save`, `lane.archive`, `lane.list`, `tag.update`, `tag.list`; the caller record carries `worker_label` and `session_ref`, and every event names the acting actor | `S32_AC1` to `S32_AC5` pass (the clauses on queue counts and claims are owed to phase 4, P2-e); the five set-up writes are on REST only, as 05#14 lists; `C16_AC2` passes; S-32 `done` |
| **W2-14** | opus | line | W2-13 | S-02, S-03; E2.5; C-16 (criterion 3); starts S-20 | Tokens: `credential.issue`, `credential.list`, `credential.revoke`, only the hash stored; the guard in `transport` turns a bearer token into the caller; the capability check from the catalogue; `relay` and `on_behalf_of`; the console command that makes the owner actor and prints one owner token once (W1-18d); the generated refusal suite (TS-14) over every route and tool. The skeleton's environment token lives on for one release as a read-only `smoke` actor (P2-h) | `S02_AC1` to `S02_AC5` and `S03_AC1` to `S03_AC4` pass; TS-14 covers no identity, missing capability, expired and revoked token and oversized body, and fails when a route is added without them (shown once on a branch); the five kinds of bad token get one code; S-02 and S-03 `done` |
| **W2-15** | opus | line | W2-14 | S-07; starts S-08 | One error format: problem documents on REST and tool errors on MCP with the same code of 02#16.4, a code per failing field, `internal` with a request id and nothing else; limits on bodies, fields and lists, rates per actor, the 30 s request limit with rollback; `meta.describe`; `setting.set` | `S07_AC1` to `S07_AC4` pass; the S-08 criteria pass for everything but files (S-08 stays open for phase 3); a test walks every refusal code the core can return and finds it in the catalogue and in both mappings; S-07 `done` |
| **W2-16** | opus | line | W2-15 | S-09 (criteria 1, 4); E2.6 (generated, committed, served); D6, G8, T5 | One source of schemas (PL-7): the catalogue's types generate `openapi.yaml` and the MCP tool schemas; routes and tools are registered from the catalogue; the `tools/list` golden; the contract is served; regenerate-and-diff in `check` | The generated file agrees with 04's draft for every shipped operation, or each difference is a decision (P2-i); Redocly passes on it; canary G8-contract (a hand edit of the generated file) is refused; TS-5 passes for every route and tool |
| **W2-17** | opus | line | W2-16 | S-09; E2.2; E2.6 (the lock) | The parity harness (TS-6) in `internal/harness`: one table driven from the catalogue, comparing the change, the event and the refusal; its list of gaps equal to 05#14's; the contract lock: oasdiff and the golden against the last release that carries a generated contract, with the check that a break comes with a breaking-change commit | Canary PAR-rest-only (an operation added to REST alone) is refused by TS-6; `S09_AC1` to `S09_AC4` pass; the lock runs in `check`. S-09 is `done` once canary D6-breaking has been refused (W2-19) |
| **W2-18** | opus | line | W2-14 | S-04, S-14; S-13 (the allow-list) | The owner's sign-in finished: the login user tied to the owner actor, wrong passwords slowed, cross-site protection on the session routes, REST deaf to the cookie, sign-out ending the session on the server; channels `ergon.instance` and `ergon.task.{id}` open to the owner's session only, client events refused; the allow-list check on task signals | `S04_AC1` to `S04_AC4` and `S14_AC1` to `S14_AC3` pass; `S13_AC1` and `S13_AC3` pass (S-13 stays open for phase 4); the page's tests still run with no socket server; S-04 and S-14 `done` |
| **W2-19** | opus + owner | line | W2-17, W2-18, W2-00 | E2.7 (cluster half); E2.6 (first locked release); DOD-R-5, DOD-R-8 | The first phase 2 release on the cluster: the 0.4.0 release pull request merged with the owner's yes and pinned by the poller; the owner command run on the cluster, its token going straight to the owner's secret store; a `smoke` credential put in place of the environment token in the poller's secret | The window passes on 0.4.0; the migration log shows the probe tables dropped; through the proxy the live prop changes within 2 s of a `task.create` over REST; canary D6-breaking (a response field removed with no breaking-change commit) is refused against 0.4.0's contract; no token is in the worker's transcript or the logs |
| **W2-20** | sonnet | line | W2-19 | E2.7; P2-h | The overlap ends: the environment token and its actor are removed, and the smoke prober takes a credential only and loses the probe's name | Nothing in the tree or the deployment is named for the probe; the next release's smoke passes with the credential |

**Part (b): one task per Producer story.** W2-21 and W2-22 come first; W2-23 and W2-24 give the
others what they share; the rest run in parallel, three at a time. Each task marks its story
`done` in `traceability.md` in the pull request that lands the story's last criterion test.

| Task | Lane | Start | After | Covers | Goal | Done when |
|---|---|---|---|---|---|---|
| **W2-21** | opus | line | W2-17 | P-01 | `task.create` complete: the key and the detail-pane link, the owner's words byte for byte, nulls and no made-up defaults, the title rules; `task.update` in its bare form over the field table, with the owner's words write-once for agents | `P01_AC1` to `P01_AC5` pass |
| **W2-22** | opus | line | W2-21 | P-13; E2.4 (stale versions) | `task.update` in full: per-field history with the reason, `expected_version` and the conflict answer, the no-op that writes nothing, the fields a Producer may not set | `P13_AC1` to `P13_AC4` pass; with two writers on real PostgreSQL every stale write is refused and none is lost (TS-4) |
| **W2-23** | opus | line | W2-21 | Operation `task.list`; needed by P-06, P-07, P-16, P-18 | `task.list`: filters on the stored fields, tags and links, closed tasks on request, the order of 02#13.5, cursors, limits | Fuzz targets for the filter and cursor parsers; the query count asserted; the SQL conditions agree with the domain's on generated tasks (TS-3); its parity row passes |
| **W2-24** | opus | line | W2-22 | Operations `task.close` (T-23), `task.reopen` (T-24); E2.8 needs them | Closing without an attempt, and reopening | Tests named by transition pass at TS-1, TS-6 and in `acceptance/`; a closed task changes status only through `task.reopen` |
| **W2-25** | opus | line | W2-21 | P-02; E2.4 (replays) | Filing with an idempotency key: the replay within 24 hours, the same key with another body, a failure a client can tell from a refusal | `P02_AC1` to `P02_AC3` pass; a replay returns the first answer and writes no second event; with the server stopped in mid-call no half-written task exists |
| **W2-26** | sonnet | line | W2-21 | P-03 | The filer from the caller's identity, never from the body; where the task came from and its session reference, empty when not sent | `P03_AC1` to `P03_AC3` pass |
| **W2-27** | opus | line | W2-23 | P-06 | Type, project, repo or app, area; `task.tag` and `task.untag` with tags that differ only in case or spaces stored as one; each filterable | `P06_AC1` to `P06_AC4` pass |
| **W2-28** | opus | line | W2-23 | P-07 | Priority and `task.move`: the ordinal, before and after a task, two movers into one gap | `P07_AC1` to `P07_AC4` pass; the two-mover case runs on real PostgreSQL (TS-4) |
| **W2-29** | sonnet | line | W2-22 | P-08 | Estimates on the scales of 02#4.5; null means "not estimated"; a changed estimate keeps its old value and reason | `P08_AC1` to `P08_AC4` pass |
| **W2-30** | sonnet | line | W2-22 | P-09 (criteria 1, 4) | The work contract's fields stored as written, each within its limit | `P09_AC1` and `P09_AC4` pass; the story stays open for phase 3, where the brief is rendered (P2-d) |
| **W2-31** | opus | line | W2-24 | P-10 | `comment.add` and `comment.list`: the seven kinds, a note on a closed task, a correction that points at the old note | `P10_AC1` to `P10_AC4` pass |
| **W2-32** | sonnet | line | W2-21 | P-12 | `attachment.add` for references: kind, label, the form each kind must have, nothing fetched | `P12_AC1` to `P12_AC3` pass |
| **W2-33** | opus | line | W2-21 | P-14 | `link.add` and `link.remove`: inverses, the cycle refusal under the instance's graph lock, self and unknown tasks refused | `P14_AC1` to `P14_AC4` pass; of two edits that would close a cycle together, one is refused (TS-4) |
| **W2-34** | opus | line | W2-23 | P-16 | Lane, reasoning effort, agent kind and `requires_approval`; the guarded-lane rule LN-3 with the owner's consent by `relay` | `P16_AC1` to `P16_AC4` pass ("cannot be pulled" is owed to phase 4, P2-e) |
| **W2-35** | opus | line | W2-30, W2-34 | P-17 | `task.ready` (T-02, T-03) with every unmet condition listed; `task.decide_approval` (T-13, T-14); a changed approved contract returns to the owner (AP-3, T-25) | `P17_AC1` to `P17_AC3` pass |
| **W2-36** | opus | line | W2-33, W2-23 | P-18 (criteria 1 to 3) | `task.drop` with its resolutions; `duplicate` and `superseded` name the other task and make the link; nothing is deleted | `P18_AC1` to `P18_AC3` pass; the story stays open for phase 4, where a task can be held (P2-d) |
| **W2-37** | sonnet | line | W2-31 | P-20 | The summary view of `task.get`: key, title, status, priority, lane, the last three notes and the link, under 1,500 characters; an unknown key answered with the closest keys | `P20_AC1` and `P20_AC2` pass |
| **W2-38** | opus | line | W2-35 | Operations `task.unready` (T-04), `task.block` (T-20), `task.unblock` (T-21); E2.3 | The transitions no phase 2 story owns | Tests named by transition pass; every phase 2 row of the transition table is driven on both surfaces |
| **W2-39** | sonnet | line | W2-22; among the last | P-21 | Not-before and due times: a zone required, stored in UTC, due never before not-before | `P21_AC1` to `P21_AC3` pass, or the story moves to phase 3 by a decision |
| **W2-40** | sonnet | line | W2-22; among the last | P-22 | `custom` keys and values, their count and size limits, no clash with a named field | `P22_AC1` to `P22_AC3` pass, or the story moves to phase 3 by a decision |

**Across the stories, and the exit.**

| Task | Lane | Start | After | Covers | Goal | Done when |
|---|---|---|---|---|---|---|
| **W2-41** | opus | line | W2-12 to start; counted after W2-38 | E2.3 | The property model (TS-2): generated sequences of every shipped operation against the memory store, checking no transition outside the table, exactly one event per change and none for a refused or replayed call; short in `check`, long in `just property-long`; failing seeds kept and replayed | Three scheduled runs in a row are green after the last operation merged, each linked; a planted rule break fails the short run. **Done 2026-12-14 (W2-41d):** [49409367134](https://github.com/zbmowrey/ergon/actions/runs/49409367134), [49415006288](https://github.com/zbmowrey/ergon/actions/runs/49415006288), [49420428169](https://github.com/zbmowrey/ergon/actions/runs/49420428169) |
| **W2-42** | opus | line | W2-22, W2-25 | E2.4 | The concurrency run on real PostgreSQL, on the plain side with its own pool: 8 writers, 1,000 changes each, with stale versions, replayed keys and a reader of `event.list` | In a recorded run: every stale write refused and none lost; each replay answered as the first time with no second event; no sequence number below one already returned, and no gap at the end. A scaled-down form runs in `check`, the full one with `just property-long` |
| **W2-43** | opus | line | W2-14; run again at the end | E2.9; S-20 (criteria 1, 2) | The no-leak suite, generated from the catalogue: a marked token and marked owner's words go through every operation, accepted and refused, and the captured logs and error bodies hold neither | The suite fails when a log line is made to print a title (shown once); it covers every operation shipped |
| **W2-44** | sonnet | line | The last story task | E2.10; DOD-P-4; G10 | Test strength at the exit: the mutation floors of 03#6 (70% core, 50% adapters) fail the scheduled job when missed; coverage floors ratcheted to what the phase reached | A scheduled mutation run is green at the floors; a canary (an assertion removed) takes one package under its floor and the job fails |
| **W2-45** | opus + owner | now | When the batch list is not empty | P2-g | **Workflow batch 2**, one pull request the owner merges, before the exit release | The owner has merged it; each changed job has run once |
| **W2-46** | opus + owner | line | Every task above | E2.8, E2.9; DOD-P-6 | The exit release on the cluster (it carries a `feat:`, so it is a minor), then the script with made-up tasks: file with the owner's words over MCP, enrich over REST, relate to a second task, mark ready, close | `task.history` shows one event per change with the actor and the fields before and after; the logs of the run hold none of its tokens and none of the made-up owner's words; the running digest is the released one |
| **W2-47** | sonnet | line | W2-46 | E2.1 to E2.10 as evidence; DOD-P-4, DOD-P-5, DOD-P-8 | Exit evidence: a link for every canary; the list of criteria and the layer that tests each (P2-f); the three property runs; the control-state rows for the gates this phase added; docs corrected where a run disagreed | The evidence file is complete; the docs' changes are listed in `decisions.md` |
| **W2-48** | fable | closing pass | W2-47; phase 1 marked done | E2, line by line; DOD-P-1 to DOD-P-9 | Exit review by a worker that built none of it | A verdict per E2 line; then the pull request that marks phase 2 `done` |

**Workflow changes, batched for the owner (P2-g).** Batch 1 (W2-08): the daily `property-long`
job; the `labeled` and `unlabeled` triggers that W2-04's label needs (until then a pull request is
opened with the label already on it). Batch 2 (W2-45), only if needed: a longer time limit or a
split for the mutation job once the core has grown (W2-44), and whatever tasks add to this list.
At W2-45 the mutation job needed no change (18.8 of its 60 minutes on run 49239381616). Batch 2
holds the release-only shortcut for the `image` job (decision RO-b, the owner's choice).
No other task changes a workflow file.

**The exit test, mapped.**

| Line | Tasks |
|---|---|
| E2.1 acceptance | Every story task (its `Pnn_ACn` and `Snn_ACn` tests); W2-23, W2-24 and W2-38 for the operations no phase 2 story owns; W2-47 lists them |
| E2.2 parity | W2-17 (harness and canary); every operation task adds its row |
| E2.3 invariants | W2-10 (table), W2-41 (model and runs), W2-08 (the job) |
| E2.4 writers, replays, order | W2-11 (`seq`), W2-22 (versions), W2-25 (replays), W2-42 (the run) |
| E2.5 refusals | W2-14 |
| E2.6 contract | W2-16 (generated, committed, served), W2-17 (lock), W2-19 (first locked release and canary), W2-06 (lint) |
| E2.7 probe gone | W2-12 (repository), W2-19 (cluster, A2), W2-20 (the token) |
| E2.8 on the cluster | W2-46 |
| E2.9 nothing leaks | W2-43 (suite), W2-46 (the run's logs) |
| E2.10 test strength | W2-44 |

**Stories, mapped.** S-05, S-12: W2-11, W2-12. S-32: W2-13. S-02, S-03: W2-14. S-07: W2-15.
S-09: W2-16, W2-17. S-04, S-14: W2-18. P-01: W2-21. P-02: W2-25. P-03: W2-26. P-06: W2-27.
P-07: W2-28. P-08: W2-29. P-09: W2-30 (then phase 3). P-10: W2-31. P-12: W2-32. P-13: W2-22.
P-14: W2-33. P-16: W2-34. P-17: W2-35. P-18: W2-36 (then phase 4). P-20: W2-37. P-21: W2-39.
P-22: W2-40. Started here: S-08 in W2-15, S-13 in W2-11 and W2-18, S-20 in W2-14 and W2-43,
C-16 in W2-13 and W2-14.

**Decisions made by this cut** (worker defaults, know task 20261212-121; the owner may overrule
any of them; W2-01 copies them to `decisions.md`):

| Id | Decision | Reason |
|---|---|---|
| P2-a | Phase 1 is judged at **the phase 1 line**: the last commit of main with no task code, recorded by W2-00 with its scheduled run and the digest running then. Phase 2 work is `now`, `line` or `closing pass` as defined above; only the exit review waits for the closing pass | The closing pass waits on owner items that the owner said should block nothing; without a line, phase 1's last reads would be taken on a main that phase 2 had changed (E1.10, DOD-P-3, DOD-P-6) |
| P2-b | The first `feat:` of phase 2 opens the 0.4.0 release pull request; it is merged at W2-19, not before W2-00. The exit release is the one open when the last story task has merged, so it carries a `feat:` and is a minor | Exit-release decision A; rule 7. Phase 1 ended on a patch and needed a decision; phase 2 should not |
| P2-c | The probe is deleted by the third task of the series (W2-12), which gives the page its new live prop, not by the first | PH-04: realtime must stay proven at every commit, and until `task.create` exists nothing else can drive the page |
| P2-d | **P-09 is done in phase 3 (from 2), P-18 in phase 4 (from 2).** P-09's criteria 2 and 3 need the rendered brief (`task.bundle`, F-01, E3.4); P-18's criterion 4 needs a held task. P-17 keeps its phase with a dependency exception: it needs only P-09's criterion 1. Phase 2 then counts 24 stories, phase 3 has 10, phase 4 has 29 | PH-02: a story's phase is the one in which its last criterion can hold |
| P2-e | **Clauses owed to a later phase.** Where one clause of a criterion names what a later phase builds, the phase 2 test asserts what REST and MCP can show now, and the named later story's task adds the rest under the same criterion id: P-16 criterion 3 "cannot be pulled" (phase 2: the task never reaches `ready` before approval; phase 4, C-02: a claim skips it); S-32 criterion 1 "queue counts" and criterion 2 "gives no claims" (phase 4, C-17 and C-01); P-18 criterion 3 "searched for" (phase 2: `task.list` with closed tasks; phase 3, P-04: `task.search`); P-21 criterion 1 "shown in the reader's zone" and P-22 criterion 1 "shown on the detail pane" (phase 5, O-03). Elsewhere in a Producer story, "shown" means present in what `task.get` returns | The precedent is S-29, done in phase 1 with criterion 2 under PH-09. Moving each such story would leave phase 2 with too little to exit on |
| P2-f | **Reading of E2.1.** Every criterion of the phase's stories has a passing test; the black-box suite holds it wherever the criterion can be seen through REST or MCP; the others (a stored hash, a log line, a check's own refusal) are tested at the layer their brief names, and W2-47 lists them | `acceptance/` may use only an HTTP and an MCP client (D-23); recorded before the phase is judged (DOD-P-2) |
| P2-g | Workflow files change only in batch pull requests (W2-08, W2-45) that the owner merges; every other gate is a `just` recipe that a workflow already calls | The agents' credential cannot change workflow files, and each such pull request stops a worker |
| P2-h | The skeleton's environment token is accepted for one release beside real credentials, as a read-only `smoke` actor, and is removed by W2-20 after the poller's secret holds a credential | The deployed smoke signs in with that token; removing it in the release that adds credentials would fail the smoke and roll the release back |
| P2-i | The generated `openapi.yaml` holds shipped operations only. The draft written with 04 stays in the repository as the target for the operations not yet shipped, and each operation is compared with it when it ships. The contract lock's first baseline is 0.4.0, the first release with a generated contract | An operation in the catalogue and missing from an adapter fails a test (PL-6), so the catalogue grows with the phases; locking against the draft would report every unshipped route as removed |
| P2-j | W2-10 builds one field table for the task, and `task.create` and `task.update` are generic over it (W2-21, W2-22) | Seven stories set fields through `task.update`; with per-field code they could not be built in parallel |
| P2-k | E2.3's "three scheduled runs in a row" are three consecutive runs of `property-long` made after the last operation merged (back to back, not daily: owner, W2-41d); E2.4's full run rides in the same job | The weekly jobs would make the line take three weeks |

**For the owner in phase 2.** Merge the workflow batches (W2-08, W2-45). Say yes to each release
pull request, or once for the phase (W2-19, W2-46). At W2-19, run the owner command from a
terminal and change the poller's secret. Overrule P2-d or P2-e if the stories should stay whole
in phase 2. DCO sign-off stays in phase 7 unless pulled earlier (CO-b).

### 5.2 Phase 3: filing

**Goal.** The Producer has everything it needs, MCP is measured in real use, and the dispatcher
files real tasks in Ergon while its files still dispatch them.

**Stories (10).** P-04, P-05, P-09, P-11, P-15, C-06, C-07, S-06, S-08, S-10. Started here: S-26
(the journal, for filings). P-09 starts in phase 2 and closes here, with the rendered brief (P2-d).

**Operations.** `task.search`, `task.create_batch`, `attachment.upload`, `attachment.update`, `attachment.remove`, `attachment.list` and the file reads, `task.bundle` with its brief form (F-01),
`admin.redact`; MCP resources and prompts (05).

**Dispatcher's side** (08#13, stage 1 rows): crew's REST client with the journal, a crew task
made from an Ergon key, the filing steps of 08#4 in Conductor's skill, the brief template retired
in favour of Ergon's rendering.

**Exit test E3** (fixed 2026-12-11):

- **E3.1** Acceptance and parity as E2.1 and E2.2, for this phase's stories and operations.
- **E3.2 MCP budgets measured.** On an instance holding 1,000 made-up tasks, the largest answer
  of every MCP tool is within its budget in 05#9, or the budget was changed by decision. The
  budgets and limits of 05#9 and 05#10 stop being provisional.
- **E3.3 MCP in a real client.** Claude Code, connected to the released instance with a
  `consume`-only token, lists only the consumer tools; prompts and resources appear as 05 says
  they will; no tool name passes the client's limit (05#18).
- **E3.4 Brief round trip.** Golden briefs (TS-7): a task with every contract field set and one
  with every field empty render as 08#6 says; a rendered brief parsed back gives each field
  identical, rule B-4's case excepted.
- **E3.5 Files.** A 25 MB file goes in and out over REST with flat memory in the web process;
  one byte more is refused with the limit named; over MCP a file above 1 MB is answered with
  where to fetch it.
- **E3.6 Stage 1 rehearsal.** With crew set to `register` against a scratch instance: three
  made-up requests are filed over MCP; each brief file equals Ergon's rendering byte for byte;
  each result file is attached and the task closed within a minute of crew's finish; with Ergon
  stopped during one filing, the journal replays it once when Ergon returns.

**Gate G1** follows (section 6).

**Status (2026-12-15): phase 3 is done on 0.16.0** (405d1da). Judged by the W3-14+W3-15 exit review, one Opus row (FT-c; decision W3-15a): E3.1, E3.2 (under W3-13a), E3.4, E3.5 and E3.6 met; E3.3 met on a scratch instance and in CI, its run against the released instance owed (W3-15a); DOD-P-3 read by W3-15a. Phase 4 goes on from main as it stands.

### 5.2.1 Phase 3 cut into tasks

Cut on 2026-12-14 (know task 20261214-77), while phase 2's exit chain (W2-41's runs, W2-46, W2-47,
W2-48) is still open, because the owner will not hold development for it (P3-a). Same columns as
5.1.1. `W3-nn` is a phase 3 task; `P3-x` is a decision of this cut. Rules 1 to 8 of 5.1.1 hold
(both surfaces, the whole kit per operation, black-box tests, no workflow change outside a batch,
releases, migrations, the diff budget), with rule 7 read as P3-c says.

**When a task may start** (P3-b):

- **now**: adds no catalogue operation, route, tool or migration, and no `feat:` or `fix:`
  commit; code it adds is reachable from no route or tool. It merges when green. Nothing it does
  reaches the exit release's behaviour.
- **cut**: adds an operation, a migration or a `feat:`. It is built and reviewed on its branch
  now and merges once the exit release pull request of W2-46 is merged, so the phase 2 exit
  release carries phase 2 only and its E2.8 and E2.9 run proves what phase 2 built.

| Task | Lane | Start | After | Covers | Goal | Done when |
|---|---|---|---|---|---|---|
| **W3-01** | opus/medium | now | | C-07 criteria 1 to 3, P-09 criteria 2 and 3 (core); E3.4; TS-7 | The brief as pure core code: render a task into 08#6's shape (labels, "none" for an empty field, B-rules) and parse it back; golden briefs for a task with every contract field set and one with every field empty | Goldens and the round trip pass (B-4 the one exception); mutation and coverage floors of a new package met; no route or tool calls it yet |
| **W3-02** | sonnet/medium | now | | E3.2 (tool); S-10 criterion 2 | A recipe that seeds 1,000 made-up tasks in a scratch instance and records the largest answer of every MCP tool against its 05#9 budget; first run on phase 2's tools as the baseline | The table for phase 2's tools is committed under `evidence/`; a budget planted too low makes the recipe exit 1 |
| **W3-03** | opus/medium | now | | Dispatcher side, stage 1 (08#13 crew row); S-26 criteria 1 to 3 for filings | In the dispatcher's repository, not Ergon's (rule 8 of section 2): crew's REST client and its journal, filing over phase 2's operations (create, update, comment, attachment reference, close) | With Ergon stopped during a filing, the journal replays it once and in order when Ergon returns; a refused replay stops that task's entries only |
| **W3-04** | opus/high | cut | W3-01 | C-06; C-07; P-09 (done); E3.4 | `task.bundle` on REST and MCP with its size budgets, the cut order and "what was cut"; its brief form from W3-01. Questions and attempts are owed to phase 4 (P2-e) | `C06_AC1` to `C06_AC4`, `C07_AC1` to `C07_AC3`, `P09_AC2` and `P09_AC3` pass |
| **W3-05** | opus/high | cut | | P-11 (done); S-08 (file limits, the upload rate); S-10 criterion 3; E3.5 (done) | Files: `attachment_chunks` (01#8, AR-09), `attachment.upload`, `attachment.update`, `attachment.remove`, `attachment.list` and the file reads; over MCP a file above 1 MB is answered with where to fetch it | `P11_AC1` to `P11_AC4` pass; a 25 MB file in and out with flat memory; 25 MB plus one byte refused naming the limit |
| **W3-06** | opus/medium | cut | | P-04 | `task.search`: words, tags, project, status, filed-since; one line per result within 4,000 characters; a miss is not an error | `P04_AC1` to `P04_AC4` pass; AC1's timing on 5,000 made-up tasks recorded |
| **W3-07** | opus/medium | cut | | P-05 | `task.create_batch`: up to 50 tasks with local references, all or none, the failing item and field named, replay by key | `P05_AC1` to `P05_AC3` pass |
| **W3-08** | sonnet/medium | cut | | P-15 | Split: the parent lists children with status and a derived done count; copy of project, tags and contract once on request; no task its own ancestor | `P15_AC1` to `P15_AC4` pass |
| **W3-09** | opus/medium | cut | W3-05 | S-06 (done) | `admin.redact` for a field, a comment and an attachment (its chunks deleted), in the record and every event that held it; the redaction is an event without the content | `S06_AC1` to `S06_AC3` pass |
| **W3-10** | sonnet/medium | cut | W3-05 | S-08; S-10 criteria 2 and 4 | The rest of the limits: one read returns every limit, a request over 30 s is ended and rolled back, an unserved protocol version is refused with the served ones | `S08_AC1` to `S08_AC4` and `S10_AC1` to `S10_AC4` pass; S-08 and S-10 marked done |
| **W3-11** | opus/medium | cut | W3-04 | 05#11, 05#12; E3.3 (done) | MCP resources and prompts; Claude Code connected with a `consume`-only token lists only the consumer tools | E3.3 holds on a scratch instance, recorded |
| **W3-12** | opus/medium | cut | W3-03, W3-04 | Dispatcher side, stage 1 (08#4, 08#13) | crew's `task new --from <key>` writes Ergon's brief plus crew's footer; Conductor's skill files over MCP (08#4); the brief template is retired | E3.6 rehearsed on a scratch instance: three made-up filings, each brief byte for byte Ergon's |
| **W3-13** | opus + owner | cut | W3-04 to W3-12; W2-48 | E3.1, E3.2 (rerun of W3-02), E3.6; DOD-P-6 | The exit release on the cluster and the stage 1 rehearsal against it | E3.2's table for every tool within budget or a decision; the running digest is the released one |
| **W3-14** | sonnet | cut | W3-13 | E3.1 to E3.6 as evidence | Exit evidence, as W2-47 | The evidence file is complete |
| **W3-15** | fable | cut | W3-14 | E3, line by line; DOD-P-1 to DOD-P-9 | Exit review by a worker that built none of it | A verdict per E3 line; the pull request that marks phase 3 `done` |

Each operation task adds its action to the property model (rule 2), so W2-41's runs that land
after it still drive every phase 2 operation.

**Decisions made by this cut** (P3-a is the owner's; the rest are worker defaults the owner may
overrule; copied to `decisions.md`):

| Id | Decision | Reason |
|---|---|---|
| P3-a | **Phases overlap: phase 3 starts while phase 2's exit chain runs** (owner, 2026-12-14: "I do not accept an artificial 3 day delay for continuing development."). Rule 5 of section 2 (tasks are cut at the start of a phase) is read as "cut when the phase starts", and phase 3 starts now | The exit chain waits on three daily property runs and owner items; none of it needs phase 3 to stand still |
| P3-b | Phase 3 work is `now` or `cut` as above. `cut` work merges after the exit release pull request of W2-46 is merged; it is built and reviewed before that | The exit release must carry what E2.8 and E2.9 prove and nothing that phase 2 did not test; merging only after the release keeps phase 2's judgement clean without stopping work |
| P3-c | Rule 7's cap of three counts tasks that merge code into Ergon's main. A `cut` task waiting to merge, the dispatcher's side (W3-03, W3-12) and the exit chain's cluster and evidence work (W2-46, W2-47, W2-48) do not count | The cap exists because each merge makes open pull requests run again; work that does not merge causes none |
| P3-d | E2.3's three runs keep counting on main after phase 3 operations merge, as long as each brings its model action; a red run caused by a phase 3 change resets the count and is fixed first | P2-k counts runs after the last phase 2 operation merged; a run that drives more operations still drives every phase 2 one |

**Recut 2026-12-15 (5.4.1):** W3-10 starts now; W3-14 and W3-15 are one Opus row (FT-c); start
classes are retired (FT-i).

### 5.3 Phase 4: queue and dispatch

**Status (2026-12-20). Phase 4 is done on 0.31.1** (`0d1a3a2`). The W4-17 review
confirmed E4.1–E4.4 and E4.6–E4.8. W4-17d moved the restore drill (E4.5) to E7.3.
The owner has yet to authorize G2. Production remains at `register`.

- **E4.4.** A scratch Mac slept continuously for 293 seconds. Heartbeats were 312 seconds
  apart against a 120-second lease. The same attempt continued because the co-located
  server received a heartbeat before it swept the lease. In a separate test the watcher
  paused while the server stayed awake. The server swept the lease and the next heartbeat
  revived the same attempt without a second claim.
- **Hand-in.** The first finish omitted structured evidence from Markdown sections.
  Ergon returned HTTP 422. The conductor manually resubmitted the original summary and
  verification on the same attempt, which recorded one accepted finish. A second task
  using the standard labels finished automatically on the repaired scratch build.
  The Markdown variant passed parser tests.
- **E4.8.** The audit found a historical streak of 47 consecutive passes against a
  target of 20. The current streak at review was zero after two brief mismatches.
  W7-03 covers the separate production pilot, starting with one lane.

**Goal.** A Consumer can pull, hold, report, ask and finish; the dispatcher's loop runs on
Ergon; and Ergon is fit to be the source of truth for work in motion.

**Stories (28).** Consumer: C-01 to C-05, C-08 to C-19. Producer: P-18, P-19. System: S-11, S-13,
S-28, S-31, S-25, S-26, S-27, S-19, S-20. (S-18, the restore drill, moved to phase 7 by W4-17d.)

**Operations.** `queue.claim`, `queue.peek`, `attempt.start`, `attempt.heartbeat`, `attempt.nudge`, `attempt.release`, `attempt.finish`, `attempt.record_usage`, `attempt.get`, `attempt.list`, `question.ask`, `question.answer`, `question.list`, `question.withdraw`, `review.accept`, `review.request_changes`, `actor.hold`, `actor.unhold`, `lease.sweep`.

**Order of work.** (a) Ergon: claim and lease (C-01 to C-05, S-11), progress and results (C-08,
C-09, S-31), questions (C-10, P-19, C-11), changes under a worker (C-14, S-28), stuck as data
(C-13, the beat of S-13), then C-12, C-15, C-16, C-17, and last the "could" stories C-18 and
C-19. (b) Dispatcher (08#13, stage 2 rows): pull, reconcile, heartbeats in the watch loop, the
event follower, resume, give-up, result parsing (S-25, S-26, S-27). (c) Readiness: the lease series
and alert (S-19), the smoke task in the stability window. The restore drill (S-18) is phase 7's (E7.3, W4-17d).

**Exit test E4** (fixed 2026-12-11):

- **E4.1** Acceptance and parity as E2.1 and E2.2, for this phase's stories and operations.
- **E4.2 No task is handed out twice.** 50 parallel claims on 20 ready made-up tasks, repeated
  100 times against real PostgreSQL: each task is claimed exactly once per round and 30 claims
  get "nothing ready" (TS-4). With a fake clock: a lease expires on time, the sweep frees the
  task once, a late heartbeat is refused, an expired attempt nobody took revives, and the sweep
  ends nothing during the grace after a start (S-11).
- **E4.3 One whole path** (TS-10), over MCP: the Producer files; a Consumer pulls, reads one
  bundle, starts, asks a question; the Producer relays the answer; the Consumer finishes; a task
  with review required waits and is accepted. The bundle of the second attempt holds the first
  attempt's result and the question with its answer.
- **E4.4 Stage 2 entry test,** as written in 08#12: in a scratch instance the loop of 08#5 to
  08#9 runs end to end with a made-up task for each signal of 08#7.1; a forced stop reaches the
  tab; the four steps of 08#11.4 restore every attempt after Ergon is stopped for longer than a
  lease, and after the machine sleeps for longer than a lease.
- **E4.5** Moved to phase 7 (E7.3) by decision W4-17d (owner, 2026-12-15): queue and dispatch do
  not wait on backup and restore. Not a condition of phase 4 or of G2.
- **E4.6 Alerts.** Every alert of 10#7 has fired once from an induced condition or a rule test,
  the lease alert included; with the only consumer machine asleep and attempts open, the lease
  alert does not fire (F-07).
- **E4.7 The window carries a smoke task.** After a deploy, an agent token pulls, claims and
  completes a smoke task over MCP inside the stability window, and a failed window rolls the pin
  back (S-22 criteria 1 and 3, and the Consumer half of 2).
- **E4.8 Stage 1 exit test,** as written in 08#12, has passed on real work (it runs while this
  phase is built).

**Gate G2** follows (section 6).

### 5.3.1 Phase 4 cut into tasks

Cut on 2026-12-15 (know task 20261215-14, row W4-00) under the fast-track decisions FT-a to FT-n of
5.4.1, while W4-01 to W4-03 run (FT-l). Columns as 5.1.1, without "Start" (FT-i: every row merges when
green). `P4-x` is a decision of this cut. Every operation row keeps what 5.4.1 kept: both surfaces,
black-box acceptance, the generated refusal and no-leak suites, its property-model action, append-only
migrations, and the 400-line budget (FT-b): plan a row's pull requests at under 400 lines each, as
W3-05 and W3-08 did. **Start now** marks a row whose true dependencies are already on main.

| Task | Lane | After | Covers | Goal | Done when |
|---|---|---|---|---|---|
| **W4-04** | opus/high | W4-01 | C-08, C-09; S-31 criterion 1; F-05 | Results: `attempt.finish` with the result fields of 08#7.2 (outcome, summary, changed, commits, verified, findings, next, REASON), each outcome to its status (`done`, `in_review` when `review_required`, `blocked` with `attempt_partial`, `attempt_blocked` or `attempt_failed`); progress notes only by the holder; a heartbeat's short note (CL-6) | `C08_AC1` to `C08_AC4`, `C09_AC1` to `C09_AC5`, `S31_AC1` pass. **Done** (W4-04a to W4-04h) |
| **W4-05** | sonnet/medium | W4-01 | O-05 reads; C-13 criteria 1 and 4; F-13 | `attempt.get` and `attempt.list` with F-13's filters (task, holder, lease state `late`, oldest first) | Both reads on both surfaces; `C13_AC1` and `C13_AC4` pass |
| **W4-06** | opus/high | W4-01 | C-10, C-11, P-19; rule Q-7 | Questions: `question.ask` (options, recommendation; approval = approve/decline), `question.answer` (verbatim, relayed-by, revision), `question.list`, `question.withdraw`; `needs_owner` holds the lease and is never late; a heartbeat or read says an answer arrived; a claim released while waiting makes the task ready with the Q&A in the next bundle | `C10_AC1` to `C10_AC5`, `C11_AC1` to `C11_AC4`, `P19_AC1` to `P19_AC3` and a Q-7 test pass. **Done** (W4-06a to W4-06g) |
| **W4-07** | sonnet/medium | W4-04 | S-31 | Review: `review.accept` and `review.request_changes` (the note goes into the next attempt's context; the holder may not accept its own work) | `S31_AC1` to `S31_AC4` pass. **Done** (W4-07a to W4-07d) |
| **W4-08** | opus/medium | W4-04 | C-14, S-28; P-18 criterion 4 | Changes under a worker: `force` on block, close, drop and unready of a held task ends the attempt; attempt calls answer `attempt_ended` (who, why) and carry notices of what others changed; refused calls counted, the first an `attempt.stale_call` event | `C14_AC1` to `C14_AC4`, `S28_AC1`, `S28_AC2`, `P18_AC4` pass. **Done** (W4-08a to W4-08e) |
| **W4-09** | sonnet/medium | W4-05 | C-13; S-13 criterion 2; F-02 | Stuck as data: `attempt.nudge` records probes and nudges with a count; give-up is the dispatcher's `task.block` with `no_response` (CL-12); one beat when a lease goes late to live, no other heartbeat signal | `C13_AC1` to `C13_AC4`, `S13_AC2` pass. **Done** (W4-09a to d; AC3's give-up needs W4-08's `force` on task.block) |
| **W4-10** | sonnet/medium | W4-01 | C-12, C-17 | Lanes and queue: a claim for another lane records both lanes; `fable` refused without the owner's consent (LN-3); `queue.peek` counts per lane (ready, waiting, claimed, needs owner, oldest ready age; zeros for an empty lane) and the head in pull order with priority | `C12_AC1` to `C12_AC3`, `C17_AC1` to `C17_AC5` pass; AC3's timing on 1,000 tasks recorded. **Done** (W4-10a, b; AC3: 15 ms on REST, 78 ms on MCP, in memory) |
| **W4-11** | sonnet/medium | W4-04, W4-09 | C-18, C-19 ("could") | `actor.hold` and `actor.unhold` (a held worker is refused claims; its open attempt is not late); `attempt.record_usage` (empty stays empty, idempotent) | `C18_AC1` to `C18_AC3`, `C19_AC1` to `C19_AC3` pass. **Done** (W4-11a to g) |
| **W4-12** | sonnet/low | | S-27 | **Start now.** The refusal is on main (`refFree`, `ops/task.go`); this row adds `S27_AC1` and `S27_AC2` on both surfaces, a filing replayed past its key's expiry included (fake clock) | Both pass; S-27 marked done |
| **W4-13** | sonnet/medium | W4-04, W4-06, W4-03 | C-15, C-16, S-20 | Retries, identity and logs across phase 4's writes: claim, note, question and result replayed by key; same key with another body refused; unreachable told apart from refused; actor and session on every claim and result; no token or owner text in phase 4's log lines | `C15_AC1` to `C15_AC4`, `C16_AC1` to `C16_AC3`, `S20_AC1` to `S20_AC3` pass. **Done** (W4-13a to c; ergon #347 and the next) |
| **W4-14** | opus/high | W4-01, W4-04 (rehearsal only) | S-25, S-26; 08#13 stage 2, part 1 | **Start now** in the dispatcher's repository (rule 8), against `openapi-draft.yaml` and a fake: `crew pull` per lane behind the switch `pull` (per-lane pilot), reconcile before pull (08#11.4), heartbeats in the watch loop, the result file handed in as `attempt.finish`, the journal for attempt writes (a claim never journalled) | Rehearsed on a scratch instance once W4-01 and W4-04 are on main: `S25_AC1` to `S25_AC3`, `S26_AC1` to `S26_AC4` hold |
| **W4-15** | opus/medium | W4-06, W4-08, W4-09, W4-11, W4-14 | 08#13 stage 2, part 2; E4.4 | crew's event follower, `resume` (the answer pointer), `giveup`, probes and holds through Ergon, usage from the transcript; the `conduct` skill's stage 2 lines (08#13) | E4.4 passes on a scratch instance |
| **W4-16** | opus/medium | W4-04, W4-13 | E4.7; S-22 criteria 1, 3 and the Consumer half of 2 | The deploy smoke pulls, claims and completes a smoke task over MCP in the stability window; a failed window rolls the pin back | A deploy's window shows the smoke task done; an induced failure rolls back. **Done** (W4-16a to c; deploy/ergon_deploy.py, `SMOKE_AGENT_TOKEN_FILE`) |
| **W4-17** | opus/medium | W4-01 to W4-16 | E4.1 to E4.8; DOD-P-1 to DOD-P-9 | Phase 4's exit as one Opus row (FT-c): the exit release on the cluster, E4.3's whole path over MCP, one green `property-long` on the exit commit (FT-j), E4.8 from stage 1's real work, evidence and review, `decisions.md` swept (FT-d), phase 4 `done` in traceability | **Done 2026-12-20.** Section 5.3 records the exit review, the manual hand-in repair and the remaining G2 decision. |
| **W4-18** | sonnet/medium | W4-01, W4-03 | E4.6; S-19 (the lease alert); F-07 | The lease series owed since W4-03: `ergon_claims_total`, `ergon_heartbeats_total`, `ergon_lease_expiries_total{lane_state}` (the sweep labels each expiry `lane_live` or `lane_quiet`, 10#7 FX-30) and `ergon_oldest_heartbeat_age_seconds`; `task_id` on attempt log lines; the Grafana rule Leases Expiring (k8s, group `ergon`) with a promtool test | The rule fires on more than 3 `lane_live` expiries in 30 min and stays quiet on `lane_quiet` ones (the consumer machine asleep, F-07); S-19 done. **Done** (W4-18a to W4-18d; rule in k8s group `ergon`, promtool test in know projects/ergon/evidence/w4-18) |
| **W4-19** | sonnet/low | W4-14, W4-15 | S-25, S-26 | The dispatcher stories are proved by crew's tests and the W4-14 rehearsal in know, but `just stories` (CT-1) looks for `S25_AC1` and the like in this repository: name the tests in this repository (a harness test of the server side of each criterion) or let the check read a list of outside tests with their location | S-25 and S-26 `done` with `just stories` green |
| **W4-20** | opus/medium | W4-06, W4-17 | C-06 criterion 1; E4.3 | The bundle's `earlier_attempts` (decision W3-04a deferred it here; E4.3's whole path found it missing): every ended attempt with its result, newest first, on REST, MCP and `format=brief`, cut 3rd to the latest 3 | A second claim's bundle holds the first attempt's result. **Done** (W4-20a) |

**Decisions of this cut** (worker defaults under FT-a to FT-n; the owner may overrule):

| Id | Decision | Reason |
|---|---|---|
| P4-a | `attempt.get` and `attempt.list` are their own row (W4-05), not W4-01's; W5-08 waits on W4-05 too | W4-01's goal names neither read; W5-08 needs both, and a small read row lands faster than a wider W4-01 |
| P4-b | W4-12 (S-27) is test-only: the duplicate refusal by `external_ref` has been on main since phase 2 | The rule needs proof on both surfaces, not new code |
| P4-c | The dispatcher's stage 2 (W4-14) is built now against the draft contract; only its rehearsal waits for W4-01 and W4-04 | Another repository, low coupling (FT-a); a contract change shows up at rehearsal |
| P4-d | W5-09 waits on W4-06 and W4-07 by name | "Phase 4's question and review rows" are now cut |
| P4-e | E4.8 (stage 1 on real work) is gathered by W4-17 from the work that runs after W3-13 sets `register` | It needs no row of its own; it runs while phase 4 is built |

### 5.4 Phase 5: dashboard

**Goal.** The Observer watches every task, opens any of them, and steps in.

**Stories (16).** O-01, O-02, O-03, O-04, O-05, O-06, O-07, O-10, O-11, O-14, O-15, O-16; S-15,
S-16, S-30, S-22. Started here: O-19 (addresses for tasks and filtered views).

**Operations.** No new catalogue operation except `comment.edit` (PH-10). The pages call the
operations in process (AR-05).

**Order of work.** The frame and the List (O-01, O-02), then in parallel: the detail pane (O-03,
O-04, O-05), live behaviour and catch-up (O-06, O-11, S-15), the Board (O-07), Waiting on me with
answering in the pane (O-10; Q-CI-2 = B), comments and edits (O-14, O-15, O-16). S-16 and S-30
are gates every one of these passes; their stories close last.

**Exit test E5** (fixed 2026-12-11):

- **E5.1** Every criterion of the phase's stories has a passing test at its layer (TS-9 for
  views, TS-12 where an operation is involved, TS-10 for the Observer path in a browser: sees a
  task move, opens the pane, makes a break-glass edit, and a stale edit is refused).
- **E5.2 Accessible.** The automated audit reports no WCAG 2.2 AA violation on any view in its
  data, empty, loading, error and not-live states; every drag has a keyboard and a menu way; a
  keyboard-only walk of List, Board, pane and Waiting on me is recorded (S-30, DOD-S-18).
- **E5.3 Fast enough.** On the cluster with 1,000 open made-up tasks, the List's first screen
  shows within 1 s; a change made over MCP shows on an open List and Board within 2 s at the
  95th percentile over 200 changes (O-01, O-06, R1). Either number may be changed only by decision.
- **E5.4 Socket off.** Every page test runs with no socket server. On the cluster with the
  socket server stopped: each view loads, an edit succeeds, and the page says it is not live
  within 3 s; 20 changes made meanwhile all show after it returns, none twice (S-15, S-16).
- **E5.5 The owner's answer travels.** A question answered in the detail pane reaches a made-up
  worker by the same path as an answer relayed by the Producer (08#8).
- **E5.6 Looked at.** The owner's views were checked once on the running build, on a desktop and
  in a narrow window (DOD-P-7).
- **E5.7 The skeleton page is gone;** the deploy smoke and the stability window use the List, and
  S-22 is done. **Done** (W5-12, W5-12a to W5-12c).

**Status (2026-12-15): phase 5 done** (decision W5-17b): W5-17 built the 16 open criteria and named the last six tests; E5.7 is in (#362). Before that: **E5 accepted except the named criterion tests and E5.7** (decision W5-15b). E5.2 met (W5-10, #356); E5.3, E5.4 and E5.5 accepted by the owner on the local evidence plus their own look on the cluster; E5.6 passes (the owner). Still open: W5-16 named 19 criterion tests and closed O-10, O-16, S-16 and S-30 (W5-16a); 16 criteria of 10 stories wait on behaviour not built yet (row W5-17), and E5.7 lands with #362 (W5-12b). Phase 5 is marked `done` once both are in.

### 5.4.1 Fast track: the dashboard beside phases 3 and 4

Cut on 2026-12-15 (know task 20261215-09) at the owner's word: "I'd rather have a functioning product
than a perfect one" and "I don't mind ... working on multiple phases in parallel if there's minimal
coupling between the systems being built." Phase 5's core is pulled forward as rows `W5-nn` and runs
beside phase 3's tail and phase 4. `FT-x` are the decisions of this cut (the owner approved them
ahead of time); they overrule the rules of 5.1.1 and 5.2.1 where they differ. Plan and the owner's
page: know `projects/ergon/plan-visible-ui.md`.

**Three tracks, side by side; only a true dependency orders work** (FT-a):

- **A, phase 3's tail:** W3-05, then W3-09; W3-10 starts now and adds the file-limit line when W3-05
  merges; W3-13 (exit release and G1) after them; W3-14 and W3-15 are one Opus row (FT-c).
- **B, dashboard:** W5-01 and W5-02 now; W5-03 to W5-06 as their "After" merges; W5-07; W5-08 and
  W5-09 as phase 4's data lands; W5-10 closes phase 5 (E5).
- **C, phase 4:** W4-00 to W4-03 now (table below); the rows W4-00 cuts follow; then E4 and G2.
  Phase 6 may start when W4-01 has merged (stuck and slow need heartbeats).

**Dashboard rows.** Pages call the core in process (V-1). "On main" names what each slice reads or
calls; a "no" shows a placeholder that names the row that brings it. Every row: merge when green, then
merge the release pull request outside a pin-poller window (FT-k).

| Task | Lane | After | Goal | Uses (on main 2026-12-15?) |
|---|---|---|---|---|
| **W5-01** | opus/medium | | The frame (views, counts by status, live indicator) as its own first pull request, then the List at `/tasks` (O-01, O-02 core): filters, sort, search, load more; `/` opens `/tasks`; `/live` stays for the deploy smoke | task.list, task.search, lane.list, tag.list, task.count (yes); a count by status for the page, a store read with no new operation (no) |
| **W5-02** | opus/medium | | The task page `/t/{key}` (O-03, O-04 core): header, owner's words, contract, facts, relations, comments and history as one timeline, attachments, the brief | task.get with include, task.history, comment.list, attachment.list, task.bundle `format=brief` (yes); attachment download (no: W3-05); attempts (no: W5-08) |
| **W5-03** | sonnet/medium | W5-01's frame | The Board `/board` (O-07 core): a column per status with the server's counts, done and dropped for 7 days, swimlanes by lane; no drag yet | task.list, lane.list (yes); count by status (W5-01) |
| **W5-04** | opus/medium | W5-01, W5-02 | Live List, Board and task page (O-06 core): refetch on signals with a 500 ms settle, the 30 s refetch, the not-live banner; a reconnect reloads the view | instance and task channels, live props (yes) |
| **W5-05** | opus/medium | W5-02 | Actions (O-14, O-15 core): new task, comment, a status menu with a reason box, move up or down; refusals in words (BG-5) | task.create, comment.add, task.ready, unready, block, unblock, close, drop, reopen, move (yes); `available_operations` (no: derived on the server from the transition table until task.get carries it) |
| **W5-06** | sonnet/medium | W5-01's frame | Waiting on me `/waiting` and its count (O-10 core): approvals with approve or decline and a note; tasks in review listed | task.list, task.decide_approval (yes); question.*, review.* (no: W5-09) |
| **W5-07** | sonnet/medium | W5-05 | Field edits in the task page (O-15): fields, tags, links, with `expected_version`; a stale edit says so and reloads, keeping the text | task.update, task.tag, task.untag, link.add, link.remove (yes); comment.edit (no: W5-10) |
| **W5-08** | opus/medium | W4-01, W4-05 | Holder and lease state on rows and cards; the Attempts section of the task page (O-05) | attempt.list, attempt.get (no: W4-05) |
| **W5-09** | sonnet/medium | W4-06, W4-07 | The answer form on Waiting on me and in the task page; accept and request changes (O-10, E5.5) | question.list, question.answer, review.accept, review.request_changes (no: phase 4) |
| **W5-11** | opus/medium | W5-10 | E5.1: the O-stories' criterion tests at their layer, and TS-10 in `just check`: the Observer's path in Chrome (sees a task move, opens the page, a break-glass edit, a stale edit refused) with the axe WCAG 2.2 AA audit on each view it passes | the pages and REST (yes) |
| **W5-14** | sonnet/medium | W5-02, W5-10 | `comment.edit` on REST (`PATCH /comments/{comment}`) and MCP (`comment_edit`) with the comment's `expected_version`, and the page's Edit on the owner's own comments (O-14 criterion 5, CM-2, PH-10): the old words stay in the event, a stale edit says so and keeps the text | `comment.edit` (new, PH-10); `comment.list` carries `edited_at` |
| **W5-10** | opus/medium | W5-01 to W5-09 | Phase 5's exit: what FT-h and FT-m deferred (audit, keyboard walk, speed, the browser path, drag, BG-2, LV-5, comment.edit, O-story tests), the skeleton page retired, E5, then the phase 5 review (FT-c) | |
| **W5-16** | sonnet/medium | W5-15 | Name the tests of the phase 5 criteria still without one (W5-15b: O01_AC4-5, O02_AC4, O03_AC3-5, O04_AC2-3/5-6, O06_AC2-3, O07_AC2-6, O10_AC3, O11_AC1-2, O14_AC2-5, O15_AC4-6, O16_AC1-4, S15_AC1-3, S16_AC1-3, S30_AC1-4), writing a test where none proves the criterion, then mark the stories and phase 5 `done` (with #362 merged) | the pages and REST (yes) |
| **W5-17** | sonnet/medium | W5-16 | Build what phase 5's open criteria need (W5-16a): O01_AC5 (no Retry when the service cannot be reached), O02_AC4 (an unknown filter value is kept and removable but not shown as unknown), O03_AC4 (a deleted task replaces the page with "No task"; nothing keeps the last view marked not current), O03_AC5 (the pane is a page: no Escape or close), O04_AC2 (no time spent in the status left), O04_AC3 (a long field shows two cut copies, not what changed), O04_AC6 (no Retry when the history cannot be read), O06_AC3 (List rows flash, Board cards do not), O07_AC3 (no way to see more of done and dropped), O07_AC5 (the Board takes no filters; `/board?project=` is ignored), O07_AC6 (offline Board cards are not greyed and counts are not marked stale), O11_AC1 (no moved up or down marker), O14_AC3 (a lost connection keeps the text but shows no error), O15_AC5 (the field editor has no reason box to prompt), O15_AC6 (no task delete or restore), S15_AC3 (a failed catch-up read reloads the page; a failed reload says nothing); then name tests for them and for O03_AC3, O04_AC5, O06_AC2, O07_AC2, O11_AC2, S15_AC1, and mark O-01, O-02, O-03, O-04, O-06, O-07, O-11, O-14, O-15, S-15 and phase 5 `done` (with #362 merged) | the pages (yes); a soft delete and restore of a closed task (no: a new operation, 02#13.7) |
| **W5-13** | opus/medium | W5-10 | FT-m's full forms: a Board card moves by drag, by Alt+Up and Alt+Down, or by its "Move…" menu (07#3.2, 07#9.3; refused columns dimmed, a refusal in words); a stale field edit shows field by field what changed beside the owner's text, with "apply mine on top" or "discard mine" (BG-2); a reconnect reads the events after the view's seq and refetches, or reloads past 500 (LV-5; "Not live" stays at 2.5 s for E5.4) | task.move, task.ready, unready, block, unblock, drop, reopen, review.accept, review.request_changes, task.decide_approval, attempt.release with force, event.list (yes) |
| **W5-12** | opus/medium | W5-01, W4-16 | Retire `/live` (E5.7, S-22): the page, its handler and tests go; the deploy smoke checks the List behind sign-in and, with the smoke agent credential, that the smoke task's changes reach an open List live (metrics), and the window checks the 5xx rate. The poller's scripts ConfigMap in k8s follows (ergon namespace only) | system.health (yes). **Done** (W5-12a to W5-12c) |

**Phase 4 rows that start now** (the rest are cut by W4-00, FT-l):

| Task | Lane | After | Covers | Goal | Done when |
|---|---|---|---|---|---|
| **W4-00** | opus/medium | | Phase 4's other stories | Cut the rest of phase 4 into rows under FT-a to FT-n: results, questions, review, changes under a worker, stuck as data, C-12 and C-15 to C-19, P-18, the dispatcher's stage 2 | Section 5.3.1 merged |
| **W4-01** | opus/high | | C-01 to C-05, S-11; E4.2 | Claim and lease: the attempts table, `queue.claim`, `queue.peek`, `attempt.start`, `attempt.heartbeat`, `attempt.release`, `lease.sweep` on both surfaces | Their acceptance criteria pass; E4.2's race test is green. **Done** (W4-01a to W4-01j) |
| **W4-02** | sonnet/medium | | S-18; E7.3 (was E4.5) | The restore drill on scratch storage; no Ergon code | The drill is on record within 10#8's targets, or a decision changes them. **Moved to phase 7** (W4-17d): run in the final UAT |
| **W4-03** | sonnet/medium | | S-19 (the lease alert comes with W4-01) | Logs, metrics and alerts of 10#7 | Each alert has fired once from an induced condition or a rule test. **Done** (W4-03a to W4-03c) |

**Decisions of this cut.** Kept unchanged: CI green on every required check before a merge; a
security review of every workflow change; release-please and the 15-minute stability window; both
surfaces, black-box acceptance and the generated refusal and no-leak suites for every new operation;
append-only migrations; E4.2's race test.

| Id | Decision | Was |
|---|---|---|
| FT-a | Phase 3's tail, phase 4 and phase 5's core run side by side; only a true dependency orders rows. A phase may be cut while the one before runs, and a row that needs no cut starts before it | PH-13, P3-a |
| FT-b | The diff budget stays 400 lines for operation rows; dashboard rows and test-only diffs may carry `size-exception` up to 800 lines without a split | Rule 8 |
| FT-c | One Opus task per phase gathers the evidence and reviews the exit (W3-14 and W3-15 become one row); it runs beside the next phase and blocks nothing else | W2-47 and W2-48 as two rows; Fable |
| FT-d | A decision goes in the pull request body and know's log; `decisions.md` is brought up to date once, at the phase's exit. A decision that changes a doc's contract is written into that doc in its own pull request | A decisions.md row per pull request |
| FT-e | Evidence and control-state rows are written at the phase's exit, not per row | Per row |
| FT-f | No Fable review until v1; reviews run on Opus | Fable exit reviews |
| FT-g | No cap on tasks in flight; a branch is rebased and merged when green (P3-e, P3-f) | Rule 7 |
| FT-h | A dashboard row ships a component test (data, empty, error) and a page handler test, with labelled controls and markers that are not colour alone. The criterion tests of O-stories, the WCAG audit, the keyboard walk, the speed numbers and the browser path (E5.1 to E5.3) are W5-10's | CT-1 per row |
| FT-i | Start classes (now, cut, line) are retired: every row merges when green | P2-a, P3-b |
| FT-j | A phase's exit needs one green `property-long` run on its exit commit; the nightly run goes on and a red night is fixed first. Operation rows still add their model action | E2.3's three consecutive runs |
| FT-k | The worker who merges a dashboard row merges the release pull request outside a pin-poller window, so the slice reaches the cluster within the hour | Rule 5 |
| FT-l | W4-01 to W4-03 start before W4-00's cut; W4-00 cuts the rest | PH-13 |
| FT-m | The dashboard's first versions use menus not drag, a reload not the field-by-field conflict view (BG-2), a full reload on reconnect (LV-5) and a server-derived action menu (V-2); the full forms land by W5-10 | 07#3.2, 07#6, 07#9 in full from the first row |
| FT-n | A workflow change merges after one independent subagent security review (owner grant 2026-12-13); no owner-merged batches | Rule 4 |

### 5.5 Phase 6: flow observability

**Goal.** Slow and stuck work shows itself, and the owner can read how work flows.

**Stories (9).** O-08, O-09, O-12, O-13, O-17, O-18, O-19, O-20, S-17.

**Operations.** `flow.summary`, and `view.save`, `view.delete`, `view.list` (F-04).

**Exit test E6** (fixed 2026-12-11):

- **E6.1 The stalled task (R-84's test).** On the cluster, a made-up task is claimed and its
  holder stops sending heartbeats. With no terminal opened and no reload, the List and the Board
  show its stuck marker with the reason in words within 10 minutes 30 seconds of the last
  heartbeat (the late threshold plus one refresh), and the stuck count rises. One heartbeat
  clears the marker live (measure M2).
- **E6.2 Flow numbers.** For a fixed made-up event history, throughput, cycle time, lead time
  and work in progress equal the values worked by hand from the definitions of 07#10 (golden).
- **E6.3 Take-back.** A task taken back in the pane (O-17) is refused to its holder at the
  holder's next call, within one heartbeat interval (S-28).
- **E6.4 Saved views and addresses.** A saved view reopened from its address restores filters,
  sort, grouping and the open pane; a changed threshold is an audited event and moves the markers.
- **E6.5** E5.1, E5.2 and E5.4 hold for the views this phase adds (Workers, Flow, Settings).

**Status (2026-12-15): phase 6 done** (decision W6-11a; W6-11, the exit review on Opus, FT-c, FT-f). Exit line: main `ea3d84a` (W6-08's last pull request) plus the W6-11 pull request, which adds only tests, one focus rule and docs. E6.1 met: on the cluster (0.29.0) a made-up task claimed by the smoke agent read `heartbeat_late` "no heartbeat for 10 min" 601 s after its last heartbeat (late threshold 600 s, read every 15 s), the stuck count of `flow.summary` went 0 to 1, and one heartbeat cleared both (M2: 601 s to the flag; the open List adds at most one 30 s refresh); TS-10 shows the marker on an open List with no reload and clears it after one heartbeat in 0.9 s. The owner's own look at the marker in a signed-in browser on the cluster is owed to their next session (W5-15a: one web login). E6.2 met (W6-02's golden, through `flow.summary` in W6-04). E6.3 met (`O17_AC3`, W6-10). E6.4 met (TS-10 reopens a saved view from its address; `O13_AC3` audits a changed threshold and `O13_AC1` sees it move the markers at the next read). E6.5 met: the nine stories are `done` with a named test per criterion (`tools/stories` clean), TS-10 audits Settings, Workers and Flow with no WCAG 2.2 AA violation and walks each by keyboard (Flow's date fields gained a focus ring), and the three pages share the frame whose "Not live" W5-10 measured. `property-long` on the exit commit: scheduled run 49626939493 on `ea3d84a`.

### 5.5.1 Phase 6 cut into tasks

Cut on 2026-12-15 (know task 20261215-63) while phase 5's exit (W5-15) waits on owner steps, under
FT-a to FT-n of 5.4.1 (the owner: "Keep moving"; functional over perfect). Phase 6 may start: W4-01
has merged. Columns as 5.2.1. `W6-nn` is a phase 6 task, `P6-x` a decision of this cut. Every row
merges when green and, if it changes behaviour, its release pull request merges outside a pin-poller
window (FT-k). Rows that touch the List, Board, task page or Waiting on me build on the UI polish
tokens and component classes (`resources/css/app.css`, `Marks.tsx`; ergon #379 on) and rebase onto
the polish pull requests (#383 Board, #384 task page, #385 Waiting) that are still open when they start.

What phase 5 already left on main, so no row rebuilds it: settings for every threshold of 07#11
(`setting.set`, audited); `lease_state` on every attempt (live, late, expired); `attempt.release`
and `task.block` with `force` and the `attempt.stale_call` refusal (S-28, built in phase 4); the
30 s refetch and the not-live marker (W5-04); `/t/{key}` and filter addresses in the query (W5-01).

| Task | Lane | After | Covers | Goal | Done when |
|---|---|---|---|---|---|
| **W6-01** | opus/high | | 02#15 `flags` and `attention`; O-08 criteria 1 to 3 (core), O-09 criteria 2 and 3 (fixed thresholds); S-17 (server side) | Flags computed at read in core from stored fields, events, settings and the clock: every code of 02#15 with `code`, `level`, `since` and its sentence in words ("no heartbeat for 14 min"); `attention` from them; blocked's quiet time (DV-04). On `task.get`, `task.list`, `task.search` and `task.bundle` on both surfaces, and an `attention` filter (`stuck`, `slow`) on `task.list`. Slow thresholds are the fixed ones of 7.3 until W6-04 | A table test per flag code (on, off, cleared by the data); `needs_owner` never carries the lease flags (CL-7); the filter in the property model; parity and goldens updated. **Done** (W6-01a to W6-01d) |
| **W6-02** | opus/medium | | 07#10 (definitions); E6.2 | The flow numbers as pure core code over an event history: stays and time in status, done-in-period, throughput, lead, cycle, wait before work, WIP now and per day, nearest-rank median and 85th percentile, "too few (n)" under `flow.min_samples`, days in `instance.time_zone`; parents left out (DV-10) | A golden history whose numbers were worked by hand from 07#10 (E6.2) passes; mutation and coverage floors of a new package met; no route or tool calls it yet. **Done** (W6-02a to W6-02c) |
| **W6-03** | opus/medium | | O-12 criteria 2 and 4 (core), O-19 criterion 2 (core); F-04; SV-2, SV-4 | Saved views: migration `views` (07#8's fields), `view.save` (replace with `expected_version`, a name in use refused `duplicate`), `view.delete`, `view.set_default`, `view.move` on the dashboard surface and `view.list` on REST too, the three built-ins (Stuck, Active, All open: hidden, never deleted). Each with its model action, refusal and no-leak rows | Their criteria pass at the core and REST layers; deleting one leaves the others unchanged. **Done** (W6-03a to W6-03c) |
| **W6-04** | opus/medium | W6-01, W6-02 | `flow.summary`; O-09 criterion 1; O-20 criteria 1, 2, 4 (core); AG-1 to AG-5 | `flow.summary` on REST and MCP (07#10: counts by status, lane, group and flag, slow and stuck, waiting on owner, the 50 that need attention; with a period, the numbers of W6-02) under the List's filters; adaptive slow thresholds from completed stays, recomputed at most every 10 minutes, the flag saying "(default threshold)" under `flow.aging.min_samples`; the frame's counts read it | E6.2 holds through the operation; AG-2's bounds tested; MCP answer within its 05#9 budget at 1,000 tasks. **Done 2026-12-15 (W6-04a to W6-04c; #427, #428, #431 to #434)** |
| **W6-05** | sonnet/medium | #383 for the Board part | O-18; 07#3.4 | The Workers page `/workers`: agents with their open attempts, lease state in words, time since heartbeat, progress note, nudges; idle within `dashboard.idle_window_hours`, else "Not seen recently"; hold and unhold; the lanes table with "waiting — nobody pulling". Reads only `actor.list`, `attempt.list`, `queue.peek` (all on main). The Board grouped by holder (O-18 criterion 1) as its own commit, on #383's Board | FT-h's component and page tests; a late or expired holder is not counted as working. **Done 2026-12-15 (W6-05a, W6-05b)** |
| **W6-06** | sonnet/medium | | O-13; 07#3.6 (thresholds only) | The Settings page `/settings`: every threshold of 07#11 with its value, edited by `setting.set` with a reason; whole minutes, 0 only for ageing (off); a refusal names the reason and keeps the old value. Measured median and 85th percentile beside each come with W6-08 | FT-h's tests; a changed threshold shows in the task's history as `setting.set`. **Done** |
| **W6-07** | opus/medium | W6-01; #383, #384 | O-08 criteria 4 to 6, O-09 criterion 1 (page), S-17 | Stuck and slow markers on List rows, Board cards and the task page, shape and words beside colour; hover or the page says the flag's sentence; the stuck count in the frame from every view, one click to `attention=stuck`; a failed refresh keeps the last markers and says they are not current | FT-h's tests; TS-10 sees a planted late heartbeat marked and cleared after one heartbeat with no reload. **Done** |
| **W6-08** | opus/medium | W6-04, W6-06 | O-20; 07#3.5; 07#3.6 (measured values) | The Flow page `/flow`: period 7, 30, 90 days or a range, the List's filters, throughput per day, cycle and lead time, wait before work, WIP now and per day, time in status, counts by flag, each number linking to its tasks, a trend against the previous period; "too few (n = 3)"; refresh at most once a minute. The Settings page gains the measured times | FT-h's tests; each number's link opens a List of exactly the tasks it counted. **Done 2026-12-15 (W6-08a, W6-08b)** |
| **W6-09** | opus/medium | W6-03; #383 | O-12, O-19; SV-1 to SV-3; 07#3.7 | Saved views in the pages: Save and Save as, "modified" after a change, the views menu, the default view opens at `/`, `/views/<slug>`, `task=<key>` opens the pane on any address, "No saved view named …" and "No task ERG-999" pages (not error pages) | E6.4's first half (reopened from its address: filters, sort, grouping, the open pane) in TS-10. **Done 2026-12-15 (W6-09a, W6-09b)** |
| **W6-10** | sonnet/medium | #384 | O-17; E6.3 | Take back in the task page: Release (with a reason, back to ready) and Stop (block with force) on a claimed task; "no longer claimed" when someone was first; the former holder's next heartbeat refused with the owner's words (core on main) | `O17_AC1` to `O17_AC4` pass; E6.3's timing (refused within one heartbeat interval) in a test. **Done** |
| **W6-11** | opus/medium | W6-01 to W6-10 | E6.1 to E6.5; DOD-P-1 to DOD-P-9; FT-c, FT-j | Phase 6's exit: the stalled-task run on the cluster (E6.1, measure M2), a changed threshold moving markers (E6.4), axe and the keyboard walk on Workers, Flow and Settings (E6.5), `property-long` green on the exit commit, the release, decisions swept into `decisions.md` (FT-d), evidence and the review | A verdict per E6 line; the pull request that marks phase 6 `done`. **Done 2026-12-15 (W6-11a)** |

**Decisions of this cut** (worker defaults the owner may overrule; also in know's log):

| Id | Decision | Reason |
|---|---|---|
| P6-a | Flags and `attention` ride on the existing task reads (W6-01); no flag operation of their own | 02#15: they are derived values of the task, read with it |
| P6-b | Flow numbers are pure core first (W6-02) and the operation second (W6-04), as the brief was (W3-01, W3-04) | The golden of E6.2 can start now; the operation waits only on flags |
| P6-c | The Settings page in phase 6 edits thresholds only; lanes, tag colours, deleted tasks, agents and tokens (the rest of 07#3.6) are not phase 6 stories and are left for phase 7 | Functional over perfect (owner); O-13 asks for thresholds |

### 5.6 Phase 7: v1

**Goal.** Ergon has carried real work as the source of truth, and what "production" needs is on
record. No new story; S-18 (backups and a proven restore) moved here from phase 4 (W4-17d).

**Exit test E7** (fixed 2026-12-11):

- **E7.1 Stage 2 exit test,** as written in 08#12: 50 tasks (decision E7.1a),
  with no task worked twice; no result or owner's answer lost; every outage replayed with no
  entry refused for a reason of crew's making; fewer than 1 in 50 attempts flagged late while
  its worker was alive; Conductor's turns per task no higher than before.
- **E7.2 Measures M3 to M5** (section 8) are reported from that period; M3 and M4 pass.
- **E7.3 Restore drill on record** (10#8, S-18; moved from E4.5 by W4-17d). The cluster's daily
  restore test is the drill (owner, ERG-2063): the newest backup is restored to scratch storage and
  the task, comment and event counts match production within its limits; date, restore point, time
  taken and data gap are recorded, and they are within the targets or the targets were changed by
  decision. No older than 90 days at `1.0.0`. Not asked: a start of the image on the restored data, or a chosen time.
- **E7.4 Runbook.** Every row of 10#10 is a full entry that has been run once.
- **E7.5 Standards.** The OSPS Level 2 report is stored (less what Q5 = A rules out, said in the
  README); every Scorecard check is at or above its v1 target in 09#2.4.
- **E7.6 The upgrade drill (B8)** has passed at least once (PH-09).
- **E7.7 Stage 3 measured.** The stage 3 entry measurement of 08#12 is done and its result is
  recorded as go or stay. Stage 3 itself is not part of v1. **Closed by decision E7.7a
  (2026-12-23): stay; the measurement was not run.**
- **E7.8 `1.0.0`** is tagged after E7.1 to E7.7 and E7.9, as a deliberate release, with the owner's yes
  (PH-11).
- **E7.9 Branch-Protection floor restored** (closed by decision ERG-1975c, 2026-12-25: it stays 3). `.github/scorecard-floor.json` holds Branch-Protection at
  its v1 target of 09#2.4 again (4), lowered to 3 until v1 by ERG-1039, and the published score meets it.

### 5.6.1 Phase 7 cut into tasks

Cut on 2026-12-15 (know task 20261215-98, Ergon ERG-1239) under FT-a to FT-n of 5.4.1. Columns as
5.3.1; `W7-nn` is a phase 7 task, `P7-x` a decision of this cut. Every row merges when green (FT-i).
**Start now** marks a row whose true dependencies are already on main. Rows marked *(know)* work in
the dispatcher's repository (rule 8), as W4-14 did. E7.1 counts 50 tasks, with no waiting period
on the calendar (E7.1a); every other row is built beside it (section 6).

**Status (2026-12-25).** Done: W7-01, W7-02 (the report's miscounts are fixed; the dispatcher's
late-heartbeat log line was installed on 2026-12-24), W7-03, W7-04 (50 tasks, ERG-1974), W7-05 (the
daily restore test counts, ERG-2063), W7-06, W7-07, W7-08, W7-09, W7-10 (2026-12-24, ERG-1973), W7-12
(the verdicts, and the owner's yes on 2026-12-25; ERG-1975). Closed by decision: W7-11 (E7.7a), E7.9
(ERG-1975c). Left: W7-13, the release of `1.0.0`.

W7-03 as run: every switch is in the dispatcher's configuration. 2026-12-20, stage `pull` with
assisted claims, lane `sonnet` (09:22 -0500), then lane `opus` two hours later (11:17);
2026-12-23 12:52 -0500, claims became automatic. Fable tasks are still started outside Ergon.

| Task | Lane | After | Covers | Goal | Done when |
|---|---|---|---|---|---|
| **W7-01** | sonnet/medium | | M4 and M5 baselines; E7.1, E7.2 | **Start now** *(know)*. Freeze the baselines of section 8 before G2 changes how tasks run: turns per task (M4) and the share of attempts ending without QUESTION or BLOCKED (M5) over the last 50 tasks dispatched from files, read from their result files and Conductor's log, with the script that read them | Baselines and the script stored in know's ergon project; the script reruns to the same numbers |
| **W7-02** | sonnet/medium | W7-01 | E7.1, E7.2; M3 to M5 | **Start now** *(know)*. The stage 2 report as a script: over a period it reads Ergon (`attempt.list`, `event.list`) and the task folders and reports each exit condition of 08#12 (tasks worked twice; results or answers lost; outages replayed and entries refused, by reason; late while alive per 50 attempts; turns per task), M3 (hand-written briefs in `pull`) and M5 beside its baseline | Runs on a scratch instance's history with a planted case of each failure and names it |
| **W7-03** | opus/medium | W4-17 (E4 passed, ERG-1238) | G2; 08#12 "the day of the switch" | The switch to stage 2: the four steps of 08#12 on a quiet day, lane `sonnet` first (the pilot), the other lanes when it has finished 10 tasks with none worked twice and no result lost (section 6). The owner is told the day (section 11) | Every lane on `pull`; the day recorded in the chronicle; the date starts E7.1's clock |
| **W7-04** | opus/medium | W7-02, W7-03, 50 tasks on `pull` | E7.1, E7.2 | Read the stage 2 period with W7-02's report; any failed condition is fixed and the period restarts from the fix (08#12); a drop in M5 of more than 15 points opens the bundle investigation (C-06) first | A verdict on E7.1 and E7.2 with the report stored in evidence |
| **W7-05** | opus/medium | owner credential (W4-02), ERG-1140 | E7.3; S-18; 10#8 | The cluster's daily restore test as the drill (owner, ERG-2063): the newest backup recovered to scratch storage, task, comment and event counts compared, restore point, time taken and data gap recorded, scratch deleted. Not part of it: a chosen time, a start of the image | One recorded drill within the targets of 10#8 (or the targets changed by decision). **Done 2026-12-24** (ERG-2063, a run started by hand); the first scheduled run to count Ergon's rows passed on 2026-12-25, 05:15Z |
| **W7-06** | sonnet/medium | | E7.4; 10#10 | **Start now.** Each row of 10#10 not yet a full entry in 10.1 (Agents report 401, Board does not update live, Leases expiring, Signals late, 400 on every request, Migrate failed) becomes one, and is run once on a scratch instance by inducing it (a revoked token, Reverb stopped, a late lease, a wrong host, a failing migration). "Restore needed" is 10#8: the daily drill recovers the newest backup only; a chosen time and a start of the image have not been run (ERG-2063) | Every row of 10#10 is a full entry with the date it was run |
| **W7-07** | sonnet/medium | | E7.5; OSPS L2 GV-01.01/02, GV-03.02, SA-03.01, VM-01.01, VM-03.01, VM-04.01 | **Start now.** The Level 2 documents of 09#2.4 checked against the stored OSPS report and completed: `MAINTAINERS.md` (on main) and `SECURITY.md` (on main) re-read for GV-01 and VM-01/03; the contributor guide gains its acceptance rules; a security assessment (SA-03.01, none yet); how advisories are published | Each control met in the OSPS report or named in the README as ruled out by Q5 = A |
| **W7-08** | sonnet/medium | | E7.5; OSPS L2 LE-01.01 (DCO, CO-b; 09#7) | **Start now.** A sign-off on every commit: the DCO check as a required status, the agents' commit path signing off, and history before the cut-in date named in the README. A workflow change: one independent subagent security review first (FT-n) | A pull request without sign-off is refused; LE-01.01 met in the report |
| **W7-09** | sonnet/medium | W7-07, W7-08 | E7.5, E7.9; 09#2.4; ERG-1039 | Scorecard at v1: the OSPS report (already stored by `scheduled.yml`) run at Level 2; `scorecard-floor.json` raised to every v1 target of 09#2.4 (Branch-Protection back to 4, E7.9; CII-Best-Practices 5 once the owner has registered the badge, an outward act; both dropped by ERG-1975c; Maintained under P7-b) | `just scorecard-floor` green at the v1 targets; the stored report shows Level 2 less what Q5 = A rules out |
| **W7-10** | sonnet/medium | a Laravel Go release after the pinned one | E7.6; B8; S-29 criterion 2; PH-09 | The upgrade drill: bump the framework pin by the documented steps (D-26); no file under `internal/` changes and the suites pass. If no release exists by W7-12, PH-09 applies and the verdict says so | B8 passed and recorded, S-29 done, or PH-09 recorded in W7-12's verdict |
| **W7-11** | opus/medium | W7-03 | E7.7; 08#12 stage 3 entry | *(know)* The stage 3 measurement: the tokens the Ergon tools add to a worker's context, prompt-cache sharing across workers started at different times, and a 10-task trial in which every result arrives as the worker's own call or through the fallback | The result recorded as go or stay, with the token number the owner is asked to accept |
| **W7-12** | opus/medium | W7-04 to W7-11 | E7.1 to E7.9; DOD-P-1 to DOD-P-9; FT-c, FT-j | Phase 7's exit as the final UAT: the newest recorded run of the daily restore test cited (E7.3, no older than 90 days at `1.0.0`), one green `property-long` on the exit commit, `decisions.md` swept (FT-d), S-18 and phase 7 `done` in traceability (its proof counts from outside this repository, ERG-1975b), evidence and review | A verdict per E7 line; the owner's yes for `1.0.0` asked (section 11) |
| **W7-13** | sonnet/low | W7-12 and the owner's yes | E7.8; PH-11 | Release `1.0.0` (release-please `Release-As`), outside a pin-poller window (FT-k); the deploy's stability window passes | `v1.0.0` tagged, signed and running on the cluster |

**Decisions of this cut** (worker defaults the owner may overrule):

| Id | Decision | Reason |
|---|---|---|
| P7-a | E7.9 is added to the exit test: the Branch-Protection floor goes back to 4 before `1.0.0` (W7-09) | ERG-1039 lowered it to 3 "until v1"; without an exit line the restore has no owner |
| P7-b | Scorecard's Maintained check scores 0 until the repository is 90 days old (09#2.4), about 2027-03-11. If `1.0.0` comes before then, its floor stays 0 and the README says why; it is raised to 10 at the first floor run after that date | A calendar wait must not hold v1; the floor moves only up, so raising it later is in the rules |
| P7-c | The rest of 07#3.6 (lanes, tag colours, deleted tasks, agents and tokens on Settings; P6-c) is not on phase 7's exit path; it goes after v1 (section 12) | Phase 7 has no new story (5.6) |
| P7-d | Baselines (W7-01) and the report (W7-02) start before G2 | The baselines are "before G2"; frozen now, they cannot be read off a changed process |
| P7-e | The restore drill is the cluster's daily restore test, so it has no rehearsal and no separate final run; W7-12 cites the newest recorded one (changed by ERG-2224; it was two runs) | The owner: "The daily restore test counts." (ERG-2063) |

## 6. Cut-over gates

The stages, their needs and their ways back are 08#12. This section only says when each switch
may be thrown. A gate is a switch in the dispatcher's configuration, not a build phase.

| Gate | Switch | May be thrown when | Way back |
|---|---|---|---|
| **G1** | `off` to `register` | E3 has passed | Set the switch to `off`; nothing depended on Ergon |
| **G2** | `register` to `pull` | E4 has passed (which includes the stage 1 exit test and the alerts; the restore drill is E7.3, W4-17d). One lane first (08#12 recommends the most mechanical lane); the other lanes follow when that lane has finished 10 tasks with none worked twice and no result lost | Set the switch to `register` when no attempt is open |
| Stage 3 | `pull` to `direct` | Not planned: E7.7 is closed as stay (E7.7a). Reopening needs the measurement and the owner's yes to the token cost | Set the switch to `pull` |

Phases 5 and 6 are built while stage 2 runs, so
the dashboard is built against real work, and Ergon's own build tasks are among the tasks it
hands out. If stage 2 has to be switched back, phases 5 and 6 carry on: they need Ergon's data,
not the switch.

## 7. Stories by phase

The row-by-row table is `requirements/traceability.md` section 1.

| Phase | Producer | Consumer | Observer | System | Total |
|---|---|---|---|---|---|
| 1 | | | | S-01, S-21, S-23, S-24, S-29 | 5 |
| 2 | P-01, P-02, P-03, P-06 to P-08, P-10, P-12, P-13, P-14, P-16, P-17, P-20, P-21, P-22 | | | S-02, S-03, S-04, S-05, S-07, S-09, S-12, S-14, S-32 | 24 |
| 3 | P-04, P-05, P-09, P-11, P-15 | C-06, C-07 | | S-06, S-08, S-10 | 10 |
| 4 | P-18, P-19 | C-01 to C-05, C-08 to C-19 | | S-11, S-13, S-19, S-20, S-25, S-26, S-27, S-28, S-31 | 28 |
| 5 | | | O-01 to O-07, O-10, O-11, O-14, O-15, O-16 | S-15, S-16, S-22, S-30 | 16 |
| 6 | | | O-08, O-09, O-12, O-13, O-17, O-18, O-19, O-20 | S-17 | 9 |
| 7 | | | | S-18 | 1 |
| | 22 | 19 | 20 | 32 | 93 |

**Stories that start before their phase (PH-02).**

| Story | Done in | Starts in | What lands early, and what waits |
|---|---|---|---|
| S-16 Every page works with the socket off | 5 | 1 | The skeleton page is tested with no socket server from phase 1; the story closes when the phase 5 views pass |
| S-18 Backups and a proven restore | 7 | 1 | Continuous archiving and the stale-backup alert from the first deploy; the drill is the cluster's daily restore test, cited in the final UAT (E7.3, ERG-2063) |
| S-19 Logs, metrics, alerts | 4 | 1 | Logs, the metrics listener and five alerts in phase 1; the lease series, its alert and F-07 need leases |
| S-20 No secret or owner content in logs | 4 | 1 | The secret-scan canary in phase 1; the token and owner's-words log checks from phase 2 (E2.9); it depends on S-19 |
| S-22 Stability window or rollback | 5 | 1 | Health, restarts, new error kinds, error rate and rollback in phase 1; the MCP call in phase 3; the smoke task in phase 4; "an open list page" needs O-01 |
| P-09 Write the work contract | 3 | 2 | Criteria 1 and 4 (the fields stored as written) in phase 2, W2-30; criteria 2 and 3 need the rendered brief (`task.bundle`, F-01, E3.4). P-17 depends on criterion 1 only (P2-d) |
| P-18 Close a task that will not be worked | 4 | 2 | Criteria 1 to 3 in phase 2, W2-36; criterion 4 needs a held task (phase 4) |
| S-08 Limits | 3 | 2 | Body, field, list and rate limits in phase 2; file limits need uploads |
| S-13 Signals carry no content | 4 | 2 | The allow-list and its check in phase 2; the beat needs heartbeats |
| C-16 Act under my own identity | 4 | 2 | Actors, worker label and session reference in phase 2; its first criterion names claims and results |
| S-26 Journalled writes replay once, in order | 4 | 3 | The journal for filings in phase 3 (stage 1); "a claim is never journalled" and its dependency S-25 need the queue |
| O-19 Link straight to a task or a view | 6 | 5 | Addresses for tasks and filtered views in phase 5; saved views are O-12 |
| S-29 The core stays free of the framework | 1 | | Criterion 2 (the upgrade drill) runs when a framework release exists (PH-09) |

**Operations shipped by rule or by a late owner answer (traceability section 2; PH-10).** `question.withdraw` ships in
phase 4 with the question tasks, tested against rule Q-7. `comment.edit` ships in phase 5 with
O-14, whose criterion 5 is the owner editing their own comment with the old text kept (owner,
2026-12-11). The `view.*` operations, which F-04 put in the catalogue, ship in phase 6 with O-12
and O-19. Every catalogue operation ships in v1.

## 8. Measures for roadmap item R-84

Fixed here, before any build phase (the item's plan section points to this table).

| Id | Measure | Baseline | Threshold | Read at |
|---|---|---|---|---|
| M1 | Lines of the owner's request with a doc, a story and a phase | none | all of them | E0.2 |
| M2 | Time from a holder's last heartbeat to the stuck marker showing, with no terminal and no reload | today: found by probing tabs | at most 10 min 30 s | E6.1 |
| M3 | Tasks dispatched in `pull` mode whose brief was written by hand | today: every brief | none, over the stage 2 period | E7.2 |
| M4 | The stage 2 exit conditions of 08#12 (no task worked twice; nothing lost; late-while-alive under 1 in 50; turns per task no higher) | the last 50 tasks dispatched from files before G2, for turns per task | each holds | E7.1 |
| M5 | Share of attempts that end without a QUESTION or BLOCKED signal | the same share over the last 50 tasks dispatched from files before G2, read from their result files | reported beside its baseline. A tripwire, not a proof: a drop of more than 15 points opens an investigation of the bundle (C-06) before `1.0.0` | E7.2 |

M5 has no pass mark because two samples of about 50 cannot show a difference smaller than
roughly 15 points, and "the worker lacked context" cannot be read from a signal without
someone's judgement. It is kept because the item's hypothesis names it.

## 9. Numbers that a phase settles

| Number (provisional in its doc) | Settled by |
|---|---|
| Process requests and limits (10#5); PostgreSQL version; metric and command names | E1.9 |
| Commit to fresh props, 2 s (06#7) | W1-17 (R1), confirmed at E5.3 |
| MCP and bundle budgets (05#9, 05#10, 04#8) | E3.2 |
| Attachment limit 25 MB with flat memory (AT-1; the owner accepted 25 MB) | W1-08 (B3), confirmed at E3.5 |
| Restore targets: 5 minutes lost, 1 hour to restore (10#8) | E7.3, for the newest backup only |
| Late heartbeat, 10 minutes (DV-01), and the dispatcher's own tab rule | E7.1 ("fewer than 1 in 50") |
| List speed with 1,000 tasks (07#12) | E5.3 |
| Test-strength floors (03#6) | Hold from the first commit; raised by ratchet at each exit (DOD-P-4) |

## 10. Fix items and the phase that needs them

All thirteen were applied in phase 0 (traceability section 6, "Status"). The table says which
phase relies on each, so that the phase's first task re-reads those sections before it cuts tasks.

| Relied on by | Fix items (traceability section 6) |
|---|---|
| Phase 1 | F-08 (environment table, alerts), F-09 (role map: `transport`, `harness`; closure check) |
| Phase 2 | F-04 (`credential` in the entity list), F-10 (where the token guard lives), F-11 (TS-4, TS-6, TS-12 wording) |
| Phase 3 | F-01 (the bundle's brief form), F-03 (`attachments.max_total_bytes`) |
| Phase 4 | F-02 (the beat), F-03 (sweep grace, CL-2, I-8), F-05 (STATUS values and REASON), F-07 (lease alert), F-13 (`attempt.list` filters) |
| Phase 5 | F-12 (`event.list` read in process) |
| Phase 6 | F-04 (`view` and its operations), F-06 (30 s refresh) |

## 11. What the owner decides, and when

| When | What |
|---|---|
| End of phase 0 | Approve the doc set and this roadmap (E0.5), including the two changes to the draft order (PH-05, PH-06) |
| Start of phase 1 | The outward acts of W1-00. During phase 1: run the secrets script from a terminal (W1-14) and allow the poller's credential to change the one pin file (W1-15) |
| During phase 1, only on failure | A failed Part A check, or a B or R check whose fallback fails (4.3) |
| G2 | Nothing to decide: the gate is a test. The owner is told the day of the switch (08#12) |
| Near v1 | Registering for the best-practices badge (09#2.4: an outward act). Dropped (ERG-1975c) |
| End of phase 7 | The yes for `1.0.0` (E7.8), given 2026-12-25. Stage 3 is closed as stay (E7.7a) |

Already decided on 2026-12-11 and used here: Q5 = A (agents merge on green), Q-CI-1 = B, Q-CI-2
= B, PQ-1 = A, soft delete only, 25 MB per attachment, the owner may edit their own comments,
the break-glass reason is optional.

## 12. After v1

Not planned in phases, in the order they are likely to be asked for: stage 3 (workers call Ergon
themselves); agent kinds other than Claude Code (the schema names the kind; D-10); reach from
outside the LAN (D-16: a public route and OAuth on the MCP server); a second instance or web
process (06#9); phone notifications; imports from other task lists. Each becomes a roadmap phase
only by the owner's request.

## 13. Decisions made here

Also in `decisions.md` (PH-01 to PH-16; worker defaults, reversible until the owner approves this
doc).

| Id | Decision | Reason |
|---|---|---|
| PH-01 | Seven build phases after phase 0, in the draft's order and with its numbers | Docs 04 and 05 already cite build phases 2 and 3; the order puts each persona's needs after what they depend on |
| PH-02 | A story's phase is the one in which its last criterion can hold; a part delivered earlier is listed as "starts in" and is not counted done | DOD-P-1 counts whole stories; ten stories cut across phases and would otherwise be done on paper only |
| PH-03 | The walking skeleton is a probe that implements no story and is deleted at the start of phase 2 | A thin slice of P-01 would leave a story half done in phase 1 and fail the criterion-to-test check; the risk check needs the seams, not the feature |
| PH-04 | The skeleton's page stays, signed-in and with no task content, until O-01's list replaces it in phase 5 | Realtime is the check that returns to the owner (A2); it must keep being proven while phases 2 to 4 change the pipeline and bump the framework |
| PH-05 | The MCP adapter is built at the start of phase 2 and every operation lands on both surfaces in one change; phase 3 is MCP in real use and the rest of filing | D-03 and DOD-S-12 ask for parity per story; REST first would need an exception to the definition of done for a whole phase. Changes the draft, which had MCP in phase 3 |
| PH-06 | Cut-over stages are gates between phases: G1 after E3, G2 after E4 with one lane first, the stage 2 exit inside E7, stage 3 after v1 | The queue is the riskiest part and should meet real work early; the two-week soak then overlaps phases 5 and 6 instead of following them; the files stay as mirror and outage mode. Changes the draft, which made Ergon the source of truth in phase 7. To undo: move G2 to the start of phase 7; no other line changes |
| PH-07 | The first restore drill, the alerts and the outage journal are conditions of G2 (stories S-18, S-19, S-25, S-26 in phase 4); a second drill is in E7. The restore drill part is changed by W4-17d: the one drill is E7.3 | They matter from the day losing Ergon costs work, which is G2, not v1 |
| PH-08 | S-28 is built in phase 4 although it lists O-17 (phase 6) as a dependency | Its criteria use only forced operations that ship in phase 4, and stage 2's entry test needs a forced stop to reach the tab. The story's dependency line should read C-04, C-05 (section 14) |
| PH-09 | The upgrade drill (B8, S-29 criterion 2) runs at the first framework release after the skeleton exists and at every bump after it. The phase open at that time cannot exit until it passes, and `1.0.0` is not tagged before it has passed once | It cannot be run before a release exists; 09#2.3 asks that Ergon's 1.0 wait until the risk check has held |
| PH-10 | Every catalogue operation ships in v1: `question.withdraw` in phase 4, `comment.edit` in phase 5, `view.*` in phase 6 | Traceability section 2 left this to T17; the owner's answer on comments settles `comment.edit` |
| PH-11 | `1.0.0` is tagged at the exit of phase 7, with the owner's yes; every phase exit before it is a 0.x minor release | 09#2.3 leaves the placing to T17; a public 1.0 is an outward statement |
| PH-12 | R-84's measures and thresholds are M1 to M5 of section 8; M5 is a tripwire with no pass mark | The item's metrics were provisional until this task; M5's samples are too small for a threshold, and its judgement is not objective |
| PH-13 | Phase 1 is cut into tasks now; each later phase is cut by its own first task | Later cuts depend on what phase 1's risk check and each phase's lessons change |
| PH-14 | Each provisional number is settled by the exit line named in section 9 | A number nobody is assigned to measure stays provisional for good |
| PH-15 | Dispatcher-side work is cut as tasks of phases 3, 4 and 7 but follows its own repository's gates | It is not Ergon's code (08#13) |
| PH-16 | The first task of each phase re-reads the doc sections its fix items changed (section 10) before it cuts tasks | The fixes landed after the stories were written; a task cut from the older wording would build the wrong thing |

## 14. Notes for other docs (not edited here)

All six applied by the doc review T19 (2026-12-11).

1. `requirements/system.md` S-28: "Depends on" should read C-04, C-05 (PH-08).
2. `requirements/traceability.md` section 2 still lists `comment.edit` with no story, and RQ-05
   says it stays without one; since the owner's answer it belongs to O-14 (criterion 5).
3. `03-definition-of-done.md` TS-15 and DOD-R-8 and `10-hosting-and-deploy.md` section 9 say "the
   Observer's list"; until phase 5 that is the skeleton page (PH-04).
4. `03-definition-of-done.md` section 3, "Phase 1 adds": the risk check is 01#13 and 06#11, not
   only the one in `decisions.md` (Q1).
5. `09-repo-guard-rails.md` section 9 step 5 points to "plan section 7" for the risk check; it
   is section 4.3 here.
6. `00-product-brief.md` item 11 ("The road") can be written from sections 1 and 11 here (T18).
