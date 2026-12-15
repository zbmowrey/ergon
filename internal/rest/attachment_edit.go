package rest

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentUpdate is PATCH /attachments/{attachment}: title, description and role, each set when
// present (title and description cleared by null), and reason. It answers 200 with the attachment.
func (a *api) attachmentUpdate(w http.ResponseWriter, r *http.Request) {
	attachmentWrite(w, r, http.StatusOK, func(body map[string]json.RawMessage) (ops.AttachmentUpdate, error) {
		return transport.DecodeAttachmentEdit(r.PathValue("attachment"), body)
	}, a.core.UpdateAttachment)
}

// attachmentWrite reads a JSON body of named fields, decodes it and answers the attachment the
// write returns, with status.
func attachmentWrite[I any](w http.ResponseWriter, r *http.Request, status int, decode func(map[string]json.RawMessage) (I, error),
	do func(context.Context, domain.Caller, I) (ops.AttachmentAdded, error),
) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	in, err := decode(body)
	if err != nil {
		fail(w, r, err)
		return
	}
	got, err := do(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, status, transport.AttachmentJSON(got.Attachment))
}
