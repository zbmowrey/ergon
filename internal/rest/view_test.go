package rest_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
)

// TestO19_AC2_GetViewsListsEachViewWithItsQuery: GET /views lists the built-in views and the saved
// ones in menu order with their slug and query exactly as saved, so Conductor can link to one
// (/views/<slug>); a caller without read is refused, and nothing writes a view on REST (W6-03).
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
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if res := a.do(method, "/api/v1/views", "application/json", nil); res.StatusCode != http.StatusMethodNotAllowed && res.StatusCode != http.StatusNotFound {
			t.Errorf("%s /views: %d; views are written on the dashboard only", method, res.StatusCode)
		}
	}
}
