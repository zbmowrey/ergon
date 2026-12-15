package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// commentRows are comment.add's and comment.list's rows (P-10): a decision on ERG-1, read back by
// kind; an unknown kind with a blank body, and an unknown task, are refused.
func commentRows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpCommentAdd: {
			accepted: call{
				method: http.MethodPost, path: "/tasks/ERG-1/comments", body: `{"kind":"decision","body":"Parity","reason":"TS-6"}`,
				args: map[string]any{"task": "ERG-1", "kind": "decision", "body": "Parity", "reason": "TS-6"}, key: "parity-7",
			},
			refused: &call{
				method: http.MethodPost, path: "/tasks/ERG-1/comments", body: `{"kind":"question","body":" "}`,
				args: map[string]any{"task": "ERG-1", "kind": "question", "body": " "}, key: "parity-8",
			},
		},
		ops.OpCommentEdit: {
			accepted: call{
				method: http.MethodPatch, path: "/comments/{comment}", body: `{"body":"Parity, edited","expected_version":1,"reason":"TS-6"}`,
				args: map[string]any{"comment": "{comment}", "body": "Parity, edited", "expected_version": 1, "reason": "TS-6"}, key: "parity-9",
			},
			refused: &call{
				method: http.MethodPatch, path: "/comments/{comment}", body: `{"body":" ","expected_version":1}`,
				args: map[string]any{"comment": "{comment}", "body": " ", "expected_version": 1}, key: "parity-10",
			},
		},
		ops.OpCommentList: {
			accepted: get("/tasks/ERG-1/comments?kind=decision&limit=1", map[string]any{"task": "ERG-1", "kinds": []any{"decision"}, "limit": 1}),
			refused:  new(get("/tasks/ERG-404/comments", map[string]any{"task": "ERG-404"})),
		},
	}
}
