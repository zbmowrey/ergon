package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/transport"
)

// taskUnready is POST /tasks/{task}/unready (04#6.1): {reason}. It answers 200 with the task in inbox.
func (a *api) taskUnready(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskUnready, a.core.UnreadyTask)
}

// taskBlock is POST /tasks/{task}/block: {reason, reason_code, blocked_on}. It answers 200 with the
// task as blocked.
func (a *api) taskBlock(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskBlock, a.core.BlockTask)
}

// taskUnblock is POST /tasks/{task}/unblock: {reason}. It answers 200 with the task as ready, or in
// inbox when it came from there or the ready rule fails.
func (a *api) taskUnblock(w http.ResponseWriter, r *http.Request) {
	move(w, r, transport.DecodeTaskUnblock, a.core.UnblockTask)
}
