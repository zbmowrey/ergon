package rest

import (
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskCreateBatch files up to 50 tasks, all or none (04#6.1, P-05): 201 with each item's local
// name, id, key and status in input order.
func (a *api) taskCreateBatch(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	in, err := transport.DecodeTaskBatch(body)
	if err != nil {
		fail(w, r, err)
		return
	}
	created, err := a.core.CreateTaskBatch(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, transport.BatchJSON(created))
}
