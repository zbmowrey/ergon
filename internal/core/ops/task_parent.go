package ops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Split (P-15, 02#13.6): a child names its parent in parent_id; the parent's children and their
// counts are derived on read (PC-5); a new child may copy groups of its parent's fields once
// (PC-6); a chain of parents never loops and is at most domain.ParentDepthMax parents deep (PC-1).

// fieldParentID is the parent's field and the one its refusals name.
const fieldParentID = "parent_id"

// fieldExternalRef is the one task field with a unique key, which its row lock must cover.
const fieldExternalRef = "external_ref"

// parentOf reads the task a write names as parent of child, under the graph lock. One that is not there is
// refused naming parent_id; one with an open attempt cannot be given a child (PC-3, task_held), and
// a closed or deleted one takes no open child (PC-7).
func (c *Core) parentOf(ctx context.Context, id uuid.UUID, child domain.Status) (domain.Task, error) {
	p, err := c.ports.Tasks.ParentTask(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return p, parentProblem(domain.FieldNoSuchRow, "names no task")
	}
	if err != nil {
		return p, err
	}
	if p.CurrentAttemptID != nil {
		return p, &domain.RefusalError{Code: domain.CodeTaskHeld, Detail: "the parent has an open attempt and cannot be given a child; release it first (PC-3)"}
	}
	return p, c.takes(ctx, p, child)
}

// takes is PC-7 (decision ERG-2433): no open task is put under a closed or deleted parent, where
// nobody would look for it. p is read under the graph lock, so a close or drop of it at the same moment
// comes wholly before (and is seen here) or after (and sees the child).
func (c *Core) takes(ctx context.Context, p domain.Task, child domain.Status) error {
	state, way := string(p.Status), "reopen"
	switch {
	case !child.Open() || (p.Status.Open() && p.DeletedAt == nil):
		return nil
	case p.DeletedAt != nil:
		state, way = "deleted", "restore (an admin does) and reopen"
	}
	key, err := c.taskKey(ctx, p.Number)
	if err != nil {
		return err
	}
	r, _ := domain.RefusalOf(parentProblem(domain.FieldNotAllowed, "is "+key+", which is "+state))
	r.Detail = fmt.Sprintf("the parent %s is %s and takes no open child: %s %s first, or give the task another parent or none (PC-7)", key, state, way, key)
	return r
}

// underOpen is PC-7 for a task that is reopened, or restored, to status under the parent it has. PC-3 is about a new child,
// so an open attempt on the parent does not refuse it.
func (c *Core) underOpen(ctx context.Context, t *domain.Task, status domain.Status) error {
	if t.ParentID == nil {
		return nil
	}
	p, err := c.ports.Tasks.Task(ctx, *t.ParentID)
	if err != nil {
		return err
	}
	return c.takes(ctx, p, status)
}

// underGraph takes the graph lock (01#7.3), when the call needs it, before body touches a row. Every
// write that brings a task under a parent, and task.close, task.drop, a claim by name and a heartbeat that revives, is under it, so
// they never cross (PC-3, PC-7); a call that waits for it holds nothing, so it cannot be part of a deadlock.
func underGraph[In, Out any](c *Core, needs func(In) bool, body func(context.Context, In, time.Time) (Out, []effect, error)) func(context.Context, In, time.Time) (Out, []effect, error) {
	return underLock(c.ports.Links.LockGraph, needs, body)
}

// underOrder takes the lock of the one order of tasks (OR-1 to OR-3), when the call gives a task a
// place in it, after the graph lock and before body touches a row or a tag (01#7.3). Filing always does, so a
// new external_ref is given under it too: no other write takes the ref once refFree found it free.
func underOrder[In, Out any](c *Core, needs func(In) bool, body func(context.Context, In, time.Time) (Out, []effect, error)) func(context.Context, In, time.Time) (Out, []effect, error) {
	return underLock(c.ports.Tasks.LockOrder, needs, body)
}

func underLock[In, Out any](lock func(context.Context) error, needs func(In) bool, body func(context.Context, In, time.Time) (Out, []effect, error)) func(context.Context, In, time.Time) (Out, []effect, error) {
	return func(ctx context.Context, in In, now time.Time) (Out, []effect, error) {
		if needs(in) {
			if err := lock(ctx); err != nil {
				var none Out
				return none, nil, err
			}
		}
		return body(ctx, in, now)
	}
}

// always is underGraph's needs for a write that always takes the lock.
func always[In any](In) bool { return true }

func namesParent(fields domain.Input) bool {
	_, ok := fields[fieldParentID].(uuid.UUID)
	return ok
}

func names(fields domain.Input, field string) bool {
	_, ok := fields[field]
	return ok
}

func parentProblem(code domain.FieldCode, problem string) error {
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: taskInvalid,
		Fields: []domain.FieldProblem{{Field: fieldParentID, Code: code, Problem: problem}},
	}
}

