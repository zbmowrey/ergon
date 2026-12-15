package ops

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// laneCounts reads C-17's counts for the lanes of q, given the eligible count the store already
// answered: ready is that count, waiting the ready-status tasks beyond it. The oldest ready age is
// read from the eligible ready tasks only, so a task waiting on a dependency never sets it.
func (c *Core) laneCounts(ctx context.Context, q ClaimQuery, eligible int) (LaneCounts, error) {
	out := LaneCounts{Ready: eligible}
	rows, err := c.queueRows(ctx, q.Lanes) // on a failure rows holds what was read; the error is returned last
	out.Claimed = len(rows[domain.StatusClaimed]) + len(rows[domain.StatusInProgress])
	out.NeedsOwner = len(rows[domain.StatusNeedsOwner])
	ready := rows[domain.StatusReady]
	out.Waiting = max(len(ready)-eligible, 0)
	if eligible == 0 || err != nil {
		return out, err
	}
	if out.Waiting > 0 { // some ready rows cannot be claimed: only the eligible ones set the age
		var ids []uuid.UUID
		ids, _, err = c.ports.Queue.EligibleTasks(ctx, q, eligible)
		ready = slices.DeleteFunc(ready, func(t domain.Task) bool { return !slices.Contains(ids, t.ID) })
	}
	var oldest *time.Time
	for _, t := range ready {
		if t.ReadyAt != nil && (oldest == nil || t.ReadyAt.Before(*oldest)) {
			oldest = t.ReadyAt
		}
	}
	if oldest != nil {
		age := int64(q.Now.Sub(*oldest) / time.Second)
		out.OldestReadySecs = &age
	}
	return out, err
}

// queueRows reads every ready, claimed, in-progress and needs-owner task of the lanes, by status.
func (c *Core) queueRows(ctx context.Context, lanes []string) (map[domain.Status][]domain.Task, error) {
	sort := domain.TaskSort{Key: domain.SortOrder}
	q := TaskListQuery{Query: domain.TaskQuery{
		Filter: domain.TaskFilter{
			Lanes:    lanes,
			Statuses: []domain.Status{domain.StatusReady, domain.StatusClaimed, domain.StatusInProgress, domain.StatusNeedsOwner},
		}, Sort: sort,
	}, Limit: PageMax}
	rows := map[domain.Status][]domain.Task{}
	for {
		page, err := c.ports.Tasks.ListTasks(ctx, q)
		for _, t := range page {
			rows[t.Status] = append(rows[t.Status], t)
		}
		if err != nil || len(page) < q.Limit {
			return rows, err
		}
		after := sort.PositionOf(page[len(page)-1])
		q.After = &after
	}
}
