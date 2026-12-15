package harness_test

import (
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The acceptance criteria of progress and results (C-08, C-09, S-31 criterion 1; W4-04) on REST
// and on MCP, each on a fresh core per surface (onBoth). The worker is an actor with read and
// consume only, as Conductor's worker slots are (08#2).

// worker is a token of an actor with read and consume, the capabilities of a worker slot.
func (c *consumerOn) worker() string {
	caps := []domain.Capability{domain.CapRead, domain.CapConsume}
	return harness.Token(c.t, c.s.h, "worker-1", caps, caps)
}

// claimAs claims args as token and returns the attempt's id.
func (c *consumerOn) claimAs(token string, args map[string]any) string {
	c.t.Helper()
	o, got := c.claim(token, args)
	id, _ := at(got, "attempt", "id").(string)
	if !o.Accepted || id == "" {
		c.t.Fatalf("claim %v: %+v %v", args, o, got)
	}
	return id
}

// comment adds a comment to task as token.
func (c *consumerOn) comment(token, task string, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	tool := map[string]any{"task": task}
	maps.Copy(tool, args)
	return c.s.ask(c.t, token, call{op: ops.OpCommentAdd, method: http.MethodPost, path: "/tasks/" + task + "/comments", body: jsonBody(args), args: tool, key: c.key()})
}

// events are a task's events, oldest first.
func (c *consumerOn) events(key string) []domain.Event {
	c.t.Helper()
	page, err := c.s.h.TaskHistory(c.ctx, acceptOwner, key, ops.Page{Limit: 200})
	if err != nil {
		c.t.Fatal(err)
	}
	return page.Events
}

func lastOf(events []domain.Event, action string) *domain.Event {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Action == action {
			return &events[i]
		}
	}
	return nil
}

// result is a finish with every field of 02#10.2.
func result(outcome string) map[string]any {
	return map[string]any{
		"outcome": outcome, "summary": "The parser reads nested lists.", "changed": []any{map[string]any{"repo": "ergon", "path": "parse.go", "note": "nested lists"}},
		"commits": []any{map[string]any{"repo": "ergon", "sha": "4ec5036", "title": "parse nested lists"}}, "verified": "go test ./...: ok",
		"findings": []any{"the fixture had a tab"}, "next": "Port the writer.", "reason": "the work is done",
	}
}

// C-08 criterion 1: marking a claim in progress moves the task, sets started_at once (a second start
// moves nothing) and is an audit event with the worker as actor.
func TestC08_AC1_StartingTheWorkIsRecordedOnce(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		o, got := c.attempt(worker, ops.OpAttemptStart, id, map[string]any{})
		started := atTime(t, got, "attempt", "started_at")
		c.s.h.Clock.Advance(time.Minute)
		_, again := c.attempt(worker, ops.OpAttemptStart, id, map[string]any{})
		events := c.events(task.Key)
		claim, start := lastOf(events, ops.OpQueueClaim), lastOf(events, ops.OpAttemptStart)
		if !o.Accepted || c.task(task.Key).Status != domain.StatusInProgress || !atTime(t, again, "attempt", "started_at").Equal(started) ||
			start == nil || start.Actor != claim.Actor || start.Actor == domain.OwnerActorID() || len(slices.DeleteFunc(events, func(e domain.Event) bool { return e.Action != ops.OpAttemptStart })) != 1 {
			t.Errorf("the start: %+v %v; events %+v", o, got, events)
		}
	})
}

