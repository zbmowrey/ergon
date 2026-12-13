package ops_test

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// update sends task.update for a filed task, or one that is not there: good fields and bad, the
// owner's words set, changed or cleared, by an agent or the owner, with or without the version
// read. An accepted change writes one event and moves the version by one; no change writes nothing.
func (m *model) update(rt *rapid.T) {
	c := caller(rt)
	if sometimes(rt, 5, "as the owner") {
		c.ActorID = domain.OwnerActorID()
	}
	in, i := m.updateInput(rt)
	want := m.expectUpdate(c, in, i)
	before := m.written()
	got, err := m.h.UpdateTask(context.Background(), c, in)
	switch {
	case want != "":
		refusedWith(rt, "task.update", err, want)
		m.nothingWritten(rt, before, "a refused task.update")
	case err != nil:
		rt.Fatalf("task.update of %+v was refused: %v", in, err)
	case len(got.Changed) == 0:
		m.nothingWritten(rt, before, "a task.update that changed nothing")
	default:
		m.updated(rt, before, i, got)
	}
}

// updateInput draws the call and the place in m.tasks of the task it names (-1: none).
func (m *model) updateInput(rt *rapid.T) (ops.TaskUpdate, int) {
	in, i := ops.TaskUpdate{Task: "ERG-404", Fields: domain.Input{}}, -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	for _, f := range [][2]string{{"title", "a b"}, {"priority", "low high nope"}, {"owner_words", "words other"}, {"status", "done"}, {"no_such_field", "x"}} {
		if sometimes(rt, 3, "with "+f[0]) {
			in.Fields[f[0]] = rapid.SampledFrom(strings.Fields(f[1])).Draw(rt, f[0])
		}
	}
	if sometimes(rt, 6, "clearing owner_words") {
		in.Fields["owner_words"] = nil
	}
	if sometimes(rt, 8, "without the version") {
		return in, i
	}
	v := int64(1)
	if i >= 0 {
		v = m.tasks[i].Version - rapid.Int64Range(0, 1).Draw(rt, "versions behind")
	}
	in.ExpectedVersion = &v
	return in, i
}

// expectUpdate is the refusal the call must get, in the pipeline's order, or "" for none.
func (m *model) expectUpdate(c domain.Caller, in ops.TaskUpdate, i int) domain.Code {
	if c.ActorID == uuid.Nil {
		return domain.CodeForbidden
	}
	if r, ok := domain.RefusalOf(domain.CheckInput(in.Fields, domain.WriterProducer)); ok {
		return r.Code
	}
	if r, ok := domain.RefusalOf(domain.RequireVersion(in.ExpectedVersion)); ok {
		return r.Code
	}
	if i < 0 {
		return domain.CodeNotFound
	}
	t := m.tasks[i]
	if r, ok := domain.RefusalOf(domain.CheckVersion(t.Version, in.ExpectedVersion)); ok {
		return r.Code
	}
	if r, ok := domain.RefusalOf(domain.CheckOwnerWords(&t, in.Fields, c.ActorID == domain.OwnerActorID())); ok {
		return r.Code
	}
	return ""
}

// updated holds an accepted change to one event and the next version, and the model takes it.
func (m *model) updated(rt *rapid.T, before written, i int, got ops.TaskUpdated) {
	after := m.written()
	if after.events != before.events+1 || after.signals != before.signals+1 || after.tasks != before.tasks {
		rt.Fatalf("task.update wrote %d events, %d signals and %d tasks for one change; want one event and one signal",
			after.events-before.events, after.signals-before.signals, after.tasks-before.tasks)
	}
	was := m.tasks[i]
	if changed := domain.Changed(&was, &got.Task); got.Task.Version != was.Version+1 || got.Task.LastEventSeq != after.events || !slices.Equal(changed, got.Changed) {
		rt.Fatalf("task.update answered version %d, last_event_seq %d, changed %v; want %d, %d, %v",
			got.Task.Version, got.Task.LastEventSeq, got.Changed, was.Version+1, after.events, changed)
	}
	m.tasks[i] = got.Task
	m.events = append(m.events, modelEvent{task: was.ID, action: ops.OpTaskUpdate, entity: domain.EntityTask})
}
