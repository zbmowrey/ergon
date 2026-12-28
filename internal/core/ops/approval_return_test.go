package ops_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

func TestApprovalDuringClaim(t *testing.T) {
	for _, path := range []string{"release", "started", "lost", "forced", "expiry", "review", "finish", "unready"} {
		for _, mode := range []string{"named", "lane"} {
			t.Run(path+"/"+mode, func(t *testing.T) {
				r := newQueueRig(t)
				key := returnHeldTask(t, r, path)
				checkNextClaim(t, r, key, mode)
			})
		}
	}
}

func returnHeldTask(t *testing.T, r *queueRig, path string) string {
	t.Helper()
	r.two.Surface = domain.SurfaceAPI
	x := r.ready("work", domain.LaneAny, domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Task: &x.Key})
	call := ops.AttemptCall{Attempt: a.Attempt.Attempt.ID.String()}
	if path == "started" || path == "lost" {
		if _, err := r.h.StartAttempt(r.ctx, r.one, call); err != nil {
			t.Fatal(err)
		}
	}
	held, err := r.h.GetTask(r.ctx, ownerOnUI, x.Key)
	if err != nil {
		t.Fatal(err)
	}
	edit, err := update(r.h, ownerOnUI, x.Key, held.Version, domain.Input{"requires_approval": true, "review_required": path == "review"})
	if err != nil || !domain.ApprovalPending(&edit.Task) {
		t.Fatalf("require approval: %v", err)
	}
	switch path {
	case "expiry":
		expireHeld(t, r, call)
	case "finish", "review":
		finishHeld(t, r, x.Key, call, path)
	case "unready":
		_, err = r.h.UnreadyTask(r.ctx, ownerOnUI, ops.TaskUnready{Task: x.Key, Force: true, Reason: new("stop")})
	default:
		err = releaseHeld(r, call, path)
	}
	if err != nil {
		t.Fatal(err)
	}
	if path == "finish" || path == "unready" {
		if _, err = r.h.ReadyTask(r.ctx, ownerOnUI, ops.TaskReady{Task: x.Key}); err != nil {
			t.Fatal(err)
		}
	}
	return x.Key
}

func doneFinish(call ops.AttemptCall) ops.AttemptFinish {
	return ops.AttemptFinish{Attempt: call.Attempt, Outcome: new("done"), Summary: new("complete")}
}

func expireHeld(t *testing.T, r *queueRig, call ops.AttemptCall) {
	t.Helper()
	r.h.Clock.Advance(24 * time.Hour)
	if r.sweep() != 1 {
		t.Fatal("expected expiry")
	}
	if _, e := r.h.Heartbeat(r.ctx, r.one, call); e == nil {
		t.Error("revived without approval")
	}
	if _, e := r.h.FinishAttempt(r.ctx, r.one, doneFinish(call)); e == nil {
		t.Error("late finish without approval")
	}
}

// finishHeld hands the work in, then sends it round again: reopened, or with changes requested.
func finishHeld(t *testing.T, r *queueRig, key string, call ops.AttemptCall, path string) {
	t.Helper()
	got, err := r.h.FinishAttempt(r.ctx, r.one, doneFinish(call))
	if err != nil {
		t.Fatal(err)
	}
	if path == "review" {
		_, err = r.h.RequestChanges(r.ctx, ownerOnUI, ops.ReviewNote{Task: key, Note: new("revise")})
	} else {
		if got.Task.Status != domain.StatusDone || !domain.ApprovalPending(got.Task) {
			t.Error("expected done with no approval recorded")
		}
		_, err = r.h.ReopenTask(r.ctx, ownerOnUI, ops.TaskReopen{Task: key, Ready: true})
	}
	if err != nil {
		t.Fatal(err)
	}
}

func releaseHeld(r *queueRig, call ops.AttemptCall, path string) error {
	who, reason := r.one, "handoff"
	if path == "lost" {
		reason = "the worker was lost"
	}
	if path == "forced" {
		who = ownerOnUI
	}
	_, err := r.h.ReleaseAttempt(r.ctx, who, ops.AttemptRelease{Attempt: call.Attempt, Reason: &reason, Force: path == "forced"})
	return err
}

func checkNextClaim(t *testing.T, r *queueRig, key, mode string) {
	t.Helper()
	pending, err := r.h.GetTask(r.ctx, ownerOnUI, key)
	if err != nil || pending.Status != domain.StatusNeedsOwner || deref(pending.StatusReason) != domain.ReasonApproval || pending.CurrentAttemptID != nil {
		t.Errorf("before approval: %s, %v", pending.Status, err)
	}
	q := ops.QueueClaim{Task: &key}
	if mode == "lane" {
		q = ops.QueueClaim{Lane: new(domain.LaneAny)}
	}
	if got, e := r.h.ClaimTask(r.ctx, r.two, q); got.Claimed || (mode == "lane" && e != nil) {
		t.Fatalf("second claim before approval: %v, %v", got.Claimed, e)
	}
	if _, err = r.h.DecideApproval(r.ctx, ownerOnUI, approveOf(pending)); err != nil {
		t.Fatal(err)
	}
	if !r.claim(r.two, q).Claimed {
		t.Fatal("no claim after approval")
	}
}

func TestLegacyReadyWithoutApproval(t *testing.T) {
	r := newQueueRig(t)
	x := r.ready("legacy", domain.LaneAny, domain.PriorityNormal)
	x.RequiresApproval = true
	if err := r.h.Store.UpdateTask(r.ctx, x); err != nil {
		t.Fatal(err)
	}
	peek, err := r.h.PeekQueue(r.ctx, ownerOnUI, ops.QueuePeek{Lane: new("opus")})
	if err != nil || len(peek) != 1 || peek[0].EligibleCount != 0 || len(peek[0].Next) != 0 {
		t.Fatalf("legacy task advertised: %+v, %v", peek, err)
	}
	notWorkedOn(t, r.h, x.Key)
}