// C-08 criterion 2: the holder adds comments of any kind, stored in order with it as author; a
// comment does not renew the lease, a heartbeat does and carries a short progress note.
func TestC08_AC2_TheHolderNotesHowItIsGoing(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		lease := at(c.peek(opus), "lanes", 0, "open_attempts", 0, "lease_expires_at")
		c.s.h.Clock.Advance(time.Minute)
		kinds := []string{"tried", "decision", "learned", "failed", "worked", "next"}
		for _, kind := range kinds {
			if o, got := c.comment(worker, task.Key, map[string]any{"kind": kind, "body": "a " + kind}); !o.Accepted {
				t.Errorf("a %s note: %+v %v", kind, o, got)
			}
		}
		page, err := c.s.h.ListComments(c.ctx, acceptOwner, ops.CommentList{Task: task.Key, Limit: 20})
		claim := lastOf(c.events(task.Key), ops.OpQueueClaim)
		got := []string{}
		for _, cm := range page.Comments {
			got = append(got, cm.Kind)
		}
		if err != nil || !slices.Equal(got, kinds) || page.Comments[0].Author != claim.Actor {
			t.Errorf("the notes: %+v %v", page, err)
		}
		if now := at(c.peek(opus), "lanes", 0, "open_attempts", 0, "lease_expires_at"); now != lease {
			t.Errorf("a comment moved the lease from %v to %v", lease, now)
		}
		o, beat := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{"progress_note": "half way"})
		if !o.Accepted || at(beat, "attempt", "progress_note") != "half way" || at(beat, "lease", "expires_at") == lease {
			t.Errorf("a heartbeat with a note: %+v %v", o, beat)
		}
	})
}

// C-08 criterion 3: a note of an unknown kind or an empty one is refused, as a comment or as a
// heartbeat's progress note.
func TestC08_AC3_AnUnknownOrEmptyNoteIsRefused(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		for what, args := range map[string]map[string]any{"an unknown kind": {"kind": "guess", "body": "x"}, "an empty note": {"kind": "tried", "body": " "}} {
			if o, _ := c.comment(worker, task.Key, args); o.Code != string(domain.CodeValidationFailed) {
				t.Errorf("%s: %+v", what, o)
			}
		}
		if o, _ := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{"progress_note": ""}); o.Code != string(domain.CodeValidationFailed) {
			t.Errorf("an empty progress note: %+v", o)
		}
	})
}

// C-08 criterion 4: a progress note on a task the worker does not hold is refused: a comment on
// another's task (the worker has no produce) and a heartbeat on another's attempt.
func TestC08_AC4_ANoteOnATaskIDoNotHoldIsRefused(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		mine, theirs, worker := c.ready("mine", "opus", nil), c.ready("theirs", "sonnet", nil), c.worker()
		c.claimAs(worker, opus)
		other := c.claimAs(c.another(), map[string]any{"lane": "sonnet"})
		if o, _ := c.comment(worker, theirs.Key, map[string]any{"kind": "tried", "body": "x"}); o.Code != string(domain.CodeForbidden) {
			t.Errorf("a note on another's task: %+v", o)
		}
		if o, _ := c.comment(worker, c.file("nobody's", "opus", nil).Key, map[string]any{"kind": "tried", "body": "x"}); o.Code != string(domain.CodeForbidden) {
			t.Errorf("a note on a task nobody holds: %+v", o)
		}
		if o, _ := c.attempt(worker, ops.OpAttemptHeartbeat, other, map[string]any{"progress_note": "x"}); o.Code != string(domain.CodeForbidden) {
			t.Errorf("a heartbeat on another's attempt: %+v", o)
		}
		if o, _ := c.comment(worker, mine.Key, map[string]any{"kind": "tried", "body": "x"}); !o.Accepted {
			t.Errorf("a note on my own task: %+v", o)
		}
	})
}

// C-09 criterion 1: a result is stored on the attempt and the claim ends.
func TestC09_AC1_AResultIsStoredOnTheAttemptAndTheClaimEnds(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		o, got := c.attempt(worker, ops.OpAttemptFinish, id, result("done"))
		a := at(got, "attempt")
		if !o.Accepted || at(a, "state") != "ended" || at(a, "outcome") != "done" || at(a, "summary") != "The parser reads nested lists." ||
			at(a, "changed", 0, "path") != "parse.go" || at(a, "commits", 0, "sha") != "4ec5036" || at(a, "verified") != "go test ./...: ok" ||
			at(a, "findings", 0) != "the fixture had a tab" || at(a, "next") != "Port the writer." || at(got, "lease") != nil {
			t.Errorf("the finish: %+v %v", o, got)
		}
		if held := c.task(task.Key); held.CurrentAttemptID != nil {
			t.Errorf("the claim did not end: %+v", held)
		}
		if o, _ := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{}); o.Code != string(domain.CodeAttemptEnded) {
			t.Errorf("a heartbeat after the finish: %+v", o)
		}
	})
}

