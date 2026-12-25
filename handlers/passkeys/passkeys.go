// Package passkeys is the page /passkeys, where the owner adds a passkey with a one-time code from the
// console (02#11.1, decision ERG-2543). The session alone adds none.
package passkeys

import (
	"encoding/base64"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Show renders the page.
func Show(r *web.Request) *web.Response {
	return inertia.Render("Passkeys", frame.With(r, inertia.Props{}))
}

// Code is what the page sends to learn the challenge of a new passkey.
type Code struct {
	Code string `json:"code"`
}

// Rules requires the code.
func (f *Code) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required))
}

// Prompt answers with the challenge for a new passkey, when the console's code is good.
func Prompt(r *web.Request) *web.Response {
	form, err := r.Validate[Code]()
	if err != nil {
		return web.Fail(err)
	}
	return Answer(services.From(r).Core.PromptEnrolment(r.Context(), frame.Caller(r), form.Code))
}

// Answer is a prompt, or its refusal in words, as the page's script reads it.
func Answer(p ops.PasskeyPrompt, err error) *web.Response {
	out, ok := services.PasskeyPrompt(p, err)
	if !ok {
		return web.Fail(err)
	}
	return web.JSON(out)
}

// Key is a new passkey as the browser made it, its bytes in base64.
type Key struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	ClientData string `json:"client_data"`
	AuthData   string `json:"auth_data"`
	PublicKey  string `json:"public_key"`
}

// Rules requires the code and the name; the core checks the rest.
func (f *Key) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required), rule.Field(&f.Name, rule.Required))
}

// decoded is the bytes of one part, or none when it is not base64: the core refuses an empty part.
func decoded(part string) []byte {
	b, err := base64.StdEncoding.DecodeString(part)
	if err != nil {
		return nil
	}
	return b
}

// Store keeps the new passkey and says so on the page.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Key]()
	if err != nil {
		return web.Fail(err)
	}
	k, err := services.From(r).Core.RegisterPasskey(r.Context(), frame.Caller(r), domain.PasskeyRegistration{
		Code: form.Code, Name: form.Name, ClientData: decoded(form.ClientData), AuthData: decoded(form.AuthData), PublicKey: decoded(form.PublicKey),
	})
	switch problem, refused := services.Problem(err); {
	case err == nil:
		inertia.Flash(r, "done", "Passkey "+k.Name+" is added.")
	case refused:
		inertia.Flash(r, "problem", problem)
	default:
		return web.Fail(err)
	}
	return web.Redirect("/passkeys")
}
