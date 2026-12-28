package feature_test

import (
	"testing"

	"github.com/zbmowrey/ergon/handlers/waiting"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func mustWait[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// waitRig is a core with an agent that files work and the owner who reads Waiting on me.
type waitRig struct {
	t            *testing.T
	h            harness.Core
	agent, owner domain.Caller
}

func newWaitRig(t *testing.T, change ...func(*ops.Ports)) waitRig {
	return waitRig{
		t: t, h: harness.NewCore(t, change...),
		agent: domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI},
		owner: domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI},
	}
}

func (r waitRig) create(approval bool) domain.Task {
	return mustWait(r.h.CreateTask(r.t.Context(), r.agent, ops.TaskInput{Fields: domain.Input{"title": "Example", "lane": "any", "goal": "test", "requires_approval": approval}}))
}

func (r waitRig) makeReady(key string) domain.Task {
	return mustWait(r.h.ReadyTask(r.t.Context(), r.agent, ops.TaskReady{Task: key}))
}

func (r waitRig) ready(approval bool) domain.Task { return r.makeReady(r.create(approval).Key) }

func (r waitRig) ask(x domain.Task) ops.QuestionResult {
	return mustWait(r.h.AskQuestion(r.t.Context(), r.agent, ops.QuestionAsk{Task: x.Key, Question: domain.QuestionInput{Body: new("Which?"), Blocking: new(true)}}))
}

func (r waitRig) answer(q ops.QuestionResult) ops.QuestionResult {
	return mustWait(r.h.AnswerQuestion(r.t.Context(), r.owner, ops.QuestionAnswer{Question: q.Question.Question.ID.String(), Answer: new("Yes")}))
}

// closeQuestion ends a question the way named: the owner's answer or the asker's withdrawal.
func (r waitRig) closeQuestion(q ops.QuestionResult, by string) ops.QuestionResult {
	if by == "answer" {
		return r.answer(q)
	}
	return mustWait(r.h.WithdrawQuestion(r.t.Context(), r.agent, ops.QuestionWithdraw{Question: q.Question.Question.ID.String(), Note: new("Resolved")}))
}

func (r waitRig) page(cursor string) waiting.Section {
	return mustWait(waiting.Read(r.t.Context(), r.h.Core, r.owner, waiting.Wait{Status: domain.StatusNeedsOwner, Reason: domain.ReasonApproval}, cursor))
}

func (r waitRig) approvals() waiting.Section { return r.page("") }

func (r waitRig) require(x domain.Task, required bool) domain.Task {
	return mustWait(r.h.UpdateTask(r.t.Context(), r.agent, ops.TaskUpdate{Task: x.Key, ExpectedVersion: &x.Version, Fields: domain.Input{"requires_approval": required}})).Task
}

func TestWaitingApprovals(t *testing.T) {
	for _, mode := range []string{"ordinary", "passkey"} {
		t.Run("RequireAfterReady/"+mode, func(t *testing.T) { checkRequireAfterReady(t, mode) })
	}
	for _, closeBy := range []string{"answer", "withdraw"} {
		t.Run("CancelWithQuestion/"+closeBy, func(t *testing.T) { checkCancelWithQuestion(t, closeBy) })
	}
	for _, closeBy := range []string{"answer", "withdraw"} {
		t.Run("QuestionBeforeApproval/"+closeBy, func(t *testing.T) { checkQuestionBeforeApproval(t, closeBy) })
	}
	t.Run("CancelDuringReadyQuestion", checkCancelDuringReadyQuestion)
	t.Run("ApprovalBeforeQuestion", checkApprovalBeforeQuestion)
	t.Run("CancelRequirement", checkCancelRequirement)
	t.Run("ApprovalPaging", checkApprovalPaging)
}

func checkRequireAfterReady(t *testing.T, mode string) {
	r := newWaitRig(t, func(p *ops.Ports) {
		if mode == "passkey" {
			harness.PasskeyOn(p)
		}
	})
	x := r.require(r.ready(false), true)
	if x.Status != domain.StatusNeedsOwner || !domain.ApprovalPending(&x) || len(r.approvals().Items) != 1 {
		t.Errorf("approval missing after edit: %s", x.Status)
	}
	if got, err := r.h.ClaimTask(t.Context(), r.agent, ops.QueueClaim{Task: &x.Key}); err == nil || got.Claimed {
		t.Fatal("claim bypassed approval")
	}
}

