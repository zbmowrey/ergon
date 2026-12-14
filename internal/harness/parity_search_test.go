package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// searchRows are task.search's rows (P-04): words in the backlog, and a phrase too short.
func searchRows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpTaskSearch: {
			accepted: get("/tasks/search?q=parity&status_group=backlog&limit=5", map[string]any{"q": "parity", "status_group": "backlog", "limit": 5}),
			refused:  new(get("/tasks/search?q=x", map[string]any{"q": "x"})),
		},
	}
}
