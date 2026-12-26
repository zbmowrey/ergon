package ops_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

func (r *queueRig) finish(a ops.ClaimAnswer, outcome string) (ops.AttemptAnswer, error) {
	return r.h.FinishAttempt(r.ctx, r.one, ops.AttemptFinish{Attempt: a.Attempt.Attempt.ID.String(), Outcome: &outcome, Summary: new("it works"), Reason: new("handed in")})
}

// PC-4: an accepted review does not close a parent over an open child filed while it waited.
func TestAReviewIsNotAcceptedOverAnOpenChild(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	if _, err := update(r.h, ownerOnUI, task.Key, task.Version, domain.Input{"review_required": true}); err != nil {
		t.Fatal(err)
	}
	if got, err := r.finish(r.claim(r.one, ops.QueueClaim{Task: &task.Key}), "done"); err != nil || got.Task.Status != domain.StatusInReview {
		t.Fatalf("the finish: %+v %v", got.Task, err)
	}
	kid := filed(t, r.h, ownerOnUI, domain.Input{"title": "kid", "parent_id": task.ID})
	_, err := r.h.AcceptReview(r.ctx, ownerOnUI, ops.ReviewNote{Task: task.Key})
	r.refused("accept over an open child", domain.CodeOpenChildren, err)
	if _, err = closeTask(r.h, ownerOnUI, kid.Key); err != nil {
		t.Fatal(err)
	}
	if got, err := r.h.AcceptReview(r.ctx, ownerOnUI, ops.ReviewNote{Task: task.Key}); err != nil || got.Status != domain.StatusDone {
		t.Errorf("accept once the child is closed: %s %v", got.Status, err)
	}
}

// PC-4: a task whose attempt expired can be given a child, so the finish that revives the attempt
// does not close it over that child; the holder can hand in what it has as partial.
func TestARevivedFinishDoesNotCloseOverAnOpenChild(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	held := r.claim(r.one, ops.QueueClaim{Task: &task.Key})
	r.h.Clock.Advance(time.Hour)
	if n := r.sweep(); n != 1 {
		t.Fatalf("the sweep ended %d", n)
	}
	filed(t, r.h, ownerOnUI, domain.Input{"title": "kid", "parent_id": task.ID})
	_, err := r.finish(held, "done")
	r.refused("done over an open child", domain.CodeOpenChildren, err)
	if !strings.Contains(err.Error(), "as partial") {
		t.Errorf("the refusal names no way out: %v", err)
	}
	if got, err := r.finish(held, "partial"); err != nil || got.Task.Status != domain.StatusBlocked {
		t.Errorf("partial over an open child: %+v %v", got.Task, err)
	}
}

// PC-7: a task reopened while it was deleted does not come back open under a parent closed since.
func TestARestoreDoesNotPutAnOpenTaskUnderAClosedParent(t *testing.T) {
	h, ctx := harness.NewCore(t), context.Background()
	parent := filed(t, h, ownerOnUI, domain.Input{"title": "parent"})
	kid := filed(t, h, ownerOnUI, domain.Input{"title": "kid", "parent_id": parent.ID})
	_, closed := closeTask(h, ownerOnUI, kid.Key)
	_, deleted := h.DeleteTask(ctx, ownerOnUI, ops.TaskDeletion{Task: kid.Key, Reason: new("filed twice")})
	_, reopened := reopenTask(h, ownerOnUI, kid.Key, false)
	_, parentClosed := closeTask(h, ownerOnUI, parent.Key)
	if closed != nil || deleted != nil || reopened != nil || parentClosed != nil {
		t.Fatal(closed, deleted, reopened, parentClosed)
	}
	if _, err := h.RestoreTask(ctx, ownerOnUI, ops.TaskDeletion{Task: kid.Key}); fieldOf(err) != "parent_id not_allowed" {
		t.Errorf("the restore under a done parent: %v", err)
	}
	_, reopened = reopenTask(h, ownerOnUI, parent.Key, false)
	if got, err := h.RestoreTask(ctx, ownerOnUI, ops.TaskDeletion{Task: kid.Key}); reopened != nil || err != nil || got.DeletedAt != nil {
		t.Errorf("the restore once the parent is open: %v %v", reopened, err)
	}
}