// C-09 criterion 2: done makes the task done with resolution completed and its done time; partial,
// blocked and failed block it with the outcome's reason, out of the queue, with the next step on
// the attempt for a Producer. Done needs verified when the task names a verification (R-2).
func TestC09_AC2_EachOutcomeTakesTheTaskToItsStatus(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		worker := c.worker()
		done := c.ready("done", "opus", nil)
		id := c.claimAs(worker, opus)
		c.attempt(worker, ops.OpAttemptFinish, id, result("done"))
		got := c.task(done.Key)
		if got.Status != domain.StatusDone || got.Resolution == nil || *got.Resolution != domain.ResolutionCompleted || got.ClosedAt == nil ||
			got.ResultAttemptID == nil || got.ResultAttemptID.String() != id {
			t.Errorf("done: %+v", got)
		}
		for outcome, reason := range map[string]domain.StatusReason{
			"partial": domain.ReasonAttemptPartial, "blocked": domain.ReasonAttemptBlocked, "failed": domain.ReasonAttemptFailed,
		} {
			c.blockedBy(worker, outcome, reason)
		}
		checked := c.ready("checked", "opus", domain.Input{"verification": "go test ./..."})
		id = c.claimAs(worker, opus)
		args := result("done")
		delete(args, "verified")
		if o, _ := c.attempt(worker, ops.OpAttemptFinish, id, args); o.Code != string(domain.CodeEvidenceRequired) || c.task(checked.Key).Status != domain.StatusClaimed {
			t.Errorf("done without verified on a task that names a verification: %+v", o)
		}
	})
}

// blockedBy finishes a new task with outcome and holds it blocked by reason, out of the queue, with
// what it waits for, the reason as its note and the next step on the attempt.
func (c *consumerOn) blockedBy(worker, outcome string, reason domain.StatusReason) {
	c.t.Helper()
	task := c.ready(outcome, "opus", nil)
	id := c.claimAs(worker, opus)
	args := result(outcome)
	args["blocked_on"] = "the owner's key"
	o, ans := c.attempt(worker, ops.OpAttemptFinish, id, args)
	got := c.task(task.Key)
	if !o.Accepted || got.Status != domain.StatusBlocked || *got.StatusReason != reason || *got.BlockedOn != "the owner's key" ||
		*got.StatusNote != "the work is done" || got.ResultAttemptID != nil || at(ans, "attempt", "next") != "Port the writer." {
		c.t.Errorf("%s: %+v %+v", outcome, o, got)
	}
	if again := c.claimed(opus); at(again, "claimed") != false {
		c.t.Errorf("%s is still in the queue: %v", outcome, again)
	}
}

// C-09 criterion 3: a result with no outcome or no summary is refused and the claim stays.
func TestC09_AC3_AResultWithNoOutcomeOrSummaryIsRefused(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		held := c.task(task.Key)
		for _, drop := range []string{"outcome", "summary"} {
			args := result("done")
			delete(args, drop)
			o, got := c.attempt(worker, ops.OpAttemptFinish, id, args)
			if o.Code != string(domain.CodeValidationFailed) || !slices.Contains(o.Fields, drop+":required") || c.task(task.Key).Version != held.Version || !holds(got, drop) {
				t.Errorf("no %s: %+v %v", drop, o, got)
			}
		}
		if o, _ := c.attempt(worker, ops.OpAttemptHeartbeat, id, map[string]any{}); !o.Accepted {
			t.Errorf("the claim did not stay: %+v", o)
		}
	})
}

