package rest

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// actorSave is PUT /actors/{actor} (04#6.1): an upsert keyed by the handle in the path, answering
// 201 with a new actor and 200 with a changed or unchanged one.
func (a *api) actorSave(w http.ResponseWriter, r *http.Request) { //nolint:dupl // lane.save is the same upsert over another row; putRow holds what they share
	putRow(w, r, func(in domain.ActorSave, reason *string) (map[string]any, bool, error) {
		in.Handle = r.PathValue("actor")
		saved, err := a.core.SaveActor(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.ActorSaveInput{Actor: in, Reason: reason})
		return transport.ActorJSON(saved.Actor), saved.Created, err
	})
}

// putRow answers a set-up upsert (PUT, 04#6.1): the body is the row's fields and reason; save
// stores them and says whether the row is new, which is 201, or was there, which is 200.
func putRow[S any](w http.ResponseWriter, r *http.Request, save func(in S, reason *string) (map[string]any, bool, error)) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	var reason *string
	if err := json.Unmarshal(body["reason"], &reason); body["reason"] != nil && err != nil {
		badParameter(w, r, "reason", domain.FieldWrongType, "reason must be a string or null.")
		return
	}
	delete(body, "reason")
	var in S
	b, err := json.Marshal(body)
	if err == nil {
		err = json.Unmarshal(b, &in)
	}
	if err != nil {
		badParameter(w, r, "", domain.FieldWrongType, "The body's fields do not have the types the row takes.")
		return
	}
	row, created, err := save(in, reason)
	if err != nil {
		fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, row)
}

// actorDisable is POST /actors/{actor}/disable; the body, if any, carries the reason.
func (a *api) actorDisable(w http.ResponseWriter, r *http.Request) {
	reason, ok := optionalReason(w, r)
	if !ok {
		return
	}
	actor, err := a.core.DisableActor(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.ActorDisableInput{Handle: r.PathValue("actor"), Reason: reason})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.ActorJSON(actor))
}

// actorHold is POST /actors/{actor}/hold: {reason}, required (C-18).
func (a *api) actorHold(w http.ResponseWriter, r *http.Request) {
	a.hold(w, r, a.core.HoldActor)
}

// actorUnhold is POST /actors/{actor}/unhold; the body, if any, carries the reason.
func (a *api) actorUnhold(w http.ResponseWriter, r *http.Request) {
	a.hold(w, r, a.core.UnholdActor)
}

func (a *api) hold(w http.ResponseWriter, r *http.Request, do func(context.Context, domain.Caller, ops.ActorHoldInput) (domain.Actor, error)) {
	reason, ok := optionalReason(w, r)
	if !ok {
		return
	}
	actor, err := do(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.ActorHoldInput{Handle: r.PathValue("actor"), Reason: reason})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.ActorJSON(actor))
}

// optionalReason reads a body that may be empty or {"reason": ...}.
func optionalReason(w http.ResponseWriter, r *http.Request) (*string, bool) {
	var body struct {
		Reason *string `json:"reason"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return nil, false
	}
	return body.Reason, true
}
