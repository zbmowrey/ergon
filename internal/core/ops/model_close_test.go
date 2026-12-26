package ops_test

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.close and task.reopen (TS-2, W2-24): an open task closes to done with resolution
// completed (T-23); a done or dropped one reopens to inbox, or to ready when asked and the ready rule
// holds (T-24). An accepted move is one event on the task at its next version.

func (m *model) close(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskClose{Task: ref, Reason: rapid.SampledFrom([]*string{new("done outside Ergon"), nil, new(" ")}).Draw(rt, "reason"), Force: rapid.Bool().Draw(rt, "force")}
	code := m.expectClose(rt, c, in, i)
	before := m.written()
	got, err := m.h.CloseTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskClose, before, code, err) {
		return
	}
	if got.Status != domain.StatusDone || got.Resolution == nil || *got.Resolution != domain.ResolutionCompleted ||
		got.ClosedAt == nil || got.ResultAttemptID != nil || got.StatusNote == nil || *got.StatusNote != *in.Reason {
		rt.Fatalf("task.close of %+v answered %+v", in, got)
	}
	withdrawn := m.withdrawnOnClose(rt, ops.OpTaskClose, i)
	own := got // the task's event comes first, at its next version; the question events follow it (Q-7)
	own.LastEventSeq -= int64(len(withdrawn))
	m.moved(rt, written{events: before.events + int64(len(withdrawn)), tasks: before.tasks, signals: before.signals + int64(len(withdrawn))}, ops.OpTaskClose, i, own)
	m.events = append(m.events, withdrawn...)
	m.tasks[i] = got
	if got.LastEventSeq != int64(len(m.events)) {
		rt.Fatalf("task.close answered last_event_seq %d; want %d", got.LastEventSeq, len(m.events))
	}
}

// expectClose is the code the model expects task.close to refuse with, or "" when it is accepted.
func (m *model) expectClose(rt *rapid.T, c domain.Caller, in ops.TaskClose, i int) domain.Code {
	switch {
	case m.admits(rt, c, domain.CapProduce) != "":
		return domain.CodeForbidden
	case in.Reason == nil:
		return domain.CodeValidationFailed
	case codeOf(domain.CheckReason(in.Reason)) != "":
		return codeOf(domain.CheckReason(in.Reason))
	case i < 0:
		return domain.CodeNotFound
	case !m.tasks[i].Status.Open() || m.tasks[i].Status == domain.StatusInReview:
		return domain.CodeInvalidTransition
	case m.takenFrom(c, i, in.Force):
		return domain.CodeTaskHeld
	case m.hasChild(m.tasks[i].ID, true):
		return domain.CodeOpenChildren
	}
	return ""
}

func (m *model) reopen(rt *rapid.T) {
	c := caller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskReopen{Task: ref, Ready: sometimes(rt, 2, "ready"), Reason: rapid.SampledFrom([]*string{nil, new("more to do"), new("")}).Draw(rt, "reason")}
	code := m.admits(rt, c, domain.CapProduce)
	switch {
	case code != "":
	case codeOf(domain.CheckReason(in.Reason)) != "":
		code = codeOf(domain.CheckReason(in.Reason))
	default:
		code = m.expectReopen(i)
	}
	before := m.written()
	got, err := m.h.ReopenTask(context.Background(), c, in)
	if m.refusedMove(rt, ops.OpTaskReopen, before, code, err) {
		return
	}
	want := domain.StatusInbox
	if t := m.tasks[i]; in.Ready && !domain.ApprovalPending(&t) && len(domain.ReadyMissing(&t, m.readyFacts(t))) == 0 {
		want = domain.StatusReady
	}
	if got.Status != want || got.Resolution != nil || got.ClosedAt != nil || got.ResultAttemptID != nil ||
		got.StatusReason == nil || *got.StatusReason != domain.ReasonReopened {
		rt.Fatalf("task.reopen of %+v answered %+v; want status %s", in, got, want)
	}
	m.moved(rt, before, ops.OpTaskReopen, i, got)
}

func (m *model) expectReopen(i int) domain.Code {
	switch {
	case i < 0:
		return domain.CodeNotFound
	case m.tasks[i].Status.Open():
		return domain.CodeInvalidTransition
	case m.closedAbove(m.tasks[i].ParentID):
		return domain.CodeValidationFailed // PC-7
	}
	return ""
}

// drawTask is a filed task, by its index and key, or now and then one that is not there (-1).
func (m *model) drawTask(rt *rapid.T) (int, string) {
	if len(m.tasks) == 0 || sometimes(rt, 8, "an unknown task") {
		return -1, "ERG-404"
	}
	i := rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
	return i, m.tasks[i].Key
}

// hasChild says whether a task has a child, or only an open one; a deleted one is not open work (DL-2).
func (m *model) hasChild(parent uuid.UUID, open bool) bool {
	return slices.ContainsFunc(m.tasks, func(k domain.Task) bool {
		return k.ParentID != nil && *k.ParentID == parent && (!open || k.Status.Open() && k.DeletedAt == nil)
	})
}

func (m *model) readyFacts(t domain.Task) domain.ReadyFacts {
	f := domain.ReadyFacts{HasChildren: m.hasChild(t.ID, false), OpenBlockingQuestions: m.openBlocking(t.ID)}
	if t.Lane != nil {
		l, ok := m.lanes[*t.Lane]
		f.LaneArchived = ok && l.ArchivedAt != nil
	}
	return f
}

// refusedMove holds a refusal the model expected (code) and reports whether there was one.
func (m *model) refusedMove(rt *rapid.T, op string, before written, code domain.Code, err error) bool {
	if code != "" {
		refusedWith(rt, op, err, code)
		m.nothingWritten(rt, before, "a refused "+op)
		return true
	}
	if err != nil {
		rt.Fatalf("%s was refused: %v", op, err)
	}
	return false
}

// moved holds an accepted move to one event at the task's next version and takes the answer.
func (m *model) moved(rt *rapid.T, before written, op string, i int, got domain.Task) {
	m.oneEvent(rt, before, op, domain.EntityTask)
	m.events[len(m.events)-1].task = got.ID
	if was := m.tasks[i]; got.Version != was.Version+1 || got.LastEventSeq != int64(len(m.events)) {
		rt.Fatalf("%s answered version %d, last_event_seq %d; want %d, %d", op, got.Version, got.LastEventSeq, was.Version+1, len(m.events))
	}
	m.tasks[i] = got
}
