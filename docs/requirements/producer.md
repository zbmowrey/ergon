# Producer stories — Ergon

The **Producer** is Claude in a conversation with the owner: it files the tasks they agree on,
then enriches them with notes, attachments and links as more is learned. Format, ids and the
INVEST rules: `README.md` in this folder. Written by T02 (2026-12-11).
Integrated by T16 (2026-12-11): terms follow the enums and glossary of
`02-domain-model.md` (sections 5 and 21), and each "Docs:" line names `<doc number>#<section>`
(`02#4.2` is `02-domain-model.md` section 4.2). What T16 changed, and why, is in
`traceability.md`. Every owner question was answered on 2026-12-11; each story it touched cites
the answer.

Numbers in criteria (sizes, times, counts) are **provisional** unless a story says otherwise.

What the Producer needs, in one line: file a task in one call, enrich it later, never lose the
owner's words, and never create a duplicate or a lost update.

## Filing

### P-01 · File a task from the owner's words in one call
As the Producer, I want to file a task with just a title and the owner's words, so that
nothing the owner asked for is lost while the conversation moves on.
Priority: must     Size: M
Depends on: none            Docs: 02#4.2, 02#16.2, 04#6.1, 05#7.1, 08#4.1

Acceptance criteria
1. Given a title and the owner's words (`owner_words`), when the Producer files a
   task, then one call creates it in status `inbox` and returns its id, its short human key
   and the link to its detail pane.
2. Given the owner's words with line breaks, quotes, code blocks, emoji and trailing spaces,
   when the task is read back, then they are byte-for-byte the text that was sent.
3. Given a filed task, when an agent tries to change the owner's words, then the change is
   refused with an error saying the field is write-once for agents. Only the owner may change it
   (O-15), the old text stays in the history, and a later statement by the owner is a comment
   made on the owner's behalf (P-10).
4. Given a request with no title, or a title over 200 characters (provisional), when it is
   sent, then nothing is created and the error names the field and the rule.
5. Given only a title and the owner's words, then every other field is empty (null), never a
   made-up default, except status, creation time and who filed it.
Not in this story: classification, estimates, the work contract (P-04 to P-08).
INVEST: pass.

### P-02 · Retry a filing without creating a duplicate
As the Producer, I want to retry a filing whose answer I never got, so that a dropped
connection does not leave the owner with two copies of a task or none.
Priority: must     Size: S
Depends on: P-01            Docs: 04#4, 05#5.5, 08#11.2

Acceptance criteria
1. Given a filing sent with an idempotency key, when the same request is sent again with the same
   key within 24 hours (provisional), then no second task is created and the answer is the
   first task's id and key.
2. Given the same key with a different body, when it is sent, then it is refused with a conflict
   error and nothing changes.
3. Given Ergon is unreachable or times out, when the Producer files, then the Producer gets an
   error it can tell apart from a refusal (retry is safe), and no half-written task exists
   afterwards.
Not in this story: queueing filings on the Producer's side while Ergon is down (`08#11`; S-25 to S-27).
INVEST: pass (depends on P-01).

### P-03 · Record where a task came from
As the Producer, I want each task to record who filed it and from which conversation, so
that a Consumer or the owner can trace a task back to the talk that created it.
Priority: must     Size: S
Depends on: P-01            Docs: 02#3, 02#4.2, 04#3.3

Acceptance criteria
1. Given a filing, then the filer (`created_by`) is set from the caller's identity, not from
   the request body, and the request cannot override it.
2. Given where the task came from and that conversation's or session's reference, when they are
   sent, then they are stored and shown on the task; when they are not sent, the fields are empty,
   not guessed.
3. Given a caller with no valid identity, when it files, then it is refused and nothing is
   created.
INVEST: pass (depends on P-01).

### P-04 · Find existing tasks before filing
As the Producer, I want to search open and recent tasks by words, tags, project and status,
so that I add to an existing task instead of filing a duplicate.
Priority: must     Size: M
Depends on: P-01            Docs: 02#16.3, 04#7.6, 05#8

