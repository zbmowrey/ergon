# System stories — Ergon

Stories with no persona: identity and tokens, audit, contracts, realtime plumbing, operations,
backup, the public repo and accessibility. Format, ids and INVEST rules: `README.md` in this
folder. Written by T16 (2026-12-11) from the cross-doc notes of docs 01 to 10 and
`03-definition-of-done.md` (DOD-S-18 to DOD-S-22). Terms follow `02-domain-model.md` (sections
5 and 21). "Docs:" lines name `<doc number>#<section>`. Every number is provisional unless a
story says otherwise; the doc named in "Docs:" owns it.

"The maintainer" is whoever runs or changes an Ergon instance: the owner, or an agent working on
the repo. A story written as "As Ergon's maintainer" is still judged by what a persona notices.

## Summary

| Id | Story | Priority | Size |
|---|---|---|---|
| S-01 | The README says what Ergon is by saying what the name means | must | S |
| S-02 | Issue, rotate and revoke tokens | must | M |
| S-03 | Refuse every call without the identity and capability it needs | must | M |
| S-04 | The owner signs in to the dashboard | must | S |
| S-05 | Every change is one audited event | must | M |
| S-06 | Redact private content stored by mistake | should | S |
| S-07 | One error format with stable codes | must | S |
| S-08 | Size, count and rate limits | must | S |
| S-09 | One contract, two surfaces, kept in step | must | M |
| S-10 | MCP shows each caller only its tools and keeps answers small | must | M |
| S-11 | Expired leases end on their own, but not because Ergon restarted | must | S |
| S-12 | Read the events after a sequence number, with no gaps | must | S |
| S-13 | Realtime signals carry no content | must | S |
| S-14 | Only the owner's session may listen | must | S |
| S-15 | Catch up after a gap or a reconnect | must | S |
| S-16 | Every page works with the socket off | must | S |
| S-17 | Clock-driven markers refresh with no event | should | S |
| S-18 | Back up continuously and prove a restore | must | M |
| S-19 | Logs, metrics and alerts for the service | must | M |
| S-20 | No secret or owner content in logs, fixtures or diffs | must | S |
| S-21 | Nothing private in the public repo | must | S |
| S-22 | A deploy proves itself in a stability window, or rolls back | must | S |
| S-23 | Only a signed release reaches the cluster | must | M |
| S-24 | The repo refuses bad commits and keeps history linear | must | M |
| S-25 | The dispatcher reconciles before it pulls | must | S |
| S-26 | A journalled write is replayed once and in order | must | S |
| S-27 | A filing replayed after its key expired is refused as a duplicate | should | S |
| S-28 | A forced stop reaches the holder within one heartbeat interval | must | S |
| S-29 | The core stays free of the framework | must | S |
| S-30 | Every view is accessible | must | M |
| S-31 | Review handed-in work before it is done | should | S |
| S-32 | Set up lanes, actors and tags | must | M |

---

## The repo

### S-01 · The README says what Ergon is by saying what the name means
As someone opening the repository, I want the README to lead with the name and what it means,
so that I understand what the service is for before I read how to run it.
Priority: must     Size: S
Depends on: none            Docs: 09#8

Acceptance criteria
1. Given the README, when its first screen is read, then it gives the name, its origin (Greek
   *ergon*, "the work"; Aristotle's word for a thing's proper function) and, in the same passage,
   what the service does with work: holds it, hands it out, shows it moving, records it done.
2. Given the rest of the README, when the design is explained, then the meaning does real work
   in it (each task and each agent has a stated function, and a task is done when that work is
   verified) and is not only a quotation at the top.
3. Given the README, then it also has: quick start, the three users, pointers to the API and
   MCP docs, badges for CI, release and Scorecard, the licence, and the security policy.
4. Given the public repo, then the README holds nothing private (D-19).
5. Given build phase 1, when its exit test runs, then the README exists and criteria 1 to 4 hold.
Not in this story: a logo, a website.
INVEST: pass (owner requirement D-17, kept word for word from `README.md`).

### S-21 · Nothing private in the public repo
As the owner, I want every change scanned for my private names before it lands, so that a public
repo never shows my hosts, addresses, secret names or personal detail.
Priority: must     Size: S
Depends on: none            Docs: 03#2, 09#4, 10#3

Acceptance criteria
1. Given a change that adds a hostname, LAN address or secret name from the private list, when its
   checks run, then the change is refused and the finding names the file and line, not the value.
