package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// TestO12_AC1_OpeningASavedViewLoadsItsQueryExactly: /views/<slug> goes to the view's page with
// the saved query as it was written, plus the word that names the view; the List reads that
// address (the view word is not a filter).
func TestO12_AC1_OpeningASavedViewLoadsItsQueryExactly(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	client.Post("/views", url.Values{"name": {"Opus board"}, "kind": {"board"}, "query": {"lane=opus&tag=x"}}).AssertStatus(302)

	client.Get("/views/opus-board").AssertRedirect("/board?lane=opus&tag=x&v=opus-board")
	client.Get("/views/stuck").AssertRedirect("/tasks?attention=stuck&sort=status_changed_at&v=stuck")
	client.Get("/tasks?attention=stuck&v=stuck").AssertOK().AssertInertia("Tasks").AssertProp("page.problem", "")
}

// TestO12_AC5_AViewNamingAGoneTagStillOpens: a saved view whose tag no task carries any more opens
// with its query as saved; the List answers without a problem and its tag menu lacks the tag, so the
// filter bar marks it unknown and removable (O-02 criterion 4, BoardFilters.test.tsx O02_AC4).
func TestO12_AC5_AViewNamingAGoneTagStillOpens(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	client.Post("/views", url.Values{"name": {"Gone tag"}, "kind": {"list"}, "query": {"tag=w611-gone"}}).AssertStatus(302)

	client.Get("/views/gone-tag").AssertRedirect("/tasks?tag=w611-gone&v=gone-tag")
	page := pageObject(t, client.Get("/tasks?tag=w611-gone&v=gone-tag").AssertOK().AssertInertia("Tasks").Body).Props
	if p := at(t, page, "page", "problem"); p != "" {
		t.Errorf("the List refused the view: %v", p)
	}
	if strings.Contains(fmt.Sprint(page["tags"]), "w611-gone") {
		t.Errorf("the tag menu %v offers the gone tag, so the filter bar would not mark it unknown", page["tags"])
	}
}

// TestO12_AC3_TheDefaultViewOpensAtTheRoot: with a default view marked, / sends the signed-in owner
// to it; with none it is the List; a guest still sees the sign-in page.
func TestO12_AC3_TheDefaultViewOpensAtTheRoot(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	guest := client.WithoutRedirects()
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	client.Get("/").AssertRedirect("/tasks")
	guest.Get("/").AssertOK().AssertInertia("Login")

	all, err := services.From(ctx).Core.ListViews(ctx, ownerCaller)
	if err != nil {
		t.Fatalf("view.list: %v", err)
	}
	var active domain.View
	for _, v := range all {
		if v.Slug == "active" {
			active = v
		}
	}
	client.Post("/views/"+active.ID.String()+"/default", url.Values{}).AssertStatus(302)
	client.Get("/").AssertRedirect("/board?" + active.Query + "&v=active")
}

// TestO19_AC3_AnUnknownViewIsAPageNotAnError: /views/<nothing> is the "No saved view named" page
// with status 200, and a hidden built-in view is as unknown as one never made (07#3.7).
func TestO19_AC3_AnUnknownViewIsAPageNotAnError(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	client.Get("/views/nothing-here").AssertOK().AssertInertia("ViewMissing").AssertProp("requested", "nothing-here")
}

// TestO19_AC1_TaskWordOpensTheTaskOnAnyAddress: task=<key> on the List, the Board, Waiting and
// Workers opens that task's page (SV-3).
func TestO19_AC1_TaskWordOpensTheTaskOnAnyAddress(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	for _, p := range []string{"/today", "/tasks", "/board", "/waiting", "/workers"} {
		client.Get(p + "?task=ERG-9").AssertRedirect("/t/ERG-9")
	}
}
