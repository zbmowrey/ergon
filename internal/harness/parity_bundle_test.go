package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// bundleRows are task.bundle's rows (C-06): the bundle of a task, and of one that does not exist.
func bundleRows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpTaskBundle: {
			accepted: get("/tasks/ERG-1/bundle?max_bytes=65536", map[string]any{"task": "ERG-1", "max_bytes": 65536}),
			refused:  new(get("/tasks/ERG-404/bundle", map[string]any{"task": "ERG-404"})),
		},
	}
}
