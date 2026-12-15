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
		ops.OpAttachmentUpload: {
			accepted: call{
				method: http.MethodPost, path: "/tasks/ERG-1/attachments/upload?file_name=parity.txt&reason=TS-6", body: "Parity",
				args: map[string]any{"task": "ERG-1", "file_name": "parity.txt", "text": "Parity", "reason": "TS-6"}, key: "parity-upload-1",
			},
			refused: &call{method: http.MethodPost, path: "/tasks/ERG-1/attachments/upload", body: "x", args: map[string]any{"task": "ERG-1", "text": "x"}, key: "parity-upload-2"},
		},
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
