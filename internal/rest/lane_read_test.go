package rest_test

import (
	"net/http"
	"testing"
)

func TestLaneListAndATaskIntoNoLane(t *testing.T) {
	a := newAPI(t)
	res := a.do(http.MethodGet, "/api/v1/lanes", "", nil)
	if items, _ := decode(t, res)["items"].([]any); res.StatusCode != http.StatusOK || len(items) != 1 {
		t.Fatalf("GET /lanes: %d %s", res.StatusCode, res.Body)
	}
	if res := a.do(http.MethodGet, "/api/v1/lanes?include_archived=yes", "", nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a bad include_archived: %d", res.StatusCode)
	}
	if res := asDisabled(t).do(http.MethodGet, "/api/v1/lanes", "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("GET /lanes as a disabled actor: %d", res.StatusCode)
	}
	if res := a.create(`{"title":"x","lane":"nowhere"}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("a task into no lane: %d %s", res.StatusCode, res.Body)
	}
}
