package ops_test

import (
	"context"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.ready and task.decide_approval (TS-2, W2-35): an inbox task meeting the ready
// rule goes to ready (T-02), or to needs_owner while its approval is pending (T-03); one that does
// not meet it is refused not_ready. The owner's approval moves a waiting task on, to ready while the
// rule holds and else to inbox (T-13); a decline sends it to inbox (T-14).

func (m *model) ready(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskReady{Task: ref, Reason: rapid.SampledFrom([]*string{nil, new("ready now"), new(" ")}).Draw(rt, "reason")}
	code := m.admits(rt, c, domain.CapProduce)
	switch {
	case code != "":
	case codeOf(domain.CheckReason(in.Reason)) != "":
		code = codeOf(domain.CheckReason(in.Reason))
	case i < 0:
		code = domain.CodeNotFound
	case m.tasks[i].Status != domain.StatusInbox:
		code = domain.CodeInvalidTransition
	case len(domain.ReadyMissing(&m.tasks[i], m.readyFacts(m.tasks[i]))) > 0:
		code = domain.CodeNotReady
	}
	before := m.written()
	got, err := m.h.ReadyTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskReady, before, code, err) {
		return
	}
	want, reason := domain.StatusReady, (*domain.StatusReason)(nil)
	if domain.ApprovalPending(&m.tasks[i]) {
		want, reason = domain.StatusNeedsOwner, new(domain.ReasonApproval)
	}
	if got.Status != want || (reason == nil) != (got.StatusReason == nil) || (want == domain.StatusReady && got.ReadyAt == nil) {
		rt.Fatalf("task.ready of %+v answered %+v; want status %s", m.tasks[i], got, want)
	}
	m.moved(rt, before, ops.OpTaskReady, i, got)
}

func (m *model) decideApproval(rt *rapid.T) {
	c := caller(rt)
	if sometimes(rt, 2, "as the owner") {
		c.ActorID = domain.OwnerActorID()
	}
	i, ref := m.drawTask(rt)
	in := ops.TaskDecideApproval{
		Task: ref, Decision: rapid.SampledFrom([]string{ops.DecisionApproved, ops.DecisionDeclined, "maybe"}).Draw(rt, "decision"),
		Note: rapid.SampledFrom([]*string{nil, new("the owner's words"), new("")}).Draw(rt, "note"),
	}
	if i >= 0 {
		in.ExpectedVersion = &m.tasks[i].Version
	}
	code := m.admits(rt, c, domain.CapAdmin)
	switch {
	case code != "":
	case in.Decision == "maybe" || codeOf(domain.CheckReason(in.Note)) != "":
		code = domain.CodeValidationFailed
	case i < 0:
		code = domain.CodeNotFound
	case !domain.ApprovalWait(&m.tasks[i]):
		code = domain.CodeInvalidTransition
	}
	before := m.written()
	got, err := m.h.DecideApproval(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskDecideApproval, before, code, err) {
		return
	}
	t := m.tasks[i]
	want, approved := domain.StatusInbox, in.Decision == ops.DecisionApproved
	if approved && len(domain.ReadyMissing(&t, m.readyFacts(t))) == 0 {
		want = domain.StatusReady
	}
	if got.Status != want || approved != (got.ApprovedAt != nil) || (approved && *got.ApprovedBy != c.ActorID) {
		rt.Fatalf("task.decide_approval %s of %+v answered %+v; want status %s", in.Decision, t, got, want)
	}
	m.moved(rt, before, ops.OpTaskDecideApproval, i, got)
}
