package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func readyTask(h harness.Core, c domain.Caller, key string) (domain.Task, error) {
	return h.ReadyTask(context.Background(), c, ops.TaskReady{Task: key})
}

// T-02 and the ready rule: a task missing a goal and a lane is refused not_ready naming both; one
// that meets the rule is ready, with ready_at set; a ready task is not readied again.
func TestT02_ReadyListsEveryUnmetCondition(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	bare := filed(t, h, agent, domain.Input{"title": "bare"})
	_, err := readyTask(h, agent, bare.Key)
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeNotReady || len(r.Missing) != 2 || r.Missing[0] != domain.MissingGoal || r.Missing[1] != domain.MissingLane {
		t.Errorf("readying a task with no goal or lane: %v", err)
	}
	task := filed(t, h, agent, domain.Input{"title": "whole", "goal": "g", "lane": domain.LaneAny})
	got, err := readyTask(h, agent, task.Key)
	if err != nil || got.Status != domain.StatusReady || got.ReadyAt == nil || got.FirstReadyAt == nil {
		t.Fatalf("task.ready: %+v %v", got, err)
	}
	if _, err = readyTask(h, agent, task.Key); codeOf(err) != domain.CodeInvalidTransition {
		t.Errorf("readying a ready task: %v", err)
	}
	if _, err = h.ReadyTask(context.Background(), agent, ops.TaskReady{Task: task.Key, Reason: new(" ")}); codeOf(err) != domain.CodeValidationFailed {
		t.Errorf("a blank reason: %v", err)
	}
}

// T-03: a task needing an approval it has not had waits in needs_owner for the owner, reason
// approval, and returns to ready when the wait ends.
func TestT03_ATaskNeedingApprovalWaitsForTheOwner(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := filed(t, h, agent, domain.Input{"title": "needs a yes", "goal": "g", "lane": domain.LaneAny, "requires_approval": true})
	got, err := readyTask(h, agent, task.Key)
	if err != nil || got.Status != domain.StatusNeedsOwner || *got.StatusReason != domain.ReasonApproval || *got.ResumeStatus != domain.StatusReady || got.ReadyAt != nil {
		t.Fatalf("task.ready of a task needing approval: %+v %v", got, err)
	}
}

// A store failure inside task.ready is its error, and writes no event.
func TestATaskReadyStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "ListTasks", "Lanes", "UpdateTask"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent := closing(t, &fail)
			task := filed(t, h, agent, domain.Input{"title": "t", "goal": "g", "lane": domain.LaneAny})
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			if _, err := readyTask(h, agent, task.Key); !errors.Is(err, errBroken) {
				t.Errorf("%v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}