func checkCancelWithQuestion(t *testing.T, closeBy string) {
	r := newWaitRig(t)
	q := r.ask(r.ready(true))
	x := r.require(q.Task, false)
	if x.ResumeStatus == nil || *x.ResumeStatus != domain.StatusInbox {
		t.Error("expected inbox resume")
	}
	res := r.closeQuestion(q, closeBy)
	if res.Task.Status != domain.StatusInbox || res.Task.ResumeStatus != nil {
		t.Fatalf("after cancellation: %s", res.Task.Status)
	}
}

func checkQuestionBeforeApproval(t *testing.T, closeBy string) {
	r := newWaitRig(t)
	res := r.closeQuestion(r.ask(r.create(true)), closeBy)
	if res.Task.Status != domain.StatusInbox || res.Task.ResumeStatus != nil || !domain.ApprovalPending(&res.Task) {
		t.Fatalf("after %s: status %s, resume %v", closeBy, res.Task.Status, res.Task.ResumeStatus)
	}
	x := r.makeReady(res.Task.Key)
	if x.Status != domain.StatusNeedsOwner || len(r.approvals().Items) != 1 {
		t.Fatal("ready bypassed approval or hid it")
	}
	done := mustWait(r.h.DecideApproval(t.Context(), r.owner, ops.TaskDecideApproval{Task: x.Key, ExpectedVersion: &x.Version, Decision: ops.DecisionApproved}))
	if done.Status != domain.StatusReady {
		t.Fatal(done.Status)
	}
}

func checkCancelDuringReadyQuestion(t *testing.T) {
	r := newWaitRig(t)
	q := r.ask(r.ready(false))
	r.require(r.require(q.Task, true), false)
	if res := r.answer(q); res.Task.Status != domain.StatusInbox {
		t.Fatalf("after cancellation: %s", res.Task.Status)
	}
}

func checkApprovalBeforeQuestion(t *testing.T) {
	r := newWaitRig(t)
	res := r.answer(r.ask(r.ready(true)))
	if res.Task.Status != domain.StatusNeedsOwner || len(r.approvals().Items) != 1 {
		t.Fatal("lost the approval wait")
	}
}

func checkCancelRequirement(t *testing.T) {
	r := newWaitRig(t)
	got := r.require(r.ready(true), false)
	if got.Status != domain.StatusInbox || got.ResumeStatus != nil || got.ApprovedAt != nil || len(r.approvals().Items) != 0 {
		t.Fatalf("cancel left status %s and %d approvals", got.Status, len(r.approvals().Items))
	}
	wait := r.makeReady(r.require(got, true).Key)
	if wait.Status != domain.StatusNeedsOwner || len(r.approvals().Items) != 1 {
		t.Fatal("restored requirement did not gate ready")
	}
	checkRequirementUnderQuestion(r, wait)
}

// checkRequirementUnderQuestion takes the requirement away and back while a question waits.
func checkRequirementUnderQuestion(r waitRig, wait domain.Task) {
	q := r.ask(wait)
	question := r.require(q.Task, false)
	if question.Status != domain.StatusNeedsOwner || *question.StatusReason != domain.ReasonQuestion || len(r.approvals().Items) != 0 {
		r.t.Fatal("lost blocking question or kept cancelled approval")
	}
	if restored := r.require(question, true); *restored.StatusReason != domain.ReasonQuestion {
		r.t.Fatal("requirement hid question")
	}
	if res := r.answer(q); res.Task.Status != domain.StatusInbox || !domain.ApprovalPending(&res.Task) {
		r.t.Fatal("answer bypassed restored requirement")
	}
}

func checkApprovalPaging(t *testing.T) {
	r := newWaitRig(t)
	for range ops.PageMax {
		r.ask(r.create(false))
	}
	x := r.ready(true)
	p := r.approvals()
	if len(p.Items) != 1 || p.Items[0]["key"] != x.Key || p.More {
		t.Fatalf("missing %s, items=%d more=%v", x.Key, len(p.Items), p.More)
	}
	for range ops.PageMax - 1 {
		r.ready(true)
	}
	r.ask(r.create(false))
	if p = r.approvals(); len(p.Items) != ops.PageMax || p.More || p.NextCursor != "" {
		t.Fatal("trailing question counted as an approval")
	}
	checkNextApprovalPage(r, r.ready(true))
}

func checkNextApprovalPage(r waitRig, last domain.Task) {
	p := r.approvals()
	if !p.More || p.NextCursor == "" || len(p.Items) != ops.PageMax {
		r.t.Fatal("missing next page")
	}
	next := r.page(p.NextCursor)
	if next.More || len(next.Items) != 1 || next.Items[0]["key"] != last.Key {
		r.t.Fatal("skipped or repeated approval")
	}
}
