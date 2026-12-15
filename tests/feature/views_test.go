package feature_test

import (
	"net/url"
	"reflect"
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

// TestTheDashboardMovesAView: the move form puts a view at a new position and no other view
// changes; a position that is missing, no number or below zero, or a view id that is no id,
// changes nothing.
func TestTheDashboardMovesAView(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	core := services.From(ctx).Core
	before, _ := core.ListViews(ctx, ownerCaller)
	path := "/views/" + before[2].ID.String() + "/move"
	for _, c := range []struct {
		path string
		form url.Values
	}{{path, url.Values{}}, {path, url.Values{"position": {"x"}}}, {path, url.Values{"position": {"-1"}}}, {"/views/nope/move", url.Values{"position": {"1"}}}} {
		client.Post(c.path, c.form).AssertStatus(302)
	}
	if got, _ := core.ListViews(ctx, ownerCaller); !reflect.DeepEqual(got, before) {
		t.Errorf("refused moves changed the views: %+v", got)
	}
	client.Post(path, url.Values{"position": {"0"}}).AssertStatus(302)
	after, _ := core.ListViews(ctx, ownerCaller)
	if after[0].ID != before[2].ID || after[0].Position != 0 || after[1] != before[0] || after[2] != before[1] {
		t.Errorf("after moving All open to 0: %+v", after)
	}
}

// TestO12_AC2_TheDashboardDeletesAViewAndLeavesTheOthers: the delete and default forms call the
// core: Mine becomes the default, deleting the other saved view leaves Mine and the built-in views
// as they were, and an id that is no id or names no view changes nothing.
func TestO12_AC2_TheDashboardDeletesAViewAndLeavesTheOthers(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	core := services.From(ctx).Core
	client.Post("/views", url.Values{"name": {"Mine"}, "kind": {"list"}}).AssertStatus(302)
	client.Post("/views", url.Values{"name": {"Gone"}, "kind": {"list"}}).AssertStatus(302)
	all, _ := core.ListViews(ctx, ownerCaller)
	mine, gone := all[len(all)-2], all[len(all)-1]
	client.Post("/views/"+mine.ID.String()+"/default", url.Values{}).AssertStatus(302)
	before, _ := core.ListViews(ctx, ownerCaller)
	client.Post("/views/"+gone.ID.String()+"/delete", url.Values{}).AssertStatus(302)
	none := "00000000-0000-4000-8000-0000000002ff"
	for _, path := range []string{"/views/nope/delete", "/views/" + none + "/delete", "/views/nope/default", "/views/" + none + "/default"} {
		client.Post(path, url.Values{}).AssertStatus(302)
	}
	after, _ := core.ListViews(ctx, ownerCaller)
	if len(after) != len(before)-1 || !reflect.DeepEqual(after, before[:len(before)-1]) || !after[len(after)-1].IsDefault {
		t.Errorf("after deleting Gone:\n got %+v\nwant %+v with Mine the default", after, before[:len(before)-1])
	}
}
