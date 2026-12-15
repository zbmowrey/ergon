package feature_test

import (
	"net/url"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/tests"
)

// Signing in and out, around the List at /tasks (the skeleton's /live page was retired in W5-12,
// E5.7). These tests run with no socket server at all: tests.New sets
// BROADCAST_CONNECTION=discard (S-16 criterion 3, DOD-S-19).

func TestGuestsAreSentToTheLoginPage(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Get("/tasks").AssertRedirect("/login")
}

func TestTheRetiredLivePageIsGone(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/live").AssertNotFound()
}

func TestAUserLogsInAndSeesTheList(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/login").AssertOK().AssertInertia("Login")
	client.WithoutRedirects().Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/tasks").
		AssertAuthenticatedAs(&user)

	client.Get("/tasks").AssertOK().AssertInertia("Tasks")
}

func TestAWrongPasswordIsRefused(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).AssertGuest()
	client.WithoutRedirects().Get("/tasks").AssertRedirect("/login")
}

func TestTheListWorksWithTheSocketOff(t *testing.T) {
	client := ownerOnList(t)
	query := url.Values{"project": {"w512-socket-off"}}

	before := len(titles(t, listPage(t, client, query)))
	fileIn(t, client, "w512-socket-off", "Filed with no socket server", "normal")
	if after := len(titles(t, listPage(t, client, query))); after != before+1 {
		t.Errorf("the List shows %d tasks after a filing, want %d", after, before+1)
	}
}

func TestUsersLogOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticated()

	client.WithoutRedirects().Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}
