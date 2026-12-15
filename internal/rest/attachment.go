package rest

import (
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentAdd is POST /tasks/{task}/attachments (04#6.1): the reference's kind and the fields
// of that kind by name, role, title, description and reason. It answers 201 with the attachment.
// Nothing the reference names is fetched.
func (a *api) attachmentAdd(w http.ResponseWriter, r *http.Request) {
	attachmentWrite(w, r, http.StatusCreated, func(body map[string]json.RawMessage) (ops.AttachmentAdd, error) {
		return transport.DecodeAttachmentAdd(r.PathValue("task"), body)
	}, a.core.AddAttachment)
}
