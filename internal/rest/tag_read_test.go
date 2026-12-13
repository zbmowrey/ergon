package rest_test

import (
	"net/http"
	"testing"
)

func TestTagListPagesByName(t *testing.T) {
	if res := asDisabled(t).do(http.MethodGet, "/api/v1/tags", "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("GET /tags as a disabled actor: %d", res.StatusCode)
	}
	a := newAPI(t)
	a.create(`{"title":"x","tags":["bug","ci"]}`)
	first := a.do(http.MethodGet, "/api/v1/tags?limit=1", "", nil)
	body := decode(t, first)
	items, _ := body["items"].([]any)
	if first.StatusCode != http.StatusOK || len(items) != 1 || body["next_cursor"] != "bug" {
		t.Fatalf("first page: %d %v", first.StatusCode, body)
	}
	last := decode(t, a.do(http.MethodGet, "/api/v1/tags?cursor=bug", "", nil))
	if items, _ := last["items"].([]any); len(items) != 1 || last["next_cursor"] != nil {
		t.Errorf("last page: %v", last)
	}
	if res := a.do(http.MethodGet, "/api/v1/tags?limit=x", "", nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a bad limit: %d", res.StatusCode)
	}
	if res := a.do(http.MethodGet, "/api/v1/tags?limit=500", "", nil); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("a limit too large: %d", res.StatusCode)
	}
}
