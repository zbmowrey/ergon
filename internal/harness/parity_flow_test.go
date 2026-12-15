package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// flowRows is flow.summary's row (W6-04): the open tasks with a week's numbers, and too many
// attention rows refused.
func flowRows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpFlowSummary: {
			accepted: get("/flow/summary?limit=1&days=7", map[string]any{"limit": 1, "days": 7}),
			refused:  new(get("/flow/summary?limit=51", map[string]any{"limit": 51})),
		},
	}
}