Acceptance criteria
1. Given 5,000 tasks (provisional), when the Producer searches by a phrase from a task's title
   or owner's words, then that task is in the first 10 results and the answer comes in under
   1 second (provisional).
2. Given results, then each is one line (key, title, status, project, last change) and the
   answer is under 4,000 characters (provisional) unless the Producer asks for more.
3. Given filters for tag, project, status and filed-since, when combined, then only tasks
   matching all of them come back.
4. Given a search that matches nothing, then the answer says so plainly and is not an error.
5. Given a malformed filter (an unknown status, a bad date), then the error names the filter.
INVEST: pass (depends on P-01).

### P-05 · File several related tasks in one call
As the Producer, I want to file a group of tasks from one conversation in one call, with the
links between them, so that a plan agreed with the owner lands whole or not at all.
Priority: should     Size: M
Depends on: P-01, P-14            Docs: 02#16.2, 04#6.1, 05#7.1

Acceptance criteria
1. Given up to 50 tasks (provisional) with relations between them named by local references,
   when they are filed, then all are created, each relation points at the right new task, and
   the answer maps each local reference to its id and key.
2. Given one invalid task in the batch, when it is filed, then none is created and the error
   says which item and which field.
3. Given a batch retried with the same request key, then nothing is duplicated (as P-02).
INVEST: pass (depends on P-01, P-14).

## Describing the task

### P-06 · Classify a task
As the Producer, I want to set a task's type, tags, project, repo or app and area, so that
the owner can filter the board and a Consumer knows where the work lives.
Priority: must     Size: S
Depends on: P-01            Docs: 02#4.3, 02#5, 02#6

Acceptance criteria
1. Given a type (`task`, `bug`, `research`, `chore`, `decision`, `group`), tags, a project, a
   repo or app and an area, when the Producer sets them, then each is stored and filterable.
2. Given tags that differ only in case or surrounding spaces, then they are stored as one tag.
3. Given an unknown type, then the change is refused and the error lists the allowed types.
4. Given a tag added and one removed in the same change, then both happen and the audit
   history records each.
INVEST: pass (depends on P-01).

### P-07 · Set priority and place a task in the list
As the Producer, I want to set a task's priority and put it above or below another task, so
that the order the owner and I agreed is the order work is pulled.
Priority: must     Size: M
Depends on: P-01            Docs: 02#13.5, 04#5

Acceptance criteria
1. Given a priority from the allowed set (`urgent`, `high`, `normal`, `low`), when it is set, then the task shows it and lists
   sorted by priority reflect it.
2. Given "place before task X" or "place after task X", when it is applied, then the task sits
   exactly there in that ordered list (the ordinal) and no other task's relative order changes.
3. Given two Producers moving different tasks into the same gap at the same time, then both
   moves land, the final order is the same for every reader, and no two tasks share a place.
4. Given a reference to a task that does not exist or is in another list, then the move is
   refused and nothing changes.
INVEST: pass (depends on P-01).

### P-08 · Estimate effort, impact, confidence and reversibility
As the Producer, I want to record estimates of effort, impact, confidence and risk, so that
the owner can weigh tasks against each other and see what was a guess.
Priority: should     Size: S
Depends on: P-01            Docs: 02#4.5

Acceptance criteria
1. Given values on the scales that `02-domain-model.md` defines, when they are set, then they
   are stored and shown with their scale.
2. Given a value outside its scale, then it is refused and the error gives the scale.
3. Given a task with no estimates, then it shows "not estimated", never a zero.
4. Given an estimate changed later, then the earlier value and the reason stay in the history.
INVEST: pass (depends on P-01; the scales come from T01).

### P-09 · Write the work contract on a task
As the Producer, I want to write the brief's fields on the task (goal, scope, allowed changes,
verification, prohibited, data handling, known context, escalation), so that a Consumer can
be briefed from the task with nothing lost (D-07).
Priority: must     Size: M
Depends on: P-01            Docs: 02#4.7, 02#19, 08#6