2. Given the private list, then it is kept outside the repo and the check reads it at run time.
3. Given a planted private hostname in a test branch, when the checks run, then they fail (the gate
   bites, 03#7).
Not in this story: purging history (nothing private is ever committed to this repo).
INVEST: pass (DOD-S-22, D-19).

### S-24 · The repo refuses bad commits and keeps history linear
As the owner, I want the repo to refuse a commit message that is not a Conventional Commit and a
merge that is not linear, and to tag releases from the commits, so that history and versions
explain themselves without anyone curating them.
Priority: must     Size: M
Depends on: S-01            Docs: 09#2, 09#5, 09#9

Acceptance criteria
1. Given a pull request whose squash title is not a Conventional Commit, when checks run, then the
   required check fails and it cannot merge.
2. Given a merge commit or a rebase that would make main non-linear, then the ruleset refuses it.
3. Given a `feat` or `fix` merged to main, then a release pull request proposes the next semver
   tag and a changelog entry from the commits, and merging it tags the release.
4. Given the published Scorecard result, then every check meets its floor in `09#2.4`, and a drop
   below the floor fails the scheduled check.
Owner answer: Q5 = A, 2026-12-11: no required approval; an agent merges its own PR when every
required check is green; the owner observes and breaks glass (`decisions.md`, 09#11).
INVEST: pass.

### S-29 · The core stays free of the framework
As Ergon's maintainer, I want the build to fail when the task core imports the web framework, an
HTTP, SQL or environment package, so that the core can outlive a framework change (D-21).
Priority: must     Size: S
Depends on: none            Docs: 01#5.3, 09#3

Acceptance criteria
1. Given a change in which a core package imports a package its role may not use, when the checks
   run, then they fail and name the import and the rule.
2. Given a framework version bump, when it is built, then no file under the plain-Go side changes
   (the upgrade drill, 01#13).
3. Given a planted forbidden import in a test branch, then the check fails (the gate bites).
INVEST: pass.

## Identity and access

### S-02 · Issue, rotate and revoke tokens
As the owner, I want to issue a token for an actor with chosen scopes, see my tokens, and revoke
one, so that each agent has its own credential and a leaked one stops working at once.
Priority: must     Size: M
Depends on: S-32            Docs: 04#3.1, 05#4

Acceptance criteria
1. Given an actor, when the owner issues a token with scopes, then the secret is shown once, only
   its hash is stored, and the token can never carry a scope its actor lacks.
2. Given a token, when it is revoked, then the next call with it is refused, and listing tokens
   shows it revoked with who and why; no row is deleted.
3. Given a new token issued and the old one revoked later, then calls succeed throughout (rotation).
4. Given a fresh instance with no tokens, when the bootstrap command runs, then it prints one owner
   token once.
5. Given a missing, malformed, unknown, expired or revoked token, then each is refused with the same
   code, so a probe learns nothing.
INVEST: pass.

### S-03 · Refuse every call without the identity and capability it needs
As the owner, I want every operation, route and tool to refuse an unknown identity and a token
without the needed capability, so that no agent can do more than it was given.
Priority: must     Size: M
Depends on: S-02            Docs: 02#3, 04#3.2, 05#4

Acceptance criteria
1. Given any operation, when it is called with no identity, then it is refused and nothing changes.
2. Given a token whose scopes or whose actor's capabilities lack what the operation needs, then it
   is refused naming the missing capability.
3. Given an agent recording the owner's words, then it needs `relay` and the record names the owner
   on whose behalf it was made.
4. Given the operations catalogue, then a test shows each operation's refusal for a missing identity
   and a missing capability (DOD-S-20).
INVEST: pass.

### S-04 · The owner signs in to the dashboard
As the Observer, I want to sign in to the dashboard and stay signed in on my own browser, so that
only I can watch and edit work.
Priority: must     Size: S
Depends on: S-32            Docs: 04#3.4, 01#10

Acceptance criteria
1. Given no session, when any page is opened, then the sign-in page is shown and nothing else.
2. Given a wrong password, then sign-in is refused and repeated tries are slowed.
3. Given a signed-in session, then dashboard writes are protected against cross-site requests, and
   the REST API ignores the session cookie (it takes bearer tokens only).
4. Given sign-out, then the session ends on the server, not only in the browser.
INVEST: pass.

## Audit and data

### S-05 · Every change is one audited event
As the Observer, I want every change by anyone to be recorded once, with when, who, what changed
and why, so that the history can always explain the board (D-05).
Priority: must     Size: M
Depends on: none            Docs: 02#12, 01#7.4

Acceptance criteria
1. Given any call that changes something, then exactly one event is written in the same
   transaction, naming the actor, the operation, the fields before and after, and the reason if any.
2. Given a call that changes nothing, or a replay of an earlier call, then no event is written and
   no version moves.
3. Given an attempt to change or delete an event, then there is no operation that does it (except
   redaction, S-06).
4. Given a failed call, then no event is written and nothing it touched has changed.
INVEST: pass.

### S-06 · Redact private content stored by mistake
As the owner, I want to replace a secret or private text pasted into a task by mistake, everywhere
it is stored, so that it does not stay in the task, its history or its signals.
Priority: should     Size: S
Depends on: S-05            Docs: 02#12, 10#8

Acceptance criteria
1. Given a field, comment or attachment holding private content, when the owner redacts it with a
   reason, then the content is replaced by a marker in the record and in every event that held it.
2. Given a redaction, then it is itself an event that records who, when and why, but not the content.
3. Given an actor without `admin`, then redaction is refused.
Not in this story: removing the content from backups already taken (their retention is 10#8).
INVEST: pass.

### S-07 · One error format with stable codes
As the Consumer, I want every refusal on every surface to carry a stable code and a sentence saying
what to do next, so that I can tell a retry from a mistake without reading prose.
Priority: must     Size: S
Depends on: none            Docs: 04#10, 05#13, 02#16.4

Acceptance criteria
1. Given any refusal over REST, then it is a problem document with a `code` from the catalogue's
   named refusals, and over MCP a tool error carrying the same `code`.
2. Given a validation failure, then each failing field is named with its own code.
3. Given an unexpected failure, then the answer is `internal` with a request id and no stack trace,
   SQL or storage detail.
4. Given Ergon unreachable or timing out, then the client sees a failure it can tell apart from a
   refusal (C-15).
INVEST: pass.

### S-08 · Size, count and rate limits
As the owner, I want limits on sizes, counts and request rates, stated where an agent can read
them, so that one runaway agent cannot fill the database or starve the others.
Priority: must     Size: S
Depends on: S-07            Docs: 02#18, 04#11

Acceptance criteria
1. Given a body, field, list or file over its limit, then it is refused with the limit named and
   nothing is stored.
2. Given an actor over its rate (600 reads, 300 writes, 30 uploads a minute, provisional), then it
   is refused with how long to wait; minting more tokens does not raise the rate.
3. Given a request running over 30 seconds (provisional), then it is ended and rolled back.
4. Given a client asking for the limits, then one read returns all of them.
INVEST: pass.

## Contracts and surfaces

### S-09 · One contract, two surfaces, kept in step
As the Consumer, I want the API and MCP to offer the same operations with the same effects, from
one published contract, so that switching surface changes nothing about what happens.
Priority: must     Size: M
Depends on: none            Docs: 01#6, 04#12, 05#14, 05#16, 03#5

Acceptance criteria
1. Given the catalogue, the API contract file and the MCP tool list, then a check fails on any
   operation present in one and missing from another, except the listed intended gaps.
2. Given the same operation called on both surfaces, then it makes the same change, writes the same
   event and gives the same refusal; the answers may differ in shape (REST sends nulls, MCP leaves
   them out). Parity means same change, event and refusal, not the same bytes.
3. Given a change that breaks the contract without a breaking-change commit, then the check fails.
4. Given a client that meets a response field it does not know, then the contract says to ignore it.
INVEST: pass.

### S-10 · MCP shows each caller only its tools and keeps answers small
As the Consumer, I want MCP to list only the tools my capabilities allow and to keep each answer
inside a stated budget, so that a worker's context holds what it needs and nothing else.
Priority: must     Size: M
Depends on: S-03, S-09      Docs: 05#4, 05#9

Acceptance criteria
1. Given a token with only `consume`, when tools are listed, then only the consumer tools appear.
2. Given a read whose answer would pass its budget, then it is cut in the fixed order and says what
   was cut and how to get the rest.
3. Given a file over 1 MB, then MCP says to fetch it over the API instead of returning it.
4. Given a request in a protocol version Ergon does not serve, then it is refused with the versions
   it does.
INVEST: pass.

## Queue mechanics

### S-11 · Expired leases end on their own, but not because Ergon restarted
As the Consumer, I want a lease that runs out to free its task without anyone acting, and a
restart of Ergon not to count as my failure, so that dead workers free work and live ones keep it.
Priority: must     Size: S
Depends on: C-04            Docs: 02#14, 01#3

Acceptance criteria
1. Given an attempt whose lease ran out, when the sweep runs (every 30 seconds, provisional), then
   the attempt ends as `expired` and its task is `ready` again, once, however many sweeps run.
2. Given a task with 3 expired attempts (provisional), then it goes to `blocked` instead.
3. Given Ergon has just started, then the sweep expires nothing for one heartbeat interval, so
   leases that ran out during the restart are renewed by their holders first.
4. Given an expired attempt nobody else took, whose task did not become a parent since, when its
   holder sends a heartbeat, then it revives (CL-10) and no failure shows in the history.
INVEST: pass.

### S-28 · A forced stop reaches the holder within one heartbeat interval
As the Observer, I want a task I stop or take back to reach its worker quickly, so that the worker
stops spending effort on work I have ended.
Priority: must     Size: S
Depends on: C-04, C-05      Docs: 02#14, 08#10

Acceptance criteria
1. Given an attempt ended by force (block, drop, close, unready, release by another), when its
   holder next sends a heartbeat or any attempt call, then the answer is `attempt_ended` with who
   ended it and why, within one heartbeat interval (5 minutes, provisional).
2. Given the holder carries on anyway, then each refused call is counted on the attempt and the
   first is recorded as an `attempt.stale_call` event.
INVEST: pass.

## Realtime

### S-12 · Read the events after a sequence number, with no gaps
As the Observer's dashboard and as the dispatcher, I want to ask for every event after the last one
I saw, in order, with none missing, so that I can catch up exactly after any gap.
Priority: must     Size: S
Depends on: S-05            Docs: 04#7.5, 01#7.4, 06#6.3

Acceptance criteria
1. Given events committed by concurrent writers, when a reader asks for events after N, then it
   gets them in commit order and a later read never shows an event below a number it already passed.
2. Given a gap in sequence numbers seen by a reader, then it means a missed event, never a number
   that will appear later.
3. Given more events after N than one read returns (200, provisional), then the answer gives the
   first ones and says to ask again from the last one returned.
INVEST: pass.

### S-13 · Realtime signals carry no content
As the owner, I want a realtime signal to say only that a task changed, so that nothing private
travels on the socket and every page still reads through the operations.
Priority: must     Size: S
Depends on: S-05            Docs: 06#4

Acceptance criteria
1. Given any event, then its signal carries only the allowed fields (task id, action, sequence
   number, task version) and nothing else.
2. Given a heartbeat that moves a lease from late to live, then one beat is sent with no sequence
   number, and no other heartbeat sends anything.
3. Given a test that adds a field to the signal, then the allow-list check fails.
INVEST: pass.

### S-14 · Only the owner's session may listen
As the owner, I want the realtime channels to accept only my signed-in session, so that no token or
stranger can watch work move.
Priority: must     Size: S
Depends on: S-04            Docs: 06#5

Acceptance criteria
1. Given the owner's session, when the page subscribes to the instance and task channels, then it
   is allowed.
2. Given no session, an expired session, or a bearer token, then the subscription is refused.
3. Given a client trying to send its own events on a channel, then they are refused.
INVEST: pass.

### S-15 · Catch up after a gap or a reconnect
As the Observer, I want an open page to fetch whatever it missed when a signal is lost or the
socket comes back, so that no change stays missing from what I see.
Priority: must     Size: S
Depends on: S-12, S-13      Docs: 06#6.3

Acceptance criteria
1. Given a page that saw sequence N and then receives N+3, then it reads the events after N and
   applies them before showing N+3.
2. Given the socket reconnects, then the page reads the events after its last sequence number.
3. Given the catch-up read fails, then the page says it is not current and offers a reload.
INVEST: pass.

### S-16 · Every page works with the socket off
As the Observer, I want every view to load and every edit to work with no realtime connection, so
that a socket outage only costs liveness (D-04).
Priority: must     Size: S
Depends on: none            Docs: 06#6.5, 06#8, 03#2

Acceptance criteria
1. Given the socket server down, when any page is opened, then it loads, and every edit succeeds.
2. Given the socket down for more than 3 seconds (provisional), then the page shows that it is not
   live.
3. Given the page tests, then they run with no socket server at all (DOD-S-19).
INVEST: pass.

### S-17 · Clock-driven markers refresh with no event
As the Observer, I want markers that depend only on time passing (late heartbeat, ageing, overdue,
not started) to appear and clear on an open page, so that a quiet task still shows its state.
Priority: should     Size: S
Depends on: O-08            Docs: 06#6.4, 07#6

Acceptance criteria
1. Given a lease that goes late with no event, then the marker shows on an open page within the
   refresh interval (30 seconds, provisional; see fix item F-06).
2. Given the refresh read fails, then the page keeps the last markers and shows it is not current.
INVEST: pass.

## Operations

### S-18 · Back up continuously and prove a restore
As the owner, I want the database backed up continuously and a restore drill on record, so that
losing the database costs at most minutes of work.
Priority: must     Size: M
Depends on: none            Docs: 10#8, 01#8

Acceptance criteria
1. Given normal running, then changes are archived continuously and a base backup is taken daily
   (target loss 5 minutes, restore within 1 hour, provisional).
2. Given a drill (the cluster's daily restore test, ERG-2063), when the newest backup is restored
   on scratch storage, then its task, comment and event counts match production's within the
   drill's limits.
3. Given a drill, then its date, restore point, time taken and data gap are recorded; a drill with
   no record did not happen.
4. Given no successful base backup in 26 hours, then an alert fires.
Not in this story: backups of anything but the database (attachments live in it, 01#8).
INVEST: pass.

### S-19 · Logs, metrics and alerts for the service
As the owner, I want structured logs, a small set of metrics and symptom alerts, so that I learn of
a broken Ergon before an agent does.
Priority: must     Size: M
Depends on: none            Docs: 10#7, 01#12

Acceptance criteria
1. Given any process, then it logs one JSON object per line with level, request id, actor id and
   task id where one applies.
2. Given the metrics endpoint, then it is served on a separate listener that is never routed
   publicly, and carries the series named in 10#7.
3. Given Ergon down for 5 minutes, server errors above 2%, a failing queue, the socket server down,
   or many lease expiries, then the matching alert fires (thresholds provisional).
4. Given the only consumer machine asleep with open attempts, then the lease alert does not fire
   for that alone (fix item F-07).
INVEST: pass.

### S-20 · No secret or owner content in logs, fixtures or diffs
As the owner, I want tokens, the owner's words and attachment content kept out of logs, test
fixtures and diffs, so that operating Ergon never leaks what it holds.
Priority: must     Size: S
Depends on: S-19            Docs: 03#2, 10#7, 04#3.1

Acceptance criteria
1. Given a call that carries a token, then no log line, event or error holds the token.
2. Given a log line about a task, then it names the task id, not its text.
3. Given the test suite, then every fixture is made up; a planted fake token in a change fails the
   secret scan.
INVEST: pass (DOD-S-21).

### S-22 · A deploy proves itself in a stability window, or rolls back
As the owner, I want each deploy watched for 15 minutes against fixed checks and rolled back on
failure, so that a bad release costs minutes, not a day.
Priority: must     Size: S
Depends on: S-19, S-23      Docs: 10#9

Acceptance criteria
1. Given a deploy, then for 15 minutes (provisional) health is green, the pod does not restart, no
   new kind of error is logged and the error rate stays under its threshold.
2. Given the window, then an agent token pulls, claims and completes a smoke task over MCP once,
   and a change made over REST reaches an open list page live.
3. Given a check fails, then the pin goes back to the previous image, or, where the release says
   that cannot run on the new schema, the documented roll-forward or restore is followed.
INVEST: pass.

### S-23 · Only a signed release reaches the cluster
As the owner, I want the cluster to run only images that a tagged release built and signed, so
that what runs is exactly what the public repo released.
Priority: must     Size: M
Depends on: S-24            Docs: 10#6

Acceptance criteria
1. Given a new stable release, when the poller finds it, then it verifies the signature and the
   build attestation and pins the image by digest.
2. Given a release whose signature or attestation does not verify, then nothing is pinned and the
   failure is reported.
3. Given a pre-release, then it is not pinned.
Not in this story: deploying from a private manifest repo that the public CI can reach (D-19).
INVEST: pass.

## Conductor's resilience (from 08)

### S-25 · The dispatcher reconciles before it pulls
As the Consumer, I want the dispatcher, after Ergon or its own machine comes back, to settle its
open attempts before it takes new work, so that a night's sleep or an outage leaves no false
failures and no stranded claims.
Priority: must     Size: S
Depends on: C-04, S-11      Docs: 08#11.4

Acceptance criteria
1. Given the dispatcher returns, when it starts, then it sends a heartbeat for each attempt it holds,
   releases any attempt it has no worker for, replays its journal, reports, and only then pulls.
2. Given an attempt that expired while it was away and that nobody took, then it revives and
   nothing is lost.
3. Given an attempt taken by someone else meanwhile, then the dispatcher is told and stops that
   worker (S-28).
INVEST: pass.

### S-26 · A journalled write is replayed once and in order
As the Producer and the Consumer, I want writes made while Ergon was unreachable to be sent later,
once each and in order per task, so that an outage loses nothing and doubles nothing.
Priority: must     Size: S
Depends on: S-25            Docs: 08#11.2, 04#4

Acceptance criteria
1. Given entries journalled for one task, when Ergon is back, then they are sent in the order
   written, each with its own idempotency key.
2. Given an entry whose answer was lost, when it is sent again, then it takes effect once.
3. Given an entry refused on replay, then that task's later entries stop and the refusal is
   reported; other tasks go on.
4. Given a claim, then it is never journalled.
INVEST: pass.

### S-27 · A filing replayed after its key expired is refused as a duplicate
As the Producer, I want a filing replayed after a long outage to be recognised as one already made,
so that the owner never gets the same task twice.
Priority: should     Size: S
Depends on: S-26, P-02      Docs: 08#11.2, 04#4, 02#4.1

Acceptance criteria
1. Given a filing that carries an external reference, when it is replayed after its idempotency key
   has expired (24 hours, provisional), then it is refused as a duplicate naming the first task.
2. Given two different filings with different references, then both are created.
INVEST: pass.

## Accessibility, review and set-up

### S-30 · Every view is accessible
As the Observer, I want every view usable by keyboard and readable without colour, so that the
dashboard works however I use it.
Priority: must     Size: M
Depends on: O-01            Docs: 07#12, 03#2

Acceptance criteria
1. Given any view, then it meets WCAG 2.2 AA, checked by an automated test on made-up tasks.
2. Given any drag, then a keyboard and a menu way to do the same exists.
3. Given any marker, then it is told apart by a shape or a word as well as colour.
4. Given each view, then it has a defined empty, loading, error and offline state (DOD-S-18).
INVEST: pass.

### S-31 · Review handed-in work before it is done
As the Producer, I want a task that asks for review to wait after its worker finishes, until a
reviewer accepts it or asks for changes, so that work that needs a second look gets one.
Priority: should     Size: S
Depends on: C-09            Docs: 02#13.3, 02#16.2

Acceptance criteria
1. Given a task with `review_required`, when its attempt finishes `done`, then the task is
   `in_review`, not `done`, and shows as waiting on the owner.
2. Given a review accepted, then the task becomes `done` with resolution `completed`.
3. Given changes requested with a note, then the task is `ready` again and the next claim is a new
   attempt with the note in its context.
4. Given the attempt's own holder trying to accept its own work as a Producer, then it is refused.
INVEST: pass.

### S-32 · Set up lanes, actors and tags
As the owner, I want to create and change the lanes, the agent actors with their capabilities, and
tag descriptions, so that an instance fits how my agents work (08#2).
Priority: must     Size: M
Depends on: none            Docs: 02#3, 02#6, 08#2

Acceptance criteria
1. Given a new lane with a key, name, guarded flag and the lanes it accepts from, then it is saved
   and appears in routing and in queue counts.
2. Given a lane archived, then it takes no new tasks and gives no claims, and its tasks stay readable.
3. Given an actor disabled, then its tokens stop working and its history stays.
4. Given a guarded lane put in another lane's accepts-from, then it is refused (LN-3).
5. Given an actor without `admin`, then every set-up change is refused.
INVEST: pass.

---

## Covered by persona stories (no system story)
- Brief rendering is reversible (08#15 point 12): C-07 criterion 3.
- Saved views (07#8): O-12 and O-19. Flow number definitions (07#10): O-20 criterion 1.
- Pages with the socket off: S-16. Settings changes audited: O-13 criterion 3.

## Not in v1
More than one instance or web process (06#9); access from outside the LAN (D-16); a hosted socket
service; backups of anything but the database.

## Owner answers
- **Q5 = A** (S-24), answered by the owner on 2026-12-11: no required approval on the public repo.
