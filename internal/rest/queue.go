package rest

import (
	"context"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// queueClaim is POST /queue/claim (04#6.1): 201 with the attempt, the task, the lease and the
// bundle (or the brief), or 200 {claimed: false} with what waits when nothing can be claimed.
func (a *api) queueClaim(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, format, err := transport.DecodeQueueClaim(body)
	if err == nil {
		var got ops.ClaimAnswer
		if got, err = a.core.ClaimTask(r.Context(), transport.Caller(r, domain.SurfaceAPI), in); err == nil {
			status := http.StatusOK
			if got.Claimed {
				status = http.StatusCreated
			}
			writeJSON(w, status, transport.ClaimJSON(got, format, domain.SurfaceAPI))
			return
		}
	}
	fail(w, r, err)
}

// queuePeek is GET /queue/peek?lane=&include_accepted=&limit= (04#6.2): each lane's eligible count,
// next tasks and open attempts; every lane when none is named.
func (a *api) queuePeek(w http.ResponseWriter, r *http.Request) {
	in, perr := transport.ParseQueuePeek(r.URL.Query().Get)
	if perr != nil {
		badParameter(w, r, perr.Name, perr.Code, perr.Name+" "+perr.Problem+".")
		return
	}
	got, err := a.core.PeekQueue(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.PeekJSON(got))
}

// attemptStart is POST /attempts/{attempt}/start: {worker_label, session_ref, model}.
func (a *api) attemptStart(w http.ResponseWriter, r *http.Request) {
	attemptCall(w, r, func(id string, body map[string]any) (ops.AttemptCall, error) {
		return transport.DecodeAttemptCall(ops.OpAttemptStart, id, body)
	}, a.core.StartAttempt)
}

// attemptHeartbeat is POST /attempts/{attempt}/heartbeat: {progress_note}.
func (a *api) attemptHeartbeat(w http.ResponseWriter, r *http.Request) {
	attemptCall(w, r, func(id string, body map[string]any) (ops.AttemptCall, error) {
		return transport.DecodeAttemptCall(ops.OpAttemptHeartbeat, id, body)
	}, a.core.Heartbeat)
}

// attemptRelease is POST /attempts/{attempt}/release: {reason, force}.
func (a *api) attemptRelease(w http.ResponseWriter, r *http.Request) {
	attemptCall(w, r, transport.DecodeAttemptRelease, a.core.ReleaseAttempt)
}

// attemptCall is an attempt operation: the attempt from the path, the body's arguments, 200 with the
// attempt answer (04#6.1).
func attemptCall[In any](
	w http.ResponseWriter, r *http.Request, decode func(string, map[string]any) (In, error),
	do func(context.Context, domain.Caller, In) (ops.AttemptAnswer, error),
) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, err := decode(r.PathValue("attempt"), body)
	if err == nil {
		var got ops.AttemptAnswer
		if got, err = do(r.Context(), transport.Caller(r, domain.SurfaceAPI), in); err == nil {
			writeJSON(w, http.StatusOK, transport.AttemptAnswerJSON(got))
			return
		}
	}
	fail(w, r, err)
}
