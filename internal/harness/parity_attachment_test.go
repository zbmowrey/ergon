package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// attachmentRows are the attachment reads' rows (P-11): ERG-1's links and the seeded attachment by
// its id; a kind that is not one, and an id that is no attachment, are refused.
func attachmentRows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpAttachmentList: {
			accepted: get("/tasks/ERG-1/attachments?kind=link&limit=1", map[string]any{"task": "ERG-1", "kind": "link", "limit": 1}),
			refused:  new(get("/tasks/ERG-1/attachments?kind=diary", map[string]any{"task": "ERG-1", "kind": "diary"})),
		},
		ops.OpAttachmentGet: {
			accepted: get("/attachments/{attachment}", map[string]any{"attachment": "{attachment}"}),
			refused:  new(get("/attachments/ERG-1", map[string]any{"attachment": "ERG-1"})),
		},
	}
}
