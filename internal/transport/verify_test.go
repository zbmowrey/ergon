package transport_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// verifying is cfg with a verifier that knows one secret, and fails on another.
func verifying() transport.Config {
	c := cfg
	c.Verify = func(_ context.Context, secret string) (domain.Identity, error) {
		switch secret {
		case "good":
			return domain.Identity{Actor: cfg.Actor, Credential: cfg.Actor, Scopes: []domain.Capability{domain.CapRead}}, nil
		case "broken":
			return domain.Identity{}, errors.New("the store is down")
		}
		return domain.Identity{}, &domain.NotAuthenticatedError{Detail: "The bearer token was revoked."}
	}
	return c
}

func guarded(c transport.Config, token string) (*caught, *httptest.ResponseRecorder) {
	next := &caught{}
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	transport.RequestID(transport.Guard(c)(next)).ServeHTTP(rec, req)
	return next, rec
}

func TestGuardTurnsACredentialIntoTheCallerWithItsScopes(t *testing.T) {
	next, rec := guarded(verifying(), "good")
	if !next.called || rec.Code != http.StatusNoContent {
		t.Fatalf("refused: %d", rec.Code)
	}
	if next.caller.ActorID != cfg.Actor || !reflect.DeepEqual(next.caller.Scopes, []domain.Capability{domain.CapRead}) {
		t.Errorf("caller %+v", next.caller)
	}
	if next, _ := guarded(verifying(), cfg.Token); !next.called || next.caller.Scopes != nil {
		t.Errorf("the environment's token: called %v, scopes %v; want no scopes (P2-h)", next.called, next.caller.Scopes)
	}
}

func TestGuardAnswersTheVerifiersRefusal401AndItsFailure500(t *testing.T) {
	for token, want := range map[string]struct {
		status       int
		code, detail string
	}{
		"revoked": {http.StatusUnauthorized, "unauthenticated", "The bearer token was revoked."},
		"broken":  {http.StatusInternalServerError, "internal", "Something failed inside Ergon while checking the token; retry, or report the request id."},
	} {
		next, rec := guarded(verifying(), token)
		res := rec.Result()
		p := problem(t, res)
		_ = res.Body.Close()
		if next.called || res.StatusCode != want.status || p["code"] != want.code || p["detail"] != want.detail {
			t.Errorf("%s: %d %v", token, res.StatusCode, p)
		}
	}
}
