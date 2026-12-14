package ops

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Split (P-15, 02#13.6): a child names its parent in parent_id; the parent's children and their
// counts are derived on read (PC-5); a new child may copy groups of its parent's fields once
// (PC-6); a chain of parents never loops and is at most domain.ParentDepthMax parents deep (PC-1).

// The field groups task.create's inherit copies from the parent (PC-6, 05#7 task_create).
const (
	InheritClassification = "classification"
	InheritTags           = "tags"
	InheritLane           = "lane"
	InheritContract       = "contract"
)

// IncludeChildren is task.get's include of the task's children (04#7.4).
const IncludeChildren = "children"

// fieldParentID is the parent's field and the one its refusals name.
const fieldParentID = "parent_id"

// InheritGroups are the groups inherit takes, in the docs' order.
func InheritGroups() []string {
	return []string{InheritClassification, InheritTags, InheritLane, InheritContract}
}

// inheritFields names the fields of one group, or nil for a word that names none.
func inheritFields(group string) []string {
	switch group {
	case InheritClassification:
		return []string{"project", "repo", "area"}
	case InheritTags:
		return []string{"tags"}
	case InheritLane:
		return []string{"lane"}
	case InheritContract:
		return []string{"goal", "scope", "allowed_changes", "verification", "prohibited", "data_handling", "known_context", "deliverable", "escalation"}
	}
	return nil
}

// checkInherit refuses a group inherit does not know, and inherit without a parent to copy from.
func checkInherit(in TaskInput) error {
	if len(in.Inherit) == 0 {
		return nil
	}
	for _, g := range in.Inherit {
		if inheritFields(g) == nil {
			return inheritProblem(domain.FieldNotAllowed, fmt.Sprintf("%q is not a group: one of %s", g, strings.Join(InheritGroups(), ", ")))
		}
	}
	if p, ok := in.Fields[fieldParentID]; !ok || p == nil {
		return inheritProblem(domain.FieldNotAllowed, "needs parent_id: the parent the fields are copied from")
	}
	return nil
}

func inheritProblem(code domain.FieldCode, problem string) error {
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: "the task input is not valid",
		Fields: []domain.FieldProblem{{Field: "inherit", Code: code, Problem: problem}},
	}
}

// inherit copies into fields each field of the groups asked for that the call does not set itself,
// from the parent as it is now: copied once, so later edits to either do not reach the other (PC-6).
// A field the parent holds no value in is left out.
func inherit(fields domain.Input, parent *domain.Task, groups []string) domain.Input {
	out := maps.Clone(fields)
	for _, g := range groups {
		for _, name := range inheritFields(g) {
			f, _ := domain.FieldNamed(name)
			if _, given := out[name]; given {
				continue
			}
			if v := f.Get(parent); v != nil && !emptyTags(v) {
				out[name] = v
			}
		}
	}
	return out
}

func emptyTags(v any) bool {
	tags, ok := v.([]string)
	return ok && len(tags) == 0
}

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

// ChildCounts is a parent's derived children (02#15, PC-5): how many in total and by status group,
// counted on read and never stored. Deleted children are not counted.
type ChildCounts struct {
	Total   int `json:"total"`
	Open    int `json:"open"`
	Done    int `json:"done"`
	Dropped int `json:"dropped"`
}

// Closable says the parent could be closed now: it has children and none is open (02#15).
func (n ChildCounts) Closable() bool { return n.Total > 0 && n.Open == 0 }

// countChildren counts children by status group.
func countChildren(children []domain.Task) ChildCounts {
	var n ChildCounts
	for _, ch := range children {
		if ch.DeletedAt != nil {
			continue
		}
		n.Total++
		switch ch.Status { //nolint:exhaustive // every status but the two closed ones is open (02#5)
		case domain.StatusDone:
			n.Done++
		case domain.StatusDropped:
			n.Dropped++
		default:
			n.Open++
		}
	}
	return n
}

// withChildren adds to task.get's answer the counts of a parent's children (always, for a parent:
// a task with a child or of type group) and, with include=children, its first IncludeMax live
// children, each with its key and status.
func (c *Core) withChildren(ctx context.Context, out *TaskWith, include []string) error {
	children, err := c.childrenOf(ctx, out.Task.ID)
	if err != nil {
		return err
	}
	if len(children) > 0 || out.Task.Type == domain.TypeGroup {
		n := countChildren(children)
		out.Children = &n
	}
	if !slices.Contains(include, IncludeChildren) {
		return nil
	}
	prefix, err := c.keyPrefix(ctx)
	if err != nil {
		return err
	}
	out.ChildList = make([]domain.Task, 0, min(len(children), IncludeMax))
	for _, ch := range children {
		if ch.DeletedAt != nil || len(out.ChildList) == IncludeMax {
			continue
		}
		ch.Key = domain.TaskKey(prefix, ch.Number)
		out.ChildList = append(out.ChildList, ch)
	}
	return nil
}
