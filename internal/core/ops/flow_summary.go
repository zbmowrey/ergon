package ops

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpFlowSummary counts the open tasks and works the flow numbers (07#10).
const OpFlowSummary = "flow.summary"

// FlowAttentionMax is how many attention rows flow.summary gives unless fewer are asked for
// (07#10; MCP's default is its own, 05#9).
const FlowAttentionMax = 50

// FlowQuery is what flow.summary takes: the List's filters and how many attention rows (0 for
// FlowAttentionMax).
type FlowQuery struct {
	Filter    domain.TaskFilter
	Attention int
}

// FlowRow is a task that needs attention, with its flags.
type FlowRow struct {
	Task  domain.Task
	Flags domain.FlagSet
}

// FlowSummary is flow.summary's answer (07#10): over the open tasks matching the filter, the
// count per status, per lane and status, per status group and per flag code, the slow and stuck
// counts, those waiting on the owner and the tasks that need attention, stuck first, then the
// longest in their status. Aging is the slow and stuck thresholds in use (AG-4).
type FlowSummary struct {
	ByStatus       map[domain.Status]int
	ByLane         map[string]map[domain.Status]int
	ByGroup        map[domain.StatusGroup]int
	ByFlag         map[domain.FlagCode]int
	Slow, Stuck    int
	WaitingOnOwner int
	Attention      []FlowRow
	Aging          map[domain.Status]domain.Aging
}

// SummarizeFlow is flow.summary.
func (c *Core) SummarizeFlow(ctx context.Context, caller domain.Caller, in FlowQuery) (FlowSummary, error) {
	return read(ctx, c, caller, OpFlowSummary, func(ctx context.Context) (FlowSummary, error) {
		if in.Attention < 0 || in.Attention > FlowAttentionMax {
			return FlowSummary{}, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "attention is 0 to 50 rows"}
		}
		if err := c.mayListDeleted(ctx, caller, in.Filter.Deleted); err != nil {
			return FlowSummary{}, err
		}
		in.Filter.IncludeClosed = false
		open, sets, err := c.allTasks(ctx, in.Filter)
		if err != nil {
			return FlowSummary{}, err
		}
		return c.countFlow(ctx, open, sets, cmp.Or(in.Attention, FlowAttentionMax))
	})
}

// allTasks reads every task of the filter, in the one order, with its key and flags.
func (c *Core) allTasks(ctx context.Context, f domain.TaskFilter) ([]domain.Task, []domain.FlagSet, error) {
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return nil, nil, err
	}
	q := domain.TaskQuery{Filter: f, Sort: domain.TaskSort{Key: domain.SortOrder}}
	var tasks []domain.Task
	var sets []domain.FlagSet
	for after := (*domain.Position)(nil); ; {
		batch, bs, err := c.flaggedBatch(ctx, TaskListQuery{Query: q, After: after, Limit: PageMax}, prefix)
		if err != nil {
			return nil, nil, err
		}
		tasks, sets = append(tasks, batch...), append(sets, bs...)
		if len(batch) < PageMax {
			return tasks, sets, nil
		}
		after = new(q.Sort.PositionOf(batch[len(batch)-1]))
	}
}

// countFlow counts the open tasks and picks the n that need attention most.
func (c *Core) countFlow(ctx context.Context, tasks []domain.Task, sets []domain.FlagSet, n int) (FlowSummary, error) {
	s := FlowSummary{
		ByStatus: map[domain.Status]int{}, ByLane: map[string]map[domain.Status]int{},
		ByGroup: map[domain.StatusGroup]int{}, ByFlag: map[domain.FlagCode]int{},
	}
	waiting, err := c.withOpenQuestions(ctx, tasks)
	if err != nil {
		return s, err
	}
	for i, t := range tasks {
		s.ByStatus[t.Status]++
		lane := ""
		if t.Lane != nil {
			lane = *t.Lane
		}
		if s.ByLane[lane] == nil {
			s.ByLane[lane] = map[domain.Status]int{}
		}
		s.ByLane[lane][t.Status]++
		s.ByGroup[groupOf(t.Status)]++
		for _, f := range sets[i].Flags {
			s.ByFlag[f.Code]++
		}
		s.Stuck += b2i(sets[i].Attention == domain.AttentionStuck)
		s.Slow += b2i(sets[i].Attention == domain.AttentionSlow)
		if t.Status == domain.StatusNeedsOwner || t.Status == domain.StatusInReview || waiting[t.ID] {
			s.WaitingOnOwner++
		}
		if sets[i].Attention != domain.AttentionNone {
			s.Attention = append(s.Attention, FlowRow{Task: t, Flags: sets[i]})
		}
	}
	slices.SortStableFunc(s.Attention, func(a, b FlowRow) int {
		stuck := func(r FlowRow) int { return b2i(r.Flags.Attention == domain.AttentionStuck) }
		return cmp.Or(cmp.Compare(stuck(b), stuck(a)), a.Task.StatusChangedAt.Compare(b.Task.StatusChangedAt))
	})
	s.Attention = s.Attention[:min(len(s.Attention), n)]
	th, err := c.flagThresholds(ctx)
	s.Aging = th.Aging
	return s, err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// groupOf is the group an open status is in (02#5): waiting when no other holds it.
func groupOf(s domain.Status) domain.StatusGroup {
	for _, g := range []domain.StatusGroup{domain.GroupBacklog, domain.GroupQueued, domain.GroupActive} {
		if ss, _ := domain.StatusesOf(g); slices.Contains(ss, s) {
			return g
		}
	}
	return domain.GroupWaiting
}

// withOpenQuestions are the tasks with a question open (waiting_on_owner, 02#15).
func (c *Core) withOpenQuestions(ctx context.Context, tasks []domain.Task) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(tasks) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	q := QuestionQuery{Filter: domain.QuestionFilter{States: []domain.QuestionState{domain.QuestionOpen}, Tasks: ids}, Limit: PageMax}
	for {
		page, err := c.ports.Questions.ListQuestions(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, k := range page {
			out[k.TaskID] = true
		}
		if len(page) < PageMax {
			return out, nil
		}
		q.After = page[len(page)-1].Number
	}
}
