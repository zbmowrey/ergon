package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskDrop is POST /tasks/{task}/drop (04#6.1): resolution, other_task, reason, force and
// cascade. It answers 200 with the task as dropped and, to a cascade, the keys of the tasks below it
// dropped with it.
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
	out := transport.TaskJSON(got.Task)
	if in.Cascade {
		keys := make([]string, 0, len(got.Cascaded))
		for _, t := range got.Cascaded {
			keys = append(keys, t.Key)
		}
		out["cascaded"] = keys
	}
	writeJSON(w, http.StatusOK, out)
}