// 01#7.3: the writes above decide by the children or the parent too, so they take the graph lock first.
func TestTheGraphLockComesFirstForAFinishAReviewAndARestore(t *testing.T) {
	var locked []uuid.UUID
	r := newQueueRig(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Links = graphLock{LinkStore: p.Links, locked: &locked}
		p.Tasks = lateChild{Store: store, child: &domain.Task{}, locked: &locked}
	})
	plain, reviewed := r.ready("plain", "opus", domain.PriorityNormal), r.ready("reviewed", "opus", domain.PriorityNormal)
	if _, err := update(r.h, ownerOnUI, reviewed.Key, reviewed.Version, domain.Input{"review_required": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.finish(r.claim(r.one, ops.QueueClaim{Task: &reviewed.Key}), "done"); err != nil {
		t.Fatal(err)
	}
	held := r.claim(r.one, ops.QueueClaim{Task: &plain.Key})
	for i, op := range []func() error{
		func() error { _, err := r.finish(held, "done"); return err },
		func() error {
			_, err := r.h.AcceptReview(r.ctx, ownerOnUI, ops.ReviewNote{Task: reviewed.Key})
			return err
		},
		func() error {
			_, err := r.h.RestoreTask(r.ctx, ownerOnUI, ops.TaskDeletion{Task: plain.Key})
			return err
		},
	} {
		locked = nil
		if err := op(); err != nil || len(locked) == 0 || locked[0] != uuid.Nil || slices.Contains(locked[1:], uuid.Nil) {
			t.Errorf("write %d: %v; it locked %v, want the graph once and first", i, err, locked)
		}
	}
}

// PC-2: a task that became a parent after its attempt expired is worked through its children, so a
// heartbeat does not bring it back to a holder (CL-10), not even once the children are closed.
func TestAHeartbeatDoesNotReviveAnAttemptOnAParent(t *testing.T) {
	for name, split := range map[string]func(r *queueRig, task domain.Task) error{
		"a child filed since": func(r *queueRig, task domain.Task) error {
			filed(t, r.h, ownerOnUI, domain.Input{"title": "kid", "parent_id": task.ID})
			return nil
		},
		"a child filed and closed since": func(r *queueRig, task domain.Task) error {
			_, err := closeTask(r.h, ownerOnUI, filed(t, r.h, ownerOnUI, domain.Input{"title": "kid", "parent_id": task.ID}).Key)
			return err
		},
		"a child filed, closed and deleted since": func(r *queueRig, task domain.Task) error {
			kid := filed(t, r.h, ownerOnUI, domain.Input{"title": "kid", "parent_id": task.ID})
			_, err := closeTask(r.h, ownerOnUI, kid.Key)
			if err == nil {
				_, err = r.h.DeleteTask(r.ctx, ownerOnUI, ops.TaskDeletion{Task: kid.Key, Reason: new("filed twice")})
			}
			return err
		},
		"made a group since": func(r *queueRig, task domain.Task) error {
			now, err := r.h.GetTask(r.ctx, ownerOnUI, task.Key)
			if err == nil {
				_, err = update(r.h, ownerOnUI, task.Key, now.Version, domain.Input{"type": string(domain.TypeGroup)})
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newQueueRig(t)
			task := r.ready("work", "opus", domain.PriorityNormal)
			held := r.claim(r.one, ops.QueueClaim{Task: &task.Key})
			r.h.Clock.Advance(time.Hour)
			if n := r.sweep(); n != 1 {
				t.Fatalf("the sweep ended %d", n)
			}
			if err := split(r, task); err != nil {
				t.Fatal(err)
			}
			_, err := r.beat(r.one, *held.Attempt)
			r.refused("a heartbeat on a parent", domain.CodeAttemptEnded, err)
			if got, err := r.h.GetTask(r.ctx, ownerOnUI, task.Key); err != nil || got.Status != domain.StatusReady || got.CurrentAttemptID != nil {
				t.Errorf("the parent after the heartbeat: %s, held by %v, %v; want it ready and free", got.Status, got.CurrentAttemptID, err)
			}
		})
	}
}

// TestAHeldTaskIsNotMadeAGroup is PC-3 for the other way to become a parent (ERG-2642): a task with an
// open attempt is refused the type group, naming the holder; its other fields change as before, and
// once the attempt is given back it may be a group.
func TestAHeldTaskIsNotMadeAGroup(t *testing.T) {
	r := newQueueRig(t)
	task := r.ready("work", "opus", domain.PriorityNormal)
	held := r.claim(r.one, ops.QueueClaim{Task: &task.Key})
	set := func(kind domain.TaskType) error {
		now, err := r.h.GetTask(r.ctx, ownerOnUI, task.Key)
		if err == nil {
			_, err = update(r.h, ownerOnUI, task.Key, now.Version, domain.Input{"type": string(kind)})
		}
		return err
	}
	err := set(domain.TypeGroup)
	r.refused("a held task made a group", domain.CodeTaskHeld, err)
	if rf, ok := domain.RefusalOf(err); !ok || rf.Holder != "agent-1" || rf.Attempt != held.Attempt.Attempt.ID.String() || rf.LeaseExpiresAt == nil {
		t.Errorf("the refusal names %+v; want the holder, the attempt and its lease", rf)
	}
	if err = set(domain.TypeBug); err != nil {
		t.Errorf("a held task made a bug: %v", err)
	}
	if _, err = r.h.ReleaseAttempt(r.ctx, r.one, ops.AttemptRelease{Attempt: held.Attempt.Attempt.ID.String(), Reason: new("to split it")}); err != nil {
		t.Fatal(err)
	}
	if err = set(domain.TypeGroup); err != nil {
		t.Errorf("a released task made a group: %v", err)
	}
}
