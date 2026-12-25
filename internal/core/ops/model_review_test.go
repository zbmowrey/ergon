package ops_test

import (
	"context"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's review.accept and review.request_changes (TS-2, W4-07): a task in in_review is
// accepted to done (T-18) or sent back to ready with a note (T-19), by a caller with admin or
// produce; produce alone may not review the work of an attempt it held or claimed (S-31 criterion
// 4). A request writes two events: the move and the note as a decision comment (W4-07a).

func (m *model) reviewAccept(rt *rapid.T)  { m.review(rt, true) }
func (m *model) reviewChanges(rt *rapid.T) { m.review(rt, false) }

func (m *model) review(rt *rapid.T, accept bool) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	op, call := ops.OpReviewRequestChanges, m.h.RequestChanges
	if accept {
		op, call = ops.OpReviewAccept, m.h.AcceptReview
	}
	in := ops.ReviewNote{Task: ref, Note: rapid.SampledFrom([]*string{new("check the edge case"), nil, new(" ")}).Draw(rt, "note")}
	finished := m.finishedFor(rt, i)
	code := m.expectReview(rt, c, reviewCase{in: in, i: i, accept: accept, finished: finished})
	before := m.written()
	got, err := call(context.Background(), c, in)
	if m.refusedMove(rt, op, before, code, err) {
		return
	}
	if (in.Note == nil) != (got.StatusNote == nil) || (in.Note != nil && *got.StatusNote != *in.Note) {
		rt.Fatalf("%s of %+v kept the status note %v", op, in, got.StatusNote)
	}
	if accept {
		m.accepted(rt, before, i, got, finished)
		return
	}
	m.changesRequested(rt, before, c, in, got)
}

// accepted holds an accepted review to T-18: done, completed, the finished attempt as the result.
func (m *model) accepted(rt *rapid.T, before written, i int, got domain.Task, finished *domain.Attempt) {
	if got.Status != domain.StatusDone || got.Resolution == nil || *got.Resolution != domain.ResolutionCompleted || got.ClosedAt == nil ||
		finished == nil || got.ResultAttemptID == nil || *got.ResultAttemptID != finished.ID {
		rt.Fatalf("review.accept answered %+v", got)
	}
	m.moved(rt, before, ops.OpReviewAccept, i, got)
}

// changesRequested holds a request to T-19 and its two events: the move, and the note as a decision
// comment by the reviewer (W4-07a).
func (m *model) changesRequested(rt *rapid.T, before written, c domain.Caller, in ops.ReviewNote, got domain.Task) {
	i := m.taskIndex(got.ID)
	was := m.tasks[i]
	if got.Status != domain.StatusReady || got.StatusReason == nil || *got.StatusReason != domain.ReasonChangesRequested ||
		got.CurrentAttemptID != nil || got.Ordinal != was.Ordinal || got.ResultAttemptID != nil {
		rt.Fatalf("review.request_changes answered %+v", got)
	}
	if after := m.written(); after.events != before.events+2 || after.signals != before.signals+2 || after.tasks != before.tasks {
		rt.Fatalf("review.request_changes wrote %d events and %d signals; want the move and the comment", after.events-before.events, after.signals-before.signals)
	}
	m.comments = append(m.comments, m.noteComment(rt, got, c, *in.Note))
	m.events = append(m.events, modelEvent{task: got.ID, action: ops.OpReviewRequestChanges, entity: domain.EntityTask}, modelEvent{task: got.ID, action: ops.OpCommentAdd, entity: domain.EntityComment})
	if got.Version != was.Version+1 || got.LastEventSeq != int64(len(m.events)) {
		rt.Fatalf("review.request_changes answered version %d, last_event_seq %d; want %d, %d", got.Version, got.LastEventSeq, was.Version+1, len(m.events))
	}
	m.tasks[i] = got
}

// handIn claims task n and finishes it done as c, so a task that asks for review waits in in_review;
// claimableTask does it to some of its tasks, so reviews get drawn often (the draws rarely get a
// task to in_review).
func (m *model) handIn(rt *rapid.T, c domain.Caller, n int) {
	ctx := context.Background()
	before := m.written()
	claimed, err := m.h.ClaimTask(ctx, c, ops.QueueClaim{Task: &m.tasks[n].Key})
	if err != nil || !claimed.Claimed {
		rt.Skip("the agent may not claim it")
	}
	m.moved(rt, before, ops.OpQueueClaim, n, *claimed.Task)
	m.attempts = append(m.attempts, claimed.Attempt.Attempt.ID)
	a := claimed.Attempt.Attempt
	before = m.written()
	done, err := m.h.FinishAttempt(ctx, c, ops.AttemptFinish{Attempt: a.ID.String(), Outcome: new("done"), Summary: new("it works")})
	if err != nil || done.Task.Status != domain.StatusInReview {
		rt.Fatalf("the finish of a task that asks for review: %+v %v", done, err)
	}
	m.finished(rt, before, a, n, *done.Task)
}

// finishedFor is the newest attempt of task i that finished done, or nil.
func (m *model) finishedFor(rt *rapid.T, i int) *domain.Attempt {
	if i < 0 {
		return nil
	}
	all, err := m.h.Store.TaskAttempts(context.Background(), m.tasks[i].ID)
	if err != nil {
		rt.Fatalf("attempts of %s: %v", m.tasks[i].Key, err)
	}
	for j := len(all) - 1; j >= 0; j-- {
		if o := all[j].Outcome; o != nil && *o == domain.OutcomeDone {
			return &all[j]
		}
	}
	return nil
}

// noteComment is the newest comment of the task, which must be the reviewer's note as a decision.
func (m *model) noteComment(rt *rapid.T, t domain.Task, c domain.Caller, note string) domain.Comment {
	page, err := m.h.Store.TaskComments(context.Background(), ops.CommentQuery{Task: t.ID, Limit: ops.PageMax})
	if err != nil || len(page) == 0 {
		rt.Fatalf("the comments of %s: %v %v", t.Key, page, err)
	}
	cm := page[len(page)-1]
	if cm.Kind != domain.CommentDecision || cm.Body != note || cm.Author != c.ActorID {
		rt.Fatalf("the note was kept as %+v", cm)
	}
	return cm
}

// reviewCase is a review the model expects an answer to: the call, its task's place, which operation
// and the attempt under review.
type reviewCase struct {
	in       ops.ReviewNote
	i        int
	accept   bool
	finished *domain.Attempt
}

// expectReview is the code the model expects a review to refuse with, or "" when it is accepted.
func (m *model) expectReview(rt *rapid.T, c domain.Caller, r reviewCase) domain.Code {
	admin := m.admits(rt, c, domain.CapAdmin) == ""
	switch {
	case !admin && m.admits(rt, c, domain.CapProduce) != "":
		return domain.CodeForbidden
	case r.in.Note == nil && !r.accept, r.in.Note != nil && codeOf(domain.CheckReason(r.in.Note)) != "":
		return domain.CodeValidationFailed
	case r.i < 0:
		return domain.CodeNotFound
	case m.tasks[r.i].Status != domain.StatusInReview:
		return domain.CodeInvalidTransition
	case r.finished != nil && r.finished.IsActor(c.ActorID) && !admin:
		return domain.CodeForbidden
	case r.accept && m.hasChild(m.tasks[r.i].ID, true):
		return domain.CodeOpenChildren // PC-4
	}
	return ""
}