Acceptance criteria
1. Given some or all work contract fields, when the Producer sets them, then
   each is stored as written and the others stay empty.
2. Given a task with a full contract, when a brief is rendered from it, then every field appears
   word for word in the brief's shape.
3. Given a task with missing contract fields, when it is rendered, then each missing field is
   marked missing, not dropped.
4. Given a contract field over the markdown limit of 02#18 (64 KB, provisional), then it is refused with the
   limit; a long text goes in as an attachment (P-11).
INVEST: pass (depends on P-01).

### P-10 · Add a note while the work is discussed
As the Producer, I want to add notes of a stated kind (`note`, `decision`, `tried`, `failed`,
`worked`, `learned`, `next`) to a task, so that what the owner and I discover later travels with the task.
Priority: must     Size: S
Depends on: P-01            Docs: 02#8

Acceptance criteria
1. Given a note with a kind and a body, when it is added, then it appears on the task with
   its author, time and kind, after the notes already there.
2. Given an unknown kind or an empty body, then it is refused and the error says why.
3. Given a note added to a task that is done or dropped, then it is accepted and the task's
   status does not change.
4. Given a note, when the Producer later needs to correct it, then the correction is a new note
   that points at the old one; the old note stays readable.
Not in this story: questions and answers, which are their own record (P-19, C-10).
INVEST: pass (depends on P-01).

### P-11 · Attach a file
As the Producer, I want to attach a file (a log, a screenshot, a long spec) to a task, so
that a Consumer has the evidence without hunting for it.
Priority: must     Size: M
Depends on: P-01            Docs: 02#9, 01#8, 04#9, 05#10

Acceptance criteria
1. Given a file up to 25 MB, when it is attached, then the task lists it with
   name, media type, size and checksum, and reading it back returns the same bytes.
2. Given a file over the limit, then it is refused with the limit and nothing is stored.
3. Given the same file attached twice to one task, then the second attach is reported as a
   duplicate and stores no second copy.
4. Given an upload cut off part way, then no partial attachment is listed.
INVEST: pass (depends on P-01).
Owner answer: PQ-3, 2026-12-11: 25 MB per attachment is fine (`decisions.md`).

### P-12 · Link a task to things outside Ergon
As the Producer, I want to attach references (a web address, a knowledge-base id, a file path,
a commit, a pull request), so that a Consumer can open the sources the conversation used.
Priority: must     Size: S
Depends on: P-01            Docs: 02#9

Acceptance criteria
1. Given a reference of a stated kind with an optional label, when it is added, then the task
   lists it with its kind and label.
2. Given a reference whose form does not fit its kind (a web address with no scheme, a commit
   that is not a hash), then it is refused with the expected form.
3. Given a reference, then Ergon stores it without fetching it; whether it resolves is not checked.
INVEST: pass (depends on P-01).

## Changing and connecting tasks

### P-13 · Update a task as details emerge, without overwriting someone else
As the Producer, I want to change a task's fields with a reason, and be told if someone else
changed it first, so that no update is silently lost.
Priority: must     Size: M
Depends on: P-01            Docs: 02#12, 04#5, 05#5.4

Acceptance criteria
1. Given a change to one or more fields with an optional reason, when it is applied, then only
   those fields change and the history records, per field, the old value, the new value, who,
   when and why (D-05).
2. Given a change that states the version it was based on, when the task has moved on since,
   then the change is refused with a conflict error that carries the current version, and
   nothing is written.
3. Given a change with no field that differs from the stored values, then it succeeds, writes
   no history entry and the version does not move.
4. Given a field a Producer may not set (the filer, claim fields, derived times), then that
   change is refused and the error names the field.
INVEST: pass (depends on P-01).

