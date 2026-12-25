package ops_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// brokenClose adds to brokenLinks the store methods task.close and task.reopen call beside
// TaskForUpdate.
type brokenClose struct{ brokenLinks }

func (b brokenClose) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	ts, err := b.Store.ListTasks(ctx, q)
	return ts, errors.Join(b.err("ListTasks"), err)
}

// Task fails as "Task", and as "Held" answers the task with an open attempt (PC-3).
func (b brokenClose) Task(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	t, err := b.Store.Task(ctx, id)
	if *b.fail == "Held" {
		t.CurrentAttemptID = &id
	}
	return t, errors.Join(b.err("Task"), err)
}

func (b brokenClose) ParentTask(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	return b.Task(ctx, id)
}

func (b brokenClose) LockTaskKey(ctx context.Context, id uuid.UUID) error {
	return errors.Join(b.err("LockTaskKey"), b.Store.LockTaskKey(ctx, id))
}

func (b brokenClose) Lanes(ctx context.Context) ([]domain.Lane, error) {
	ls, err := b.Store.Lanes(ctx)
	return ls, errors.Join(b.err("Lanes"), err)
}

func (b brokenClose) UpdateTask(ctx context.Context, t domain.Task) error {
	return errors.Join(b.err("UpdateTask"), b.Store.UpdateTask(ctx, t))
}

// closing is a core whose store fails as *fail says, and a caller that may produce.
func closing(t *testing.T, fail *string) (harness.Core, domain.Caller) {
	t.Helper()
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		b := brokenClose{brokenLinks{Store: store, fail: fail}}
		p.Tasks, p.Lanes = b, b
	})
	return h, domain.Caller{ActorID: harness.Agent(0).ID}
}

func closeTask(h harness.Core, c domain.Caller, task string) (domain.Task, error) {
	return h.CloseTask(context.Background(), c, ops.TaskClose{Task: task, Reason: new("done outside Ergon")})
}

func reopenTask(h harness.Core, c domain.Caller, task string, ready bool) (domain.Task, error) {
	return h.ReopenTask(context.Background(), c, ops.TaskReopen{Task: task, Ready: ready})
}

