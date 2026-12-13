package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskGet reads one task by its id or its key (OP-2): every field, nulls sent (API-01).
func (a *api) taskGet(w http.ResponseWriter, r *http.Request) {
	t, err := a.core.GetTask(r.Context(), transport.Caller(r, domain.SurfaceAPI), r.PathValue("task"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.TaskJSON(t))
}
