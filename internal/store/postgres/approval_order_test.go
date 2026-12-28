package postgres_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Interleave contract edits with the holder's lifecycle at every boundary.
// Keep the independent approval history even when a stored timestamp survives.
func TestApprovalOrders(t *testing.T) {
	clock := harness.NewClock(harness.Epoch)
	core := newCore(t, scratchSchema(t), func(p *ops.Ports) { p.Clock = clock })
	// Keep both decisions from the same view across changes and new waits.
	for _, path := range []string{
		"on save goal replay claim",
		"on save decline ready replay claim",
		"on save approve claim goal release replay claim",
		"on save approve claim off on release replay claim",
		"on save ask answer goal replay claim",
		"on save ask goal replay answer claim",
		"on save approve claim ask goal release answer ready replay claim",
		"on save approve claim goal ask release answer ready replay claim",
	} {
		for _, decision := range []string{"approved", "declined"} {
			steps := strings.Fields(strings.Replace(path, "save", decision, 1))
			t.Run(strings.Join(steps, "-"), func(t *testing.T) { walkApproval(t, core, clock, steps) })
		}
	}
	for _, start := range []string{"", "on approve", "on approve off", "on decline ready approve"} {
		for _, end := range []string{"release", "expire", "finish rework"} {
			for _, middle := range []string{"", "ask decline answer", "ask approve answer", "ask answer"} {
				approvalEdits(strings.Fields(start), strings.Fields("claim "+middle+" "+end), func(steps []string) {
					t.Run(strings.Join(steps, "-"), func(t *testing.T) { walkApproval(t, core, clock, steps) })
				})
			}
		}
	}
}

func approvalEdits(start, path []string, run func([]string)) {
	for _, edit := range []string{"on", "goal", "on+goal", "off on", "goal on", "on goal"} {
		for i := 1; i <= len(path); i++ {
			run(slices.Concat(start, path[:i], strings.Fields(edit), path[i:], []string{"claim"}))
		}
	}
}

type approvalTrace struct {
	t                           *testing.T
	core                        *ops.Core
	owner                       domain.Caller
	must                        func(error)
	attempt, question, approved string
}

func walkApproval(t *testing.T, c *ops.Core, clock *harness.Clock, steps []string) {
	ctx := t.Context()
	owner := domain.Caller{ActorID: actor, Surface: domain.SurfaceUI}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	x, err := c.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "order", "goal": "first", "lane": domain.LaneAny, "review_required": true}})
	must(err)
	x, err = c.ReadyTask(ctx, owner, ops.TaskReady{Task: x.Key})
	must(err)
	var saved ops.TaskDecideApproval
	r := approvalTrace{t: t, core: c, owner: owner, must: must}
	for _, step := range steps {
		switch step {
		case "approved", "declined":
			if !domain.ApprovalWait(&x) {
				t.Fatal("no decision to save")
			}
			saved = ops.TaskDecideApproval{Task: x.Key, ExpectedVersion: new(x.Version), Decision: step}
		case "replay":
			if !domain.ApprovalWait(&x) || x.Version == *saved.ExpectedVersion {
				t.Fatalf("expected another approval wait, got %s at %d", x.Status, x.Version)
			}
			_, e := c.DecideApproval(ctx, owner, saved)
			if ref, ok := domain.RefusalOf(e); !ok || ref.Code != domain.CodeVersionConflict || ref.Version != x.Version {
				t.Fatalf("delayed decision: %v", e)
			}
			after, e := c.GetTask(ctx, owner, x.Key)
			must(e)
			if after.Version != x.Version || after.LastEventSeq != x.LastEventSeq || !domain.ApprovalWait(&after) {
				t.Fatal("delayed decision changed the wait")
			}
		case "on", "off", "goal", "on+goal":
			r.edit(x, step)
		case "approve", "decline":
			r.decide(x, step)
		case "ready":
			_, err = c.ReadyTask(ctx, owner, ops.TaskReady{Task: x.Key})
			must(err)
		case "claim":
			r.claim(x)
		case "ask":
			var attempt *string
			if r.attempt != "" {
				attempt = &r.attempt
			}
			q, e := c.AskQuestion(ctx, owner, ops.QuestionAsk{Task: x.Key, Attempt: attempt, Question: domain.QuestionInput{Body: new("which?"), Blocking: new(true)}})
			must(e)
			r.question = q.Question.Question.ID.String()
		case "answer":
			_, err = c.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: r.question, Answer: new("yes")})
			must(err)
			r.question = ""
		case "release":
			_, err = c.ReleaseAttempt(ctx, owner, ops.AttemptRelease{Attempt: r.attempt, Reason: new("return")})
			must(err)
			r.attempt = ""
		case "expire":
			clock.Advance(24 * time.Hour)
			r.expire()
			r.attempt = ""
		case "finish":
			_, err = c.FinishAttempt(ctx, owner, ops.AttemptFinish{Attempt: r.attempt, Outcome: new("done"), Summary: new("complete")})
			must(err)
			r.attempt = ""
		case "rework":
			_, err = c.RequestChanges(ctx, owner, ops.ReviewNote{Task: x.Key, Note: new("revise")})
			must(err)
		}
		x, err = c.GetTask(ctx, owner, x.Key)
		must(err)
		r.checkHolder(x, step)
	}
	// Keep later lease sweeps independent of successful final claims.
	_, err = c.ReleaseAttempt(ctx, owner, ops.AttemptRelease{Attempt: r.attempt, Reason: new("complete trace")})
	must(err)
}

