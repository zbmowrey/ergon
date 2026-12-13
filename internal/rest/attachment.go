package rest

import (
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentAdd is POST /tasks/{task}/attachments (04#6.1): the reference's kind and the fields
// of that kind by name, role, title, description and reason. It answers 201 with the attachment.
// Nothing the reference names is fetched.
func (a *api) attachmentAdd(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	in, err := transport.DecodeAttachmentAdd(r.PathValue("task"), body)
	if err != nil {
		fail(w, r, err)
		return
	}
	got, err := a.core.AddAttachment(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, transport.AttachmentJSON(got.Attachment))
}
