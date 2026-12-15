package feature_test

import (
	"net/url"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// TestO12_AC4_TheDashboardSavesDeletesAndRefusesANameInUse: the dashboard's view forms call the
// core (W6-03): a save writes a view, a second one under the same name is refused and writes
// nothing, a default and a move take effect, and deleting a view leaves the others as they were.
func TestO12_AC4_TheDashboardSavesDeletesAndRefusesANameInUse(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	list := func() map[string]domain.View {
		all, err := core.ListViews(ctx, ownerCaller)
		if err != nil {
			t.Fatalf("view.list: %v", err)
		}
		out := map[string]domain.View{}
		for _, v := range all {
			out[v.Slug] = v
		}
		return out
	}
	client.WithoutRedirects().Post("/views", url.Values{"name": {"Opus board"}, "kind": {"board"}, "query": {"lane=opus"}, "back": {"/board?lane=opus"}}).
		AssertStatus(302).AssertRedirect("/board?lane=opus")
	client.WithoutRedirects().Post("/views", url.Values{"name": {"Mine"}, "kind": {"list"}, "back": {"//evil.example"}}).
		AssertStatus(302).AssertRedirect("/tasks")
	saved := list()
	if saved["opus-board"].Query != "lane=opus" || saved["mine"].Kind != domain.ViewList {
		t.Fatalf("views after two saves: %+v", saved)
	}
	client.WithoutRedirects().Post("/views", url.Values{"name": {"opus board"}, "kind": {"list"}}).AssertStatus(302)
	if len(list()) != len(saved) {
		t.Errorf("a refused save wrote a view")
	}
	id := saved["opus-board"].ID.String()
	client.WithoutRedirects().Post("/views/"+id+"/default", url.Values{}).AssertStatus(302)
	client.WithoutRedirects().Post("/views/"+id+"/move", url.Values{"position": {"0"}}).AssertStatus(302)
	if v := list()["opus-board"]; !v.IsDefault || v.Position != 0 {
		t.Errorf("after default and move: %+v", v)
	}
	before := list()
	client.WithoutRedirects().Post("/views/"+saved["mine"].ID.String()+"/delete", url.Values{}).AssertStatus(302)
	after := list()
	delete(before, "mine")
	if len(after) != len(before) || after["opus-board"] != before["opus-board"] || after["stuck"] != before["stuck"] {
		t.Errorf("deleting Mine changed the others: %+v", after)
	}
	client.WithoutRedirects().Post("/views/nope/delete", url.Values{}).AssertStatus(302)
	if len(list()) != len(after) {
		t.Errorf("a delete of no view changed the views")
	}
}
