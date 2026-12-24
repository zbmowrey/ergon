// Package sessions is the owner's sign-in (S-04; docs/04-api.md section 3.4): the sign-in form,
// signing in with wrong passwords slowed, signing out, and the answer for a path that is no page.
package sessions

import (
	"errors"
	"math"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// WrongTries is how many wrong sign-ins one address may make for one email in a minute. The next
// is refused, the right password too, until the minute has passed (S-04 criterion 2, decision
// W2-18b). A sign-in that succeeds clears the count.
const WrongTries = 5

// The sentences the sign-in page shows (docs/12-sign-in-page.md section 6). A refusal is about the
// whole form, so it is an error on "form", not on a field: the page never says which of the two
// was wrong.
const (
	Wrong     = "Wrong email or password."
	TooMany   = "Too many tries. Try again in :seconds seconds."
	SignedOut = "You signed out."
)

// refusal is a failure of the whole form with the sentence the page shows above the fields.
func refusal(sentence string) *web.InputError {
	return &web.InputError{Fields: validation.Errors{{Field: "form", Messages: []string{sentence}}}}
}

// Login is the sign-in form: an email, lowercased, and a password.
type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

// Rules requires both fields and a well-formed email.
func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

// Create shows the sign-in form.
func Create(*web.Request) *web.Response {
	return inertia.Render("Login")
}

// Store signs the user in, or answers with the validation, credential or limit failure.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}
	if err := signIn(r, form); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntendedRoute("dashboard")
}

// signIn tries the password unless the limit is reached. Only a wrong password counts toward the
// limit, and signing in clears the count; once it is reached the form says how long to wait, and
// the page is flashed the same wait in seconds to count down.
func signIn(r *web.Request, form Login) error {
	limit := rate.PerMinute(WrongTries)
	key := "login:" + form.Email + "|" + r.IPNetwork()
	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			inertia.Flash(r, "wait", max(int(math.Ceil(tooMany.RetryAfter.Seconds())), 1))
			err = tooMany.On("form", TooMany)
		}
		return err
	}
	if err := auth.Attempt(r, form.Email, form.Password, false); err != nil {
		if _, wrong := errors.AsType[*web.InputError](err); wrong {
			err = errors.Join(refusal(Wrong), rate.Hit(r, key, limit))
		}
		return err
	}
	return rate.Clear(r, key)
}

// Destroy signs the user out and returns to the sign-in form, which says so once. The session's
// data goes on the server and the session gets a new id (S-04 criterion 4).
func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.Redirect("/login").With("status", SignedOut)
}

// Nowhere answers a path that is no page: a guest is sent to sign in (S-04 criterion 1), a
// signed-in user gets 404.
func Nowhere(r *web.Request) *web.Response {
	if !auth.Check(r) {
		return web.Fail(auth.ErrUnauthenticated)
	}
	return web.Abort(http.StatusNotFound)
}
