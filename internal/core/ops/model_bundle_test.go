package ops_test

import (
	"context"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.bundle (TS-2, W3-04): a task the model filed or one it did not, with a budget in
// range or out of it. It writes nothing; a budget out of range is refused naming max_bytes before
// the task is read; the bundle holds the task as the model knows it, its comments and its links.
func (m *model) bundle(rt *rapid.T) {
	c := caller(rt)
	ref, want := m.ref(rt)
	asked := rapid.SampledFrom([]int{0, 0, ops.BundleBudgetMin, ops.BundleBudgetMin - 1, ops.BundleBudgetMCPMax + 1}).Draw(rt, "max_bytes")
	most := map[domain.Surface]int{domain.SurfaceAPI: ops.BundleBudgetAPIMax, domain.SurfaceMCP: ops.BundleBudgetMCPMax}[c.Surface]
	before := m.written()
	got, err := m.h.ReadBundle(context.Background(), c, ops.TaskBundle{Task: ref, MaxBytes: asked})
	m.nothingWritten(rt, before, ops.OpTaskBundle)
	code := m.admits(rt, c, domain.CapRead)
	switch {
	case code != "":
		refusedWith(rt, ops.OpTaskBundle, err, code)
	case asked != 0 && (asked < ops.BundleBudgetMin || asked > most):
		refusedWith(rt, ops.OpTaskBundle, err, domain.CodeValidationFailed)
	case want == nil:
		refusedWith(rt, ops.OpTaskBundle+" "+ref, err, domain.CodeNotFound)
	default:
		b := got.Bundle
		if err != nil || !reflect.DeepEqual(b.Task, *want) || len(b.Comments) != m.commentsOn(want) || len(b.Dependencies)+len(b.Links) != m.linksOf(want.ID) {
			rt.Fatalf("task.bundle %s answered %+v (error %v); want the task %+v, %d comments and %d links", ref, b, err, *want, m.commentsOn(want), m.linksOf(want.ID))
		}
	}
}

func (m *model) commentsOn(t *domain.Task) int {
	n := 0
	for _, c := range m.comments {
		if c.TaskID == t.ID {
			n++
		}
	}
	return n
}
