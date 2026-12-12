# Observer stories — Ergon

Written 2026-12-11 by task T04 (`ergon-stories-observer`). Format, ids and the INVEST rules:
`README.md` in this folder. The Observer is the owner: they watch Ergon, open what looks wrong,
and edit or comment only when something needs a human (break-glass). Producer and Consumer are
Claude (`producer.md`, `consumer.md`). Integrated by T16 (2026-12-11): terms follow the enums and glossary of
`02-domain-model.md` (sections 5 and 21), and each "Docs:" line names `<doc number>#<section>`
(`02#4.2` is `02-domain-model.md` section 4.2). What T16 changed, and why, is in
`traceability.md`. Every owner question was answered on 2026-12-11; each story it touched cites
the answer.

Every number below is **provisional**: T10 (`07-dashboard-views.md`) sets the defaults and T16
re-checks them. "Signal" means the realtime message of D-04 (task id, verb, new version).

## Summary

| Id | Story | Priority | Size |
|---|---|---|---|
| O-01 | See every task in a list | must | M |
| O-02 | Filter and sort the list | must | M |
| O-03 | Open any task in a detail pane | must | M |
| O-04 | Read a task's history | must | S |
| O-05 | Read what each attempt was told and what it reported | must | S |
| O-06 | Watch views change without reloading | must | M |
| O-07 | Watch work flow across a board | must | M |
| O-08 | Spot stuck work at a glance | must | M |
| O-09 | Spot slow work before it is stuck | should | S |
| O-10 | See what is waiting on me | must | S |
| O-11 | See priority changes as they happen | should | S |
| O-12 | Save and reuse a view | should | M |
| O-13 | Tune what counts as slow and stuck | should | S |
| O-14 | Comment on any task | must | S |
| O-15 | Edit a task when it needs a human | must | M |
| O-16 | Reorder priorities by hand | should | M |
| O-17 | Take a task back from the agent holding it | should | S |
| O-18 | See who is working on what | should | S |
| O-19 | Link straight to a task or a view | should | S |
| O-20 | Read the flow numbers | could | M |

---

### O-01 · See every task in a list
As the Observer, I want one list of tasks with the facts I scan for on each row, so that I can
see the state of all work without opening anything.
Priority: must     Size: M
Depends on: none            Docs: 07#3.1, 07#12

Acceptance criteria
1. Given tasks exist, when I open the list, then each row shows the short key, title, status,
   priority, tags, lane, who holds it if claimed, and time in its current status.
2. Given more tasks than fit on one screen, when I scroll or page, then every task matching the
   view is reachable and none appears twice.
3. Given 1,000 open tasks (provisional), when I open the list, then the first screen of rows is
   shown within 1 second on the LAN (provisional).
4. Given no task matches, when the list loads, then it says so and offers to clear the filters
   instead of showing an empty table.
5. Given the service cannot be reached, when the list loads, then it shows an error with a retry,
   not a blank page or stale rows presented as current.
Not in this story: filters and sorting (O-02); live updates (O-06).

### O-02 · Filter and sort the list
As the Observer, I want to narrow and order the list by the facts I care about, so that I can find
one kind of work fast.
Priority: must     Size: M
Depends on: O-01            Docs: 04#7.2, 07#3.1

Acceptance criteria
1. Given the list, when I filter by any combination of status, priority, tag, project, lane,
   holder and type, then only tasks matching all of them are shown and the
   active filters are visible.
2. Given the list, when I search by text, then tasks whose title, key or description contain it are
   shown.
3. Given the list, when I sort by priority order (ordinal), last change, time in status, or created
   time, then rows follow that order, and the default is priority order.
4. Given a filter value that no longer exists (a deleted tag), when the view loads, then the filter
   is shown as unknown and can be removed; the list does not fail.
Not in this story: saving a filter set (O-12).

### O-03 · Open any task in a detail pane
As the Observer, I want to click any task and see all of it beside the view I was on, so that I can
look closer without losing my place.
Priority: must     Size: M
Depends on: O-01            Docs: 07#5

Acceptance criteria
1. Given the list or the board, when I click a task, then a pane opens with every non-empty field:
   the owner's words verbatim, the work contract, relations, comments, attachments and
   the current claim; the view behind it keeps its scroll position and filters.
2. Given empty fields, when the pane opens, then they are hidden or grouped as empty, not shown as
   a wall of blanks.
3. Given a related task in the pane, when I click it, then the pane shows that task and I can go
   back to the one before.
