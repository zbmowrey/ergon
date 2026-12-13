package ops_test

import (
	"context"
	"reflect"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's task.list (TS-2, W2-23): the domain's rule over the tasks the model filed.

func (m *model) taskList(rt *rapid.T) {
	c := caller(rt)
	q := domain.TaskQuery{Sort: domain.TaskSort{
		Key:  rapid.SampledFrom([]domain.SortKey{"order", "created_at", "updated_at", "status_changed_at", "due_at", "number"}).Draw(rt, "sort"),
		Desc: rapid.Bool().Draw(rt, "desc"),
	}}
	q.Filter.IncludeClosed = rapid.Bool().Draw(rt, "closed")
	if rapid.Bool().Draw(rt, "by priority") {
		q.Filter.Priorities = []domain.Priority{rapid.SampledFrom([]domain.Priority{"urgent", "high", "normal", "low"}).Draw(rt, "priority")}
	}
	if rapid.Bool().Draw(rt, "by tag") {
		q.Filter.Tags = []string{rapid.SampledFrom([]string{"bug", "c", "Bug"}).Draw(rt, "tag")}
	}
	var after *domain.Position
	if len(m.tasks) > 0 && rapid.Bool().Draw(rt, "after") {
		after = new(q.Sort.PositionOf(m.tasks[rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "from")]))
	}
	limit := rapid.SampledFrom([]int{0, 1, 2, 3, ops.PageMax, ops.PageMax + 1, -1}).Draw(rt, "limit")
	before := m.written()
	page, err := m.h.ListTasks(context.Background(), c, ops.TaskList{Query: q, After: after, Limit: limit})
	m.nothingWritten(rt, before, "task.list")
	switch {
	case c.ActorID == uuid.Nil:
		refusedWith(rt, "task.list", err, domain.CodeForbidden)
		return
	case limit < 0 || limit > ops.PageMax:
		refusedWith(rt, "task.list", err, domain.CodeValidationFailed)
		return
	case limit == 0:
		limit = ops.PageDefault
	}
	want := domain.ListTasks(m.tasks, q, after, len(m.tasks))
	if err != nil || page.More != (len(want) > limit) || !reflect.DeepEqual(page.Tasks, want[:min(limit, len(want))]) {
		rt.Fatalf("task.list %+v after %+v, limit %d, answered %+v (error %v); the model lists %+v", q, after, limit, page, err, want)
	}
}
