package feature_test

import (
	"net/url"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// TestO12_AC4_TheDashboardSavesAndRefusesANameInUse: the dashboard's Save form calls view.save
// (W6-03): a save writes a view and goes back to the page it came from (a path on this site, else
// the List), a second one under the same name is refused and writes nothing, a form with no name
// or an id that is no id changes nothing, and Save with the id and version replaces the view.
func TestO12_AC4_TheDashboardSavesAndRefusesANameInUse(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	core := services.From(ctx).Core
	list := func() []domain.View {
		all, err := core.ListViews(ctx, ownerCaller)
		if err != nil {
			t.Fatalf("view.list: %v", err)
		}
		return all
	}
	client.Post("/views", url.Values{"name": {"Opus board"}, "kind": {"board"}, "query": {"lane=opus"}, "back": {"/board?lane=opus"}}).
		AssertStatus(302).AssertRedirect("/board?lane=opus")
	client.Post("/views", url.Values{"name": {"Mine"}, "kind": {"list"}, "back": {"//evil.example"}}).AssertStatus(302).AssertRedirect("/tasks")
	saved := list()
	mine := saved[len(saved)-1]
	if saved[len(saved)-2].Query != "lane=opus" || mine.Name != "Mine" {
		t.Fatalf("views after two saves: %+v", saved)
	}
	for _, form := range []url.Values{
		{"name": {"opus board"}, "kind": {"list"}},
		{"kind": {"list"}},
		{"id": {"nope"}, "expected_version": {"1"}, "name": {"Mine"}, "kind": {"list"}},
	} {
		client.Post("/views", form).AssertStatus(302)
	}
	if got := list(); len(got) != len(saved) || got[len(got)-1] != mine {
		t.Errorf("refused saves changed the views: %+v", got)
	}
	client.Post("/views", url.Values{"id": {mine.ID.String()}, "expected_version": {"1"}, "name": {"Mine"}, "kind": {"board"}, "query": {"by=lane"}}).AssertStatus(302)
	if got := list(); got[len(got)-1].Kind != domain.ViewBoard || got[len(got)-1].Query != "by=lane" {
		t.Errorf("Save with the id did not replace Mine: %+v", got[len(got)-1])
	}
}
