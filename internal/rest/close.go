package rest

import (
	"context"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskClose is POST /tasks/{task}/close (04#6.1): {reason}. It answers 200 with the task as done.
func (a *api) taskClose(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskClose, a.core.CloseTask)
}

// taskReopen is POST /tasks/{task}/reopen: {ready, reason}. It answers 200 with the task reopened.
func (a *api) taskReopen(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskReopen, a.core.ReopenTask)
}

// move reads a status move's body beside the path's task, makes it and answers 200 with the task.
func move[In any](
	w http.ResponseWriter, r *http.Request, decode func(string, map[string]any) (In, error),
	do func(context.Context, domain.Caller, In) (domain.Task, error),
) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, err := decode(r.PathValue("task"), body)
	if err == nil {
		var got domain.Task
		if got, err = do(r.Context(), transport.Caller(r, domain.SurfaceAPI), in); err == nil {
			writeJSON(w, http.StatusOK, transport.TaskJSON(got))
			return
		}
	}
	fail(w, r, err)
}
