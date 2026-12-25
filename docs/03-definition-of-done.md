# Definition of ready, definition of done and test strategy — Ergon

Doc 3 of the Ergon doc set (task T05, 2026-12-11). It settles when a story may be built, when a
story, a build phase and a release are done, and how Ergon is tested. It moves into the public
repo's `docs/` in build phase 1 (D-02), so it holds nothing private (D-19).

## 0. How to read this doc
- Every line has an id (`DOR-n`, `DOD-S-n`, `DOD-P-n`, `DOD-R-n`, `TS-n`) so a review, a pull
  request or a phase exit test can cite it. Ids are never reused or renumbered.
- **Control** names the control the line rests on: `A1`…`H7` from the guard-rails lexicon
  (deterministic controls; the tool for each is chosen in `09-repo-guard-rails.md`, T14) or
  `T1`…`T7` from the test-strength controls. "—" means no control exists: the line is checked
  by review or by a named custom check, and says which.
- **Check** says how the line is verified: `gate` (CI fails the change), `script` (a custom
  check, to be written in the phase named), `review` (a person or reviewing agent reads it),
  `look` (one look at a running screen).
- Words: Producer, Consumer, Observer as in `../plan.md` section 1. Field and status names follow
  the glossary in `02-domain-model.md` (T01); until it lands they are seed names, marked (seed).
- Numbers marked *provisional* are starting points; T17 may change them when it fixes phase exit
  tests. A floor only moves toward its target (G10).

## 1. Definition of ready (a story may enter a build phase)

| Id | Rule | Control | Check |
|---|---|---|---|
| DOR-1 | The story is in `requirements/` in the README's format, with an id, priority and size S or M (an L is split first) | — | review |
| DOR-2 | It passes the INVEST check in `requirements/README.md`; every criterion is Given/When/Then and at least one covers an unhappy path | — | review |
| DOR-3 | `requirements/traceability.md` maps it to a doc section and a build phase (T16, T17) | — | script (phase 1: every story id appears in the table) |
| DOR-4 | Every story it depends on is done, or is in the same phase and ordered before it | — | review |
| DOR-5 | Every operation it needs is in the operations catalogue (`02-domain-model.md`) and in both the API and MCP docs, or the story says it adds one to all three (D-03) | D6 contract and schema lock | review |
| DOR-6 | No owner question blocks it (`decisions.md` open questions); a choice that is the owner's is asked, not guessed | — | review |
| DOR-7 | Numbers in its criteria (sizes, timings, thresholds) carry a value, marked provisional where they are | — | review |
| DOR-8 | It names its data handling: what it stores, whether any field can hold the owner's words or file contents, and what may appear in logs | — | review |
| DOR-9 | Its test plan is written in the story's task brief: which layer (section 5.1) proves each criterion | — | review |

A task cut from a story (by T17 or later) is ready when its brief has every field Conductor's
brief template has (goal, scope, allowed changes, verification, prohibited, data handling, known
context, escalation) and its verification names the `TS-` and `DOD-` ids it must meet.

## 2. Definition of done: a story
A story is done when every line holds for the change that delivers it.

**Code and gates**

| Id | Rule | Control | Check |
|---|---|---|---|
| DOD-S-1 | The single entry point (`check`) is green locally and in CI on the merge commit's parent; no gate was loosened, skipped or newly suppressed to get there | H5 entry point, G4 merge protection, G10 baseline guard, G11 gate config integrity | gate |
| DOD-S-2 | Each new suppression names the rule and gives a reason, and no suppression is unused | G9 suppression audit | gate |
| DOD-S-3 | The task core, REST and MCP packages import nothing from the web framework; only the named adapter packages cross the seam (D-21) | D1 dependency rules, D2 module boundaries | gate |
| DOD-S-4 | New code meets every target from its first commit; nothing enters a baseline | guard-rails standard, G10 | gate |
| DOD-S-5 | Commits follow Conventional Commits and land on a linear main | G1 commit message format, G3 history shape | gate |
| DOD-S-6 | The diff touches only what the story and its brief name | G5 pull request rules (size budget) | gate + review |

