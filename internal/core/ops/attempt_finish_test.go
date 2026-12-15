package ops_test

import (
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// A finish on an expired attempt nobody took revives it (CL-10): the revival and the start are
// events of their own before the finish's (W4-04a).
func TestAFinishRevivesAnExpiredAttemptNobodyTook(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	held := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(time.Hour)
	if n := r.sweep(); n != 1 {
		t.Fatalf("the sweep ended %d", n)
	}
	got, err := r.h.FinishAttempt(r.ctx, r.one, ops.AttemptFinish{Attempt: held.Attempt.Attempt.ID.String(), Outcome: new("done"), Summary: new("done late")})
	if err != nil || !got.Revived || got.Task.Status != domain.StatusDone {
		t.Fatalf("the finish: %+v %v", got, err)
	}
	page, err := r.h.TaskHistory(r.ctx, ownerOnUI, task.Key, ops.Page{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range page.Events[len(page.Events)-3:] {
		actions = append(actions, e.Action)
	}
	if want := []string{ops.OpAttemptHeartbeat, ops.OpAttemptStart, ops.OpAttemptFinish}; !slices.Equal(actions, want) {
		t.Errorf("the last events are %v, want %v", actions, want)
	}
}

// A finish by someone who is not the attempt's actor is forbidden (CL-9).
func TestAFinishByAnotherIsForbidden(t *testing.T) {
	r := newQueueRig(t)
	r.ready("work", "opus", domain.PriorityNormal)
	held := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	in := ops.AttemptFinish{Attempt: held.Attempt.Attempt.ID.String(), Outcome: new("done"), Summary: new("mine")}
	r.refused("a finish by another", domain.CodeForbidden, errOf(r.h.FinishAttempt(r.ctx, r.two, in)))
}
