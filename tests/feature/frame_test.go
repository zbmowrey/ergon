package feature_test

import (
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/tests"
)

// The frame (07#2, W5-01): the List at /tasks carries the count of tasks in each status, a live
// prop on the instance channel, and / sends a signed-in user there.

func TestTheListPageCarriesTheCountsByStatus(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)

	page := client.Get("/tasks").AssertOK().AssertInertia("Tasks")
	counts, ok := pageObject(t, page.Body).Props["counts"].(map[string]any)
	if !ok || len(counts) != 9 {
		t.Fatalf("counts: want every one of the 9 statuses, got %v", pageObject(t, page.Body).Props["counts"])
	}
	before, _ := counts["inbox"].(float64)
	fileTask(t, client)
	page.ReloadOnly("counts").AssertOK().AssertProp("counts.inbox", int(before)+1)
}

func TestTheCountsListenOnTheInstanceChannel(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	listeners := pageObject(t, client.ActingAs(&user).Get("/tasks").AssertOK().Body).LiveProps["counts"].Listeners
	if len(listeners) != 1 || listeners[0].Channel.Name != "ergon.instance" || listeners[0].Events[0] != "signal" {
		t.Errorf("counts listens on %+v; want the signal event on private ergon.instance", listeners)
	}
}

func TestTheHomeOfASignedInUserIsTheList(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).WithoutRedirects().Get("/").AssertRedirect("/tasks")
	client.WithoutRedirects().Get("/tasks").AssertRedirect("/login")
}
