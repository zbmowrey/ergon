package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// deletion is task.delete's or task.restore's input for task, with a reason.
func deletion(task string) ops.TaskDeletion {
	return ops.TaskDeletion{Task: task, Reason: new("filed twice")}
}

// deleted is a core with one task, closed and then deleted by the owner, and that task as deleted.
func deleted(t *testing.T) (h harness.Core, owner domain.Caller, gone domain.Task) {
	t.Helper()
	fail := ""
	h, agent := closing(t, &fail)
	owner = domain.Caller{ActorID: domain.OwnerActorID()}
	task := filed(t, h, agent, domain.Input{"title": "filed twice", "goal": "g", "lane": domain.LaneAny})
	if _, err := h.DeleteTask(context.Background(), owner, deletion(task.Key)); codeOf(err) != domain.CodeInvalidTransition {
		t.Errorf("deleting an open task: %v; want invalid_transition", err)
	}
	closed, err := closeTask(h, agent, task.Key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.DeleteTask(context.Background(), agent, deletion(task.Key)); codeOf(err) != domain.CodeForbidden {
		t.Errorf("a delete by a caller without admin: %v; want forbidden", err)
	}
	if _, err = h.DeleteTask(context.Background(), owner, ops.TaskDeletion{Task: task.Key}); codeOf(err) != domain.CodeValidationFailed {
		t.Errorf("a delete with no reason: %v; want validation_failed", err)
	}
	gone, err = h.DeleteTask(context.Background(), owner, deletion(task.Key))
	if err != nil || gone.DeletedAt == nil || gone.Status != domain.StatusDone || gone.Version != closed.Version+1 {
		t.Fatalf("task.delete: %+v %v; want deleted_at set, still done, at the next version", gone, err)
	}
	return h, owner, gone
}

// O-15 criterion 6 (02#13.7): an admin deletes a closed task with a reason, and it leaves the list
// and the count, while task.get still has it. An open task is refused, and a delete needs a reason
// (DL-1, DL-2).
func TestO15_AC6_DeleteHidesAClosedTask(t *testing.T) {
	h, owner, gone := deleted(t)
	ctx := context.Background()
	if n, _ := h.CountTasks(ctx, owner); n != 0 {
		t.Errorf("task.count counts %d; a deleted task is not counted", n)
	}
	page, _ := h.ListTasks(ctx, owner, ops.TaskList{Query: domain.TaskQuery{Filter: domain.TaskFilter{IncludeClosed: true}}})
	if len(page.Tasks) != 0 {
		t.Errorf("task.list lists %d tasks; a deleted task is left out", len(page.Tasks))
	}
	if got, err := h.GetTask(ctx, owner, gone.Key); err != nil || got.DeletedAt == nil {
		t.Errorf("task.get of a deleted task: %+v %v; want it, deleted_at set", got, err)
	}
}

// O-15 criterion 6: a restore brings a deleted task back as it was; deleting it again or restoring
// a live task writes nothing (DL-3).
func TestO15_AC6_RestoreBringsADeletedTaskBack(t *testing.T) {
	h, owner, gone := deleted(t)
	ctx := context.Background()
	high, _ := h.Store.HighWaterSeq(ctx)
	if again, err := h.DeleteTask(ctx, owner, deletion(gone.Key)); err != nil || again.Version != gone.Version {
		t.Errorf("deleting a deleted task: %+v %v; want it unchanged", again, err)
	}
	back, err := h.RestoreTask(ctx, owner, ops.TaskDeletion{Task: gone.Key})
	if err != nil || back.DeletedAt != nil || back.Status != domain.StatusDone || back.Version != gone.Version+1 {
		t.Fatalf("task.restore: %+v %v; want deleted_at cleared, still done", back, err)
	}
	if _, err = h.RestoreTask(ctx, owner, ops.TaskDeletion{Task: gone.Key}); err != nil {
		t.Errorf("restoring a live task: %v", err)
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != high+1 {
		t.Errorf("the repeat delete, the restore and the repeat restore wrote %d events; want 1", after-high)
	}
	if n, _ := h.CountTasks(ctx, owner); n != 1 {
		t.Errorf("task.count counts %d after the restore; want 1", n)
	}
}

// A store failure inside task.delete is its error, and writes no event.
func TestATaskDeleteStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "UpdateTask"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent := closing(t, &fail)
			task := filed(t, h, agent, domain.Input{"title": "t", "goal": "g", "lane": domain.LaneAny})
			if _, err := closeTask(h, agent, task.Key); err != nil {
				t.Fatal(err)
			}
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			if _, err := h.DeleteTask(context.Background(), domain.Caller{ActorID: domain.OwnerActorID()}, deletion(task.Key)); !errors.Is(err, errBroken) {
				t.Errorf("%v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}
