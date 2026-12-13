package ops

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpLaneList reads the lanes (02#16.3), on REST and MCP.
const OpLaneList = "lane.list"

// ListLanes reads the lanes by position and key; archived ones only when asked (04#6.2).
func (c *Core) ListLanes(ctx context.Context, caller domain.Caller, includeArchived bool) ([]domain.Lane, error) {
	return read(ctx, c, caller, OpLaneList, func(ctx context.Context) ([]domain.Lane, error) {
		all, err := c.ports.Lanes.Lanes(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]domain.Lane, 0, len(all))
		for _, l := range all {
			if includeArchived || l.ArchivedAt == nil {
				out = append(out, l)
			}
		}
		return out, nil
	})
}