### P-14 · Relate tasks to each other
As the Producer, I want to say that a task depends on, blocks, duplicates, supersedes or is
related to another, so that work is pulled in the right order and the owner sees the links.
Priority: must     Size: M
Depends on: P-01            Docs: 02#7

Acceptance criteria
1. Given a relation from task A to task B, when it is added, then A shows it and B shows the
   inverse (depends on / blocks; supersedes / superseded by).
2. Given a depends-on relation that would close a cycle, then it is refused and the error names
   the cycle.
3. Given a relation to a task that does not exist, or to the task itself, then it is refused.
4. Given a relation removed, then both sides lose it and the history records the removal.
INVEST: pass (depends on P-01).

### P-15 · Split a task into smaller ones
As the Producer, I want to make a task the parent of smaller tasks, so that a request too big
for one worker becomes pieces that can be pulled separately.
Priority: should     Size: M
Depends on: P-01, P-14            Docs: 02#13.6

Acceptance criteria
1. Given a parent and new or existing children, when they are linked, then the parent lists its
   children with each one's status, and each child names its parent.
2. Given a parent, then it shows how many children are done out of how many, derived, never typed.
3. Given a child asked to copy the parent's project, tags and contract, then those are copied
   once at that moment and later edits to either do not flow to the other.
4. Given a link that would make a task its own ancestor, then it is refused.
INVEST: pass (depends on P-01, P-14).

### P-16 · Route a task to the right worker
As the Producer, I want to set the lane, the reasoning effort, the agent kind and whether the
owner must approve the task first, so that it goes to the worker that suits it.
Priority: must     Size: S
Depends on: P-01            Docs: 02#4.6, 02#6, 02#11, 08#4.3

