package harness_test

import (
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The acceptance criteria of review (S-31 criteria 2 to 4; W4-07) on REST and on MCP.

// review calls review.accept or review.request_changes on task as token.
func (c *consumerOn) review(token, op, task string, args map[string]any) outcome {
	c.t.Helper()
	tool := map[string]any{"task": task}
	maps.Copy(tool, args)
	verb := map[string]string{ops.OpReviewAccept: "accept", ops.OpReviewRequestChanges: "request_changes"}[op]
	o, _ := c.s.ask(c.t, token, call{op: op, method: http.MethodPost, path: "/tasks/" + task + "/review/" + verb, body: jsonBody(args), args: tool, key: c.key()})
	return o
}

// bundleHolds fails unless task's bundle carries a decision comment with body.
func (c *consumerOn) bundleHolds(task, body string) {
	c.t.Helper()
	b, err := c.s.h.ReadBundle(c.ctx, acceptOwner, ops.TaskBundle{Task: task})
	if err != nil {
		c.t.Fatal(err)
	}
	if !slices.ContainsFunc(b.Bundle.Comments, func(cm domain.BundleComment) bool {
		return cm.Comment.Kind == domain.CommentDecision && cm.Comment.Body == body
	}) {
		c.t.Errorf("the next attempt's bundle lacks the note: %+v", b.Bundle.Comments)
	}
}

// refuses holds a review of task to the refusal code (the task stays as it was).
func (c *consumerOn) refuses(token, op, task string, args map[string]any, code domain.Code) {
	c.t.Helper()
	if o := c.review(token, op, task, args); o.Accepted || o.Code != string(code) {
		c.t.Errorf("%s of %s: %+v, want %s", op, task, o, code)
	}
}

// inReview files a task that asks for review and has token's actor finish it done: the task waits
// in in_review. It returns the task and its attempt's id.
func (c *consumerOn) inReview(token string) (domain.Task, string) {
	c.t.Helper()
	task := c.ready("reviewed", "opus", domain.Input{"review_required": true})
	id := c.claimAs(token, map[string]any{"lane": "opus"})
	if o, _ := c.attempt(token, ops.OpAttemptFinish, id, result("done")); !o.Accepted {
		c.t.Fatalf("the finish: %+v", o)
	}
	return c.task(task.Key), id
}

// reviewer is a token of the owner's actor: it may review any work.
func (c *consumerOn) reviewer() string {
	return harness.Token(c.t, c.s.h, domain.OwnerHandle, nil, domain.AllCapabilities())
}

// S-31 criterion 2: an accepted review makes the task done with resolution completed, the finished
// attempt its result, and only a task in review can be accepted.
func TestS31_AC2_AnAcceptedReviewMakesTheTaskDone(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		task, id := c.inReview(c.worker())
		if task.ResultAttemptID != nil {
			t.Errorf("a task in review already has a result: %+v", task)
		}
		owner := c.reviewer()
		if o := c.review(owner, ops.OpReviewAccept, task.Key, map[string]any{"note": "looks right"}); !o.Accepted {
			t.Fatalf("the accept: %+v", o)
		}
		got := c.task(task.Key)
		if got.Status != domain.StatusDone || got.Resolution == nil || *got.Resolution != domain.ResolutionCompleted || got.ClosedAt == nil ||
			got.ResultAttemptID == nil || got.ResultAttemptID.String() != id || got.StatusNote == nil || *got.StatusNote != "looks right" {
			t.Errorf("after the accept: %+v", got)
		}
		if e := lastOf(c.events(task.Key), ops.OpReviewAccept); e == nil || e.ToStatus == nil || *e.ToStatus != domain.StatusDone {
			t.Errorf("the accept's event: %+v", e)
		}
		c.refuses(owner, ops.OpReviewAccept, task.Key, nil, domain.CodeInvalidTransition)
		c.refuses(owner, ops.OpReviewAccept, c.ready("not in review", "opus", nil).Key, nil, domain.CodeInvalidTransition)
	})
}

// S-31 criterion 3: changes requested with a note make the task ready again; the next claim is a new
// attempt and its bundle holds the note. Without a note the request is refused.
func TestS31_AC3_ChangesRequestedSendTheTaskBackWithTheNote(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		worker := c.worker()
		task, _ := c.inReview(worker)
		owner := c.reviewer()
		c.refuses(owner, ops.OpReviewRequestChanges, task.Key, nil, domain.CodeValidationFailed)
		if got := c.task(task.Key); got.Status != domain.StatusInReview {
			t.Errorf("a refused request moved the task to %s", got.Status)
		}
		const note = "The writer ignores nested lists: cover them."
		if o := c.review(owner, ops.OpReviewRequestChanges, task.Key, map[string]any{"note": note}); !o.Accepted {
			t.Fatalf("the request: %+v", o)
		}
		got := c.task(task.Key)
		if got.Status != domain.StatusReady || got.StatusReason == nil || *got.StatusReason != domain.ReasonChangesRequested ||
			got.StatusNote == nil || *got.StatusNote != note || got.ResultAttemptID != nil || got.ClosedAt != nil || got.CurrentAttemptID != nil {
			t.Errorf("after the request: %+v", got)
		}
		if e := lastOf(c.events(task.Key), ops.OpReviewRequestChanges); e == nil || e.Reason == nil || *e.Reason != note {
			t.Errorf("the request's event: %+v", e)
		}
		got2 := c.claimed(map[string]any{"lane": "opus", "task": task.Key})
		if n, _ := at(got2, "attempt", "number").(float64); n != 2 {
			t.Errorf("the next claim is attempt %v, want a new one (2)", at(got2, "attempt", "number"))
		}
		c.bundleHolds(task.Key, note)
	})
}

// S-31 criterion 4: the attempt's own holder, as a Producer, may not accept or send back its own
// work; another Producer may, and a consumer with no produce is stopped at step 2.
func TestS31_AC4_TheHolderMayNotReviewItsOwnWork(t *testing.T) {
	onBoth(t, func(t *testing.T, c *consumerOn) {
		caps := []domain.Capability{domain.CapRead, domain.CapConsume, domain.CapProduce}
		holder := harness.Token(t, c.s.h, "producer-worker", caps, caps)
		task, _ := c.inReview(holder)
		for _, op := range []string{ops.OpReviewAccept, ops.OpReviewRequestChanges} {
			c.refuses(holder, op, task.Key, map[string]any{"note": "mine"}, domain.CodeForbidden)
		}
		if got := c.task(task.Key); got.Status != domain.StatusInReview {
			t.Errorf("a refused review moved the task to %s", got.Status)
		}
		c.refuses(c.worker(), ops.OpReviewAccept, task.Key, nil, domain.CodeForbidden)
		other := harness.Token(t, c.s.h, "producer-two", []domain.Capability{domain.CapRead, domain.CapProduce}, []domain.Capability{domain.CapRead, domain.CapProduce})
		if o := c.review(other, ops.OpReviewAccept, task.Key, nil); !o.Accepted {
			t.Errorf("an accept by another producer: %+v", o)
		}
		if got := c.task(task.Key); got.Status != domain.StatusDone {
			t.Errorf("after the accept: %+v", got)
		}
	})
}
