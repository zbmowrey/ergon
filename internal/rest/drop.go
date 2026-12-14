package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskDrop is POST /tasks/{task}/drop (04#6.1): resolution, other_task and reason. It answers 200
// with the task as dropped.
func (a *api) taskDrop(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, err := transport.DecodeTaskDrop(r.PathValue("task"), body)
	if err != nil {
		fail(w, r, err)
		return
	}
	got, err := a.core.DropTask(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.TaskJSON(got))
}