Acceptance criteria
1. Given a lane (one of the instance's lanes, such as `opus`, or the built-in `any`), a reasoning
   effort and an agent kind, when they are set, then they are stored and filterable.
2. Given a lane or agent kind Ergon does not know, then it is refused and the error lists the
   known values.
3. Given `requires_approval` set, then the task shows it plainly and it cannot be pulled until
   the owner approves it (O-10).
4. Given an existing task moved into a guarded lane (such as `fable`) without the owner's
   consent, then the move is refused (LN-3).
INVEST: pass (depends on P-01).

### P-17 · Mark a task ready to be pulled
As the Producer, I want to move a task from the inbox to ready once its contract is complete,
so that only tasks a Consumer can finish are handed out.
Priority: must     Size: S
Depends on: P-09, P-16            Docs: 02#13.2

Acceptance criteria
1. Given a task that meets the ready rule (02#13.2), when the
   Producer marks it ready, then its status changes and the time it became ready is recorded.
2. Given a task that does not, then it is refused and the error lists each unmet condition.
3. Given a task with `requires_approval` and no approval yet, when it is marked ready, then it
   goes to `needs_owner` (reason `approval`) to wait for the owner, not into the queue (AP-1).
INVEST: pass (depends on P-09, P-16; the rule list is 02#13.2).
Owner answer: PQ-1 = A, 2026-12-11: the Producer marks a task ready without owner review unless
"needs owner approval" is set (`decisions.md`).

### P-18 · Close a task that will not be worked
As the Producer, I want to drop a task, or mark it a duplicate of or superseded by another,
with a reason, so that the board stays honest and the owner's words stay findable.
Priority: must     Size: S
Depends on: P-01, P-14            Docs: 02#5, 02#13.3, 02#13.7

Acceptance criteria
1. Given a resolution (`wont_do`, `duplicate`, `superseded`, `obsolete`) and a reason, when it
   is applied, then the task is `dropped` with that resolution and leaves the open lists.
2. Given duplicate or superseded with no other task named, then it is refused.
3. Given a closed task, when searched for with "include closed", then it is found with its
   owner's words, notes and history intact; nothing is deleted.
4. Given a task held by a Consumer, when the Producer closes it, then it is refused unless the
   Producer sends `force`, and the holder is told (Consumer stories cover what it does then).
INVEST: pass (depends on P-01, P-14).
Owner answer: PQ-2, 2026-12-11: never hard delete; a soft delete (`deleted_at`) is fine and is the
owner's act, not the Producer's (02#13.7, O-15 criterion 6). Redaction stays the one exception for
content (DM-11).

### P-19 · Record the owner's answer to a question
As the Producer, I want to store the owner's answer next to the question it answers, word for
word, so that the Consumer that asked can carry on with exactly what the owner said.
Priority: must     Size: S
Depends on: P-01            Docs: 02#11, 08#8

Acceptance criteria
1. Given an open question on a task, when the Producer relays an answer, then the answer is
   kept verbatim on the question, on the owner's behalf, with who relayed it and when.
2. Given the task was waiting on the owner (`needs_owner`), then it returns to the status it
   held before the question and the history shows the round trip.
3. Given an answer to a question that is already answered, then it is refused unless sent as a
   revision, and the first answer stays readable.
INVEST: pass (depends on P-01; the question is asked by C-10 or by a Producer).

### P-20 · Confirm to the owner what was filed
As the Producer, I want to read back a task in one call, in a short form, so that I can tell
the owner what I filed, in a line, with a link they can open.
Priority: must     Size: S
Depends on: P-01            Docs: 02#16.3, 05#8, 07#8, 01#10

Acceptance criteria
1. Given a task key, when the Producer asks for the summary, then it gets key, title, status,
   priority, lane, the last 3 notes and the detail-pane link in under 1,500 characters (provisional).
2. Given an unknown key, then the answer says not found and suggests the closest keys.
INVEST: pass (depends on P-01).

### P-21 · Set when work may start and when it is due
As the Producer, I want to set a not-before time and a due time, so that the owner's timing
is respected without me remembering it.
Priority: could     Size: S
Depends on: P-01            Docs: 02#4.9, 02#14

Acceptance criteria
1. Given a not-before and a due time with a time zone, then both are stored in UTC and shown in
   the reader's zone.
2. Given a due time earlier than the not-before time, then it is refused.
3. Given a time with no zone, then it is refused and the error asks for one.
INVEST: pass (depends on P-01; what a Consumer does with not-before is a Consumer story).

### P-22 · Store a field Ergon has no name for
As the Producer, I want to put small extra key-value data on a task, so that a need the
schema did not foresee does not force a schema change first.
Priority: could     Size: S
Depends on: P-01            Docs: 02#4.10, 02#18

Acceptance criteria
1. Given keys and values (`custom`), when they are set, then they are stored, shown on the
   detail pane and returned on read.
2. Given more than 50 keys or 16 KB in total (provisional), then the change is refused with the limit.
3. Given a key that clashes with a named field, then it is refused.
INVEST: pass (depends on P-01).

## Not in v1
From D-10, not written as stories: a second human user; phone notifications; importing the
roadmap or lab queue; replacing project folders (a task links to its project with P-06);
time tracking; Producers that are not Claude Code (the agent kind is stored, nothing more).
Hard deletion of a task, in any version (owner, PQ-2): P-18 closes; the owner may soft delete a
closed task (O-15 criterion 6).

## Owner answers (2026-12-11; were open questions)
Answered by the owner on 2026-12-11 (`owner-answers-2026-12-11.md`, `decisions.md`): **PQ-1 = A**;
**PQ-2** never hard delete, soft delete is fine; **PQ-3** 25 MB is fine. The questions as asked:
- **PQ-1 May the Producer mark a task ready without the owner seeing it first?** (A) yes,
  unless "needs owner approval" is set (P-16, P-17 as written); (B) every task waits in the
  inbox for the owner. Recommended: A, since the owner's role is "observe and break-glass".
- **PQ-2 Hard delete.** Recommended: never in v1; dropping keeps everything (P-18). A delete for
  something filed by mistake with private content in it may be wanted later.
- **PQ-3 Attachment limit.** 25 MB per file is provisional; the owner may want larger (video).
