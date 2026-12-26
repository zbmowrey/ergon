package ops_test

import (
	"context"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.delete and task.restore (TS-2, O15_AC6; 02#13.7): an admin deletes a done or
// dropped task with a reason and restores it; an open task is refused with invalid_transition, and
// deleting a deleted task or restoring a live one writes nothing (DL-3). An accepted change is one
// event on the task at its next version.

func (m *model) taskDelete(rt *rapid.T)  { m.setDeleted(rt, ops.OpTaskDelete) }
func (m *model) taskRestore(rt *rapid.T) { m.setDeleted(rt, ops.OpTaskRestore) }

func (m *model) setDeleted(rt *rapid.T, op string) {
	c := setupCaller(rt)
	i, ref := m.drawTask(rt)
	in := ops.TaskDeletion{Task: ref, Reason: rapid.SampledFrom([]*string{new("filed twice"), nil, new(" ")}).Draw(rt, "reason")}
	change, do := domain.DeleteTask, m.h.DeleteTask
	if op == ops.OpTaskRestore {
		change, do = domain.RestoreTask, m.h.RestoreTask
	}
	code := m.expectSetDeleted(rt, c, op, i, in)
	var want domain.Task
	changed := false
	if code == "" {
		var refusal error
		want, changed, refusal = change(m.tasks[i], m.h.Clock.Now())
		code = codeOf(refusal)
	}
	if op == ops.OpTaskRestore && changed && want.Status.Open() && m.closedAbove(want.ParentID) {
		code = domain.CodeValidationFailed // PC-7
	}
	before := m.written()
	got, err := do(context.Background(), c, in)
	if m.refusedMove(rt, op, before, code, err) {
		return
	}
	if !changed {
		m.nothingWritten(rt, before, op+" that changes nothing")
		if got.Version != m.tasks[i].Version {
			rt.Fatalf("%s of %+v answered version %d; nothing changed, so want %d", op, in, got.Version, m.tasks[i].Version)
		}
		return
	}
	if got.Status != want.Status || (got.DeletedAt == nil) != (want.DeletedAt == nil) || (got.DeletedAt != nil && !got.DeletedAt.Equal(*want.DeletedAt)) {
		rt.Fatalf("%s of %+v answered %+v; want status %s, deleted_at %v", op, in, got, want.Status, want.DeletedAt)
	}
	counted := before // task.count leaves a deleted task out (DL-2): one fewer live task, or one more
	counted.tasks += map[string]int64{ops.OpTaskDelete: -1, ops.OpTaskRestore: 1}[op]
	m.moved(rt, counted, op, i, got)
}

// expectSetDeleted is the code a delete or a restore is refused with before the task is looked at, or "".
func (m *model) expectSetDeleted(rt *rapid.T, c domain.Caller, op string, i int, in ops.TaskDeletion) domain.Code {
	if code := m.admits(rt, c, domain.CapAdmin); code != "" {
		return code
	}
	if op == ops.OpTaskDelete && in.Reason == nil {
		return domain.CodeValidationFailed
	}
	if code := codeOf(domain.CheckReason(in.Reason)); code != "" {
		return code
	}
	if i < 0 {
		return domain.CodeNotFound
	}
	return ""
}

// live is the number of the model's tasks not deleted, which task.count counts (DL-2).
func (m *model) live() int {
	n := 0
	for _, t := range m.tasks {
		if t.DeletedAt == nil {
			n++
		}
	}
	return n
}
