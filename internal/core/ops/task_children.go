package ops

import (
	"context"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// IncludeChildren is task.get's include of the task's children (04#7.4).
const IncludeChildren = "children"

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
