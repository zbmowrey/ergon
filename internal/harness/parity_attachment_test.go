package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// attachmentRows are the attachment rows (P-11): ERG-1's links, the seeded attachment by its id and
// the seeded file's bytes; a kind that is not one, an id that is no attachment and a pointer's
// bytes are refused.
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
		ops.OpAttachmentUpdate: {
			accepted: call{method: http.MethodPatch, path: "/attachments/{attachment}", body: `{"title":"Parity","description":null,"reason":"TS-6"}`, args: map[string]any{"attachment": "{attachment}", "title": "Parity", "description": nil, "reason": "TS-6"}, key: "parity-update-1"},
			refused:  &call{method: http.MethodPatch, path: "/attachments/{attachment}", body: `{"role":"boss"}`, args: map[string]any{"attachment": "{attachment}", "role": "boss"}, key: "parity-update-2"},
		},
		ops.OpAttachmentRemove: {
			accepted: call{method: http.MethodPost, path: "/attachments/{attachment}/remove", body: `{"reason":"TS-6"}`, args: map[string]any{"attachment": "{attachment}", "reason": "TS-6"}, key: "parity-remove-1"},
			refused:  &call{method: http.MethodPost, path: "/attachments/ERG-1/remove", body: `{"reason":"TS-6"}`, args: map[string]any{"attachment": "ERG-1", "reason": "TS-6"}, key: "parity-remove-2"},
		},
		ops.OpAttachmentDownload: {
			accepted: get("/attachments/{file}/content", map[string]any{"attachment": "{file}"}),
			refused:  new(get("/attachments/{attachment}/content", map[string]any{"attachment": "{attachment}"})),
		},
		ops.OpAttachmentGet: {
			accepted: get("/attachments/{attachment}", map[string]any{"attachment": "{attachment}"}),
			refused:  new(get("/attachments/ERG-1", map[string]any{"attachment": "ERG-1"})),
		},
	}
}
