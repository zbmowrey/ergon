package transport

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Config is what transport is given once, by the composition root (SP-8).
type Config struct {
	// Token is the one bearer value phase 1 accepts (docs/11-roadmap.md section 4.2: one value
	// from the environment). Real tokens, hashed and scoped, are S-02 in phase 2. An empty
	// Token refuses every request.
	Token string
	// Actor is the actor a request with that token speaks as.
	Actor uuid.UUID
}

type (
	requestIDKey struct{}
	actorKey     struct{}
)

// RequestIDHeader carries the request id on every answer (04#2). Ergon makes the id; it does
// not take the caller's.
const RequestIDHeader = "X-Request-Id"

// RequestID gives every request a new id, sets it on the answer and puts it in the context.
// It goes outermost, so even a 401 carries it.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.Must(uuid.NewV7()).String()
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the id RequestID gave the request, or "".
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// ActorFrom returns the actor the guard let through, and whether it let one through.
func ActorFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(actorKey{}).(uuid.UUID)
	return id, ok
}

// Caller builds the caller record for a request that passed the guard (01#6 step 1). A
// request that did not pass it gets a caller with no actor, which the core refuses.
func Caller(r *http.Request, surface domain.Surface) domain.Caller {
	actor, _ := ActorFrom(r.Context())
	return domain.Caller{
		ActorID:        actor,
		Surface:        surface,
		RequestID:      RequestIDFrom(r.Context()),
		IdempotencyKey: r.Header.Get("Idempotency-Key"),
	}
}