func filed(t *testing.T, h harness.Core, c domain.Caller, fields domain.Input) domain.Task {
	t.Helper()
	task, err := h.CreateTask(context.Background(), c, ops.TaskInput{Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

// T-23: a closed task is done and completed with no result attempt, and the table then allows it
// task.reopen alone; a close needs a reason.
func TestT23_CloseMarksATaskDone(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := filed(t, h, agent, domain.Input{"title": "closed by hand", "goal": "g", "lane": domain.LaneAny})
	if _, err := h.CloseTask(context.Background(), agent, ops.TaskClose{Task: task.Key}); codeOf(err) != domain.CodeValidationFailed {
		t.Errorf("a close with no reason: %v", err)
	}
	got, err := closeTask(h, agent, task.Key)
	if err != nil || got.Status != domain.StatusDone || *got.Resolution != domain.ResolutionCompleted || got.ClosedAt == nil || got.ResultAttemptID != nil {
		t.Fatalf("task.close: %+v %v", got, err)
	}
	_, err = closeTask(h, agent, task.Key)
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeInvalidTransition || strings.Join(r.Allowed, " ") != domain.OpTaskReopen {
		t.Errorf("closing a done task: %v; want invalid_transition allowing task.reopen alone", err)
	}
}

// PC-4: a parent with an open child is not closed, and the refusal names the child; once the child
// is closed, the parent closes.
func TestT23_AParentClosesAfterItsChildren(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	parent := filed(t, h, agent, domain.Input{"title": "parent", "goal": "g"})
	child := filed(t, h, agent, domain.Input{"title": "child", "parent_id": parent.ID})
	if _, err := closeTask(h, agent, parent.Key); codeOf(err) != domain.CodeOpenChildren || !strings.HasSuffix(err.Error(), child.Key) {
		t.Errorf("closing a parent with an open child: %v", err)
	}
	for _, key := range []string{child.Key, parent.Key} {
		if _, err := closeTask(h, agent, key); err != nil {
			t.Fatal(err)
		}
	}
}

// A store failure inside task.close is its error, not a refusal (PL-5), and writes no event.
func TestATaskCloseStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "ListTasks", "UpdateTask"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent := closing(t, &fail)
			task := filed(t, h, agent, domain.Input{"title": "open"})
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			if _, err := closeTask(h, agent, task.Key); !errors.Is(err, errBroken) {
				t.Errorf("%v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}

// ERG-1330: a close whose reason is longer than status_note holds (500 characters) is refused
// validation_failed naming reason, not a failed write, and writes no event; 500 characters close.
func TestACloseReasonOverStatusNoteIsRefused(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := filed(t, h, agent, domain.Input{"title": "closed with a long reason"})
	before, _ := h.Store.HighWaterSeq(context.Background())
	long := strings.Repeat("ü", domain.LineMax+1)
	_, err := h.CloseTask(context.Background(), agent, ops.TaskClose{Task: task.Key, Reason: &long})
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeValidationFailed || len(r.Fields) != 1 ||
		r.Fields[0].Field != "reason" || r.Fields[0].Code != domain.FieldTooLong || r.Fields[0].Max != domain.LineMax {
		t.Fatalf("a %d-character reason: %v; want validation_failed, reason too_long", domain.LineMax+1, err)
	}
	if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
		t.Errorf("%d events written", after-before)
	}
	fits := long[:len(long)-len("ü")]
	if got, err := h.CloseTask(context.Background(), agent, ops.TaskClose{Task: task.Key, Reason: &fits}); err != nil || *got.StatusNote != fits {
		t.Errorf("a %d-character reason: %+v %v", domain.LineMax, got, err)
	}
}

// T-24: a reopen clears what closing set and goes to ready when asked and the rule holds; an open
// task is not reopened.
func TestT24_ReopenUndoesTheClose(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := filed(t, h, agent, domain.Input{"title": "reopened", "goal": "g", "lane": domain.LaneAny})
	if _, err := closeTask(h, agent, task.Key); err != nil {
		t.Fatal(err)
	}
	got, err := reopenTask(h, agent, task.Key, true)
	if err != nil || got.Status != domain.StatusReady || got.Resolution != nil || got.ClosedAt != nil || *got.StatusReason != domain.ReasonReopened {
		t.Errorf("task.reopen ready: %+v %v", got, err)
	}
	if _, err = reopenTask(h, agent, task.Key, false); codeOf(err) != domain.CodeInvalidTransition {
		t.Errorf("reopening an open task: %v", err)
	}
}

// A parent reopened as ready needs no lane (13.6); a task on a lane archived since goes to inbox.
func TestT24_ReadyNeedsTheRule(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	ctx := context.Background()
	lane := domain.Lane{ID: h.IDs.New(), Key: "walk", Name: "walk", AcceptsFrom: []string{}}
	if err := h.Store.PutLane(ctx, lane); err != nil {
		t.Fatal(err)
	}
	parent := filed(t, h, agent, domain.Input{"title": "parent", "goal": "g"})
	child := filed(t, h, agent, domain.Input{"title": "child", "parent_id": parent.ID})
	task := filed(t, h, agent, domain.Input{"title": "on a lane", "goal": "g", "lane": "walk"})
	for _, key := range []string{child.Key, parent.Key, task.Key} {
		if _, err := closeTask(h, agent, key); err != nil {
			t.Fatal(err)
		}
	}
	lane.ArchivedAt = new(h.Clock.Now())
	if err := h.Store.PutLane(ctx, lane); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]domain.Status{parent.Key: domain.StatusReady, task.Key: domain.StatusInbox} {
		if got, err := reopenTask(h, agent, key, true); err != nil || got.Status != want {
			t.Errorf("reopening %s as ready: %+v %v; want %s", key, got, err, want)
		}
	}
}

// A store failure inside task.reopen is its error, and writes no event.
func TestATaskReopenStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "ListTasks", "Lanes", "UpdateTask"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent := closing(t, &fail)
			task := filed(t, h, agent, domain.Input{"title": "t", "goal": "g", "lane": domain.LaneAny})
			if _, err := closeTask(h, agent, task.Key); err != nil {
				t.Fatal(err)
			}
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			if _, err := reopenTask(h, agent, task.Key, true); !errors.Is(err, errBroken) {
				t.Errorf("%v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}
