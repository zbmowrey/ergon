// Package services is the composition root of the shell: it builds the core with its ports
// and hands the shell what it needs (callers, REST and MCP handlers, metrics).
package services

import (
	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The callers the shell hands the core for its own surfaces: the dashboard and the ticks.

// UserCaller is a signed-in dashboard user's caller. v1 has one human, the owner (A-5, D-10), so
// the session's login user is the owner actor (SP-10; decision W2-13a).
func UserCaller(requestID string) domain.Caller {
	return domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI, RequestID: requestID}
}

// SystemCaller is the caller of the ticks: the system actor (A-4).
func SystemCaller(requestID string) domain.Caller {
	return domain.Caller{ActorID: domain.SystemActorID(), Surface: domain.SurfaceSystem, RequestID: requestID}
}

// ParseID reads an id from a route or channel parameter, so the shell need not import uuid.
func ParseID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
