package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// adminRedact is POST /admin/redact with {entity, id, field, reason} (04#6, E-7): the row, the
// field and the seq of the redaction's event.
func (a *api) adminRedact(w http.ResponseWriter, r *http.Request) {
	var body ops.RedactInput
	if !readJSON(w, r, &body) {
		return
	}
	got, err := a.core.Redact(r.Context(), transport.Caller(r, domain.SurfaceAPI), body)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, got)
}
