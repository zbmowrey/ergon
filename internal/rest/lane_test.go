package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestLaneRoutes(t *testing.T) {
	a := asOwner(t)
	put := func(key, body string) *reply {
		return a.do(http.MethodPut, "/api/v1/lanes/"+key, "application/json", strings.NewReader(body))
	}
	if res := put("fable", `{"name":"Fable","guarded":true}`); res.StatusCode != http.StatusCreated || decode(t, res)["guarded"] != true {
		t.Fatalf("create: %d %s", res.StatusCode, res.Body)
	}
	if res := put("opus", `{"name":"Opus","accepts_from":["fable"]}`); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("LN-3: %d %s", res.StatusCode, res.Body)
	}
	if res := put("fable", `{"name":"Fable 5","guarded":true,"reason":"rename"}`); res.StatusCode != http.StatusOK || decode(t, res)["name"] != "Fable 5" {
		t.Errorf("change: %d %s", res.StatusCode, res.Body)
	}
	if res := put("fable", "{"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", res.StatusCode)
	}
	if res := a.do(http.MethodPost, "/api/v1/lanes/fable/archive", "", nil); res.StatusCode != http.StatusOK || decode(t, res)["archived_at"] == nil {
		t.Errorf("archive: %d %s", res.StatusCode, res.Body)
	}
	if res := a.do(http.MethodPost, "/api/v1/lanes/fable/archive", "application/json", strings.NewReader("[")); res.StatusCode != http.StatusBadRequest {
		t.Errorf("archive with a bad body: %d", res.StatusCode)
	}
	if res := a.do(http.MethodPost, "/api/v1/lanes/nowhere/archive", "", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("archive nowhere: %d", res.StatusCode)
	}
	for q, n := range map[string]int{"": 1, "?include_archived=true": 2} {
		res := a.do(http.MethodGet, "/api/v1/lanes"+q, "", nil)
		if items, _ := decode(t, res)["items"].([]any); res.StatusCode != http.StatusOK || len(items) != n {
			t.Errorf("GET /lanes%s: %d, %d items, want %d", q, res.StatusCode, len(items), n)
		}
	}
}
