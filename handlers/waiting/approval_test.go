package waiting

import (
	"testing"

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

func TestWaitingApprovals(t *testing.T) {
	ctx := t.Context()
	agent := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI}
	owner := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI}
	create := func(h harness.Core, approval bool) domain.Task {
		return mustWait(h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "Example", "lane": "any", "goal": "test", "requires_approval": approval}}))
	}
	ready := func(h harness.Core, a bool) domain.Task {
		return mustWait(h.ReadyTask(ctx, agent, ops.TaskReady{Task: create(h, a).Key}))
	}
	ask := func(h harness.Core, x domain.Task) ops.QuestionResult {
		return mustWait(h.AskQuestion(ctx, agent, ops.QuestionAsk{Task: x.Key, Question: domain.QuestionInput{Body: new("Which?"), Blocking: new(true)}}))
	}
	approvals := func(h harness.Core) Section {
		return mustWait(read(ctx, h.Core, owner, domain.StatusNeedsOwner, domain.ReasonApproval, ""))
	}
	for _, closeBy := range []string{"answer", "withdraw"} {
		t.Run("QuestionBeforeApproval/"+closeBy, func(t *testing.T) {
			h := harness.NewCore(t)
			q := ask(h, create(h, true))
			id := q.Question.Question.ID.String()
			var res ops.QuestionResult
			if closeBy == "answer" {
				res = mustWait(h.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: id, Answer: new("Yes")}))
			} else {
				res = mustWait(h.WithdrawQuestion(ctx, agent, ops.QuestionWithdraw{Question: id, Note: new("Resolved")}))
			}
			if res.Task.Status != domain.StatusInbox || res.Task.ResumeStatus != nil || !domain.ApprovalPending(&res.Task) {
				t.Fatalf("after %s: status %s, resume %v", closeBy, res.Task.Status, res.Task.ResumeStatus)
			}
			x := mustWait(h.ReadyTask(ctx, agent, ops.TaskReady{Task: res.Task.Key}))
			if x.Status != domain.StatusNeedsOwner || len(approvals(h).Items) != 1 {
				t.Fatal("ready bypassed approval or hid it")
			}
			done := mustWait(h.DecideApproval(ctx, owner, ops.TaskDecideApproval{Task: x.Key, Decision: ops.DecisionApproved}))
			if done.Status != domain.StatusReady {
				t.Fatal(done.Status)
			}
		})
	}
	t.Run("ApprovalBeforeQuestion", func(t *testing.T) {
		h := harness.NewCore(t)
		q := ask(h, ready(h, true))
		res := mustWait(h.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: q.Question.Question.ID.String(), Answer: new("Yes")}))
		if res.Task.Status != domain.StatusNeedsOwner || len(approvals(h).Items) != 1 {
			t.Fatal("lost the approval wait")
		}
	})

	t.Run("CancelRequirement", func(t *testing.T) {
		h := harness.NewCore(t)
		x := ready(h, true)
		edit := func(x domain.Task, required bool) domain.Task {
			return mustWait(h.UpdateTask(ctx, agent, ops.TaskUpdate{Task: x.Key, ExpectedVersion: &x.Version, Fields: domain.Input{"requires_approval": required}})).Task
		}
		got := edit(x, false)
		if got.Status != domain.StatusInbox || got.ResumeStatus != nil || got.ApprovedAt != nil || len(approvals(h).Items) != 0 {
			t.Fatalf("cancel left status %s and %d approvals", got.Status, len(approvals(h).Items))
		}
		again := edit(got, true)
		wait := mustWait(h.ReadyTask(ctx, agent, ops.TaskReady{Task: again.Key}))
		if wait.Status != domain.StatusNeedsOwner || len(approvals(h).Items) != 1 {
			t.Fatal("restored requirement did not gate ready")
		}
		q := ask(h, wait)
		question := edit(q.Task, false)
		if question.Status != domain.StatusNeedsOwner || *question.StatusReason != domain.ReasonQuestion || len(approvals(h).Items) != 0 {
			t.Fatal("lost blocking question or kept cancelled approval")
		}
		restored := edit(question, true)
		if *restored.StatusReason != domain.ReasonQuestion {
			t.Fatal("requirement hid question")
		}
		res := mustWait(h.AnswerQuestion(ctx, owner, ops.QuestionAnswer{Question: q.Question.Question.ID.String(), Answer: new("Yes")}))
		if res.Task.Status != domain.StatusInbox || !domain.ApprovalPending(&res.Task) {
			t.Fatal("answer bypassed restored requirement")
		}
	})

	t.Run("ApprovalPaging", func(t *testing.T) {
		h := harness.NewCore(t)
		for range ops.PageMax {
			ask(h, create(h, false))
		}
		x := ready(h, true)
		p := approvals(h)
		if len(p.Items) != 1 || p.Items[0]["key"] != x.Key || p.More {
			t.Fatalf("missing %s, items=%d more=%v", x.Key, len(p.Items), p.More)
		}
		for range ops.PageMax - 1 {
			ready(h, true)
		}
		ask(h, create(h, false))
		if p = approvals(h); len(p.Items) != ops.PageMax || p.More || p.NextCursor != "" {
			t.Fatal("trailing question counted as an approval")
		}
		last := ready(h, true)
		p = approvals(h)
		if !p.More || p.NextCursor == "" || len(p.Items) != ops.PageMax {
			t.Fatal("missing next page")
		}
		next := mustWait(read(ctx, h.Core, owner, domain.StatusNeedsOwner, domain.ReasonApproval, p.NextCursor))
		if next.More || len(next.Items) != 1 || next.Items[0]["key"] != last.Key {
			t.Fatal("skipped or repeated approval")
		}
	})
}
