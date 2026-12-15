package rest

import (
	"context"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// reviewAccept is POST /tasks/{task}/review/accept: {note, on_behalf_of}. It answers 200 with the
// task as done.
func (a *api) reviewAccept(w http.ResponseWriter, r *http.Request) {
	review(w, r, transport.DecodeReviewNote(ops.OpReviewAccept), a.core.AcceptReview)
}

// reviewRequestChanges is POST /tasks/{task}/review/request_changes: {note, on_behalf_of}, the note
// required. It answers 200 with the task as ready.
func (a *api) reviewRequestChanges(w http.ResponseWriter, r *http.Request) {
	review(w, r, transport.DecodeReviewNote(ops.OpReviewRequestChanges), a.core.RequestChanges)
}

func review(
	w http.ResponseWriter, r *http.Request, decode func(string, map[string]any) (ops.ReviewNote, string, error),
	do func(context.Context, domain.Caller, ops.ReviewNote) (domain.Task, error),
) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, onBehalfOf, err := decode(r.PathValue("task"), body)
	if err == nil {
		c := transport.Caller(r, domain.SurfaceAPI)
		c.OnBehalfOf = onBehalfOf
		var got domain.Task
		if got, err = do(r.Context(), c, in); err == nil {
			writeJSON(w, http.StatusOK, transport.TaskJSON(got))
			return
		}
	}
	fail(w, r, err)
}
