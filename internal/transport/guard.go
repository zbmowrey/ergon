package transport

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// Guard is the bearer check REST and MCP share (AR-04, MCP-12): plain middleware, so it
// behaves the same under a test server, in the binary and behind any router. A missing,
// malformed or wrong token gets the same 401 problem with WWW-Authenticate: Bearer; only the
// detail differs (04#3.1). The token is compared by its SHA-256, in constant time.
func Guard(cfg Config) func(http.Handler) http.Handler {
	want := sha256.Sum256([]byte(cfg.Token))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearer(r.Header.Get("Authorization"))
			got := sha256.Sum256([]byte(token))
			switch {
			case !ok:
				unauthenticated(w, r, "Send a bearer token in the Authorization header.")
			case cfg.Token == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1:
				unauthenticated(w, r, "The bearer token is not valid.")
			default:
				ctx := context.WithValue(r.Context(), actorKey{}, cfg.Actor)
				if cfg.OnActor != nil {
					ctx = cfg.OnActor(ctx, cfg.Actor)
				}
				next.ServeHTTP(w, r.WithContext(ctx))
			}
		})
	}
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

func unauthenticated(w http.ResponseWriter, r *http.Request, detail string) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	WriteProblem(w, r, Problem{Status: http.StatusUnauthorized, Code: CodeUnauthenticated, Detail: detail})
}
