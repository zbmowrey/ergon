package ops

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpTaskList reads a page of tasks (04#7, 05#7).
const OpTaskList = "task.list"

// TaskList is what task.list takes once the adapter has read its arguments: the query, the parent
// (an id or a key) and the filer (a handle) it names, the position the page starts after, how many
// tasks (0 for PageDefault), QueryID, the name a cursor of the query carries, and Attention and
// FlagCodes, the attention levels and the flags to keep, any of each (none: every task; 04#7.2).
type TaskList struct {
	Query             domain.TaskQuery
	Attention         []domain.Attention
	FlagCodes         []domain.FlagCode
	Parent, CreatedBy *string
	After             *domain.Position
	Limit             int
	QueryID           string
}

// TaskPage is a page of tasks in the query's order, each with its flags at the clock (Flags[i] are
// Tasks[i]'s). More says a later page has more.
type TaskPage struct {
	Tasks   []domain.Task
	Flags   []domain.FlagSet
	More    bool
	Sort    domain.TaskSort
	QueryID string
}

// CursorAfter continues the list after t, a task of the page.
func (p TaskPage) CursorAfter(t domain.Task) string {
	return domain.EncodeCursor(p.QueryID, p.Sort.PositionOf(t))
}

// NextCursor continues the list after the page's last task, "" on the last page.
func (p TaskPage) NextCursor() string {
	if !p.More || len(p.Tasks) == 0 {
		return ""
	}
	return p.CursorAfter(p.Tasks[len(p.Tasks)-1])
}

// ListTasks reads a page of tasks that match the query, in its order, each with its key. Deleted
// tasks are left out unless an admin asks for them (DL-2).
func (c *Core) ListTasks(ctx context.Context, caller domain.Caller, in TaskList) (TaskPage, error) {
	return read(ctx, c, caller, OpTaskList, func(ctx context.Context) (TaskPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		if err == nil {
			err = c.mayListDeleted(ctx, caller, in.Query.Filter.Deleted)
		}
		if err == nil {
			err = c.resolveListRefs(ctx, &in)
		}
		if err != nil {
			return TaskPage{}, err
		}
		if in.Query.Sort.Key == "" {
			in.Query.Sort.Key = domain.SortOrder // the one order unless another is asked for (13.5)
		}
		tasks, flags, err := c.listPage(ctx, in, limit+1)
		if err != nil {
			return TaskPage{}, err
		}
		more := len(tasks) > limit
		n := min(len(tasks), limit)
		return TaskPage{Tasks: tasks[:n], Flags: flags[:n], More: more, Sort: in.Query.Sort, QueryID: in.QueryID}, nil
	})
}

// keeps reports whether a task with the flags s passes the filters on what is derived at the clock.
func (in TaskList) keeps(s domain.FlagSet) bool {
	return (len(in.Attention) == 0 || slices.Contains(in.Attention, s.Attention)) &&
		(len(in.FlagCodes) == 0 || slices.ContainsFunc(s.Flags, func(f domain.Flag) bool { return slices.Contains(in.FlagCodes, f.Code) }))
}

// listPage reads up to n tasks of the query in its order, with keys and flags. Flags and attention
// are derived at the clock (02#15), so with a filter on either it reads the store's pages in order
// and keeps the tasks that pass, until it has n or the list ends.
func (c *Core) listPage(ctx context.Context, in TaskList, n int) ([]domain.Task, []domain.FlagSet, error) {
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return nil, nil, err
	}
	step := n
	if len(in.Attention)+len(in.FlagCodes) > 0 {
		step = max(n, PageMax)
	}
	tasks, flags := make([]domain.Task, 0, n), make([]domain.FlagSet, 0, n)
	for after := in.After; ; {
		batch, sets, err := c.flaggedBatch(ctx, TaskListQuery{Query: in.Query, After: after, Limit: step}, prefix)
		if err != nil {
			return nil, nil, err
		}
		for i, t := range batch {
			if in.keeps(sets[i]) {
				tasks, flags = append(tasks, t), append(flags, sets[i])
			}
		}
		if len(tasks) >= n || len(batch) < step {
			return tasks[:min(len(tasks), n)], flags[:min(len(flags), n)], nil
		}
		after = new(in.Query.Sort.PositionOf(batch[len(batch)-1]))
	}
}

// flaggedBatch reads one store page of q, each task with its key and its flags.
func (c *Core) flaggedBatch(ctx context.Context, q TaskListQuery, prefix string) ([]domain.Task, []domain.FlagSet, error) {
	batch, err := c.ports.Tasks.ListTasks(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	for i := range batch {
		batch[i].Key = domain.TaskKey(prefix, batch[i].Number)
	}
	sets, err := c.flagsOf(ctx, batch)
	return batch, sets, err
}

// mayListDeleted refuses deleted=include or only to a caller without admin (DL-2, 04#7.2).
func (c *Core) mayListDeleted(ctx context.Context, caller domain.Caller, d domain.Deleted) error {
	if d == "" || d == domain.DeletedExclude {
		return nil
	}
	caps, err := c.Capabilities(ctx, caller)
	if err != nil {
		return err
	}
	if !slices.Contains(caps, domain.CapAdmin) {
		return &domain.RefusalError{Code: domain.CodeForbidden, Capability: domain.CapAdmin, Detail: "deleted=" + string(d) + " needs the admin capability"}
	}
	return nil
}

// resolveListRefs turns the parent's id or key and the filer's handle into ids. One that names
// nothing matches no task: the page is empty, not a refusal.
func (c *Core) resolveListRefs(ctx context.Context, in *TaskList) error {
	if in.Parent != nil {
		t, err := c.task(ctx, *in.Parent)
		if r, ok := domain.RefusalOf(err); ok && r.Code == domain.CodeNotFound {
			t.ID, err = uuid.Nil, nil
		}
		if err != nil {
			return err
		}
		in.Query.Filter.Parent = &t.ID
	}
	if in.CreatedBy != nil {
		a, err := c.ports.Actors.ActorByHandle(ctx, *in.CreatedBy)
		if errors.Is(err, ErrNotFound) {
			a.ID, err = uuid.Nil, nil
		}
		if err != nil {
			return err
		}
		in.Query.Filter.CreatedBy = &a.ID
	}
	return nil
}
