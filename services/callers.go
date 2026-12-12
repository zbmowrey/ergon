// Package services is the composition root of the shell: it builds the core with its ports
// and hands the shell what it needs (callers, REST and MCP handlers, metrics).
package services

import (
	"strconv"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The callers the shell hands the core in phase 1, before the actors table (S-02) and the
// login-to-actor mapping (SP-10). Actor ids are name-based UUIDs, so each is stable (W1-09d).

var actorSpace = uuid.MustParse("6f1c7f0e-2d0b-5c43-9a55-6b0d8b7e5a21") //nolint:gochecknoglobals // a constant-like namespace UUID derived once; it cannot be a const

// UserCaller is a signed-in dashboard user's caller.
func UserCaller(userID int64, requestID string) domain.Caller {
	return domain.Caller{
		ActorID:   uuid.NewSHA1(actorSpace, []byte("user:"+strconv.FormatInt(userID, 10))),
		Surface:   domain.SurfaceUI,
		RequestID: requestID,
	}
}

// SystemCaller is the caller of the ticks.
func SystemCaller(requestID string) domain.Caller {
	return domain.Caller{
		ActorID:   uuid.NewSHA1(actorSpace, []byte("system")),
		Surface:   domain.SurfaceSystem,
		RequestID: requestID,
	}
}

// ParseID reads an id from a route or channel parameter, so the shell need not import uuid.
func ParseID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
