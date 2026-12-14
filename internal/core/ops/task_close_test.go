package ops_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// brokenClose adds to brokenLinks the store methods task.close calls beside TaskForUpdate.
type brokenClose struct{ brokenLinks }

func (b brokenClose) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	ts, err := b.Store.ListTasks(ctx, q)
	return ts, errors.Join(b.err("ListTasks"), err)
}

func (b brokenClose) UpdateTask(ctx context.Context, t domain.Task) error {
	return errors.Join(b.err("UpdateTask"), b.Store.UpdateTask(ctx, t))
}

// closing is a core whose store fails as *fail says, and a caller that may produce.
func closing(t *testing.T, fail *string) (harness.Core, domain.Caller) {
	t.Helper()
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Tasks = brokenClose{brokenLinks{Store: store, fail: fail}}
	})
	return h, domain.Caller{ActorID: harness.Agent(0).ID}
}

func closeTask(h harness.Core, c domain.Caller, task string) (domain.Task, error) {
	return h.CloseTask(context.Background(), c, ops.TaskClose{Task: task, Reason: new("done outside Ergon")})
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
