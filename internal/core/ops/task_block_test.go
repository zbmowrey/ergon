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

// T-20: a block needs a reason and a known code; a blocked inbox task will resume to inbox, and
// keeps what it waits for.
func TestT20_ABlockNeedsAReasonAndAKnownCode(t *testing.T) {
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
}

// T-20 from ready: the block is manual by default and will resume to ready.
func TestT20_ABlockedReadyTaskResumesToReady(t *testing.T) {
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
}
