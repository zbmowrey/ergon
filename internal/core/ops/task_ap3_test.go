package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// approvedTask is a task the owner approved, ready, and a change of it that holds the answer.
func approvedTask(t *testing.T, h harness.Core, agent domain.Caller) (*domain.Task, func(domain.Input) ops.TaskUpdated) {
	t.Helper()
	task := decide(t, h, ownerCaller, ops.TaskDecideApproval{Task: waitingTask(t, h, agent).Key, Decision: ops.DecisionApproved})
	return &task, func(fields domain.Input) ops.TaskUpdated {
		t.Helper()
		got, err := h.UpdateTask(context.Background(), agent, ops.TaskUpdate{Task: task.Key, Fields: fields, ExpectedVersion: &task.Version})
		if err != nil {
			t.Fatal(err)
		}
		task = got.Task
		return got
	}
}

// AP-3 and T-25: changing an approved ready task's goal lapses its approval, and it goes back to
// needs_owner, reason approval, with the status move on its event. A change outside the contract
// keeps the approval.
func TestAP3_AChangedContractGoesBackToTheOwner(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task, update := approvedTask(t, h, agent)
	if got := update(domain.Input{"priority": "high"}); got.ApprovalCleared || got.Task.ApprovedAt == nil || got.Task.Status != domain.StatusReady {
		t.Errorf("a priority change: %+v", got)
	}
	got := update(domain.Input{"goal": "a different goal"})
	if !got.ApprovalCleared || got.Task.ApprovedAt != nil || got.Task.ApprovedBy != nil || got.Task.Status != domain.StatusNeedsOwner || *got.Task.StatusReason != domain.ReasonApproval {
		t.Fatalf("a goal change of a ready approved task: %+v", got)
	}
	history, err := h.TaskHistory(context.Background(), agent, task.Key, ops.Page{Limit: 50})
	if err != nil || len(history.Events) == 0 {
		t.Fatal(history, err)
	}
	if last := history.Events[len(history.Events)-1]; last.FromStatus == nil || *last.FromStatus != domain.StatusReady || *last.ToStatus != domain.StatusNeedsOwner {
		t.Errorf("the event of T-25: %+v", last)
	}
}

// AP-3 outside ready: an approved task closed and reopened to inbox loses its approval to a lane
// change and stays in inbox.
func TestAP3_AnApprovedInboxTaskStaysInInbox(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	if err := h.Store.PutLane(context.Background(), domain.Lane{ID: h.IDs.New(), Key: "walk", Name: "walk", AcceptsFrom: []string{}}); err != nil {
		t.Fatal(err)
	}
	task, update := approvedTask(t, h, agent)
	if _, err := closeTask(h, agent, task.Key); err != nil {
		t.Fatal(err)
	}
	reopened, err := reopenTask(h, agent, task.Key, false)
	if err != nil {
		t.Fatal(err)
	}
	*task = reopened
	if got := update(domain.Input{"lane": "walk"}); !got.ApprovalCleared || got.Task.Status != domain.StatusInbox || got.Task.ApprovedAt != nil {
		t.Errorf("a lane change of an approved inbox task: %+v", got)
	}
}
