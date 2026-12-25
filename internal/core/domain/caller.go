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
// the context (docs/03-definition-of-done.md section 5.2). SessionRef and WorkerLabel are the
// session context the caller states about itself (A-2): recorded on its events as stated, never
// used to decide whether a call is allowed. on_behalf_of comes with relay (W2-14).
type Caller struct {
	ActorID uuid.UUID
	// Scopes are the scopes of the token the call came with; nil for a call with no token (the
	// dashboard's session, the ticks), which the actor's capabilities alone decide (04#3.2).
	Scopes []Capability
	// Credential is the credential the call came with; uuid.Nil for none.
	Credential uuid.UUID
	// OnBehalfOf is the handle the caller speaks for (rule A-3): "" for itself, or the owner's,
	// which needs relay and an operation that lists relay (OP-8).
	OnBehalfOf     string
	Surface        Surface
	RequestID      string
	IdempotencyKey string
	SessionRef     string
	WorkerLabel    string
	// Passkey is the passkey's answer that came with a dashboard call; nil for none. Only the pages
	// set it: REST and MCP have no argument for it (02#11.1).
	Passkey *PasskeyAssertion
	// Replayed, when not nil, is set by the pipeline when it answers the call from its idempotency
	// key's record instead of running it (IK-4): REST sends Idempotent-Replay from it.
	Replayed *bool
}

// SessionMax is the longest session_ref or worker_label an event keeps.
const SessionMax = 200

// CheckSession refuses a session context the events cannot keep: more than 200 characters, or
// not one line of UTF-8.
func CheckSession(c Caller) error {
	var p problems
	for _, f := range []struct{ name, value string }{{"session_ref", c.SessionRef}, {"worker_label", c.WorkerLabel}} {
		if f.value != "" {
			p.add(f.name, lineProblem(&f.value, SessionMax))
		}
	}
	return p.refusal("session context")
}