4. Given the task is deleted or I lose the connection while the pane is open, then the pane says so
   and keeps what it last showed, marked as not current.
5. Given the pane, when I press Escape or close it, then I am back on the view as I left it.
Not in this story: history (O-04); attempts and results (O-05); editing (O-15).

### O-04 · Read a task's history
As the Observer, I want to read who changed what on a task, when and why, so that I can tell how
it got to where it is without asking Claude.
Priority: must     Size: S
Depends on: O-03            Docs: 02#12, 07#5

Acceptance criteria
1. Given a task with changes, when I open its history in the detail pane, then each entry shows
   when, who (the agent identity or the owner), which fields changed from what to what, and the
   reason when one was given, newest first.
2. Given a status change, then the history shows how long the task spent in the status it left.
3. Given a long field (a description) changed, then the entry shows what changed in it, not two
   full copies.
4. Given a change made by the owner through break-glass (O-15), then it is marked as such.
5. Given a task with no changes since it was filed, then the history shows the filing entry only.
6. Given the history cannot be loaded (connection lost or a server error), then the pane says so in
   words with a Retry, keeps what it already showed, and never shows a partial history as complete.
Not in this story: undoing a change from the history.

### O-05 · Read what each attempt was told and what it reported
As the Observer, I want to see each attempt at a task with its brief and its result, so that I can
judge whether a failure came from the work or from the instructions.
Priority: must     Size: S
Depends on: O-03            Docs: 02#10, 07#5

Acceptance criteria
1. Given a task worked more than once, when I open it, then I see one entry per attempt,
   numbered, each with its holder, start and end times, outcome and result summary.
2. Given an attempt, when I expand it, then I see the work contract it was given and its full result:
   files changed, commits, verification, findings, next task, and any question with its answer.
3. Given an attempt still running, then it shows as running with its last heartbeat, and no
   result.
4. Given an attempt that ended without a result (lease expired), then it says so plainly.
Not in this story: usage and cost per attempt (O-20 may show totals).

### O-06 · Watch views change without reloading
As the Observer, I want the list, board and detail pane to update on their own when a task changes,
so that I can leave them open and watch work move.
Priority: must     Size: M
Depends on: O-01            Docs: 06#6, 06#7, 07#6

Acceptance criteria
1. Given a view is open, when a Producer or Consumer changes a task in it, then the view shows the
   change within 2 seconds (provisional) with no action from me.
2. Given a change makes a task enter or leave the view's filter, then the row or card appears or
   disappears.
3. Given a changed row or card, then it is briefly highlighted so I notice which one moved.
4. Given the live connection drops, then the view says it is not live, keeps working by reload, and
   when the connection returns it refreshes itself so that nothing missed while offline stays
   missing.
5. Given I am editing a task (O-15) when someone else changes it, then my edit is not overwritten
   silently; I am told it changed (see O-15 criterion 3).
Not in this story: notifications outside the browser tab (D-10).

### O-07 · Watch work flow across a board
As the Observer, I want a board with one column per status and a card per task, so that I can see
work moving through the flow at a glance.
Priority: must     Size: M
Depends on: O-06            Docs: 07#3.2

Acceptance criteria
1. Given open tasks, when I open the board, then there is one column per status (`inbox`, `ready`,
   `claimed`, `in_progress`, `needs_owner`, `blocked`, `in_review`, `done`, `dropped`) with a count on each, and
   cards ordered by priority order within a column.
2. Given a task changes status, then its card moves to the new column live (O-06).
3. Given done and dropped hold many tasks, then those columns show only recent ones (last 7 days,
   provisional) with a way to see more.
4. Given a column with more cards than fit, then it scrolls on its own and the count stays correct.
5. Given the board filtered like the list (O-02), then only matching cards show and counts reflect
   the filter.
