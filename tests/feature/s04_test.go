package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/handlers/sessions"
	"github.com/zbmowrey/ergon/tests"
)

// S-04, the owner signs in to the dashboard (docs/requirements/system.md; decisions W2-18a-c),
// through the framework's test client with no socket server.

// Every path a guest may open: the pages, a page's own query, the form's address and a path that
// is no page.
var guestPaths = []string{"/", "/login", "/live", "/live?task=0193b6c2-7a1e-7c3d-9a51-2f0c8e4d1b77", "/nowhere", "/tasks/ERG-1"}

// sharedProps are the props every page carries (bootstrap/app.go share, Inertia's own): no task,
// count or name of anyone's work.
var sharedProps = map[string]bool{"name": true, "status": true, "echo": true, "head": true, "errors": true}

func TestS04_AC1_AGuestSeesTheSignInPageAndNothingElse(t *testing.T) {
	client := tests.New(t)
	fileTask(t, client)

	for _, path := range guestPaths {
		res := client.NewBrowser().Get(path).AssertOK().AssertInertia("Login")
		page := pageObject(t, res.Body)
		for prop := range page.Props {
			if !sharedProps[prop] {
				t.Errorf("GET %s as a guest: the sign-in page carries prop %q", path, prop)
			}
		}
		if len(page.LiveProps) != 0 {
			t.Errorf("GET %s as a guest: the page has live props %v", path, page.LiveProps)
		}
	}
	// A signed-in user is sent from the sign-in page to the dashboard, and gets 404 for no page.
	user := client.Create(factories.User)
	signedIn := client.ActingAs(&user).WithoutRedirects()
	signedIn.Get("/").AssertRedirect("/live")
	signedIn.Get("/login").AssertRedirect("/live")
	signedIn.Get("/nowhere").AssertNotFound()
}

func TestS04_AC2_WrongPasswordsAreRefusedAndSlowed(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	// signIn posts the form and reads the form again, as the browser does: the refusal is on it.
	signIn := func(password string) string {
		client.WithoutRedirects().Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertStatus(302)
		errs, _ := pageObject(t, client.Get("/login").Body).Props["errors"].(map[string]any)
		msg, _ := errs["email"].(string)
		return msg
	}

	for i := range sessions.WrongTries {
		if msg := signIn("wrong"); msg == "" || strings.Contains(msg, "Too many") {
			t.Fatalf("wrong password %d: got %q, want the credential refusal", i+1, msg)
		}
		client.WithoutRedirects().Get("/live").AssertRedirect("/login")
	}
	// The limit is reached: the right password is refused too, with the wait.
	if msg := signIn("password"); !strings.Contains(msg, "Too many tries") {
		t.Fatalf("after %d wrong passwords: got %q, want the wait", sessions.WrongTries, msg)
	}
	client.WithoutRedirects().Get("/live").AssertRedirect("/login")

	// Another address is not slowed by these tries.
	client.WithIP("203.0.113.7").Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticated()

	client.Travel(time.Minute + time.Second)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticatedAs(&user)
}
