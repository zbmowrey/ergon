package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/transport"
)

// taskReady is POST /tasks/{task}/ready (04#6.1): {reason}. It answers 200 with the task as ready,
// or as needs_owner while its approval is pending.
func (a *api) taskReady(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskReady, a.core.ReadyTask)
}
