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
	leaseBounds(t, put)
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

// leaseBounds: a lane's lease is at most 86400 seconds, and a longer one is refused with its field
// named (ERG-2287).
func leaseBounds(t *testing.T, put func(key, body string) *reply) {
	t.Helper()
	if res := put("fable", `{"name":"Fable 5","guarded":true,"lease_seconds":86400}`); res.StatusCode != http.StatusOK || decode(t, res)["lease_seconds"] != 86400.0 {
		t.Errorf("a lease of a day: %d %s", res.StatusCode, res.Body)
	}
	for _, long := range []string{"86401", "9223372036854775807", "99999999999999999999", "-99999999999999999999"} {
		p := wantProblem(t, put("fable", `{"name":"Fable 5","guarded":true,"lease_seconds":`+long+`}`), http.StatusUnprocessableEntity, "validation_failed")
		errs, _ := p["errors"].([]any)
		if len(errs) != 1 {
			t.Fatalf("a lease of %s: %v", long, p)
		}
		if first, _ := errs[0].(map[string]any); first["field"] != "lease_seconds" || first["code"] != "out_of_range" {
			t.Errorf("a lease of %s: %v", long, first)
		}
	}
}
