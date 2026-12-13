// Package services is the composition root of the shell: it builds the core with its ports
// and hands the shell what it needs (callers, REST and MCP handlers, metrics).
package services

import (
	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The callers the shell hands the core for its own surfaces: the dashboard and the ticks.

// UserCaller is a signed-in dashboard user's caller: the actor the login user row names (SP-10,
// decision W2-18a), with surface ui. An id that does not parse names no actor, so the core
// refuses the call (forbidden) rather than the shell guessing who it is.
func UserCaller(actorID, requestID string) domain.Caller {
	id, err := uuid.Parse(actorID)
	if err != nil {
		id = uuid.Nil
	}
	return domain.Caller{ActorID: id, Surface: domain.SurfaceUI, RequestID: requestID}
}

// SystemCaller is the caller of the ticks: the system actor (A-4).
func SystemCaller(requestID string) domain.Caller {
	return domain.Caller{ActorID: domain.SystemActorID(), Surface: domain.SurfaceSystem, RequestID: requestID}
}

// ParseID reads an id from a route or channel parameter, so the shell need not import uuid.
func ParseID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
