package rest_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/zbmowrey/ergon/internal/harness"
)

// asDisabled is the API with the token speaking as a disabled agent: every call is refused.
func asDisabled(t *testing.T) api {
	h := harness.NewCore(t)
	gone := harness.Agent(0)
	gone.DisabledAt = new(harness.Epoch)
	if err := h.Store.PutActor(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	return as(t, h, harness.NewCore(t), gone.ID) // the guard of h would refuse the token first (401)
}

func TestActorListAndMeOverREST(t *testing.T) {
	a := newAPI(t)
	list := a.do(http.MethodGet, "/api/v1/actors", "", nil)
	items, _ := decode(t, list)["items"].([]any)
	if list.StatusCode != http.StatusOK || len(items) != 13 {
		t.Fatalf("list: %d, %d items (owner, smoke, system, ten agents)", list.StatusCode, len(items))
	}
	first, _ := items[0].(map[string]any)
	if first["handle"] != "agent-0" || first["last_seen_at"] != nil {
		t.Errorf("first: %v (nulls are sent, API-01)", first)
	}
	for _, path := range []string{"/api/v1/actors", "/api/v1/actors/me"} {
		if res := asDisabled(t).do(http.MethodGet, path, "", nil); res.StatusCode != http.StatusForbidden {
			t.Errorf("GET %s as a disabled actor: %d", path, res.StatusCode)
		}
	}
	me := a.do(http.MethodGet, "/api/v1/actors/me", "", nil)
	got := decode(t, me)
	credential, _ := got["credential"].(map[string]any)
	if actor, _ := got["actor"].(map[string]any); me.StatusCode != http.StatusOK || actor["handle"] != "agent-0" || actor["is_owner"] != false || credential["name"] != "sign-in" {
		t.Fatalf("me: %d %v", me.StatusCode, got)
	}
}
