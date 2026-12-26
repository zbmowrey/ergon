package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestAParentAcceptedWhileAChildComesNeverKeepsItOpen is TS-4 for PC-4 and PC-7 (ERG-2525): at the
// same moment the review of a parent is accepted and a child is filed under it, or one that was
// reopened while deleted is restored.
func TestAParentAcceptedWhileAChildComesNeverKeepsItOpen(t *testing.T) {
	t.Parallel()
	pool := scratchDatabase(t)
	core, ctx := newCore(t, pool), context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.SaveLane(ctx, c, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "race", Name: "race"}}); err != nil {
		t.Fatal(err)
	}
	for pass, key := range fileReady(t, pool, core, 40, "race") {
		parent := inReview(t, core, c, key)
		kid := domain.Input{"title": "kid", "parent_id": parent}
		come := func() (domain.Task, error) { return core.CreateTask(ctx, c, ops.TaskInput{Fields: kid}) }
		if pass%2 == 0 {
			gone := reopenedWhileDeleted(t, core, c, kid)
			come = func() (domain.Task, error) {
				return core.RestoreTask(ctx, c, ops.TaskDeletion{Task: gone})
			}
		}
		var comeErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, comeErr = come() })
		_, acceptErr := core.AcceptReview(ctx, c, ops.ReviewNote{Task: key})
		wg.Wait()
		accepted := acceptErr == nil && codeIs(comeErr, domain.CodeValidationFailed)
		if came := comeErr == nil && codeIs(acceptErr, domain.CodeOpenChildren); accepted == came {
			t.Fatalf("pass %d: the child: %v; the review: %v; want one of them refused", pass, comeErr, acceptErr)
		}
	}
}

// reopenedWhileDeleted files a task that is deleted and open, and returns its key.
func reopenedWhileDeleted(t *testing.T, core *ops.Core, c domain.Caller, fields domain.Input) string {
	t.Helper()
	ctx, reason := context.Background(), new("not needed")
	task, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: fields})
	if err == nil {
		_, err = core.CloseTask(ctx, c, ops.TaskClose{Task: task.Key, Reason: reason})
	}
	if err == nil {
		_, err = core.DeleteTask(ctx, c, ops.TaskDeletion{Task: task.Key, Reason: reason})
	}
	if err == nil {
		_, err = core.ReopenTask(ctx, c, ops.TaskReopen{Task: task.Key})
	}
	if err != nil {
		t.Fatal(err)
	}
	return task.Key
}

// inReview has the ready task handed in for review and returns its id.
func inReview(t *testing.T, core *ops.Core, c domain.Caller, key string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	task, err := core.GetTask(ctx, c, key)
	if err == nil {
		_, err = core.UpdateTask(ctx, c, ops.TaskUpdate{Task: key, Fields: domain.Input{"review_required": true}, ExpectedVersion: &task.Version})
	}
	var held ops.ClaimAnswer
	if err == nil {
		held, err = core.ClaimTask(ctx, c, ops.QueueClaim{Task: &key})
	}
	if err == nil {
		_, err = core.FinishAttempt(ctx, c, ops.AttemptFinish{Attempt: held.Attempt.Attempt.ID.String(), Outcome: new("done"), Summary: new("it works")})
	}
	if err != nil {
		t.Fatal(err)
	}
	return task.ID
}

// TestAnAttemptRevivedWhileAChildComesNeverHoldsAParent is TS-4 for PC-2 and PC-3 (ERG-2603): at the
// same moment the holder of an expired attempt sends a heartbeat and a child is filed under its task.
func TestAnAttemptRevivedWhileAChildComesNeverHoldsAParent(t *testing.T) {
	t.Parallel()
	clock := harness.NewClock(harness.Epoch)
	core, ctx := newCore(t, scratchDatabase(t), func(p *ops.Ports) { p.Clock = clock }), context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.SaveLane(ctx, c, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "race", Name: "race"}}); err != nil {
		t.Fatal(err)
	}
	races(128, func(pass int) (a, b func() error) {
		p := fileUrgent(t, core, c, "race")
		held, err := core.ClaimTask(ctx, c, ops.QueueClaim{Task: &p.Key})
		if err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Hour)
		if n, err := core.SweepLeases(ctx, harness.Epoch); err != nil || n == 0 { // the attempts revived in earlier passes too
			t.Fatalf("the sweep ended %d: %v", n, err)
		}
		return func() error {
				_, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "child", "parent_id": p.ID}})
				return err
			}, func() error {
				time.Sleep(time.Duration(pass*7%41) * 100 * time.Microsecond) // up to 4 ms: the child is filed in 2 to 4
				_, err := core.Heartbeat(ctx, c, ops.AttemptCall{Attempt: held.Attempt.Attempt.ID.String()})
				return err
			}
	}, func(pass int, child, beat error) {
		revived := beat == nil && codeIs(child, domain.CodeTaskHeld)
		if split := child == nil && codeIs(beat, domain.CodeAttemptEnded); revived == split {
			t.Fatalf("pass %d: the child: %v; the heartbeat: %v; want one of them refused", pass, child, beat)
		}
	})
}
