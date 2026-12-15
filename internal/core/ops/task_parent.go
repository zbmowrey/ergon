package ops

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Split (P-15, 02#13.6): a child names its parent in parent_id; the parent's children and their
// counts are derived on read (PC-5); a new child may copy groups of its parent's fields once
// (PC-6); a chain of parents never loops and is at most domain.ParentDepthMax parents deep (PC-1).

// fieldParentID is the parent's field and the one its refusals name.
const fieldParentID = "parent_id"

// parentOf reads the task a write names as parent. One that is not there is refused naming
// parent_id; one with an open attempt cannot be given a child (PC-3, task_held).
func (c *Core) parentOf(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	p, err := c.ports.Tasks.Task(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return p, parentProblem(domain.FieldNoSuchRow, "names no task")
	}
	if err != nil {
		return p, err
	}
	if p.CurrentAttemptID != nil {
		return p, &domain.RefusalError{Code: domain.CodeTaskHeld, Detail: "the parent has an open attempt and cannot be given a child; release it first (PC-3)"}
	}
	return p, nil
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
	parent, err := c.parentOf(ctx, *after.ParentID)
	if err != nil {
		return err
	}
	below, err := c.levelsBelow(ctx, after.ID)
	if err != nil {
		return err
	}
	return c.placeUnder(ctx, after.ID, parent, below)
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
