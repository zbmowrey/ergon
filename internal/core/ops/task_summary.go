package ops

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// SummaryNotes is how many of a task's last comments its summary view holds, and ClosestMax how
// many keys task.get's not_found suggests for an unknown key (05#6 TaskSummary, 05#7 task_get).
const (
	SummaryNotes = 3
	ClosestMax   = 3
)

// TaskSummary is task.get's summary view (P-20): the task and its last SummaryNotes comments,
// oldest first. The adapters shape it and hold it to its size (05#6).
type TaskSummary struct {
	Task  domain.Task
	Notes []domain.Comment
	Flags domain.FlagSet
}

// SummarizeTask reads one task by its id or key for the summary view (P-20 criterion 1).
func (c *Core) SummarizeTask(ctx context.Context, caller domain.Caller, ref string) (TaskSummary, error) {
	return read(ctx, c, caller, OpTaskGet, func(ctx context.Context) (TaskSummary, error) {
		t, err := c.taskOrClosest(ctx, ref)
		if err != nil {
			return TaskSummary{}, err
		}
		notes, err := c.ports.Comments.LastComments(ctx, t.ID, SummaryNotes)
		if err != nil {
			return TaskSummary{}, err
		}
		flags, err := c.flagOf(ctx, t)
		return TaskSummary{Task: t, Notes: notes, Flags: flags}, err
	})
}

// taskOrClosest is task, whose not_found for a key also names the keys of the live tasks whose
// numbers are nearest the key's (P-20 criterion 2). A key is read by its last digits, so a wrong
// prefix or case still finds its neighbours; an id or a word without digits gets none.
func (c *Core) taskOrClosest(ctx context.Context, ref string) (domain.Task, error) {
	t, err := c.task(ctx, ref)
	r, refused := domain.RefusalOf(err)
	if !refused || r.Code != domain.CodeNotFound {
		return t, err
	}
	n, ok := trailingNumber(ref)
	if _, isID := uuid.Parse(ref); isID == nil || !ok {
		return t, err
	}
	numbers, nerr := c.ports.Tasks.NearestTaskNumbers(ctx, n, ClosestMax)
	if nerr != nil {
		return t, nerr
	}
	prefix, perr := c.keyPrefix(ctx)
	if perr != nil {
		return t, perr
	}
	if len(numbers) == 0 {
		return t, err
	}
	near := *r
	for _, m := range numbers {
		near.Closest = append(near.Closest, domain.TaskKey(prefix, m))
	}
	near.Detail += "; the closest keys are " + strings.Join(near.Closest, ", ")
	return t, &near
}

// trailingNumber is the number a reference ends with: 12 of "ERG-12", "erg12" or "ERH-12".
func trailingNumber(ref string) (int64, bool) {
	i := len(ref)
	for i > 0 && ref[i-1] >= '0' && ref[i-1] <= '9' {
		i--
	}
	n, err := strconv.ParseInt(ref[i:], 10, 64)
	return n, err == nil
}
