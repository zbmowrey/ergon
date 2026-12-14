package ops_test

import (
	"context"
	"slices"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.tag and task.untag (TS-2, W2-27): refusals as expected; names that differ only
// in case or the spaces around them are one tag; a change is one event on the task and the
// version up by one; a call that changes nothing writes nothing.

func (m *model) tag(rt *rapid.T)   { m.retag(rt, ops.OpTaskTag) }
func (m *model) untag(rt *rapid.T) { m.retag(rt, ops.OpTaskUntag) }

func (m *model) retag(rt *rapid.T, op string) {
	c := caller(rt)
	refs := []string{"ERG-404"}
	for _, t := range m.tasks {
		refs = append(refs, t.Key)
	}
	in := ops.TaskTagInput{
		Task:  rapid.SampledFrom(refs).Draw(rt, "task"),
		Names: rapid.SliceOfN(rapid.SampledFrom([]string{"bug", " Bug", "ci ", "ui", "not ok"}), 0, 3).Draw(rt, "names"),
	}
	add := op == ops.OpTaskTag
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckTagNames(in.Names))
	}
	t := m.taskKeyed(in.Task)
	if code == "" && t == nil {
		code = domain.CodeNotFound
	}
	retag := m.h.TagTask
	if !add {
		retag = m.h.UntagTask
	}
	before := m.written()
	got, err := retag(context.Background(), c, in)
	switch {
	case code != "":
		refusedWith(rt, op, err, code)
		m.nothingWritten(rt, before, "a refused "+op)
		return
	case err != nil || !slices.Equal(got.Tags, domain.TagTask(t.Tags, in.Names, add)):
		rt.Fatalf("%s %v on %v answered %v (error %v)", op, in.Names, t.Tags, got.Tags, err)
	case slices.Equal(got.Tags, t.Tags):
		m.nothingWritten(rt, before, "a "+op+" that changes nothing")
		return
	}
	m.oneEvent(rt, before, op, domain.EntityTask)
	m.events[len(m.events)-1].task = t.ID
	if got.Version != t.Version+1 || got.LastEventSeq != int64(len(m.events)) {
		rt.Fatalf("%s answered version %d, last_event_seq %d; want %d, %d", op, got.Version, got.LastEventSeq, t.Version+1, len(m.events))
	}
	*t = got
	for _, name := range got.Tags {
		if _, ok := m.tags[name]; !ok {
			m.tags[name] = domain.Tag{Name: name}
		}
	}
}
