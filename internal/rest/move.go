package rest

import (
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskMove is POST /tasks/{task}/move (04#6.1): one of before, after, top and bottom, with
// expected_version and reason. It answers 200 with the task as placed.
func (a *api) taskMove(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	in, err := transport.DecodeTaskMove(r.PathValue("task"), body)
	if err != nil {
		fail(w, r, err)
		return
	}
	got, err := a.core.MoveTask(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.TaskJSON(got))
}
