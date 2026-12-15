package ops_test

import (
	"context"
	"slices"
	"strings"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.unready, task.block and task.unblock (TS-2, W2-38): a ready task goes back to
// inbox (T-04); an inbox or ready task is blocked with a reason, resuming where it came from (T-20);
// a blocked one goes to its resume status, ready only while the ready rule holds (T-21).

func (m *model) reasonDraw(rt *rapid.T) *string {
	return rapid.SampledFrom([]*string{nil, new("the reason"), new(" ")}).Draw(rt, "reason")
}

// moveCode is the code a move is refused with before its own rules: capability, reason, task and
// the statuses it leaves from; "" when it gets that far.
func (m *model) moveCode(rt *rapid.T, c domain.Caller, reason *string, i int, from ...domain.Status) domain.Code {
	if code := m.admits(rt, c, domain.CapProduce); code != "" {
		return code
	}
	switch {
	case codeOf(domain.CheckReason(reason)) != "":
		return codeOf(domain.CheckReason(reason))
	case i < 0:
		return domain.CodeNotFound
	case !slices.Contains(from, m.tasks[i].Status):
		return domain.CodeInvalidTransition
	}
	return ""
}

// heldOr is code, or task_held when the move got that far and F-1 refuses it.
func (m *model) heldOr(code domain.Code, c domain.Caller, i int, force bool) domain.Code {
	if code == "" && m.takenFrom(c, i, force) {
		return domain.CodeTaskHeld
	}
	return code
}

// takenFrom is F-1: the task is held by someone other than c, and the call did not send force.
func (m *model) takenFrom(c domain.Caller, i int, force bool) bool {
	t := m.tasks[i]
	if t.CurrentAttemptID == nil || force {
		return false
	}
	a, err := m.h.Store.Attempt(context.Background(), *t.CurrentAttemptID)
	return err != nil || !a.Open() || !a.IsActor(c.ActorID)
}

func (m *model) unready(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskUnready{Task: ref, Reason: m.reasonDraw(rt), Force: rapid.Bool().Draw(rt, "force")}
	code := m.heldOr(m.moveCode(rt, c, in.Reason, i, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress), c, i, in.Force)
	before := m.written()
	got, err := m.h.UnreadyTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskUnready, before, code, err) {
		return
	}
	if got.Status != domain.StatusInbox || got.StatusReason == nil || *got.StatusReason != domain.ReasonUnreadied {
		rt.Fatalf("task.unready of %+v answered %+v", m.tasks[i], got)
	}
	m.moved(rt, before, ops.OpTaskUnready, i, got)
}

func (m *model) block(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskBlock{
		Task: ref, Reason: m.reasonDraw(rt),
		ReasonCode: rapid.SampledFrom([]*string{nil, new("manual"), new("no_response"), new("later")}).Draw(rt, "reason_code"),
		BlockedOn:  rapid.SampledFrom([]*string{nil, new("the vendor"), new(strings.Repeat("x", 501))}).Draw(rt, "blocked_on"),
		Force:      rapid.Bool().Draw(rt, "force"),
	}
	code := m.expectBlock(rt, c, in, i)
	before := m.written()
	got, err := m.h.BlockTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskBlock, before, code, err) {
		return
	}
	back, want := domain.StatusReady, domain.ReasonManual
	if m.tasks[i].Status == domain.StatusInbox {
		back = domain.StatusInbox
	}
	if in.ReasonCode != nil {
		want = domain.StatusReason(*in.ReasonCode)
	}
	if got.Status != domain.StatusBlocked || *got.StatusReason != want || *got.ResumeStatus != back || *got.StatusNote != *in.Reason ||
		(in.BlockedOn == nil) != (got.BlockedOn == nil) {
		rt.Fatalf("task.block of %+v with %+v answered %+v", m.tasks[i], in, got)
	}
	m.moved(rt, before, ops.OpTaskBlock, i, got)
}

// expectBlock is the code the model expects task.block to refuse with, or "" when it is accepted.
func (m *model) expectBlock(rt *rapid.T, c domain.Caller, in ops.TaskBlock, i int) domain.Code {
	if code := m.admits(rt, c, domain.CapProduce); code != "" {
		return code
	}
	if in.Reason == nil || codeOf(domain.CheckReason(in.Reason)) != "" || (in.BlockedOn != nil && len(*in.BlockedOn) > 500) {
		return domain.CodeValidationFailed
	}
	code := m.heldOr(m.moveCode(rt, c, nil, i, domain.StatusInbox, domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress), c, i, in.Force)
	if code == "" && in.ReasonCode != nil && *in.ReasonCode == "later" {
		return domain.CodeValidationFailed
	}
	return code
}

func (m *model) unblock(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskUnblock{Task: ref, Reason: m.reasonDraw(rt)}
	code := m.moveCode(rt, c, in.Reason, i, domain.StatusBlocked)
	before := m.written()
	got, err := m.h.UnblockTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskUnblock, before, code, err) {
		return
	}
	t := m.tasks[i]
	want := *t.ResumeStatus
	if want == domain.StatusReady && (domain.ApprovalPending(&t) || len(domain.ReadyMissing(&t, m.readyFacts(t))) > 0) {
		want = domain.StatusInbox
	}
	if got.Status != want || *got.StatusReason != domain.ReasonUnblocked || got.ResumeStatus != nil || got.BlockedOn != nil {
		rt.Fatalf("task.unblock of %+v answered %+v; want %s", t, got, want)
	}
	m.moved(rt, before, ops.OpTaskUnblock, i, got)
}
