package transport

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Guard is the bearer check REST and MCP share (AR-04, MCP-12): plain middleware, so it
// behaves the same under a test server, in the binary and behind any router. A missing bearer,
// or one that speaks for no one (malformed, unknown, expired, revoked, a disabled actor's) gets
// the same 401 problem with WWW-Authenticate: Bearer; only the detail differs (04#3.1, S-02
// criterion 5). cfg.Token, when set, is compared by its SHA-256 in constant time and speaks as
// cfg.Actor with no scopes: a seam for tests, which the binary never sets (W2-20); any other
// bearer goes to cfg.Verify, the core's token verifier.
func Guard(cfg Config) func(http.Handler) http.Handler {
	want := sha256.Sum256([]byte(cfg.Token))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearer(r.Header.Get("Authorization"))
			got := sha256.Sum256([]byte(token))
			var id domain.Identity
			switch {
			case !ok:
				unauthenticated(w, r, cfg.Rates, "Send a bearer token in the Authorization header.")
				return
			case cfg.Token != "" && subtle.ConstantTimeCompare(got[:], want[:]) == 1:
				id = domain.Identity{Actor: cfg.Actor}
			case cfg.Verify == nil:
				unauthenticated(w, r, cfg.Rates, "The bearer token is not valid.")
				return
			default:
				var err error
				if id, err = cfg.Verify(r.Context(), token); err != nil {
					refuse(w, r, cfg.Rates, err)
					return
				}
			}
			ctx := context.WithValue(r.Context(), identityKey{}, id)
			if cfg.OnActor != nil {
				ctx = cfg.OnActor(ctx, id.Actor)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// refuse answers a verifier's error: 401 for a token that speaks for no one, else 500.
func refuse(w http.ResponseWriter, r *http.Request, rates *Rates, err error) {
	if na, ok := errors.AsType[*domain.NotAuthenticatedError](err); ok {
		unauthenticated(w, r, rates, na.Detail)
		return
	}
	slog.ErrorContext(r.Context(), "transport: the token could not be checked", "error", err)
	WriteProblem(w, r, Problem{
		Status: http.StatusInternalServerError, Code: CodeInternal,
		Detail: "Something failed inside Ergon while checking the token; retry, or report the request id.",
	})
}

// bearer returns the token of an "Authorization: Bearer <token>" value (the scheme is
// case-insensitive, RFC 9110 section 11.1).
func bearer(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

func unauthenticated(w http.ResponseWriter, r *http.Request, rates *Rates, detail string) {
	if rates != nil {
		d := rates.Take(ClassUnauthenticated, clientAddress(r))
		d.Headers(w.Header())
		if !d.Allowed {
			WriteProblem(w, r, d.Limited())
			return
		}
	}
	w.Header().Set("WWW-Authenticate", "Bearer")
	WriteProblem(w, r, Problem{Status: http.StatusUnauthorized, Code: CodeUnauthenticated, Detail: detail})
}
