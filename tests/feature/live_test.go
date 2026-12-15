package feature_test

import (
	"net/url"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/tests"
)

// The signed-in page with one live prop (11#4.2, PH-04). These tests run with no socket server
// at all: tests.New sets BROADCAST_CONNECTION=discard (S-16 criterion 3, DOD-S-19).

func TestGuestsAreSentToTheLoginPage(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Get("/live").AssertRedirect("/login")
}

func TestAUserLogsInAndSeesTheLivePage(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/login").AssertOK().AssertInertia("Login")
	client.WithoutRedirects().Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/tasks").
		AssertAuthenticatedAs(&user)

	tasksOn(t, client.Get("/live").AssertOK().AssertInertia("Live").Body)
}

func TestAWrongPasswordIsRefused(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).AssertGuest()
	client.WithoutRedirects().Get("/live").AssertRedirect("/login")
}

func TestThePageWorksWithTheSocketOff(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)

	page := client.Get("/live").AssertOK().AssertInertia("Live")
	before := tasksOn(t, page.Body)
	fileTask(t, client)
	page.ReloadOnly("tasks").AssertOK().AssertProp("tasks", before+1)
}

// The live prop's wiring as the client receives it: the tasks count listens for the signal
// event on the private instance channel.
func TestTheLivePropListensOnTheInstanceChannel(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	res := client.ActingAs(&user).Get("/live").AssertOK()
	page := pageObject(t, res.Body)
	listeners := page.LiveProps["tasks"].Listeners
	if len(listeners) != 1 || listeners[0].Channel.Name != "ergon.instance" || listeners[0].Channel.Type != "private" ||
		len(listeners[0].Events) != 1 || listeners[0].Events[0] != "signal" {
		t.Errorf("tasks listens on %+v; want the signal event on private ergon.instance", listeners)
	}
	if _, ok := page.LiveProps["task"]; ok {
		t.Error("the task prop is live with no ?task= on the page")
	}
}

// R2's server half: with ?task=<id> a second prop listens on that task's channel only, so a
// signal for another task never reaches it.
func TestATaskPropListensOnItsOwnChannelOnly(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	id := fileTask(t, client)

	res := client.Get("/live?task="+id).AssertOK().AssertProp("task.id", id)
	listeners := pageObject(t, res.Body).LiveProps["task"].Listeners
	if len(listeners) != 1 || listeners[0].Channel.Name != "ergon.task."+id || listeners[0].Events[0] != "signal" {
		t.Errorf("task listens on %+v; want only private ergon.task.%s", listeners, id)
	}

	client.Get("/live?task=0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77").AssertOK().AssertProp("task", nil)
	client.Get("/live?task=ERG-1").AssertNotFound()
}

func TestUsersLogOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticated()

	client.WithoutRedirects().Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}