// C-09 criterion 4: the same result sent twice with its key (a lost connection) is stored once.
func TestC09_AC4_TheSameResultTwiceIsStoredOnce(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		args := result("done")
		tool := map[string]any{"attempt": id}
		maps.Copy(tool, args)
		send := call{op: ops.OpAttemptFinish, method: http.MethodPost, path: "/attempts/" + id + "/finish", body: jsonBody(args), args: tool, key: "lost-connection"}
		first, a := c.s.ask(t, worker, send)
		second, b := c.s.ask(t, worker, send)
		finishes := slices.DeleteFunc(c.events(task.Key), func(e domain.Event) bool { return e.Action != ops.OpAttemptFinish })
		if !first.Accepted || !second.Accepted || len(finishes) != 1 || at(a, "attempt", "ended_at") != at(b, "attempt", "ended_at") {
			t.Errorf("sent twice: %+v %+v, %d finish events", first, second, len(finishes))
		}
	})
}

// resultFile is a result in the result-file shape of 08#7.2, STATUS failed with its REASON.
const resultFile = `STATUS: failed
SUMMARY: The fixture tests still fail on nested lists.
REASON: nested lists need a second pass the parser does not have
CHANGED: ergon:parse.go
COMMITS: none
VERIFIED: go test ./parse/...: 3 failures
FINDINGS:
- the fixture had a tab
NEXT: Add the second pass.
`

// C-09 criterion 5: a result in the result-file shape is handed in with no field lost: STATUS
// failed is the outcome, REASON the reason (the event's, the task's status_note and the attempt's
// end note), the lines their fields and the whole file result_raw. STATUS checkpoint is a next
// comment and a release with the reason, the task ready in its old place. STATUS approval is
// question.ask's (W4-06).
func TestC09_AC5_AResultFileIsHandedInWithNoFieldLost(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("work", "opus", nil), c.worker()
		id := c.claimAs(worker, opus)
		reason := "nested lists need a second pass the parser does not have"
		o, got := c.attempt(worker, ops.OpAttemptFinish, id, map[string]any{
			"outcome": "failed", "summary": "The fixture tests still fail on nested lists.", "reason": reason,
			"changed": []any{map[string]any{"repo": "ergon", "path": "parse.go"}}, "commits": []any{}, "verified": "go test ./parse/...: 3 failures",
			"findings": []any{"the fixture had a tab"}, "next": "Add the second pass.", "result_raw": resultFile,
		})
		blocked, finish := c.task(task.Key), lastOf(c.events(task.Key), ops.OpAttemptFinish)
		if !o.Accepted || at(got, "attempt", "result_raw") != resultFile || at(got, "attempt", "end_note") != reason || at(got, "attempt", "commits") == nil ||
			blocked.Status != domain.StatusBlocked || *blocked.StatusReason != domain.ReasonAttemptFailed || *blocked.StatusNote != reason ||
			finish == nil || *finish.Reason != reason {
			t.Errorf("STATUS failed: %+v %v; task %+v", o, got, blocked)
		}
		checkpoint := c.ready("checkpoint", "opus", nil)
		id = c.claimAs(worker, opus)
		if o, _ := c.comment(worker, checkpoint.Key, map[string]any{"kind": "next", "body": "resume at the writer"}); !o.Accepted {
			t.Errorf("the checkpoint's next note: %+v", o)
		}
		if o, _ := c.attempt(worker, ops.OpAttemptRelease, id, map[string]any{"reason": "context getting long"}); !o.Accepted {
			t.Errorf("the checkpoint's release: %+v", o)
		}
		if got := c.task(checkpoint.Key); got.Status != domain.StatusReady || got.Ordinal != checkpoint.Ordinal || *got.StatusNote != "context getting long" {
			t.Errorf("after the checkpoint: %+v", got)
		}
	})
}

// S-31 criterion 1: a task with review_required whose attempt finishes done is in_review, not done.
func TestS31_AC1_ATaskThatAsksForReviewWaitsAfterItsWorkerFinishes(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, worker := c.ready("reviewed", "opus", domain.Input{"review_required": true}), c.worker()
		id := c.claimAs(worker, opus)
		if o, _ := c.attempt(worker, ops.OpAttemptFinish, id, result("done")); !o.Accepted {
			t.Fatalf("the finish: %+v", o)
		}
		if got := c.task(task.Key); got.Status != domain.StatusInReview || got.Resolution != nil || got.ClosedAt != nil {
			t.Errorf("after the finish: %+v", got)
		}
	})
}
