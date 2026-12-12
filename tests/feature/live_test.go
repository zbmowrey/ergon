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
		AssertRedirect("/live").
		AssertAuthenticatedAs(&user)

	client.Get("/live").AssertOK().AssertInertia("Live").AssertProp("probes", 0)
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

	page := client.Get("/live").AssertOK().AssertInertia("Live").AssertProp("probes", 0)
	writeProbe(t, client)
	page.ReloadOnly("probes").AssertOK().AssertProp("probes", 1)
}

// The live prop's wiring as the client receives it: the probes count listens for the signal
// event on the private instance channel.
func TestTheLivePropListensOnTheInstanceChannel(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	res := client.ActingAs(&user).Get("/live").AssertOK()
	page := pageObject(t, res.Body)
	listeners := page.LiveProps["probes"].Listeners
	if len(listeners) != 1 || listeners[0].Channel.Name != "ergon.instance" || listeners[0].Channel.Type != "private" ||
		len(listeners[0].Events) != 1 || listeners[0].Events[0] != "signal" {
		t.Errorf("probes listens on %+v; want the signal event on private ergon.instance", listeners)
	}
	if _, ok := page.LiveProps["probe"]; ok {
		t.Error("the probe prop is live with no ?probe= on the page")
	}
}

// R2's server half: with ?probe=<id> a second prop listens on that probe's channel only, so a
// signal for another probe never reaches it.
func TestAProbePropListensOnItsOwnChannelOnly(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	id := writeProbe(t, client)

	res := client.Get("/live?probe="+id).AssertOK().AssertProp("probe.id", id)
	listeners := pageObject(t, res.Body).LiveProps["probe"].Listeners
	if len(listeners) != 1 || listeners[0].Channel.Name != "ergon.task."+id || listeners[0].Events[0] != "signal" {
		t.Errorf("probe listens on %+v; want only private ergon.task.%s", listeners, id)
	}

	client.Get("/live?probe=0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77").AssertOK().AssertProp("probe", nil)
	client.Get("/live?probe=not-a-uuid").AssertNotFound()
}

func TestUsersLogOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticated()

	client.WithoutRedirects().Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}
