package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskTag is POST /tasks/{task}/tag and taskUntag POST /tasks/{task}/untag: {names, reason}
// (04#5); both answer 200 with the task.
func (a *api) taskTag(w http.ResponseWriter, r *http.Request) { a.retag(w, r, ops.OpTaskTag) }

func (a *api) taskUntag(w http.ResponseWriter, r *http.Request) { a.retag(w, r, ops.OpTaskUntag) }

func (a *api) retag(w http.ResponseWriter, r *http.Request, op string) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, err := transport.DecodeTaskTag(op, r.PathValue("task"), "names", body)
	if err != nil {
		fail(w, r, err)
		return
	}
	retag := a.core.TagTask
	if op == ops.OpTaskUntag {
		retag = a.core.UntagTask
	}
	got, err := retag(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.TaskJSON(got))
}
