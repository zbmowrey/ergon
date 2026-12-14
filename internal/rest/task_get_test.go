package rest_test

import (
	"net/http"
	"testing"
)

// TestTaskGetSummaryViewOverREST: view=summary answers the summary view, nulls sent; a view it
// does not know, or include beside it, is 400 naming the parameter; an unknown key names the
// closest keys (P-20).
func TestTaskGetSummaryViewOverREST(t *testing.T) {
	a := newAPI(t)
	if res := a.create(`{"title":"Sum"}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", res.StatusCode, res.Body)
	}
	got := a.do(http.MethodGet, "/api/v1/tasks/ERG-1?view=summary", "", nil)
	view := decode(t, got)
	if got.StatusCode != http.StatusOK || view["key"] != "ERG-1" || view["status_note"] != nil || view["truncated"] != false {
		t.Errorf("summary: %d %v", got.StatusCode, view)
	}
	if _, ok := view["status_note"]; !ok {
		t.Error("the summary left out a null (API-01 sends them)")
	}
	for _, path := range []string{"/api/v1/tasks/ERG-1?view=short", "/api/v1/tasks/ERG-1?view=summary&include=links"} {
		if res := a.do(http.MethodGet, path, "", nil); res.StatusCode != http.StatusBadRequest || decode(t, res)["code"] != "invalid_parameter" {
			t.Errorf("%s: %d %s", path, res.StatusCode, res.Body)
		}
	}
	missing := decode(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-5", "", nil))
	if closest, _ := missing["closest"].([]any); missing["code"] != "not_found" || len(closest) != 1 || closest[0] != "ERG-1" {
		t.Errorf("not_found: %v", missing)
	}
}
