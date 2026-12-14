package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// holdRows are task.unready's, task.block's and task.unblock's rows (T-04, T-20, T-21): ERG-3 is
// readied, then unreadied; ERG-1 is blocked, then unblocked. An inbox task is not unreadied or
// unblocked, and a block needs a reason.
func holdRows() map[string]row {
	post := func(path, body string, args map[string]any, key string) call {
		return call{method: http.MethodPost, path: path, body: body, args: args, key: key}
	}
	readied := post("/tasks/ERG-3/ready", `{}`, map[string]any{"task": "ERG-3"}, "parity-hold-0")
	readied.op = ops.OpTaskReady
	blocked := post("/tasks/ERG-1/block", `{"reason":"TS-6","blocked_on":"TS-6"}`, map[string]any{"task": "ERG-1", "reason": "TS-6", "blocked_on": "TS-6"}, "parity-hold-1")
	before := blocked
	before.op, before.key = ops.OpTaskBlock, "parity-hold-2"
	return map[string]row{
		ops.OpTaskUnready: {
			before:   &readied,
			accepted: post("/tasks/ERG-3/unready", `{"reason":"TS-6"}`, map[string]any{"task": "ERG-3", "reason": "TS-6"}, "parity-hold-3"),
			refused:  new(post("/tasks/ERG-1/unready", `{}`, map[string]any{"task": "ERG-1"}, "parity-hold-4")),
		},
		ops.OpTaskBlock: {accepted: blocked, refused: new(post("/tasks/ERG-1/block", `{}`, map[string]any{"task": "ERG-1"}, "parity-hold-5"))},
		ops.OpTaskUnblock: {
			before:   &before,
			accepted: post("/tasks/ERG-1/unblock", `{"reason":"TS-6"}`, map[string]any{"task": "ERG-1", "reason": "TS-6"}, "parity-hold-6"),
			refused:  new(post("/tasks/ERG-2/unblock", `{}`, map[string]any{"task": "ERG-2"}, "parity-hold-7")),
		},
	}
}
