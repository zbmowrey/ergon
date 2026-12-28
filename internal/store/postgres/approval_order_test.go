package postgres_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Interleave contract edits with the holder's lifecycle at every boundary.
// Keep the independent approval history even when a stored timestamp survives.
// approvalGroups splits the traces so that they run beside one another: enough of them that one
// after another they push the package past its time limit under -race.
const approvalGroups = 3

func TestApprovalOrders(t *testing.T) {
	t.Parallel()
	traces := approvalTraces()
	for group := range approvalGroups {
		t.Run(strconv.Itoa(group), func(t *testing.T) {
			t.Parallel()
			clock := harness.NewClock(harness.Epoch)
			core := newCore(t, scratchDatabase(t), func(p *ops.Ports) { p.Clock = clock })
			for i := group; i < len(traces); i += approvalGroups {
				t.Run(strings.Join(traces[i], "-"), func(t *testing.T) { walkApproval(t, core, clock, traces[i]) })
			}
		})
	}
}

// approvalTraces are the orders of steps walked: decisions sent late, then an edit at every point.
func approvalTraces() [][]string {
	var traces [][]string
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
			traces = append(traces, strings.Fields(strings.Replace(path, "save", decision, 1)))
		}
	}
	for _, start := range []string{"", "on approve", "on approve off", "on decline ready approve"} {
		for _, end := range []string{"release", "expire", "finish rework"} {
			for _, middle := range []string{"", "ask decline answer", "ask approve answer", "ask answer"} {
				approvalEdits(strings.Fields(start), strings.Fields("claim "+middle+" "+end), func(steps []string) {
					traces = append(traces, steps)
				})
			}
		}
	}
	return traces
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
			saved = r.save(x, step)
		case "replay":
			r.replay(x, saved)
		case "on", "off", "goal", "on+goal":
			r.edit(x, step)
		case "approve", "decline":
			r.decide(x, step)
		case "ready":
			r.ready(x)
		case "claim":
			r.claim(x)
		case "ask":
			r.ask(x)
		case "answer":
			_, err = c.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: r.question, Answer: new("yes")})
			must(err)
			r.question = ""
		case "release":
			r.release()
		case "expire":
			clock.Advance(24 * time.Hour)
			r.expire()
			r.attempt = ""
		case "finish":
			r.finish()
		case "rework":
			r.rework(x)
		}
		x, err = c.GetTask(ctx, owner, x.Key)
		must(err)
		r.checkHolder(x, step)
	}
	// Keep later lease sweeps independent of successful final claims.
	_, err = c.ReleaseAttempt(ctx, owner, ops.AttemptRelease{Attempt: r.attempt, Reason: new("complete trace")})
	must(err)
}

func (r *approvalTrace) rework(x domain.Task) {
	_, err := r.core.RequestChanges(r.t.Context(), r.owner, ops.ReviewNote{Task: x.Key, Note: new("revise")})
	r.must(err)
}

func (r *approvalTrace) release() {
	_, err := r.core.ReleaseAttempt(r.t.Context(), r.owner, ops.AttemptRelease{Attempt: r.attempt, Reason: new("return")})
	r.must(err)
	r.attempt = ""
}

func (r *approvalTrace) ready(x domain.Task) {
	_, err := r.core.ReadyTask(r.t.Context(), r.owner, ops.TaskReady{Task: x.Key})
	r.must(err)
}

// save keeps a decision on the current wait, to be sent later.
func (r *approvalTrace) save(x domain.Task, step string) ops.TaskDecideApproval {
	if !domain.ApprovalWait(&x) {
		r.t.Fatal("no decision to save")
	}
	return ops.TaskDecideApproval{Task: x.Key, ExpectedVersion: new(x.Version), Decision: step}
}

func (r *approvalTrace) finish() {
	_, err := r.core.FinishAttempt(r.t.Context(), r.owner, ops.AttemptFinish{Attempt: r.attempt, Outcome: new("done"), Summary: new("complete")})
	r.must(err)
	r.attempt = ""
}

// replay sends a saved decision again, after the task went to another approval wait.
func (r *approvalTrace) replay(x domain.Task, saved ops.TaskDecideApproval) {
	t, ctx := r.t, r.t.Context()
	if !domain.ApprovalWait(&x) || x.Version == *saved.ExpectedVersion {
		t.Fatalf("expected another approval wait, got %s at %d", x.Status, x.Version)
	}
	_, e := r.core.DecideApproval(ctx, r.owner, saved)
	if ref, ok := domain.RefusalOf(e); !ok || ref.Code != domain.CodeVersionConflict || ref.Version != 0 {
		t.Fatalf("delayed decision: %v", e)
	}
	after, e := r.core.GetTask(ctx, r.owner, x.Key)
	r.must(e)
	if after.Version != x.Version || after.LastEventSeq != x.LastEventSeq || !domain.ApprovalWait(&after) {
		t.Fatal("delayed decision changed the wait")
	}
}

func (r *approvalTrace) ask(x domain.Task) {
	var attempt *string
	if r.attempt != "" {
		attempt = &r.attempt
	}
	q, err := r.core.AskQuestion(r.t.Context(), r.owner, ops.QuestionAsk{Task: x.Key, Attempt: attempt, Question: domain.QuestionInput{Body: new("which?"), Blocking: new(true)}})
	r.must(err)
	r.question = q.Question.Question.ID.String()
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
