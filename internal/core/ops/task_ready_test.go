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

func decide(t *testing.T, h harness.Core, c domain.Caller, in ops.TaskDecideApproval) domain.Task {
	t.Helper()
	got, err := h.DecideApproval(context.Background(), c, in)
	if err != nil {
		t.Fatal(err)
	}
	return got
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

// waitingTask is a task needing approval, readied: it waits in needs_owner, reason approval (T-03).
func waitingTask(t *testing.T, h harness.Core, agent domain.Caller) domain.Task {
	t.Helper()
	task := filed(t, h, agent, domain.Input{"title": "needs a yes", "goal": "g", "lane": domain.LaneAny, "requires_approval": true})
	got, err := readyTask(h, agent, task.Key)
	if err != nil || got.Status != domain.StatusNeedsOwner || *got.StatusReason != domain.ReasonApproval || *got.ResumeStatus != domain.StatusReady {
		t.Fatalf("task.ready of a task needing approval: %+v %v", got, err)
	}
	return got
}

// T-14: a decline sends the waiting task to inbox with the owner's note, unapproved; a decision
// that is neither approved nor declined, or a blank note, is refused.
func TestT14_ADeclineSendsTheTaskToInbox(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := waitingTask(t, h, agent)
	got := decide(t, h, ownerCaller, ops.TaskDecideApproval{Task: task.Key, ExpectedVersion: &task.Version, Decision: ops.DecisionDeclined, Note: new("not this week")})
	if got.Status != domain.StatusInbox || *got.StatusReason != domain.ReasonApprovalDeclined || *got.StatusNote != "not this week" || got.ApprovedAt != nil {
		t.Errorf("declined: %+v", got)
	}
	for _, in := range []ops.TaskDecideApproval{{Task: task.Key, ExpectedVersion: &task.Version, Decision: "maybe"}, {Task: task.Key, ExpectedVersion: &task.Version, Decision: ops.DecisionApproved, Note: new("")}} {
		_, err := h.DecideApproval(context.Background(), ownerCaller, in)
		if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeValidationFailed || (in.Note != nil && r.Fields[0].Field != "note") {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

// T-13 and A-3: an approval relayed for the owner records the owner as approver and moves the task
// to ready.
func TestT13_ARelayedApprovalNamesTheOwner(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := waitingTask(t, h, agent)
	saved, err := h.SaveActor(context.Background(), ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "conductor", DisplayName: "Conductor", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapRelay},
	}})
	if err != nil {
		t.Fatal(err)
	}
	relay := domain.Caller{ActorID: saved.Actor.ID, Surface: domain.SurfaceAPI, OnBehalfOf: domain.OwnerHandle}
	got := decide(t, h, relay, ops.TaskDecideApproval{Task: task.Key, ExpectedVersion: &task.Version, Decision: ops.DecisionApproved})
	if got.Status != domain.StatusReady || got.ApprovedAt == nil || *got.ApprovedBy != domain.OwnerActorID() || got.ReadyAt == nil {
		t.Errorf("approved on the owner's behalf: %+v", got)
	}
}

// A store failure inside task.ready or task.decide_approval is its error, and writes no event.
func TestReadyAndDecideStoreFailuresLeaveNothing(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "ListTasks", "Lanes", "UpdateTask"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent := closing(t, &fail)
			task := filed(t, h, agent, domain.Input{"title": "t", "goal": "g", "lane": domain.LaneAny, "requires_approval": true})
			waiting := filed(t, h, agent, domain.Input{"title": "w", "goal": "g", "lane": domain.LaneAny, "requires_approval": true})
			waiting, readyErr := readyTask(h, agent, waiting.Key)
			if readyErr != nil {
				t.Fatal(readyErr)
			}
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			_, err := readyTask(h, agent, task.Key)
			_, err2 := h.DecideApproval(context.Background(), ownerCaller, ops.TaskDecideApproval{Task: waiting.Key, ExpectedVersion: &waiting.Version, Decision: ops.DecisionApproved})
			if !errors.Is(err, errBroken) || !errors.Is(err2, errBroken) {
				t.Errorf("%v, %v; want the store's failure", err, err2)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}
