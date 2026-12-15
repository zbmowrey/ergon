package ops

import (
	"context"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The view family (07#8, 02#16.2): the writes on the dashboard only, the read on REST too, so a
// caller can link to a view by name; none on MCP (F-04, MCP-16).
const (
	OpViewList = "view.list"
)

// ListViews reads the saved views and the built-in ones in menu order (07#8), hidden ones too,
// marked, so the menu can offer to show them again.
func (c *Core) ListViews(ctx context.Context, caller domain.Caller) ([]domain.View, error) {
	return read(ctx, c, caller, OpViewList, func(ctx context.Context) ([]domain.View, error) {
		return c.ports.Views.Views(ctx)
	})
}
