package ops_test

import (
	"context"
	"reflect"
	"slices"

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
	attention := rapid.SampledFrom([][]domain.Attention{nil, nil, {domain.AttentionStuck}, {domain.AttentionSlow}, {domain.AttentionSlow, domain.AttentionStuck}}).Draw(rt, "attention")
	before := m.written()
	page, err := m.h.ListTasks(context.Background(), c, ops.TaskList{Query: q, After: after, Limit: limit, Attention: attention})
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
	want, flags := m.withAttention(rt, domain.ListTasks(m.tasks, q, after, len(m.tasks)), attention)
	if err != nil || page.More != (len(want) > limit) || !reflect.DeepEqual(page.Tasks, want[:min(limit, len(want))]) {
		rt.Fatalf("task.list %+v after %+v, limit %d, answered %+v (error %v); the model lists %+v", q, after, limit, page, err, want)
	}
	if !reflect.DeepEqual(page.Flags, flags[:min(limit, len(flags))]) {
		rt.Fatalf("task.list with attention %v answered the flags %+v; task.get reads %+v", attention, page.Flags, flags)
	}
}

// withAttention keeps the tasks whose attention, as task.get reads it at the clock, is one of
// attention (all of them when it is empty), each with those flags (02#15, W6-01).
func (m *model) withAttention(rt *rapid.T, tasks []domain.Task, attention []domain.Attention) ([]domain.Task, []domain.FlagSet) {
	keep, flags := []domain.Task{}, []domain.FlagSet{}
	for _, t := range tasks {
		got, err := m.h.GetTaskWith(context.Background(), domain.Caller{ActorID: actorA, Surface: domain.SurfaceAPI, RequestID: "r"}, t.ID.String(), nil)
		if err != nil {
			rt.Fatalf("task.get %s: %v", t.Key, err)
		}
		if len(attention) == 0 || slices.Contains(attention, got.Flags.Attention) {
			keep, flags = append(keep, t), append(flags, got.Flags)
		}
	}
	return keep, flags
}
