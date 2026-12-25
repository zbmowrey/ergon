package rest

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"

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
	in, ok := rowFields[S](w, r, body)
	if !ok {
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

// rowFields reads body into a row's fields, or refuses the first member, by name, that does not fit
// its field, and reports false: a whole number too long for the field is out_of_range, as one over
// the field's own bound is; anything else is wrong_type.
func rowFields[S any](w http.ResponseWriter, r *http.Request, body map[string]json.RawMessage) (S, bool) {
	var in S
	for _, name := range slices.Sorted(maps.Keys(body)) {
		one, err := json.Marshal(map[string]json.RawMessage{name: body[name]})
		if err == nil {
			err = json.Unmarshal(one, &in)
		}
		if err == nil {
			continue
		}
		if tooLong(err, body[name]) {
			fail(w, r, &domain.RefusalError{
				Code: domain.CodeValidationFailed, Detail: "a number is out of range",
				Fields: []domain.FieldProblem{{Field: name, Code: domain.FieldOutOfRange, Problem: "is a number past what the field can hold"}},
			})
		} else {
			badParameter(w, r, name, domain.FieldWrongType, name+" does not have the type the row takes.")
		}
		return in, false
	}
	return in, true
}

// tooLong says whether err is that of a whole number past int64 in a whole-number field.
func tooLong(err error, value json.RawMessage) bool {
	var typeErr *json.UnmarshalTypeError
	if !errors.As(err, &typeErr) || typeErr.Type.String() != "int64" {
		return false
	}
	_, err = strconv.ParseInt(string(value), 10, 64)
	return errors.Is(err, strconv.ErrRange)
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