6. Given the board cannot load or the connection drops, then it shows the error or offline state
   of the List (07#3.1): cards already shown stay, greyed, with the time they were last current,
   and counts are never shown as current while stale.
Not in this story: moving cards between columns by hand (O-15 covers status edits; dragging is a
T10 choice).

### O-08 · Spot stuck work at a glance
As the Observer, I want stuck tasks marked on every view, with the reason, so that I see problems
before I go looking for them.
Priority: must     Size: M
Depends on: O-01, O-07      Docs: 02#15, 06#4.3, 07#7

Acceptance criteria
1. Given a claimed task whose lease has expired or whose last heartbeat is older than 10 minutes
   (setting `lease.late_after_seconds`, provisional), then its row and card carry a stuck marker that is visible without opening it.
2. Given a task blocked with nothing changed on it, or on what blocks it, for longer than its
   threshold (O-13), then it is marked stuck with that reason.
3. Given a stuck marker, when I hover or open the task, then the reason is stated in words (for
   example "no heartbeat for 14 min"), computed from recorded events, never typed in by hand (D-05).
4. Given stuck tasks exist, then a count is visible from every view and one click filters to them.
5. Given a task stops being stuck (a heartbeat arrives), then the marker clears live (by a beat
   signal, 06#4.3).
6. Given the marker, then it is told apart without colour alone (a shape or a word as well).
Not in this story: alerts outside the dashboard; changing thresholds (O-13).

### O-09 · Spot slow work before it is stuck
As the Observer, I want tasks that have spent unusually long in a status shown as ageing, so that I
can look before they turn into problems.
Priority: should     Size: S
Depends on: O-07            Docs: 07#7.3, 07#7.4

Acceptance criteria
1. Given a task in a status longer than that status's slow threshold (provisional default: 2 × the
   median of completed stays in that status, within the bounds of 07#7.4; stuck is never adaptive), then its card and row show an ageing level
   that grows with time.
2. Given too little history to compute a median, then a fixed default is used and the marker says
   it is a default.
3. Given done, dropped and needs owner tasks, then they are not marked slow (needs owner is covered
   by O-10).
Not in this story: forecasting finish times.

### O-10 · See what is waiting on me
As the Observer, I want every task that needs my answer or approval in one place, oldest first, so
that I am never the hidden reason work stops.
Priority: must     Size: S
Depends on: O-01            Docs: 02#11, 07#3.3, 07#5, 08#8

Acceptance criteria
1. Given tasks in `needs_owner` (a question or an approval waits for me) or `in_review`, then a
   "waiting on me" count shows on every view and opens them oldest first.
2. Given such a task, then the question is shown in full with its options and recommendation, and
   how long it has waited.
3. Given an answer recorded (by Conductor or by me), then the task leaves the list live.
4. Given none, then the count shows zero rather than disappearing, so I know it is working.
5. Given a waiting question, when I answer it on the board (Waiting on me or the detail pane) with
   an option and my own words, then it is recorded as my answer, the task leaves the list live, and
   the worker gets it by the same path as an answer relayed by Conductor (08#8.1).
Owner answer: open question 1 and Q-CI-2 = B, 2026-12-11: the owner may also answer in the detail
pane (`decisions.md`; 07#3.3).

### O-11 · See priority changes as they happen
As the Observer, I want to see when a task moves up or down the order and who moved it, so that I
can follow how Claude is re-planning.
Priority: should     Size: S
Depends on: O-06            Docs: 07#6

Acceptance criteria
1. Given a task's priority or order changes, then its row or card moves to its new place live and
   shows that it moved up or down, for 1 minute (provisional).
2. Given the detail pane, then its history (O-04) shows each change of priority or order with who
   and why.
3. Given many reorders arrive at once, then the view settles in the final order and does not jump
   row by row.
Not in this story: reordering by hand (O-16).

### O-12 · Save and reuse a view
As the Observer, I want to save a view's layout, filters, sort and grouping under a name, so that I
can return to the ways I like to watch work with one click.
Priority: should     Size: M
Depends on: O-02, O-07      Docs: 07#8

Acceptance criteria
1. Given any list or board with filters, sort and grouping set, when I save it with a name, then it
   appears among my views and opens exactly as saved.
2. Given a saved view, when I change and save it, or delete it, then that takes effect and other
   saved views are unchanged.
3. Given one saved view marked default, when I open Ergon, then it opens.
4. Given a name already in use, when I save, then I am asked to replace it or choose another.
5. Given a saved view refers to something gone (a tag), then it still opens and marks the missing
   filter (as O-02 criterion 4).
Not in this story: sharing views with other people (D-10: one human user).

### O-13 · Tune what counts as slow and stuck
As the Observer, I want to change the thresholds for slow and stuck, so that the markers match how
long work really takes.
Priority: should     Size: S
Depends on: O-08, O-09      Docs: 07#3.6, 07#11

Acceptance criteria
1. Given the settings, when I set the heartbeat limit, the blocked limit, or a slow threshold per
   status, then every view applies it within one refresh.
2. Given a value that is not allowed (not a whole number of minutes, negative, or 0 anywhere but an
   ageing threshold, where 0 turns that flag off), when I save, then it is refused with the reason
   and the old value stays (07#3.6).
3. Given a change, then it is recorded with who and when, like any other change (D-05).
Not in this story: thresholds per project or per lane.

### O-14 · Comment on any task
As the Observer, I want to add a comment to any task, so that I can steer or explain without
changing its fields.
Priority: must     Size: S
Depends on: O-03            Docs: 02#8, 07#5

Acceptance criteria
1. Given the detail pane, when I write and post a comment, then it shows with me as the author and
   the time, and the Consumer holding the task sees it the next time it reads the task.
2. Given a comment, then I can mark its kind (`note`, `decision`, `tried`, `failed`, `worked`,
   `learned`, `next`); a question or an answer is its own record, not a comment kind (O-10).
3. Given posting fails (lost connection), then my text is kept in the box with the error, not lost.
4. Given an empty comment, then it cannot be posted.
5. Given a comment I posted, when I edit it, then the new text shows, marked edited, and the old
   text stays in the history; no comment can be deleted by anyone (02#8 CM-2, CM-3).
Not in this story: deleting a comment (never; redaction is the one exception, E-7).
Owner answer: open question 2, 2026-12-11: the owner may edit their own comments, old text kept in
history; no deletes (`decisions.md`).

### O-15 · Edit a task when it needs a human
As the Observer, I want to change any field of a task from the detail pane, with a reason, so that
I can fix what Claude got wrong without asking Claude to do it.
Priority: must     Size: M
Depends on: O-03, O-04      Docs: 02#13.3, 02#13.7, 07#9

Acceptance criteria
1. Given the detail pane, when I edit title, description, status, priority, tags, model lane, due
   date or the work contract and save with a reason, then the change is stored and shows
   in the history as a break-glass edit by the owner with that reason.
2. Given a status change the state machine does not allow (from T01), then it is refused with the
   reason and the allowed next statuses.
3. Given the task changed after I opened it, when I save, then I am shown what changed and choose
   to reapply my edit or discard it; nothing is overwritten silently.
4. Given a task held by a Consumer, when I save an edit, then the edit is stored and the holder is
   told on its next read or heartbeat that the task changed under it.
5. Given an edit without a reason, then save still works and the reason is recorded as empty,
   except for release, block, close, drop, redact and delete, which need one (E-4). The dialog
   prompts for a reason; it never requires one for any other edit.
6. Given a closed task, when I delete it with a reason, then it leaves every list, board and
   count, nothing is removed, and I can restore it as it was (02#13.7).
Owner answer: open question 3, 2026-12-11: a break-glass reason is optional, prompted, not
required. PQ-2, 2026-12-11: never hard delete; soft delete is fine (criterion 6).
Not in this story: bulk edits; editing results of past attempts (they are a record).

### O-16 · Reorder priorities by hand
As the Observer, I want to drag a task up or down the priority order on the list or board, so that
I can say what matters most without writing a comment.
Priority: should     Size: M
Depends on: O-15            Docs: 02#13.5, 07#9.3

Acceptance criteria
1. Given a list sorted by priority order or a board column, when I drag a task to a new place, then
   its order is saved, the history records it as mine, and other open views show the new order.
2. Given the order changed under me while dragging, then the drop applies against the current
   order and the task lands where I put it relative to its neighbours, or I am told it could not.
3. Given a list sorted by anything other than priority order, then dragging is not offered.
4. Given a keyboard user, then the same move can be made without a mouse.
Not in this story: changing priority level by drag (that is an edit, O-15).

### O-17 · Take a task back from the agent holding it
As the Observer, I want to release or stop a claimed task, so that work held by a stuck or wrong
agent can go back to the queue or wait for me.
Priority: should     Size: S
Depends on: O-08, O-15      Docs: 02#14, 07#9.1

Acceptance criteria
1. Given a claimed task, when I release it with a reason, then the claim ends, the attempt is
   closed as released by the owner, and the task returns to ready for any Consumer to claim.
2. Given a claimed task, when I stop it (a block with `force`), then the claim ends and the task
   goes to `blocked` with my reason, and is not handed out again until I change it.
3. Given the former holder sends a heartbeat or a result after I released it, then it is refused
   with a message saying the owner took the task back, and the refusal is in the history (an `attempt.stale_call` event, CL-9).
4. Given the task was released by someone else first, when I act, then I am told it is no longer
   claimed.
Not in this story: stopping the agent's process (Conductor's job, `08-conductor-integration.md`).

### O-18 · See who is working on what
As the Observer, I want to group the board or list by holder or model lane, so that I can see each
worker's load and which lanes are waiting.
Priority: should     Size: S
Depends on: O-07            Docs: 07#3.4

Acceptance criteria
1. Given the board, when I group by holder (the actor and its `worker_label`) or by model lane, then each
   group is a row of the board with its own counts.
2. Given a lane with ready tasks and no holder working in it, then that is visible from the group's
   counts.
3. Given a holder with nothing claimed, then it is still listed as idle if it has worked in the last
   24 hours (provisional), so an idle worker is visible.
4. Given a holder whose attempt's heartbeat is late or whose lease has expired, then its row says
   so in words ("late", "lease expired") and it is not counted as working.
Not in this story: starting or stopping workers.

### O-19 · Link straight to a task or a view
As the Observer, I want every task, saved view and filtered view to have its own address, so that
Conductor can link me to it and a reload keeps my place.
Priority: should     Size: S
Depends on: O-03            Docs: 07#8

Acceptance criteria
1. Given a task's short key, when I open its address, then the view opens with that task's detail
   pane open.
2. Given a filtered or saved view, when I reload or open its address, then the same filters, sort,
   grouping and open pane come back.
3. Given an address for a task that does not exist, then I see "no such task" with the key, not an
   error page.
Not in this story: access from outside the LAN (D-16).

### O-20 · Read the flow numbers
As the Observer, I want throughput, cycle time, lead time and work in progress for a period, so
that I can tell whether work is flowing better or worse over time.
Priority: could     Size: M
Depends on: O-04            Docs: 07#3.5, 07#10

Acceptance criteria
1. Given a period (last 7 days by default, provisional), then I see tasks done per day, median and
   85th-percentile cycle time and lead time, and current work in progress per status, using the
   definitions in `07-dashboard-views.md`.
2. Given the same filters as the list (O-02), then the numbers cover only matching tasks.
3. Given a number, then I can open the tasks it was computed from.
4. Given too few tasks in the period to compute a percentile, then it says so instead of showing a
   misleading value.
Not in this story: charts beyond a simple trend per number; cost reports.

---

## INVEST check
Every story above was checked against the README's six tests:
- **Independent:** each names the stories it needs in "Depends on"; none needs an unfinished story
  outside this file except the state machine (T01), which O-15 criterion 2 refers to.
- **Negotiable:** no endpoint, table or component is named. Layout choices (columns, drag) are left
  to T10 and T11.
- **Valuable:** each "so that" is something the owner would notice while watching or fixing work.
- **Estimable:** the unknowns (thresholds, numbers) are marked provisional for T10, not hidden.
- **Small:** all S or M; nothing is L. The original "dashboard" was split into O-01 to O-07, and
  "stuck and slow" into O-08, O-09 and O-13.
- **Testable:** every criterion is Given/When/Then; each has at least one unhappy path (empty, lost
  connection, two writers, bad input).

## Defaults set here (reversible until T10 and T16 approve them)
- Break-glass edits need no reason, but ask for one (O-15 criterion 5; owner, open question 3).
- The owner may release or stop a task a Consumer holds, and the holder's late heartbeat or result
  is refused (O-17).
- Stuck is computed from recorded events only: expired lease, stale heartbeat, blocked too long
  (O-08). Slow is relative to past time in the same status (O-09).
- Sign-in for the owner is a system story (T16), so no Observer story covers it.

## Not in v1
- Notifications outside the browser, on a phone, or by email (D-10, D-16).
- More than one human user, shared views, or roles (D-10).
- Time tracking by hand (D-10).
- Access to the dashboard from outside the LAN (D-16).

## Owner answers (2026-12-11; were open questions)
All three were answered by the owner on 2026-12-11 (`decisions.md`): **1 = B** (also answer in the
detail pane: O-10 criterion 5); **2** the owner edits their own comments, old text kept, no
deletes (O-14 criterion 5); **3** reason optional, prompted (O-15 criterion 5). As asked:
1. **Answering owner questions on the board.** Today questions reach the owner only through
   Conductor. Options: A, the board only shows them (O-10) and answers go through Conductor;
   B, the owner can also answer in the detail pane and Conductor relays the answer to the worker.
   Recommendation: B as a could story after T07 settles the relay, since the answer still reaches
   the worker through one path. For the owner, through Conductor; T07 should note it.
2. **Editing or deleting comments.** Recommendation: the owner may edit their own comments, with
   the old text kept in the history; nobody deletes. Owner to confirm.
3. **Reason on break-glass edits.** Recommendation: optional but prompted (as written). Required
   would make the audit stronger and edits slower. Owner to confirm.