// placeUnder checks task t as a child of parent (PC-1): parent and its ancestors must not be t
// (a cycle), and the chain above t's deepest descendant must be at most ParentDepthMax parents.
// below is how many levels of children t has (0 for a new task).
func (c *Core) placeUnder(ctx context.Context, t uuid.UUID, parent domain.Task, below int) error {
	depth := 1 // parents above t: parent is the first
	for p := parent; ; depth++ {
		if p.ID == t {
			return &domain.RefusalError{Code: domain.CodeCycle, Detail: "the task would be its own ancestor: a chain of parents never loops (PC-1)"}
		}
		if p.ParentID == nil || depth > domain.ParentDepthMax+1 {
			break
		}
		next, err := c.ports.Tasks.Task(ctx, *p.ParentID)
		if err != nil {
			return err
		}
		p = next
	}
	if depth+below > domain.ParentDepthMax {
		return parentProblem(domain.FieldOutOfRange, fmt.Sprintf("would make a chain of parents %d deep; at most %d (PC-1)", depth+below, domain.ParentDepthMax))
	}
	return nil
}

// levelsBelow is how many levels of children t has: 0 for none, up to one past ParentDepthMax.
func (c *Core) levelsBelow(ctx context.Context, t uuid.UUID) (int, error) {
	level, n := []uuid.UUID{t}, -1
	for len(level) > 0 && n <= domain.ParentDepthMax {
		var next []uuid.UUID
		for _, id := range level {
			children, err := c.childrenOf(ctx, id)
			if err != nil {
				return 0, err
			}
			for _, ch := range children {
				next = append(next, ch.ID)
			}
		}
		level, n = next, n+1
	}
	return n, nil
}

// reparent is PC-1 and PC-3 for task.update when parent_id changed to a task.
func (c *Core) reparent(ctx context.Context, before, after domain.Task) error {
	if after.ParentID == nil || (before.ParentID != nil && *before.ParentID == *after.ParentID) {
		return nil
	}
	if *after.ParentID == after.ID {
		return &domain.RefusalError{Code: domain.CodeCycle, Detail: "a task cannot be its own parent (PC-1)"}
	}
	parent, err := c.parentOf(ctx, *after.ParentID, after.Status)
	if err != nil {
		return err
	}
	below, err := c.levelsBelow(ctx, after.ID)
	if err != nil {
		return err
	}
	return c.placeUnder(ctx, after.ID, parent, below)
}

// regroup is PC-3 for task.update when it makes the task a group: that is a parent too, and no parent is held.
func (c *Core) regroup(ctx context.Context, before, after domain.Task) error {
	if after.Type != domain.TypeGroup || before.Type == domain.TypeGroup || before.CurrentAttemptID == nil {
		return nil
	}
	a, err := c.ports.Attempts.Attempt(ctx, *before.CurrentAttemptID)
	if err != nil {
		return err
	}
	return domain.TaskHeldError("the task has an open attempt and cannot be made a group; release it first (PC-3)", c.handleOf(ctx, a.Holder), &a)
}

// childrenOf reads every child of a task, closed and deleted ones too, in the one order.
func (c *Core) childrenOf(ctx context.Context, parent uuid.UUID) ([]domain.Task, error) {
	sort := domain.TaskSort{Key: domain.SortOrder}
	q := TaskListQuery{Query: domain.TaskQuery{
		Filter: domain.TaskFilter{Parent: &parent, IncludeClosed: true, Deleted: domain.DeletedInclude}, Sort: sort,
	}, Limit: PageMax}
	var out []domain.Task
	for {
		page, err := c.ports.Tasks.ListTasks(ctx, q)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < q.Limit {
			return out, nil
		}
		after := sort.PositionOf(page[len(page)-1])
		q.After = &after
	}
}
