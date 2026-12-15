package ops_test

import (
	"cmp"
	"context"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's flow.summary (TS-2, W6-04): its counts are the model's open tasks under the filter,
// its slow and stuck counts and attention rows agree with task.get's flags, and it writes nothing.
func (m *model) flowSummary(rt *rapid.T) {
	c := caller(rt)
	var f domain.TaskFilter
	if rapid.Bool().Draw(rt, "by priority") {
		f.Priorities = []domain.Priority{rapid.SampledFrom([]domain.Priority{"urgent", "high", "normal", "low"}).Draw(rt, "priority")}
	}
	n := rapid.SampledFrom([]int{0, 1, 3, ops.FlowAttentionMax, ops.FlowAttentionMax + 1, -1}).Draw(rt, "attention")
	days := rapid.SampledFrom([]int{0, 0, 7, ops.FlowPeriodMax + 1}).Draw(rt, "days")
	before := m.written()
	got, err := m.h.SummarizeFlow(context.Background(), c, ops.FlowQuery{Filter: f, Attention: n, Days: days})
	m.nothingWritten(rt, before, "flow.summary")
	switch {
	case c.ActorID == uuid.Nil:
		refusedWith(rt, "flow.summary", err, domain.CodeForbidden)
		return
	case n < 0 || n > ops.FlowAttentionMax || days > ops.FlowPeriodMax:
		refusedWith(rt, "flow.summary", err, domain.CodeValidationFailed)
		return
	case err != nil:
		rt.Fatalf("flow.summary: %v", err)
	}
	open, flags := m.withAttention(rt, domain.ListTasks(m.tasks, domain.TaskQuery{Filter: f}, nil, len(m.tasks)), nil)
	byStatus, slow, stuck := map[domain.Status]int{}, 0, 0
	for i, t := range open {
		byStatus[t.Status]++
		slow += b2i(flags[i].Attention == domain.AttentionSlow)
		stuck += b2i(flags[i].Attention == domain.AttentionStuck)
	}
	if !sameCounts(got.ByStatus, byStatus) || got.Slow != slow || got.Stuck != stuck {
		rt.Fatalf("flow.summary %+v counted %v, slow %d, stuck %d; the model has %v, %d, %d", f, got.ByStatus, got.Slow, got.Stuck, byStatus, slow, stuck)
	}
	if (days > 0) != (got.Period != nil) {
		rt.Fatalf("flow.summary over %d days gave the period %+v", days, got.Period)
	}
	if want := min(slow+stuck, cmp.Or(n, ops.FlowAttentionMax)); len(got.Attention) != want {
		rt.Fatalf("flow.summary gave %d attention rows; want %d", len(got.Attention), want)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func sameCounts(a, b map[domain.Status]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
