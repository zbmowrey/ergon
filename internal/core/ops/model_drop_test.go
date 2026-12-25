package ops_test

import (
	"context"
	"slices"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.drop (TS-2, W2-36): every resolution and a few that are not, with the other task
// named or not, for a filed task or one that is not there. An accepted drop writes one event about
// the task at its next version and, when it makes a new link, one about the link after it.
func (m *model) drop(rt *rapid.T) {
	c := caller(rt)
	in := ops.TaskDrop{Task: "ERG-404", Drop: domain.DropInput{
		Resolution: rapid.SampledFrom([]domain.Resolution{"wont_do", "duplicate", "superseded", "obsolete", "completed", "", "later"}).Draw(rt, "resolution"),
	}}
	i := -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	if !sometimes(rt, 4, "no other task") {
		refs := []string{"ERG-404"}
		for _, t := range m.tasks[:min(3, len(m.tasks))] {
			refs = append(refs, t.Key)
		}
		in.Drop.OtherTask = new(rapid.SampledFrom(refs).Draw(rt, "other"))
	}
	in.Reason = rapid.SampledFrom([]*string{new("filed twice"), nil, new(" ")}).Draw(rt, "reason")
	in.Force = rapid.Bool().Draw(rt, "force")
	in.Cascade = rapid.Bool().Draw(rt, "cascade") && (i < 0 || !m.hasChild(m.tasks[i].ID, true)) // over open children: see task_cascade_test.go
	code := m.expectDrop(rt, c, in, i)
	before := m.written()
	got, err := m.h.DropTask(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "task.drop", err, code)
		m.nothingWritten(rt, before, "a refused task.drop")
		return
	}
	if err != nil {
		rt.Fatalf("task.drop of %+v was refused: %v", in, err)
	}
	m.dropped(rt, before, i, in, got.Task)
}

// expectDrop is the code the model expects task.drop to refuse in with, or "" when it is accepted.
func (m *model) expectDrop(rt *rapid.T, c domain.Caller, in ops.TaskDrop, i int) domain.Code {
	if code := m.admits(rt, c, domain.CapProduce); code != "" {
		return code
	}
	if code := codeOf(domain.CheckDrop(in.Drop, in.Reason)); code != "" {
		return code
	}
	if i < 0 {
		return domain.CodeNotFound
	}
	t := m.tasks[i]
	var other *domain.Task
	if in.Drop.OtherTask != nil {
		other = m.taskKeyed(*in.Drop.OtherTask)
	}
	switch {
	case !t.Status.Open():
		return domain.CodeInvalidTransition
	case m.takenFrom(c, i, in.Force):
		return domain.CodeTaskHeld
	case slices.ContainsFunc(m.tasks, func(k domain.Task) bool { return k.ParentID != nil && *k.ParentID == t.ID && k.Status.Open() }):
		return domain.CodeOpenChildren
	case in.Drop.OtherTask != nil && other == nil:
		return domain.CodeNotFound
	case other != nil && other.ID == t.ID:
		return domain.CodeValidationFailed
	}
	return ""
}

// dropLinkMade is the link an accepted drop of was must have made, as stored; nil when it names no
// other task or the model holds the link already.
func (m *model) dropLinkMade(rt *rapid.T, was domain.Task, in ops.TaskDrop) *domain.Link {
	if in.Drop.OtherTask == nil {
		return nil
	}
	l, _ := domain.DropLink(in.Drop.Resolution, was.ID, m.taskKeyed(*in.Drop.OtherTask).ID)
	if slices.ContainsFunc(m.links, func(k domain.Link) bool { return k.From == l.From && k.To == l.To && k.Kind == l.Kind }) {
		return nil
	}
	stored, err := m.h.Store.FindLink(context.Background(), l.From, l.To, l.Kind)
	if err != nil {
		rt.Fatalf("task.drop as %s made no link: %v", in.Drop.Resolution, err)
	}
	return &stored
}

// dropped holds an accepted task.drop to its events and its answer, and the model takes the task as
// answered and the link as stored.
func (m *model) dropped(rt *rapid.T, before written, i int, in ops.TaskDrop, got domain.Task) {
	was, events := m.tasks[i], []modelEvent{{task: m.tasks[i].ID, action: ops.OpTaskDrop, entity: domain.EntityTask}}
	link := m.dropLinkMade(rt, was, in)
	if link != nil {
		events = append(events, modelEvent{task: was.ID, action: ops.OpTaskDrop, entity: domain.EntityLink})
	}
	events = append(events, m.withdrawnOnClose(rt, ops.OpTaskDrop, i)...)
	after, n := m.written(), int64(len(events))
	if after.events != before.events+n || after.signals != before.signals+n || after.tasks != before.tasks {
		rt.Fatalf("task.drop wrote %d events and %d signals; want %d of each", after.events-before.events, after.signals-before.signals, n)
	}
	if got.Status != domain.StatusDropped || got.Resolution == nil || *got.Resolution != in.Drop.Resolution || got.ClosedAt == nil ||
		got.Version != was.Version+1 || got.LastEventSeq != after.events || got.StatusNote == nil || *got.StatusNote != *in.Reason {
		rt.Fatalf("task.drop of %+v answered %+v", in, got)
	}
	m.tasks[i] = got
	m.events = append(m.events, events...)
	if link != nil {
		m.links = append(m.links, *link)
	}
}
