package transport_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func guarded(c transport.Config, token string) (*caught, *httptest.ResponseRecorder) {
	next := &caught{}
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	transport.RequestID(transport.Guard(c)(next)).ServeHTTP(rec, req)
	return next, rec
}

func TestGuardTurnsACredentialIntoTheCallerWithItsScopes(t *testing.T) {
	next, rec := guarded(cfg, "good")
	if !next.called || rec.Code != http.StatusNoContent {
		t.Fatalf("refused: %d", rec.Code)
	}
	if next.caller.ActorID != agent || !reflect.DeepEqual(next.caller.Scopes, []domain.Capability{domain.CapRead}) {
		t.Errorf("caller %+v", next.caller)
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
		next, rec := guarded(cfg, token)
		res := rec.Result()
		p := problem(t, res)
		_ = res.Body.Close()
		if next.called || res.StatusCode != want.status || p["code"] != want.code || p["detail"] != want.detail {
			t.Errorf("%s: %d %v", token, res.StatusCode, p)
		}
	}
}
