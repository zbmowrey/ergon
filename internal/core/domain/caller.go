package domain

import "github.com/google/uuid"

// Surface is where a call came in (docs/01-architecture.md section 6, step 1).
type Surface string

// The four surfaces.
const (
	SurfaceAPI    Surface = "api"
	SurfaceMCP    Surface = "mcp"
	SurfaceUI     Surface = "ui"
	SurfaceSystem Surface = "system"
)

// Caller is the record every operation takes as an explicit argument, never from a global or
// the context (docs/03-definition-of-done.md section 5.2). It carries what the operations so far
// need; on_behalf_of and the stated session context come with the actors (W2-13, W2-14).
type Caller struct {
	ActorID        uuid.UUID
	Surface        Surface
	RequestID      string
	IdempotencyKey string
}
