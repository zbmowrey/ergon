package rest_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
)

// TestO19_AC2_GetViewsListsEachViewWithItsQuery: GET /views lists the built-in views and the saved
// ones in menu order with their slug and query exactly as saved, so Conductor can link to one
// (/views/<slug>); a caller without read is refused, and only POST writes a view on REST (W6-03d).
func TestO19_AC2_GetViewsListsEachViewWithItsQuery(t *testing.T) {
	h := harness.NewCore(t)
	a := api{t: t, h: rest.New(h.Core, cfg)}
	at := domain.ViewsBuiltAt()
	if err := h.Store.PutView(context.Background(), domain.View{
		ID: uuid.New(), Slug: "opus-board", Name: "Opus board", Kind: domain.ViewBoard, Query: "lane=opus&tag=b%20c",
		Position: 3, CreatedAt: at, UpdatedAt: at, Version: 1,
	}); err != nil {
		t.Fatalf("PutView: %v", err)
	}
	res := a.do(http.MethodGet, "/api/v1/views", "", nil)
	items, _ := decode(t, res)["items"].([]any)
	if res.StatusCode != http.StatusOK || len(items) != 4 {
		t.Fatalf("GET /views: %d %s", res.StatusCode, res.Body)
	}
	want := []string{"stuck", "active", "all-open", "opus-board"}
	for i, item := range items {
		v, _ := item.(map[string]any)
		if v["slug"] != want[i] {
			t.Errorf("item %d is %v; want %s", i, v["slug"], want[i])
		}
	}
	if last, _ := items[3].(map[string]any); last["query"] != "lane=opus&tag=b%20c" || last["builtin"] != false || last["kind"] != "board" {
		t.Errorf("the saved view reads %v", last)
	}
	if res := asDisabled(t).do(http.MethodGet, "/api/v1/views", "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("GET /views as a disabled actor: %d", res.StatusCode)
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if res := a.do(method, "/api/v1/views", "application/json", nil); res.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s /views: %d; only POST writes a view", method, res.StatusCode)
		}
	}
}

// TestPostViewsSavesAView: POST /views creates a view (201) that GET /views then lists, replaces it
// at the version read (200), refuses a second view whose name makes the same slug (409 duplicate)
// and a stale version (409), and refuses a caller without admin (403) (W6-03d).
func TestPostViewsSavesAView(t *testing.T) {
	a := asOwner(t)
	body := `{"name":"Marching order","kind":"list","query":"tag=marching-order","reason":"triage"}`
	created := a.do(http.MethodPost, "/api/v1/views", "application/json", strings.NewReader(body))
	v := decode(t, created)
	if created.StatusCode != http.StatusCreated || v["slug"] != "marching-order" || v["query"] != "tag=marching-order" || v["version"] != float64(1) {
		t.Fatalf("POST /views: %d %s", created.StatusCode, created.Body)
	}
	items, _ := decode(t, a.do(http.MethodGet, "/api/v1/views", "", nil))["items"].([]any)
	if last, _ := items[len(items)-1].(map[string]any); last["id"] != v["id"] {
		t.Errorf("GET /views does not end with the new view: %v", items)
	}
	wantProblem(t, a.do(http.MethodPost, "/api/v1/views", "application/json", strings.NewReader(body)), http.StatusConflict, "duplicate")
	id, _ := v["id"].(string)
	replace := `{"id":"` + id + `","expected_version":1,"name":"Marching order","kind":"board","query":"tag=marching-order"}`
	replaced := a.do(http.MethodPost, "/api/v1/views", "application/json", strings.NewReader(replace))
	if r := decode(t, replaced); replaced.StatusCode != http.StatusOK || r["kind"] != "board" || r["version"] != float64(2) {
		t.Errorf("replace: %d %s", replaced.StatusCode, replaced.Body)
	}
	stale := strings.Replace(replace, `"kind":"board"`, `"kind":"list"`, 1)
	wantProblem(t, a.do(http.MethodPost, "/api/v1/views", "application/json", strings.NewReader(stale)), http.StatusConflict, "version_conflict")
	wantProblem(t, newAPI(t).do(http.MethodPost, "/api/v1/views", "application/json", strings.NewReader(body)), http.StatusForbidden, "forbidden")
}
