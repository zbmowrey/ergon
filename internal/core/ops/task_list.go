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
// tasks (0 for PageDefault), and QueryID, the name a cursor of the query carries.
type TaskList struct {
	Query             domain.TaskQuery
	Parent, CreatedBy *string
	After             *domain.Position
	Limit             int
	QueryID           string
}

// TaskPage is a page of tasks in the query's order. More says a later page has more.
type TaskPage struct {
	Tasks   []domain.Task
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
		tasks, err := c.ports.Tasks.ListTasks(ctx, TaskListQuery{Query: in.Query, After: in.After, Limit: limit + 1})
		prefix, perr := c.keyPrefix(ctx)
		if err = errors.Join(err, perr); err != nil {
			return TaskPage{}, err
		}
		more := len(tasks) > limit
		tasks = tasks[:min(len(tasks), limit)]
		for i := range tasks {
			tasks[i].Key = domain.TaskKey(prefix, tasks[i].Number)
		}
		return TaskPage{Tasks: tasks, More: more, Sort: in.Query.Sort, QueryID: in.QueryID}, nil
	})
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
