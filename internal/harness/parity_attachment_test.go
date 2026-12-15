package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// attachmentRows are the attachment reads' rows (P-11): the seeded attachment by its id; an id that
// is no attachment is refused.
func attachmentRows() map[string]row {
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpAttachmentGet: {
			accepted: get("/attachments/{attachment}", map[string]any{"attachment": "{attachment}"}),
			refused:  new(get("/attachments/ERG-1", map[string]any{"attachment": "ERG-1"})),
		},
	}
}
