package transport

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Config is what transport is given once, by the composition root (SP-8).
type Config struct {
	// Token is the environment's bearer value, kept for one release beside credentials (P2-h);
	// empty accepts none.
	Token string
	// Actor is the actor a request with that token speaks as, with no scopes.
	Actor uuid.UUID
	// Verify is the core's token verifier (MCP-12): the identity a credential's secret speaks as,
	// or a *domain.NotAuthenticatedError. Nil accepts no credential.
	Verify func(ctx context.Context, secret string) (domain.Identity, error)
	// OnActor, when set, is called with the actor the guard let through; the context it
	// returns is the one the request goes on with. The shell uses it to put the actor id on
	// every log line of the request (S-19 criterion 1), so transport needs no logger.
	OnActor func(ctx context.Context, actor uuid.UUID) context.Context
	// Rates, when set, limits each actor's calls and the calls with no valid token (04#11); one
	// value shared by REST and MCP, so an actor's rate is one whatever the surface.
	Rates *Rates
	// OnTool, when set, is told of each MCP tool call: the tool's name (or "unknown" for a
	// name the server does not offer) and its outcome, ok, refused or error (10#7).
	OnTool func(tool, outcome string)
	// AppURL is the instance's one https name (APP_URL, 01#10): links to the dashboard are built
	// from it (P-01, P-20). Empty gives links relative to the host the caller reached.
	AppURL string
}

type (
	requestIDKey struct{}
	identityKey  struct{}
)

// RequestIDHeader carries the request id on every answer (04#2). Ergon makes the id; it does
// not take the caller's.
const RequestIDHeader = "X-Request-Id"

// RequestID gives every request an id, sets it on the answer and puts it in the context. It
// goes outermost, so even a 401 carries it. An id the shell already put in the context (with
// WithRequestID: the framework's, which its log lines carry) is kept, so the answer, the log
// lines and the caller record share one id (W1-16b); otherwise a new one is made.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := RequestIDFrom(r.Context())
		if id == "" {
			id = uuid.Must(uuid.NewV7()).String()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// WithRequestID returns ctx carrying id as the request id, for RequestID to keep.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFrom returns the id RequestID gave the request, or "".
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// IdentityFrom returns the identity the guard let through, and whether it let one through.
func IdentityFrom(ctx context.Context) (domain.Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(domain.Identity)
	return id, ok
}

// Caller builds the caller record for a request that passed the guard (01#6 step 1). A
// request that did not pass it gets a caller with no actor, which the core refuses.
func Caller(r *http.Request, surface domain.Surface) domain.Caller {
	id, _ := IdentityFrom(r.Context())
	return domain.Caller{
		ActorID:        id.Actor,
		Scopes:         id.Scopes,
		Credential:     id.Credential,
		Surface:        surface,
		RequestID:      RequestIDFrom(r.Context()),
		IdempotencyKey: r.Header.Get(IdempotencyKeyHeader),
		SessionRef:     r.Header.Get(SessionRefHeader),
		WorkerLabel:    r.Header.Get(WorkerLabelHeader),
		Replayed:       replayNoteFrom(r.Context()),
	}
}

// IdempotencyKeyHeader carries a write's idempotency key over REST (04#4).
const IdempotencyKeyHeader = "Idempotency-Key"

// replayNoteKey keys the note WithReplayNote puts in a request's context.
type replayNoteKey struct{}

// WithReplayNote returns ctx carrying a note that Caller hands the core, which marks it when it
// answers the call from its idempotency key's record (IK-4), and a function that reads the note.
func WithReplayNote(ctx context.Context) (context.Context, func() bool) {
	replayed := new(bool)
	return context.WithValue(ctx, replayNoteKey{}, replayed), func() bool { return *replayed }
}

func replayNoteFrom(ctx context.Context) *bool {
	replayed, _ := ctx.Value(replayNoteKey{}).(*bool)
	return replayed
}

// The session context a caller states about itself on any call (04#3.3, rule A-2).
const (
	SessionRefHeader  = "Ergon-Session-Ref"
	WorkerLabelHeader = "Ergon-Worker-Label"
)
