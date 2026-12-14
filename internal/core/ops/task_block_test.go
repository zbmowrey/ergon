package ops_test

import (
	"context"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// T-04: a ready task goes back to inbox, reason unreadied, with the reason as its note; an inbox
// task is not unreadied.
func TestT04_UnreadySendsAReadyTaskBackToInbox(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	task := filed(t, h, agent, domain.Input{"title": "ready", "goal": "g", "lane": domain.LaneAny})
	if _, err := readyTask(h, agent, task.Key); err != nil {
		t.Fatal(err)
	}
	got, err := h.UnreadyTask(context.Background(), agent, ops.TaskUnready{Task: task.Key, Reason: new("not yet")})
	if err != nil || got.Status != domain.StatusInbox || *got.StatusReason != domain.ReasonUnreadied || *got.StatusNote != "not yet" {
		t.Fatalf("task.unready: %+v %v", got, err)
	}
	if _, err = h.UnreadyTask(context.Background(), agent, ops.TaskUnready{Task: task.Key}); codeOf(err) != domain.CodeInvalidTransition {
		t.Errorf("unreadying an inbox task: %v", err)
	}
}

// T-20 and T-21: a block needs a reason and a known code; a blocked inbox task resumes to inbox, a
// blocked ready task to ready while the ready rule holds, else inbox. blocked_on is kept while
// blocked and cleared on unblock (F-4).
func TestT20_T21_BlockAndUnblock(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	ctx := context.Background()
	bare := filed(t, h, agent, domain.Input{"title": "bare"})
	for _, in := range []ops.TaskBlock{
		{Task: bare.Key},
		{Task: bare.Key, Reason: new("why"), ReasonCode: new("later")},
		{Task: bare.Key, Reason: new("why"), BlockedOn: new(strings.Repeat("x", 501))},
	} {
		if _, err := h.BlockTask(ctx, agent, in); codeOf(err) != domain.CodeValidationFailed {
			t.Errorf("task.block %+v: %v", in, err)
		}
	}
	got, err := h.BlockTask(ctx, agent, ops.TaskBlock{Task: bare.Key, Reason: new("waits"), ReasonCode: new("no_response"), BlockedOn: new("the vendor")})
	if err != nil || got.Status != domain.StatusBlocked || *got.StatusReason != domain.ReasonNoResponse || *got.ResumeStatus != domain.StatusInbox || *got.BlockedOn != "the vendor" {
		t.Fatalf("blocking an inbox task: %+v %v", got, err)
	}
	if _, err = h.BlockTask(ctx, agent, ops.TaskBlock{Task: bare.Key, Reason: new("again")}); codeOf(err) != domain.CodeInvalidTransition {
		t.Errorf("blocking a blocked task: %v", err)
	}
	got, err = h.UnblockTask(ctx, agent, ops.TaskUnblock{Task: bare.Key})
	if err != nil || got.Status != domain.StatusInbox || *got.StatusReason != domain.ReasonUnblocked || got.BlockedOn != nil || got.ResumeStatus != nil {
		t.Fatalf("unblocking to inbox: %+v %v", got, err)
	}
}

// T-20 and T-21 from ready: the block is manual by default and resumes to ready.
func TestT20_T21_ABlockedReadyTaskResumesToReady(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	ctx := context.Background()
	ready := filed(t, h, agent, domain.Input{"title": "ready", "goal": "g", "lane": domain.LaneAny})
	if _, err := readyTask(h, agent, ready.Key); err != nil {
		t.Fatal(err)
	}
	got, err := h.BlockTask(ctx, agent, ops.TaskBlock{Task: ready.Key, Reason: new("stop")})
	if err != nil || *got.StatusReason != domain.ReasonManual || *got.ResumeStatus != domain.StatusReady {
		t.Fatalf("blocking a ready task: %+v %v", got, err)
	}
	if got, err = h.UnblockTask(ctx, agent, ops.TaskUnblock{Task: ready.Key, Reason: new("go")}); err != nil || got.Status != domain.StatusReady {
		t.Errorf("unblocking to ready: %+v %v", got, err)
	}
}
