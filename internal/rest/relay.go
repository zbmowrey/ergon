package rest

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// relayed is a write whose body may speak for the owner (on_behalf_of, A-3): decode reads the
// body with the path's task, call makes the write, and the answer is status with answer's body.
type relayed[I, O any] struct {
	// param is the path's value decode takes: task unless named.
	param  string
	decode func(task string, raw map[string]json.RawMessage) (I, string, error)
	call   func(ctx context.Context, c domain.Caller, in I) (O, error)
	status int
	answer func(O) map[string]any
}

func (rw relayed[I, O]) serve(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	param := rw.param
	if param == "" {
		param = "task"
	}
	in, onBehalfOf, err := rw.decode(r.PathValue(param), body)
	if err != nil {
		fail(w, r, err)
		return
	}
	c := transport.Caller(r, domain.SurfaceAPI)
	c.OnBehalfOf = onBehalfOf
	got, err := rw.call(r.Context(), c, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, rw.status, rw.answer(got))
}
