package waiting

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func TestDelayedDecision(t *testing.T) {
	ctx, h := t.Context(), harness.NewCore(t)
	agent := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI}
	owner := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI}
	x := mustWait(h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "Example", "lane": "any", "goal": "first", "requires_approval": true}}))
	x = mustWait(h.ReadyTask(ctx, agent, ops.TaskReady{Task: x.Key}))
	old := Decision{Decision: ops.DecisionApproved, Note: "approve first", Version: x.Version}
	mustWait(h.DecideApproval(ctx, owner, old.call(x.Key)))
	q := ops.QueueClaim{Task: &x.Key}
	a := mustWait(h.ClaimTask(ctx, agent, q))
	held := mustWait(h.GetTask(ctx, agent, x.Key))
	mustWait(h.UpdateTask(ctx, owner, ops.TaskUpdate{Task: x.Key, ExpectedVersion: &held.Version, Fields: domain.Input{"goal": "second"}, Reason: new("revise")}))
	y := mustWait(h.ReleaseAttempt(ctx, agent, ops.AttemptRelease{Attempt: a.Attempt.Attempt.ID.String(), Reason: new("return")})).Task
	if !domain.ApprovalWait(y) {
		t.Fatal("missing fresh wait")
	}
	_, err := h.DecideApproval(ctx, owner, old.call(x.Key))
	if ref, ok := domain.RefusalOf(err); !ok || ref.Code != domain.CodeVersionConflict || ref.Version != y.Version {
		t.Fatalf("stale decision: %v", err)
	}
	if got, err := h.ClaimTask(ctx, agent, q); err == nil && got.Claimed {
		t.Fatalf("decision for %s v%d allowed claim of %s v%d", *x.Goal, old.Version, *y.Goal, y.Version)
	}
	fresh := Decision{Decision: ops.DecisionApproved, Version: y.Version}
	mustWait(h.DecideApproval(ctx, owner, fresh.call(y.Key)))
	if !mustWait(h.ClaimTask(ctx, agent, q)).Claimed {
		t.Fatal("fresh approval did not permit claim")
	}
}
