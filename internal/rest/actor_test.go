package rest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// asOwner is the API with the token speaking as the owner, who holds admin.
func asOwner(t *testing.T) api {
	return api{t: t, h: rest.New(harness.NewCore(t).Core, transport.Config{Token: "t", Actor: domain.OwnerActorID()})}
}

const workerBody = `{"display_name":"Worker one","kind":"agent","agent_kind":"claude-code","capabilities":["read","consume"]}`

func TestActorWriteRoutes(t *testing.T) {
	a := asOwner(t)
	for i, c := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPut, "/actors/worker-1", workerBody, http.StatusCreated},
		{http.MethodPut, "/actors/worker-1", `{"display_name":"W1","kind":"agent","agent_kind":"claude-code","capabilities":["read"],"reason":"narrow"}`, http.StatusOK},
		{http.MethodPost, "/actors/worker-1/disable", "", http.StatusOK},
		{http.MethodPost, "/actors/worker-1/disable", `{"reason":"again"}`, http.StatusOK},
		{http.MethodPut, "/actors/Worker", workerBody, http.StatusUnprocessableEntity},
		{http.MethodPut, "/actors/w", `{"reason":7}`, http.StatusBadRequest},
		{http.MethodPut, "/actors/w", `{"kind":7}`, http.StatusBadRequest},
		{http.MethodPost, "/actors/nobody/disable", "", http.StatusNotFound},
		{http.MethodPost, "/actors/owner/disable", "[", http.StatusBadRequest},
	} {
		ct := map[bool]string{true: "application/json"}[c.body != ""]
		if res := a.do(c.method, "/api/v1"+c.path, ct, strings.NewReader(c.body)); res.StatusCode != c.status {
			t.Errorf("%d: %s %s: %d %s, want %d", i, c.method, c.path, res.StatusCode, res.Body, c.status)
		}
	}
	got, _ := decode(t, a.do(http.MethodGet, "/api/v1/actors/me", "", nil))["actor"].(map[string]any)
	items, _ := decode(t, a.do(http.MethodGet, "/api/v1/actors", "", nil))["items"].([]any)
	if w, _ := items[12].(map[string]any); got["is_owner"] != true || w["handle"] != "worker-1" || fmt.Sprint(w["capabilities"]) != "[read]" || w["disabled_at"] == nil {
		t.Errorf("me %v; worker-1 %v", got, w)
	}
	// S-32 criterion 5 on this layer: an agent without admin changes nothing.
	if res := newAPI(t).do(http.MethodPut, "/api/v1/actors/worker-1", "application/json", strings.NewReader(workerBody)); res.StatusCode != http.StatusForbidden {
		t.Errorf("an agent's actor.save: %d %s", res.StatusCode, res.Body)
	}
}
