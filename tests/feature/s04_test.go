package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/handlers/sessions"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/tests"
)

// S-04, the owner signs in to the dashboard (docs/requirements/system.md; decisions W2-18a-c),
// through the framework's test client with no socket server.

// Every path a guest may open: the pages, a page's own query, the form's address and a path that
// is no page.
var guestPaths = []string{"/", "/login", "/nowhere", "/tasks", "/tasks/ERG-1"}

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
	signedIn.Get("/").AssertRedirect("/tasks")
	signedIn.Get("/login").AssertRedirect("/tasks")
	signedIn.Get("/nowhere").AssertNotFound()
}

func TestS04_AC2_WrongPasswordsAreRefusedAndSlowed(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	// signIn posts the form and reads the form again, as the browser does: the refusal is on it,
	// as an error of the whole form (never of one field), with the wait it flashed, if any.
	signIn := func(password string) (msg string, wait float64) {
		client.WithoutRedirects().Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertStatus(302)
		page := pageObject(t, client.Get("/login").Body)
		errs, _ := page.Props["errors"].(map[string]any)
		if len(errs) > 1 {
			t.Fatalf("the refusal is on more than the whole form: %v", errs)
		}
		msg, _ = errs["form"].(string)
		wait, _ = page.Flash["wait"].(float64)
		return msg, wait
	}

	for i := range sessions.WrongTries {
		if msg, wait := signIn("wrong"); msg != sessions.Wrong || wait != 0 {
			t.Fatalf("wrong password %d: got %q and a wait of %v, want %q and no wait", i+1, msg, wait, sessions.Wrong)
		}
		client.WithoutRedirects().Get("/tasks").AssertRedirect("/login")
	}
	// The limit is reached: the right password is refused too, with the wait in the sentence and,
	// as a number for the page to count down, in the flash.
	msg, wait := signIn("password")
	if wait < 1 || wait > 60 || msg != strings.Replace(sessions.TooMany, ":seconds", strconv.Itoa(int(wait)), 1) {
		t.Fatalf("after %d wrong passwords: got %q and a wait of %v, want the wait in both", sessions.WrongTries, msg, wait)
	}
	client.WithoutRedirects().Get("/tasks").AssertRedirect("/login")

	// Another address is not slowed by these tries.
	client.WithIP("203.0.113.7").Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticated()

	client.Travel(time.Minute + time.Second)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticatedAs(&user)
}

// An IPv6 client owns a whole /64, so a new address in it does not reset the count.
func TestS04_AC2_WrongPasswordsCountPerIPv6Network(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	form := func(password string) url.Values {
		return url.Values{"email": {user.Email}, "password": {password}}
	}

	for range sessions.WrongTries {
		client.WithIP("2001:db8::1").Post("/login", form("wrong"))
	}
	client.WithIP("2001:db8::2").Post("/login", form("password")).AssertGuest()
	client.WithIP("2001:db8:0:1::1").Post("/login", form("password")).AssertAuthenticated()
}

// signedIn signs the user in through the form and returns the client, which keeps the session
// cookie, and that cookie's name and value.
func signedIn(t *testing.T, client *laraveltest.Client, user *models.User) (name, value string) {
	t.Helper()
	res := client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticatedAs(user)
	name = config.From(client.Context()).Session.Cookie
	cookie := res.Cookie(name)
	if cookie == nil || cookie.Value == "" {
		t.Fatalf("no session cookie %q after signing in", name)
	}
	return name, cookie.Value
}

func TestS04_AC3_SessionRoutesRefuseCrossSiteAndRESTIgnoresTheCookie(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	signedIn(t, client, &user)

	// A form another site posts with the owner's cookie and no CSRF token is refused, and the
	// session survives it.
	crossSite := client.WithoutRedirects().WithHeader("Sec-Fetch-Site", "cross-site")
	crossSite.Post("/logout", nil).AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	client.Get("/tasks").AssertOK().AssertInertia("Tasks")
	client.NewBrowser().WithHeader("Sec-Fetch-Site", "cross-site").
		Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertForbidden()

	// REST takes bearer tokens only (API-03): the signed-in cookie opens nothing and writes nothing.
	before := taskCount(t, client)
	client.GetJSON("/api/v1/actors/me").AssertStatus(http.StatusUnauthorized)
	client.PostJSON("/api/v1/tasks", map[string]any{"title": "by cookie"}).AssertStatus(http.StatusUnauthorized)
	if after := taskCount(t, client); after != before {
		t.Errorf("a cookie-only REST write changed the task count from %d to %d", before, after)
	}
}

// Signing out ends the session on the server: the cookie the browser had before is refused when
// it comes back, with the session in memory, with the database sessions production uses, and
// when the environment asks for cookie sessions, which Ergon keeps in the database (W2-18c).
func TestS04_AC4_SignOutEndsTheSessionOnTheServer(t *testing.T) {
	for _, driver := range []string{"memory", "database", "cookie"} {
		t.Run(driver, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": driver}))
			if got := config.From(client.Context()).Session.Driver; got == "cookie" {
				t.Fatal("sessions are kept in the browser's cookie, where sign-out cannot end them")
			}
			user := client.Create(factories.User)
			name, old := signedIn(t, client, &user)
			client.NewBrowser().WithCookie(name, old).Get("/tasks").AssertOK()

			client.WithoutRedirects().Post("/logout", nil).AssertRedirect("/login").AssertGuest()
			// The sign-in page says so once.
			for _, want := range []any{sessions.SignedOut, nil} {
				if got := pageObject(t, client.Get("/login").Body).Props["status"]; got != want {
					t.Errorf("the sign-in page's status after sign-out: got %v, want %v", got, want)
				}
			}

			client.NewBrowser().WithCookie(name, old).WithoutRedirects().Get("/tasks").AssertRedirect("/login")
			client.WithoutRedirects().Get("/tasks").AssertRedirect("/login")
		})
	}
}
