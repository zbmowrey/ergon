package ops_test

import (
	"context"
	"slices"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.move (TS-2, W2-28): before or after a filed task, itself or one that is not
// there, or the top or bottom of a band, with or without the version read. An accepted move
// writes one event at the next version, or none when the task sits there already; either way the
// task ends where the move said and no two tasks of a band share an ordinal.
func (m *model) move(rt *rapid.T) {
	c := caller(rt)
	in, i := m.moveInput(rt)
	code := m.expectMove(rt, c, in, i)
	before := m.written()
	got, err := m.h.MoveTask(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "task.move", err, code)
		m.nothingWritten(rt, before, "a refused task.move")
		return
	}
	if err != nil {
		rt.Fatalf("task.move of %+v was refused: %v", in, err)
	}
	was := m.tasks[i]
	m.tasks[i] = got
	if !m.placed(got, in.Move) {
		rt.Fatalf("task.move %+v left the task at %s %q", in.Move, got.Priority, got.Ordinal)
	}
	if got.Priority == was.Priority && got.Ordinal == was.Ordinal {
		m.nothingWritten(rt, before, "a task.move to where the task sits")
		return
	}
	after := m.written()
	if after.events != before.events+1 || after.signals != before.signals+1 || got.Version != was.Version+1 || got.LastEventSeq != after.events {
		rt.Fatalf("task.move wrote %d events, answered version %d; want one event and version %d", after.events-before.events, got.Version, was.Version+1)
	}
	m.events = append(m.events, modelEvent{task: was.ID, action: ops.OpTaskMove, entity: domain.EntityTask})
}

// moveInput draws the call and the place in m.tasks of the task it moves (-1: none).
func (m *model) moveInput(rt *rapid.T) (ops.TaskMove, int) {
	in, i := ops.TaskMove{Task: "ERG-404", Reason: new("reorder")}, -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	refs := []string{"ERG-404"}
	for _, t := range m.tasks {
		refs = append(refs, t.Key)
	}
	band := rapid.SampledFrom([]domain.Priority{"urgent", "high", "normal", "low", "soon"}).Draw(rt, "band")
	switch rapid.IntRange(0, 4).Draw(rt, "where") {
	case 0:
		in.Move.Before = new(rapid.SampledFrom(refs).Draw(rt, "before"))
	case 1:
		in.Move.After = new(rapid.SampledFrom(refs).Draw(rt, "after"))
	case 2:
		in.Move.Top = &band
	case 3:
		in.Move.Bottom = &band
	}
	if !sometimes(rt, 8, "without the version") {
		v := int64(1)
		if i >= 0 {
			v = m.tasks[i].Version - rapid.Int64Range(0, 1).Draw(rt, "versions behind")
		}
		in.ExpectedVersion = &v
	}
	return in, i
}

// expectMove is the code the model expects task.move to refuse in with, or "" when it is accepted.
func (m *model) expectMove(rt *rapid.T, c domain.Caller, in ops.TaskMove, i int) domain.Code {
	if code := m.admits(rt, c, domain.CapProduce); code != "" {
		return code
	}
	if code := codeOf(domain.CheckMove(in.Move)); code != "" {
		return code
	}
	if code := codeOf(domain.RequireVersion(in.ExpectedVersion)); code != "" {
		return code
	}
	if i < 0 {
		return domain.CodeNotFound
	}
	if code := codeOf(domain.CheckVersion(m.tasks[i].Version, in.ExpectedVersion)); code != "" {
		return code
	}
	ref := in.Move.Before
	if in.Move.After != nil {
		ref = in.Move.After
	}
	switch {
	case ref == nil:
		return ""
	case m.taskKeyed(*ref) == nil:
		return domain.CodeNotFound
	case m.taskKeyed(*ref).ID == m.tasks[i].ID:
		return domain.CodeValidationFailed
	}
	return ""
}

// placed says whether t sits where mv put it in the model's order (OR-2), and the band it is in
// has no ordinal twice.
func (m *model) placed(t domain.Task, mv domain.MoveInput) bool {
	var band []domain.Task
	for _, k := range m.tasks {
		if k.Priority == t.Priority {
			band = append(band, k)
		}
	}
	slices.SortFunc(band, func(a, b domain.Task) int { return compareOrdinals(a.Ordinal, b.Ordinal) })
	at := slices.IndexFunc(band, func(k domain.Task) bool { return k.ID == t.ID })
	for j := 1; j < len(band); j++ {
		if band[j].Ordinal == band[j-1].Ordinal {
			return false
		}
	}
	switch {
	case mv.Top != nil:
		return t.Priority == *mv.Top && at == 0
	case mv.Bottom != nil:
		return t.Priority == *mv.Bottom && at == len(band)-1
	case mv.Before != nil:
		return at+1 < len(band) && band[at+1].Key == m.taskKeyed(*mv.Before).Key
	}
	return at > 0 && band[at-1].Key == m.taskKeyed(*mv.After).Key
}

func compareOrdinals(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
