package rest

import (
	"context"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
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

// taskDelete is POST /tasks/{task}/delete (04#6.1): {reason}. It answers 200 with the task, deleted_at set.
func (a *api) taskDelete(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskDeletion(ops.OpTaskDelete), a.core.DeleteTask)
}

// taskRestore is POST /tasks/{task}/restore: {reason}. It answers 200 with the task, deleted_at cleared.
func (a *api) taskRestore(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskDeletion(ops.OpTaskRestore), a.core.RestoreTask)
}

// move reads a status move's body beside the path's task, makes it and answers 200 with the task.
func move[In any](
	w http.ResponseWriter, r *http.Request, decode func(string, map[string]any) (In, error),
	do func(context.Context, domain.Caller, In) (domain.Task, error),
) {
	pathWrite(w, r, pathOp[In, domain.Task]{param: "task", decode: decode, do: do, wire: func(t domain.Task) any { return transport.TaskJSON(t) }})
}

// pathOp is a write on the row a path names: the path's value, how the body is read beside it, the
// call and how its answer is written.
type pathOp[In, Out any] struct {
	param  string
	decode func(string, map[string]any) (In, error)
	do     func(context.Context, domain.Caller, In) (Out, error)
	wire   func(Out) any
}

// pathWrite reads the body beside the path's value, makes the call and answers 200 with what it gave.
func pathWrite[In, Out any](w http.ResponseWriter, r *http.Request, p pathOp[In, Out]) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, err := p.decode(r.PathValue(p.param), body)
	if err == nil {
		var got Out
		if got, err = p.do(r.Context(), transport.Caller(r, domain.SurfaceAPI), in); err == nil {
			writeJSON(w, http.StatusOK, p.wire(got))
			return
		}
	}
	fail(w, r, err)
}
