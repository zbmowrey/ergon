package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskReady is POST /tasks/{task}/ready (04#6.1): {reason}. It answers 200 with the task as ready,
// or as needs_owner while its approval is pending.
func (a *api) taskReady(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskReady, a.core.ReadyTask)
}

// taskDecideApproval is POST /tasks/{task}/decide_approval: {expected_version, decision, note, reason, on_behalf_of}.
// It answers 200 with the task moved on (approved) or back to inbox (declined).
func (a *api) taskDecideApproval(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, onBehalfOf, err := transport.DecodeTaskDecideApproval(r.PathValue("task"), body)
	if err == nil {
		c := transport.Caller(r, domain.SurfaceAPI)
		c.OnBehalfOf = onBehalfOf
		var got domain.Task
		if got, err = a.core.DecideApproval(r.Context(), c, in); err == nil {
			writeJSON(w, http.StatusOK, transport.TaskJSON(got))
			return
		}
	}
	fail(w, r, err)
}
