package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentGet is GET /attachments/{attachment}: one attachment's fields, never its bytes.
func (a *api) attachmentGet(w http.ResponseWriter, r *http.Request) {
	got, err := a.core.GetAttachment(r.Context(), transport.Caller(r, domain.SurfaceAPI), r.PathValue("attachment"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.AttachmentJSON(got))
}