func (r *approvalTrace) edit(x domain.Task, step string) {
	ctx, c, owner, must := r.t.Context(), r.core, r.owner, r.must
	fields := domain.Input{}
	if step != "goal" {
		fields["requires_approval"] = step != "off"
	}
	if strings.Contains(step, "goal") {
		fields["goal"] = "second"
	}
	edited, err := c.UpdateTask(ctx, owner, ops.TaskUpdate{Task: x.Key, ExpectedVersion: &x.Version, Fields: fields, Reason: new("revise")})
	must(err)
	if strings.Contains(step, "goal") || x.RequiresApproval != edited.Task.RequiresApproval {
		if edited.Task.ApprovedAt != nil || edited.Task.ApprovedBy != nil {
			r.t.Errorf("stale approval after %s", step)
		}
		r.approved = ""
	}
}

func (r *approvalTrace) decide(x domain.Task, step string) {
	ctx, c, owner, must := r.t.Context(), r.core, r.owner, r.must
	t := r.t
	d := ops.TaskDecideApproval{Task: x.Key, ExpectedVersion: &x.Version, Decision: ops.DecisionApproved, Note: new("decision")}
	if step == "decline" {
		d.Decision = ops.DecisionDeclined
	}
	_, err := c.DecideApproval(ctx, owner, d)
	if r.question != "" {
		if refusal, ok := domain.RefusalOf(err); !ok || refusal.Code != domain.CodeInvalidTransition {
			t.Errorf("decision during question: %v", err)
		}
	} else {
		must(err)
		if step == "approve" {
			r.approved = *x.Goal
		}
	}
}

func (r *approvalTrace) claim(x domain.Task) {
	ctx, c, owner, must := r.t.Context(), r.core, r.owner, r.must
	t := r.t
	got, e := c.ClaimTask(ctx, owner, ops.QueueClaim{Task: &x.Key})
	allowed := !x.RequiresApproval || r.approved == *x.Goal
	if got.Claimed != allowed {
		t.Fatalf("claim %v, approved goal %q, current %q: %v", got.Claimed, r.approved, *x.Goal, e)
	}
	if !allowed {
		if x.Status != domain.StatusNeedsOwner || x.StatusReason == nil || *x.StatusReason != domain.ReasonApproval {
			t.Fatalf("no approval route: %s", x.Status)
		}
		_, err := c.DecideApproval(ctx, owner, ops.TaskDecideApproval{Task: x.Key, ExpectedVersion: &x.Version, Decision: ops.DecisionApproved, Note: new("fresh")})
		must(err)
		r.approved = *x.Goal
		got, e = c.ClaimTask(ctx, owner, ops.QueueClaim{Task: &x.Key})
	}
	must(e)
	if !got.Claimed {
		t.Fatal("cannot claim after approval")
	}
	r.attempt = got.Attempt.Attempt.ID.String()
}

func (r *approvalTrace) checkHolder(x domain.Task, step string) {
	if r.attempt == "" {
		if x.CurrentAttemptID != nil {
			r.t.Fatalf("holder left after %s", step)
		}
		return
	}
	a, e := r.core.GetAttempt(r.t.Context(), r.owner, r.attempt)
	r.must(e)
	waiting := a.Attempt.Attempt.State == domain.AttemptWaiting
	if x.CurrentAttemptID == nil || *x.CurrentAttemptID != a.Attempt.Attempt.ID || waiting != (r.question != "") || (waiting && x.Status != domain.StatusNeedsOwner) {
		r.t.Fatalf("stranded after %s: %s / %s", step, x.Status, a.Attempt.Attempt.State)
	}
}

// A failed trace can leave a claim behind. Drain complete batches so its
// lease cannot crowd this trace out of the sweep on a regression run.
func (r *approvalTrace) expire() {
	for {
		n, err := r.core.SweepLeases(r.t.Context(), harness.Epoch)
		r.must(err)
		if n < ops.SweepBatch {
			return
		}
	}
}