**Behaviour and tests**

| Id | Rule | Control | Check |
|---|---|---|---|
| DOD-S-7 | Every acceptance criterion has at least one test, named with the story id and criterion number (`C04_AC2` in the test name), at the layer the brief named (DOR-9), or, where what meets it is outside this repository, a row in the traceability file's table of outside proofs (ERG-1975b) | — | script (phase 1: list criteria from `requirements/`, match test names, fail on a missing one) |
| DOD-S-8 | Each new test was seen failing for the right reason before the code that passes it; for a bug, the regression test came first | — | review (the brief's result records the red run) |
| DOD-S-9 | Acceptance tests changed in the same pull request as the code they test are listed in the PR body with the reason; a weakened assertion (removed check, exact to approximate, new skip) needs the story changed first | T7 test-code analysis | review (agent-written tests weaken assertions; `TS-12`) |
| DOD-S-10 | Test-strength floors in section 6 hold for the changed packages: strict runner, diff coverage, isolation | T1, T2, T6, T7 | gate |
| DOD-S-11 | Mutation score on changed core packages meets its floor | T3 mutation score | gate on the scheduled run; a drop blocks the next phase exit |
| DOD-S-12 | Every operation the story adds or changes behaves the same over REST and MCP (where the catalogue puts it on both): the parity suite covers it (`TS-6`) | D6 contract and schema lock | gate |
| DOD-S-13 | Every state change the story makes writes an audit event with who, when, field-level before and after, and the reason when one was given; a test asserts the event (D-05) | — | gate (test) |
| DOD-S-14 | Every write path is tested for the unhappy cases it can hit: wrong input, stale version (two writers), repeated idempotency key, refused identity or scope | — | gate (test) |

**Contracts, data and interface**

| Id | Rule | Control | Check |
|---|---|---|---|
| DOD-S-15 | `openapi.yaml` and the MCP tool schemas are regenerated or edited with the change; the contract diff is clean, or the break is called out in the commit (`feat!`) and the changelog | D5 public API lock, D6 contract and schema lock, G8 drift checks | gate |
| DOD-S-16 | Migrations are new files only, run forward from empty on the pinned PostgreSQL version, are linted for locking, and are expand-then-contract when they change a column in use | F8 migration safety, G8 drift checks | gate |
| DOD-S-17 | New list and read paths assert their query count; MCP responses that list things stay within their size budget (`05-mcp.md`) | F6 performance budgets | gate (test) |
| DOD-S-18 | New Observer screens pass static accessibility lint and an automated audit of the rendered page (WCAG 2.2 AA), work by keyboard, and show their empty, loading, error and no-live-connection states | F7 accessibility checks | gate + look |
| DOD-S-19 | Pages the story adds or changes still work with the realtime channel off (D-04) | — | gate (test, `TS-8`) |

**Security, data handling and docs**

| Id | Rule | Control | Check |
|---|---|---|---|
| DOD-S-20 | Every new route, operation and MCP tool refuses an unknown identity and a token without the needed scope, and a test shows each refusal | — | gate (test) |
| DOD-S-21 | No secret, token, owner's words or attachment content in logs, test fixtures or the diff; fixtures are made up | E3 secret scan, G2 commit content rules | gate + review |
| DOD-S-22 | Nothing private in the repo: no hostnames, LAN addresses, secret names or personal detail (D-19) | G2 commit content rules | script (phase 1: deny-list scan over the diff, the private list kept outside the repo) |
| DOD-S-23 | SAST and dependency audit are clean for the change | E1 SAST, E4 dependency audit, E5 license compliance | gate |
| DOD-S-24 | Docs the story touches are current: the doc section in `traceability.md`, the glossary, the API and MCP docs, the README; a decision made while building is in `decisions.md` | B7 documentation checks (where the tool covers it) | review |
| DOD-S-25 | Each new failure mode is logged with identifiers only and has a metric or alert, or the PR says why not (`10-hosting-and-deploy.md`) | — | review |

## 3. Definition of done: a build phase
A phase is done when its exit test, fixed in advance in `11-roadmap.md` (T17), passes and:

| Id | Rule | Control | Check |
|---|---|---|---|
| DOD-P-1 | Every story assigned to the phase is done (section 2) or moved to a later phase by a recorded decision | — | script (traceability table) + review |
| DOD-P-2 | The exit test is the one written before the phase started; changing it needs a decision in `decisions.md` with the reason | — | review |
| DOD-P-3 | The full CI run, including the scheduled jobs (mutation, fuzzing, full lint, image rescan), is green on main at the phase's last commit | T3, E9 fuzzing, E8 image scan | gate |
| DOD-P-4 | Every floor that was beaten during the phase was ratcheted, and no floor moved away from its target | G10 baseline guard | gate |
| DOD-P-5 | Each gate added in the phase was proven to bite: a deliberately bad change was refused, and the refusal is recorded (section 7) | G11 gate config integrity | review of the recorded run |
| DOD-P-6 | The phase is released (section 4) and running on the cluster, and the running image is the released one (read from the cluster, not the deploy tool's label) | H7 artifact verification | script (`10-hosting-and-deploy.md`) |
| DOD-P-7 | Observer stories in the phase were checked once on the running build, on a desktop and a narrow window | — | look |
| DOD-P-8 | The roadmap, `traceability.md` and the project's handoff say the phase is done and what the next phase starts from | — | review |
| DOD-P-9 | Lessons from the phase (what failed, what a gate missed) are recorded as decisions or as a new control; a convention lands with its control (guard-rails standard) | — | review |

**Phase 1 adds** (guard rails and a walking skeleton, D-12): every control T14 maps for Ergon is
in one of the standard's four states (gated, ratcheting, advisory with an end date, absent with
a scheduled fix), and every gated one passed DOD-P-5; the README meets S-01; the framework risk
check passes (`11-roadmap.md` section 4.3: `01-architecture.md` section 13 and
`06-realtime.md` section 11).

## 4. Definition of done: a release

| Id | Rule | Control | Check |
|---|---|---|---|
| DOD-R-1 | The version and changelog come from the Conventional Commits since the last tag; nobody types a version | G6 changelog and version automation | gate |
| DOD-R-2 | A breaking change to the REST API, the MCP surface, the event envelope or the database bumps the major version (minor while 0.x) and the changelog says what a client must do | D5 public API lock, D6 contract and schema lock | gate (contract diff) + review |
| DOD-R-3 | The release builds reproducibly from the tag with the pinned toolchains and the pinned framework version | H1 toolchain pin, H7 artifact verification | gate |
| DOD-R-4 | Release artifacts (image, binaries) carry provenance and an SBOM; the image passes the scan with no unwaived high or critical finding | E6 supply-chain integrity, E8 image scan, H7 artifact verification | gate |
| DOD-R-5 | Upgrading from the previous release works: its database, migrated forward, passes the integration suite (`TS-11`) | F8 migration safety | gate |
| DOD-R-6 | The OpenSSF Scorecard result is published and has not dropped below the last release's score on any check T14 targets | E6 supply-chain integrity | gate (scheduled) + review |
| DOD-R-7 | The deploy guide still matches what the release needs (new processes, settings, migrations) | — | review |
| DOD-R-8 | After deploy, a stability window passes: health checks green, no new error kinds in the logs, the Consumer's pull-claim-complete path and the Observer's list (the List behind sign-in, and a change reaching it live; W5-12) checked once (window length in `10-hosting-and-deploy.md`; 15 min *provisional*) | — | script + look |
| DOD-R-9 | The rollback path is stated: the previous image runs against the migrated database, or the release notes say it cannot and why | F8 migration safety | review |

## 5. Test strategy

### 5.1 Layers
The suite is a pyramid: many fast tests on the plain Go core, fewer against real PostgreSQL and
real HTTP, a handful end to end. Each layer has one job.

| Id | Layer | What it proves | Runs against | Where |
|---|---|---|---|---|
| TS-1 | Core unit | Operations, the status state machine, claim and lease rules, derived values (age in status, stuck), validation | The plain Go core with in-memory fakes for storage, a fake clock and a fixed id source | every change |
| TS-2 | Core property | State-machine invariants hold for any sequence of operations: no transition outside the table, one holder per claim at most, every change leaves exactly one audit event, derived times never go negative | Generated operation sequences with shrinking; a failing seed is kept and replayed | every change (short), schedule (long) |
| TS-3 | Storage integration | The PostgreSQL store does what the fakes promise: the same contract suite runs against both | Real PostgreSQL at the production major version, one fresh schema per test | every change |
| TS-4 | Concurrency | Two Consumers pulling at once never get the same task; a lease expires on time and the task can be claimed again; a late heartbeat is refused; version checks stop a lost update | Real PostgreSQL with parallel clients, on the plain side (core and store, no framework) with its own connection pool; lease time driven by a fake clock, not sleeps | every change |
| TS-5 | Adapter contract | Each REST route matches `openapi.yaml`; each MCP tool matches its schema; errors are problem details | The HTTP handlers in-process (`httptest`), REST and MCP | every change |
| TS-6 | Parity | Every operation the catalogue puts on both REST and MCP makes the same change, the same audit event and the same refusal over either (D-03); the reply bytes differ by protocol and are not compared; an operation missing from either fails, and one the catalogue limits to other surfaces (02#16) is listed as such (FX-35) | One table of operations driven through both adapters, in `internal/harness` (`01-architecture.md` section 11) | every change |
| TS-7 | Context and brief | A Consumer's one-read context bundle has everything the brief template needs; a brief rendered from a task and a result written back round-trip with nothing lost (D-07) | Golden files of rendered briefs and results; CI never writes new goldens | every change |
| TS-8 | Realtime | A change emits one signal (task id, verb, new version) and nothing else; a client that missed signals resyncs by refetching; every page works with the socket off (D-04) | The signal publisher behind an interface, recorded in-process; no socket server in tests | every change |
| TS-9 | UI component | Observer views render their data, empty, loading, error and offline states; filters and sort behave | Front-end unit tests with made-up tasks; accessibility audit in the same run | every change |
| TS-10 | End to end | A few whole paths: the Producer files and enriches a task, a Consumer pulls, claims, reports a question, gets the answer and completes; the Observer sees it move, opens the detail pane and makes a break-glass edit | The built app with PostgreSQL in CI; browser for the Observer path, REST and MCP clients for the others | every change to main; at most 10 tests (*provisional*) |
| TS-11 | Migration and upgrade | Every migration runs forward from empty; the previous release's database with made-up data upgrades and passes TS-3 | Real PostgreSQL | every change (from empty), release (upgrade) |
| TS-12 | Black-box acceptance | The acceptance criteria of every done story, as tests that drive Ergon only through REST and MCP, in a package that imports nothing from the implementation; lease tests shorten the lease by setting (`setting.set`), since a built Ergon has no fake clock | A built Ergon, as in TS-10 | every change |
| TS-13 | Fuzzing | Parsers and decoders do not panic or accept garbage: filter and sort expressions, JSON bodies, MCP arguments, idempotency keys, attachment metadata | Native Go fuzzing; seed corpus runs as normal tests | every change (seeds), schedule (time-boxed fuzz) |
| TS-14 | Security refusals | Unknown identity, wrong scope, expired or revoked token, oversized input: each refused with the right error, on every route and tool | Generated from the route and tool lists, so a new route is covered or the test fails | every change |
| TS-15 | Deploy smoke | The released image starts, migrates, answers health, serves the Observer list (`/tasks`, behind sign-in; W5-12) and accepts one MCP call | The cluster after deploy (DOD-R-8) | release |

### 5.2 Test seams
The core is written so TS-1 and TS-2 need no mocks (`01-architecture.md`, T13, places them):
- **Clock:** every time the core reads comes from an injected clock; lease, heartbeat, stuck and
  age tests advance it. Concurrency tests use a fake clock too, never a real sleep.
- **Ids and keys:** short human keys and ids come from an injected source, so goldens are stable.
- **Storage:** one store interface with an in-memory fake and the PostgreSQL store, both held to
  the same contract suite (TS-3), so the fake cannot drift from the real one.
- **Signals:** the realtime publisher is an interface; tests record signals instead of sending them.
- **Identity:** the actor (owner, or an agent identity) is an explicit argument to every
  operation, never read from a global, so audit events are asserted exactly.
- **Framework seam (D-21):** the web shell is tested only through its adapters. Core tests never
  start the framework; a test that needs it is an adapter or end-to-end test.

### 5.3 Rules for the suite
- Tests assert behaviour through public interfaces, one reason to fail each, named after the
  behaviour and carrying the story and criterion id where one applies (DOD-S-7).
- Deterministic or deleted: no network, real clock or shared state in TS-1 to TS-9; a flaky test
  fails and is fixed the same week, never retried to green (T6).
- Fakes over mocks; a mock only at a boundary Ergon does not own.
- Test data is made up. No fixture copies a real task, conversation or person (D-19, DOD-S-21).
- **Agent-written tests (TS-12).** Ergon will be built mostly by agents, and agents loosen
  assertions to reach green. So the acceptance suite sits outside the implementation, changing
  an existing acceptance test needs the story changed first (DOD-S-9), and mutation testing
  (T3) measures whether assertions bite.

## 6. Test-strength floors
New code meets these from the first commit (guard-rails standard); none applies through a
baseline. Tool choices are T14's and the runtime maps'; the numbers are *provisional*.

| Control | Go (core, adapters, shell) | TypeScript (Observer UI) | Stage |
|---|---|---|---|
| T1 Strict test runner | race detector on, shuffled order; a committed bare skip fails | shuffled; focused or skipped tests fail; every test asserts | commit, CI |
| T2 Coverage floor | 80% per package (strata's floor), raised per package to what it reached at a phase exit (W2-44b); 90% diff coverage on changed lines | 80% per file, 90% diff coverage | CI |
| T3 Mutation score | 70% on each core package, 50% on each adapter package, each package on its own (W2-44a) | 60% on view logic | schedule; floor blocks a phase exit (DOD-P-3) |
| T4 Property-based tests | state machine and claim rules (TS-2) | filter and sort logic | CI |
| T5 Golden tests | rendered briefs, results, contract snapshots (TS-7) | none planned; screenshots out of v1 | CI; never regenerated in CI |
| T6 Test isolation | leak check for goroutines; per-test timeout; no network | no network; fake timers; console output fails | CI |
| T7 Test-code analysis | tests pass the same lint as source, plus the test-specific linters | same | commit, CI |

## 7. Proving that a gate bites
A gate that is wired is not yet proven (a check can run and pass while checking nothing). For
every gate in this doc, phase 1 (and the phase that adds a gate later) records one refused run:
- a commit message that breaks G1, and a merge that would break linear history (G3);
- a core package importing the framework (D1, DOD-S-3);
- a test with a removed assertion, which mutation testing reports as a surviving mutant (T3);
- coverage below the floor in a changed package (T2), run the way CI runs it, not with a filter
  that skips the floor;
- an acceptance criterion with no test (DOD-S-7);
- an operation added to REST and not to MCP (TS-6);
- a planted fake token and a planted private hostname (E3, DOD-S-22);
- a scanner that cannot reach its target must fail as "scan failed", not pass or report findings.
The refused run's link goes in the phase's record (DOD-P-5).

## 8. Decisions made here
Appended to `decisions.md` as D-22 to D-25 (worker defaults, reversible until this doc is approved).

## 9. Open questions
None for the owner. For other docs: T14 picks the tools behind each control id and owns G-family
wiring; T13 places the test seams; T15 fixes the stability window and the deploy smoke; T17
writes phase exit tests that cite `DOD-P` and adds the custom checks named "script" here to
phase 1's tasks; T16 adds system stories for DOD-S-20 to DOD-S-22 if no story covers them.
