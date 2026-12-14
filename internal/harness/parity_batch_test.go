package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// batchRows are task.create_batch's rows (P-05): a plan and its step, the step's parent and link
// naming the plan as @plan; a batch whose second item has a blank title is refused whole.
func batchRows() map[string]row {
	items := func(second string) []any {
		return []any{
			map[string]any{"local_name": "plan", "title": "Parity plan"},
			map[string]any{"local_name": "step", "title": second, "parent": "@plan", "links": []any{map[string]any{"kind": "depends_on", "to": "@plan"}}},
		}
	}
	return map[string]row{
		ops.OpTaskCreateBatch: {
			accepted: call{
				method: http.MethodPost, path: "/tasks/create_batch",
				body: `{"items":[{"local_name":"plan","title":"Parity plan"},{"local_name":"step","title":"Parity step","parent":"@plan","links":[{"kind":"depends_on","to":"@plan"}]}],"reason":"TS-6"}`,
				args: map[string]any{"items": items("Parity step"), "reason": "TS-6"}, key: "parity-batch-1",
			},
			refused: &call{
				method: http.MethodPost, path: "/tasks/create_batch",
				body: `{"items":[{"local_name":"plan","title":"Parity plan"},{"local_name":"step","title":" ","parent":"@plan","links":[{"kind":"depends_on","to":"@plan"}]}]}`,
				args: map[string]any{"items": items(" ")}, key: "parity-batch-2",
			},
		},
	}
}
